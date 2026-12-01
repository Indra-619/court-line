# Architecture

CourtLine is a fullstack court-booking application: a Go/Gin backend, a
Nuxt 3 frontend, and MongoDB, wired together with Docker Compose. This
document describes the layered backend design and the dependency-injection
shape it uses today.

## Backend layering

```
cmd/server/main.go
        │  constructs mongo client, config, repositories, handlers
        ▼
internal/handlers ──► internal/domain/repository (interfaces)
                              ▲
                              │ implements
        internal/infrastructure (Mongo repos)
                              │
                    internal/models (BSON structs)
```

- **`internal/handlers`** – HTTP handlers (Gin). They depend only on the
  repository interfaces, never on the Mongo driver directly.
- **`internal/domain/entity`** – pure domain structs (`Court`, `Booking`,
  `User`, `BookingStatus`) with no persistence or JSON tags.
- **`internal/domain/repository`** – the `CourtRepository`,
  `BookingRepository`, and `UserRepository` interfaces, in domain terms.
- **`internal/infrastructure`** – Mongo implementations of those interfaces
  (`MongoCourtRepo`, `MongoBookingRepo`, `MongoUserRepo`), mapping between
  `internal/models` BSON structs (the wire format) and domain entities.
- **`internal/models`** – MongoDB/BSON persistence structs for the
  `booklapangan` database, kept separate from the domain layer.

Shared, dependency-free packages live under `pkg/`:

| Package | Responsibility |
|---|---|
| `pkg/config` | Fail-fast config loading (`MustLoad`, `JWTSecret`) |
| `pkg/validate` | Strict date (`YYYY-MM-DD`) and clock (`HH:MM`) validation, past-date check |
| `pkg/pricing` | Minute-based duration/price calculation and interval overlap detection |
| `pkg/result` | Generic `Result[T]` value-or-error container |

## Dependency injection

In the target design, `cmd/server/main.go` is the composition root: it loads
config, builds the Mongo client, constructs the infrastructure repositories,
injects them into handler structs, and passes the handlers to
`routes.SetupRouter(deps)`. Nothing outside `main` touches the global
environment or a package-level database handle.

Handlers depend only on repository interfaces from `internal/domain`.
`cmd/server/main.go` builds the Mongo repositories and passes them in, and
`routes.SetupRouter(deps)` receives its handlers the same way. The
`internal/database` package owns only the connection and index creation.

## Authentication flow

Google OAuth with a one-time exchange code instead of a JWT in the URL:

```mermaid
sequenceDiagram
    participant B as Browser
    participant F as Frontend (Nuxt)
    participant S as Backend (Gin)
    participant G as Google OAuth

    B->>S: GET /auth/google
    S->>S: generate random 32-byte state
    S-->>B: Set-Cookie oauth_state (HttpOnly) + 307 redirect
    B->>G: authorization request with state
    G-->>B: 302 /auth/google/callback?code=...&state=...
    B->>S: GET /auth/google/callback?code=...&state=...
    S->>S: constant-time state validation vs cookie, then clear cookie
    S->>G: exchange authorization code, fetch userinfo
    S->>S: upsert user in MongoDB (role "user" on insert)
    S->>S: issue single-use exchange code (5 min TTL, in-memory)
    S-->>B: 307 FRONTEND_URL/auth/callback?code=<exchange-code>
    B->>F: lands on callback page
    F->>S: POST /auth/exchange {code}
    S->>S: consume code exactly once (delete on use, expiry checked)
    S-->>F: 200 {token: JWT, 24h, HS256, userId claim}
    F->>S: subsequent requests with Authorization: Bearer <JWT>
```

Key properties:

- The OAuth `state` is cryptographically random and compared with
  `crypto/subtle.ConstantTimeCompare`; a missing or mismatched state is a 400.
- The Google access token never reaches the browser; only the short-lived,
  single-use exchange code does.
- `AuthMiddleware` verifies the JWT (HMAC-only) and puts the user's ObjectID
  into the Gin context; `OptionalAuthMiddleware` does the same without
  rejecting anonymous requests.
