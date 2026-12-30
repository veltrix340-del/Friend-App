# Social Travel & Ride-Sharing Backend

A calm, lightweight **Go + PostgreSQL** API designed to run easily on a modest Ubuntu PC or VPS (no Redis, Kafka, or microservices).

> **"Travel your way. Meet people going your way."**

## What Is Included (Balanced MVP)

- **Auth**: Register, Login, OTP verification, Argon2id password hashing, JWT access tokens + rotating refresh tokens, Logout
- **Users & Vehicles**: Own/public profiles, cars, motorcycles, and scooters (2-wheelers capped at 1 passenger seat)
- **Journeys & Route Matching**: Create, discover (browse **or** route-overlap scoring with reasons), view, mine, start, complete, cancel
- **Requests (Zero Overbooking)**: Send, list sent/received, accept/reject/cancel using PostgreSQL transactions and row locking (`SELECT ... FOR UPDATE`)
- **Limited Messaging**: Tied to a journey request, enforces pre-acceptance message limits, block checks, and closes after reject/cancel
- **Expenses & Payments**: Exact **integer paise** splits (`equal`, `distance`, `custom`), approve/dispute, claim payment (cash / external UPI), receiver confirmation
- **Social, Safety & Notifications**: Connections, reviews (only after completed shared journeys), block, report, notification history
- **Hosting-ready**: Auto-migrations embedded in the binary, per-IP rate limiting, 1 MB payload cap, DB-backed `/health`, Docker Compose, Caddy HTTPS, systemd unit, and backup script

## Quick Start (Host with Docker Compose — Recommended)

1. Copy the env template and set real secrets:
   ```bash
   cd travel-backend
   cp .env.example .env
   # Edit .env: set POSTGRES_PASSWORD and a 32+ char JWT_SECRET (openssl rand -hex 32)
   ```

2. Start PostgreSQL + Go API (migrations run automatically on boot):
   ```bash
   docker compose up -d --build
   ```

3. Verify it is healthy:
   ```bash
   curl http://127.0.0.1:8080/health
   # {"status":"ok"}
   ```

PostgreSQL is **not** exposed to the public internet, and the API binds to `127.0.0.1:8080` only.

## Expose Over HTTPS (Pick One)

### Option A: Cloudflare Tunnel (Best for a friend's home PC)
No port forwarding or static IP needed:
```bash
cloudflared tunnel login
cloudflared tunnel create travel-api
cloudflared tunnel route dns travel-api api.yourdomain.com
cloudflared tunnel run --url http://127.0.0.1:8080 travel-api
```

### Option B: Caddy (VPS / server with public IP)
Edit `travel-backend/Caddyfile` with your domain and run:
```bash
sudo cp Caddyfile /etc/caddy/Caddyfile
sudo systemctl reload caddy
```

## Backups

Add a daily cron job (keeps the last 14 days):
```bash
chmod +x /opt/travel-backend/backup.sh
# crontab -e
0 3 * * * /opt/travel-backend/backup.sh
```

## API Overview (`/api/v1`)

| Group | Endpoints |
|---|---|
| Health | `GET /health` |
| Auth | `POST /auth/register`, `POST /auth/login`, `POST /auth/verify-otp`, `POST /auth/refresh`, `POST /auth/logout` |
| Users | `GET /users/me`, `PUT /users/me`, `GET /users/{id}` |
| Vehicles | `POST /vehicles`, `GET /vehicles`, `DELETE /vehicles/{id}` |
| Journeys | `POST /journeys`, `GET /journeys`, `GET /journeys/mine`, `GET /journeys/{id}`, `DELETE /journeys/{id}`, `POST /journeys/{id}/start`, `POST /journeys/{id}/complete` |
| Requests | `POST /journeys/{id}/requests`, `GET /requests/sent`, `GET /requests/received`, `POST /requests/{id}/accept`, `POST /requests/{id}/reject`, `POST /requests/{id}/cancel` |
| Messages | `GET /requests/{id}/messages`, `POST /requests/{id}/messages` |
| Expenses | `POST /journeys/{id}/expenses`, `GET /journeys/{id}/expenses`, `POST /expenses/{id}/approve`, `POST /expenses/{id}/dispute` |
| Payments | `POST /expense-shares/{id}/payments`, `POST /payments/{id}/confirm`, `GET /journeys/{id}/payments` |
| Social & Safety | `POST /connections`, `GET /connections`, `POST /connections/{id}/accept`, `POST /connections/{id}/reject`, `POST /journeys/{id}/reviews`, `POST /safety/block`, `POST /safety/report`, `GET /notifications`, `POST /notifications/{id}/read` |

## Local Development (Without Docker)

```powershell
cd travel-backend
go mod tidy
go test ./...
# Set DATABASE_URL in your shell, then:
go run ./cmd/server
```

*(Note: OTP codes are currently logged to stdout as `otp_dev_only` during registration. Hook up an SMS/email provider before public launch.)*

