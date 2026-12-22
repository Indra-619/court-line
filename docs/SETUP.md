# ⚙️ Setup Guide

Welcome to the setup guide for **CourtLine**. Follow these steps to get your development environment ready in minutes.

---

## 📋 Prerequisites

Before we begin, ensure you have the necessary tools installed.

### 🐳 Docker (Recommended)
The easiest way to run the project.
- **Docker** & **Docker Compose**

### 🛠️ Manual Setup
If you prefer running services individually on your machine.
- **Go** (v1.27+, see `backend/go.mod`)
- **Node.js** (v22+) & **npm**
- **MongoDB** (Local instance or Atlas URI)

---

## 1. 📥 Clone the Repository

Get the code on your local machine:

```bash
git clone https://github.com/Indra-619/court-line.git
cd court-line
```

## 2. ✅ Verify Installation

Run our safety script to ensure your environment is ready (Go, Node, Docker modules):

```powershell
# Run verification script
.\scripts\verify_build.ps1
```

---

## 3. 🔐 Environment Configuration

We use environment variables to keep secrets safe.

1. **Copy the example file**:
   ```bash
   cp .env.example .env
   ```

2. **Configure keys** in `.env`:

   | Variable | Description |
   | :--- | :--- |
   | `MONGODB_URI` | Connection string (e.g., `mongodb://localhost:27017/booklapangan`) |
   | `GOOGLE_CLIENT_ID` | OAuth Client ID from Google Cloud Console |
   | `GOOGLE_CLIENT_SECRET` | OAuth Client Secret |
   | `JWT_SECRET` | Secret key for signing session tokens |
   | `COOKIE_SECURE` | Set to `true` in production (HTTPS) to mark session cookies as Secure |

---

## 4. 🚀 Running the App

Choose your preferred method below.

### Option A: Docker (✨ Recommended)

This builds and starts the **Backend**, **Frontend**, and **MongoDB** automatically.

```bash
docker-compose up --build
```

| Service | URL |
| :--- | :--- |
| **Frontend** | [http://localhost:3000](http://localhost:3000) |
| **Backend API** | [http://localhost:8080](http://localhost:8080) |
| **MongoDB** | `localhost:27017` |

### Option B: Manual Execution

#### 🖥️ Backend (Go)
```bash
cd backend
go mod download
go run cmd/server/main.go
```

#### 🎨 Frontend (Nuxt 3)
```bash
cd frontend
npm install
npm run dev
```

---

## 🆘 Troubleshooting

- **🚧 Port Conflicts**: Check if ports `3000`, `8080`, or `27017` are already in use.
- **🔌 Database Connection**: Ensure `MONGODB_URI` is correct if running manually.

---

## 👤 Admin user

Court management endpoints (`POST`/`PUT`/`DELETE /api/courts`) require the `admin` role. New users are created with the `user` role on first Google sign-in.

To promote a user to admin, sign in once with their Google account, then run:

```bash
./scripts/seed_admin.sh user@example.com
```

This requires `mongosh` and a running MongoDB at `mongodb://localhost:27017/booklapangan`.

With Docker Compose, MongoDB is not published on the host, so promote the first admin inside the container:

```bash
docker compose exec mongo mongosh booklapangan --eval 'db.users.updateOne({email:"user@example.com"},{$set:{role:"admin"}})'
```

After the first admin exists, add the others from the **Users** page.