- `AdminMiddleware` enforces RBAC: it resolves the user's `role` from the
  `users` collection (via an injectable `userRoleLookup`, so it is unit
  testable) and returns 403 unless the role is `admin`. Admin routes:
  `POST/PUT/DELETE /api/courts`.

## Booking flow

`POST /api/bookings` (authenticated):

1. **Validation** (`pkg/validate`): date must be a real `YYYY-MM-DD` calendar
   date and not in the past; start/end must be strict zero-padded `HH:MM`;
   end must be after start. Failures return 400 with a specific message.
2. **Court lookup**: invalid ObjectID → 400, unknown court → 404.
3. **Pricing** (`pkg/pricing.CalculateHours`): exact minute-based duration
   (`(end-start)/60`) multiplied by `pricePerHour` — no whole-hour rounding.
4. **Overlap prevention**: existing `pending`/`confirmed` bookings for the
   same `{courtId, date}` (compound index created at startup) are checked
   with `pricing.Overlaps` using half-open `[start, end)` intervals, so
   back-to-back bookings are allowed. A conflict returns **409** with the
   conflicting slot, which the frontend's BookingForm surfaces to the user.
5. **Insert** with status `pending` → 201.

This is a check-then-insert; on a standalone Mongo without transactions there
is a small race window, an accepted trade-off at this project's scale.

## Data exposure / PII

`GET /api/courts/:id/bookings` is public, so responses are projected into
`BookingPublicView` (id, date, start/end time, status only). Customer name
and phone are never returned to unauthenticated callers. `GET /api/bookings`
returns only the authenticated user's own bookings.

## Security controls

- **JWT fail-fast config**: `config.MustLoad()` runs first in `main`; the
  process exits if `JWT_SECRET` is missing or equals a known insecure default.
- **RBAC**: `AdminMiddleware` gates court writes (see auth flow above).
- **PII redaction**: public booking listings strip customer data.
- **One-time exchange codes**: no JWT or Google token in URLs.
- **Containers**: backend and frontend images are multi-stage, pinned
  (`golang:1.27-alpine`, `alpine:3.20`, `node:22-alpine`, `mongo:7.0`), and
  run as non-root users (`app` / `node`). Mongo has no published host port —
  it is reachable only on the internal `app-network`.
- **Healthchecks**: all three compose services define healthchecks, and
  `backend` waits for `mongo` to be healthy before starting. The backend and
  frontend images also declare a `HEALTHCHECK`, so they report health when run
  without compose.
- **Rate limits**: `/auth/*` is limited to 20 requests per minute per client
  IP. `POST` and `DELETE` on `/api/bookings` are limited to 30 per minute per
  IP, before authentication, so anonymous write spam is counted too. Reads are
  not limited. The client IP is only taken from `X-Forwarded-For` when the
  peer is in `TRUSTED_PROXIES`.
- **Security headers**: every API response sends `nosniff`, `X-Frame-Options:
  DENY`, `Referrer-Policy: no-referrer`, a strict CSP (`default-src 'none'`),
  and `Cross-Origin-Resource-Policy: same-site`. HSTS is added when cookies are
  `Secure`. The frontend sends `nosniff`, `DENY`, a referrer policy, and a
  `Permissions-Policy`. A frontend CSP is not set yet, because Nuxt inlines
  scripts and needs per-request nonces.
- **Request size**: bodies are capped at 1 MiB, enforced with
  `http.MaxBytesReader` on every request.
- **Admin audit log**: each successful court create, update, or delete, and
  each booking status change, emits an `admin_action` structured log entry
  (action, target, acting admin, client IP). These are log lines, not a
  queryable store.
- **CORS**: explicit origin allowlist (`localhost:3000`, `frontend:3000`)
  with credentials.

## Listing and paging

