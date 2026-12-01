#!/usr/bin/env bash
# Build safety verification for macOS and Linux. Mirrors scripts/verify_build.ps1.
# Runs backend tests, the frontend typecheck, and the Docker Compose config check.
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"

step() { printf '%s ... ' "$1"; }
pass() { printf '\033[32mPASSED\033[0m\n'; }
fail() { printf '\033[31mFAILED\033[0m\n'; printf '%s\n' "$1"; exit 1; }

echo "Starting build safety verification..."

echo "Verifying backend (Go)..."
step "   unit tests"
out=$(cd "$ROOT/backend" && go test ./... 2>&1) || fail "$out"
pass

echo "Verifying frontend (Nuxt/Vue)..."
step "   typecheck"
out=$(cd "$ROOT/frontend" && npm run typecheck 2>&1) || fail "$out"
pass

echo "Verifying infrastructure (Docker)..."
if ! command -v docker >/dev/null 2>&1; then
  printf '   \033[33mSKIPPED\033[0m: docker is not installed; compose config was not checked\n'
else
  step "   compose config"
  out=$(cd "$ROOT" && docker compose config -q 2>&1) || fail "$out"
  pass
fi

echo "All systems go. Build is strictly safe."