List endpoints take `limit` (default 50, max 100) and `offset`. The database
applies both, sorted by `_id` so consecutive pages never skip or repeat a
document. `GET /api/courts/:id/bookings` also takes an optional
`date=YYYY-MM-DD`, filtered in the database, which the availability calendar
uses to load one day.

## Session management

- **Access token**: JWT (HS256), 30-minute default expiry (`JWT_TTL_MINUTES`,
  clamped to 5–1440), carrying a unique `jti` claim.
- **Refresh token**: 32-byte `crypto/rand` hex, 30-day TTL. It is set as an
  `HttpOnly` cookie named `refresh_token`, scoped to path `/auth`, by
  `POST /auth/exchange` and `POST /auth/refresh`. It is never returned in a
  JSON body, and `POST /auth/refresh` ignores any token sent in the body.
  Only its SHA-256 hash is persisted (`refresh_tokens` collection, TTL index
  on `expiresAt`). Cookies use `SameSite=None; Secure` when `COOKIE_SECURE`
  is on, and `SameSite=Lax` otherwise.
- **Rotation**: every successful `POST /auth/refresh` deletes the presented
  token and issues a new pair, so a refresh token is single-use.
- **Logout**: `POST /auth/logout` deletes all refresh tokens for the user,
  clears the refresh cookie, and blacklists the current JWT's `jti`
  (`revoked_tokens` collection, TTL index) until it expires naturally;
  `AuthMiddleware` rejects blacklisted `jti`s.

## Booking consistency

Double-booking is prevented by the database, not by the application alone:

- Each pending or confirmed booking holds one `booking_slots` document per
  minute of its time range, with a unique index on `(courtId, date, minute)`.
- `Create` inserts the booking, then reserves its minutes. A conflict returns
  `ErrConflict`, which the handler maps to HTTP 409, and the booking is
  removed.
- Cancelling a booking releases its minutes. Completed bookings keep their
  minutes, which are only released by cancellation.
- On every startup `ReconcileSlots` frees minutes held by inactive bookings,
  and `BackfillSlots` reserves minutes for active bookings created before slot
  reservation existed. Legacy rows that overlap or are malformed are skipped
  and reported in the log.
- A crash between inserting a booking and reserving its minutes leaves that
  booking without minutes until the next startup backfills it.

## CI pipeline

GitHub Actions (`.github/workflows/ci.yml`) runs on pushes to `main` and on
all pull requests:

- **backend** job: Go version pinned via `go.mod`; a `mongo:7.0` service
  backs the integration tests (`MONGODB_TEST_URI`). Runs `go vet ./...`,
  `go build ./...`, `go test -race -coverprofile=coverage.out ./...`, a
  `govulncheck` scan, then uploads the coverage artifact.
- **backend** job also enforces a **coverage gate**: the job fails when total
  statement coverage drops below 40%.
- **frontend** job: Node 22, `npm ci`, a production dependency audit,
  typecheck, `npm test` (Vitest), and `npm run build` (Nuxt production build).

`scripts/verify_build.sh` runs the same backend tests, frontend typecheck, and
compose check locally on macOS and Linux (`scripts/verify_build.ps1` does the
same in PowerShell).

API contract: `docs/openapi.yaml` (OpenAPI 3.0.3) describes every registered
route.

## Frontend notes

The Nuxt 3 app talks to the backend through `runtimeConfig.public.apiBase`;
auth state lives in the `useAuth` composable. The access token is kept in
`localStorage` for its 30-minute lifetime, and the user is fetched from
`/auth/me`. The refresh token is an `HttpOnly` cookie that the browser sends
on `/auth/refresh`, `/auth/exchange`, and `/auth/logout` (`credentials:
'include'`), so page scripts cannot read it. Devtools are disabled in
production builds, and the 409 conflict response is shown in the BookingForm.
The home page loads courts with `useAsyncData`, so the list is server-rendered
and reused when the user returns to it. Unit tests (Vitest) cover pure helpers
such as the post-login redirect check; `useAuth` and components are not tested
yet.
The API base must be set in production (`NUXT_PUBLIC_API_BASE`); the server
refuses to start without it.
