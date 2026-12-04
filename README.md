# URL Shortener

A full-stack URL shortener with accounts, custom aliases, expiring and click-limited links, QR codes and privacy-respecting analytics.

- **Frontend:** React 19, TypeScript, Vite, Tailwind CSS v4, React Router, Axios, Recharts
- **Backend:** Go, Chi, REST, pgx, embedded SQL migrations
- **Data:** PostgreSQL (source of truth) and Redis (redirect cache and token denylist)
- **Auth:** JWT access tokens, rotating refresh tokens in HTTP-only cookies, bcrypt
- **Tooling:** Docker, Docker Compose, OpenAPI 3 + Swagger UI, Go tests, Vitest

---

## Contents

1. [Features](#features)
2. [Architecture](#architecture)
3. [Quick start (Docker)](#quick-start-docker)
4. [Local development](#local-development)
5. [Configuration](#configuration)
6. [Project structure](#project-structure)
7. [API](#api)
8. [Redirects and caching](#redirects-and-caching)
9. [Authentication](#authentication)
10. [Analytics and privacy](#analytics-and-privacy)
11. [Security](#security)
12. [Database and migrations](#database-and-migrations)
13. [Testing](#testing)
14. [Known limitations](#known-limitations)
15. [Troubleshooting](#troubleshooting)

---

## Features

**Shortening**
- Guest shortening from the landing page. Guest links are basic and expire after `GUEST_LINK_TTL` (30 days by default).
- URL validation: only `http`/`https`, no embedded credentials, maximum length, no private, loopback or link-local targets, no links back to the shortener itself, and an optional blocklist of domains.
- Random 7-character base62 codes from `crypto/rand`, retried on collision. The code grows longer if collisions keep happening. Reserved words are never generated.
- Custom aliases (3–32 characters of letters, digits, `-` and `_`). Words used by the app's own routes, such as `api`, `login` and `dashboard`, are reserved.
- Optional title, expiry date and click limit. One-click copy and QR codes (PNG, downloadable).

**Dashboard**
- Summary stats: total links, total clicks, active, expired and inactive links, and clicks in the selected period.
- The link list supports search across URL, alias and title, status filters (all, active, inactive, expired), sorting by newest, oldest, most or fewest clicks, and pagination. These are kept in the URL so the view can be shared and survives a reload.
- Edit the destination, alias, title, expiry and click limit. Enable or disable a link, delete it, and opt in to public stats.

**Analytics** (charts drawn with Recharts)
- Overview: daily clicks, weekly clicks over 12 weeks, top links, recent clicks, and breakdowns by referrer, device, browser and OS.
- Per-link: the same breakdowns plus a paginated click log.
- Public stats page at `/stats/<code>`, only for links whose owner opted in.

**Abuse prevention:** per-IP rate limits (separate for the API, auth, link creation and redirects), request body size limits, a domain blocklist and click limits.

---

## Architecture

```mermaid
flowchart LR
    B[Browser] -->|":3000"| N[nginx<br/>static SPA + reverse proxy]
    N -->|"/api/*, /health, /ready"| A[Go API<br/>Chi]
    N -->|"/&lt;code&gt;"| A
    A -->|pgx pool| P[(PostgreSQL)]
    A -->|cache-aside, denylist| R[(Redis)]
    A -.->|async click queue| W[Click workers] --> P
```

In Docker the browser sees **one origin**. nginx serves the built SPA and proxies three kinds of request to the API: `/api/*`, `/health` and `/ready`, and single-segment short-code paths. The API container is not published to the host.

Single origin means:
- the refresh cookie can be `SameSite=Strict`;
- CORS is not needed;
- nginx is the only client the API trusts for the real client IP (`TRUST_PROXY=true`).

Backend layering:

```
handlers (HTTP, JSON, cookies)  →  services (business rules)  →  repository (SQL via pgx)
                                     ↘ cache (Redis)   ↘ click recorder (bounded queue + workers)
```

---

## Quick start (Docker)

Requirements: Docker with Compose v2.

```powershell
Copy-Item .env.example .env
```

Edit `.env` and set at least:
- `POSTGRES_PASSWORD` to a strong password;
- `JWT_SECRET` to 32 or more random characters, e.g. from `openssl rand -base64 48`.

Then build and start the stack:

```powershell
docker compose up --build -d
```

Then open:

| What | URL |
|---|---|
| App | http://localhost:3000 |
| Swagger UI | http://localhost:3000/api/docs |
| OpenAPI spec | http://localhost:3000/api/openapi.yaml |
| Health / readiness | http://localhost:3000/health, http://localhost:3000/ready |

Migrations run automatically on API start (`AUTO_MIGRATE=true`). Postgres data persists in the `postgres-data` volume. Redis is a cache only and keeps no data on disk.

Stop the stack with `docker compose down`. Add `-v` to also delete the database volume.

---

## Local development

Requirements:
- Go 1.27+
- Node 22.12+
- PostgreSQL 14+ and Redis 7+. You can start just these two with Compose: `docker compose up -d postgres redis`, after adding a `ports:` mapping to each, or use local installs.

### Backend

```powershell
cd backend
$env:DATABASE_URL = "postgres://USER:PASSWORD@localhost:5432/urlshortener?sslmode=disable"
$env:REDIS_URL = "redis://localhost:6379/0"
$env:JWT_SECRET = "<at least 32 random characters>"
go run ./cmd/api
```

The API listens on `:8080`, and its defaults expect the Vite dev server on `http://localhost:5173`. Redis is optional: without `REDIS_URL` the API runs uncached, and if Redis becomes unreachable the API logs a warning and reads from Postgres.

Run migrations by hand with:

```powershell
go run ./cmd/migrate up
go run ./cmd/migrate status
go run ./cmd/migrate down 1
```

### Frontend

```powershell
cd frontend
npm install
npm run dev
```

The Vite dev server proxies `/api` to `http://localhost:8080`. Set `VITE_API_PROXY_TARGET` to proxy somewhere else. Because of the proxy, cookies work the same way they do in production.

Scripts: `npm run dev`, `build`, `preview`, `lint`, `typecheck`, `test`, `test:watch`.

---

## Configuration

All backend configuration comes from environment variables, which are validated at startup. The main ones:

| Variable | Default | Notes |
|---|---|---|
| `APP_ENV` | `development` | `production` requires `COOKIE_SECURE=true` |
| `HTTP_ADDR` | `:8080` | |
| `BASE_URL` | `http://localhost:8080` | Origin used to build short links (`http://localhost:3000` in Compose) |
| `FRONTEND_URL` | `http://localhost:5173` | Used for links back to the app |
| `CORS_ALLOWED_ORIGINS` | `http://localhost:5173` | Comma-separated |
| `DATABASE_URL` | — (required) | |
| `DB_MAX_CONNS` / `DB_MIN_CONNS` | `20` / `2` | pgx pool size |
| `AUTO_MIGRATE` | `true` | Apply migrations on start |
| `REDIS_URL` | empty (cache off) | |
| `CACHE_TTL` / `NEGATIVE_CACHE_TTL` | `1h` / `30s` | Redirect cache; never outlives a link's expiry |
| `JWT_SECRET` | — (required, ≥32 chars) | |
| `ACCESS_TOKEN_TTL` / `REFRESH_TOKEN_TTL` | `15m` / `168h` | |
| `BCRYPT_COST` | `12` | |
| `COOKIE_SECURE` / `COOKIE_DOMAIN` | `false` / empty | Set `COOKIE_SECURE=true` behind HTTPS |
| `TRUST_PROXY` | `false` | Trust `X-Real-IP`/`X-Forwarded-For`; only behind a proxy you control |
| `SHORT_CODE_LENGTH` | `7` | 5–16 |
| `GUEST_LINK_TTL` | `720h` | |
| `MAX_URL_LENGTH` | `2048` | |
| `BLOCKED_DOMAINS` | empty | Comma-separated; subdomains included |
| `ALLOW_PRIVATE_TARGETS` | `false` | Allow shortening private or loopback hosts (dev only) |
| `RATE_LIMIT_*_PER_MIN` | API 300, auth 10, create 30, redirect 600 | Per client IP |
| `CLICK_QUEUE_SIZE` / `CLICK_WORKERS` | `10000` / `4` | Async click recording |
| `SHUTDOWN_TIMEOUT` | `15s` | Graceful shutdown budget |

Frontend build-time variables:
- `VITE_API_BASE_URL`, default `/api/v1`;
- `VITE_API_PROXY_TARGET`, used by the dev server only.

`.env.example` contains placeholders only. Never commit a real `.env`.

---

## Project structure

```
backend/
  cmd/api/             API entry point (wiring, graceful shutdown)
  cmd/migrate/         Migration CLI (up | down N | status)
  api/                 OpenAPI spec + Swagger UI handler
  migrations/          Embedded SQL migrations (up/down)
  internal/
    config/            Env config + validation
    database/          pgx pool, migrator (advisory-locked, transactional)
    models/            Domain types
    repository/        Interfaces, PostgreSQL implementation, in-memory fakes for tests
    services/          URL, redirect, auth, analytics, click recorder, code generator
    cache/             Redis cache-aside store and token denylist (+ no-op store)
    auth/              bcrypt hasher, JWT manager, opaque refresh tokens
    middleware/        Auth, rate limiting, logging, security headers, body limits
    handlers/          HTTP handlers
    routes/            Router assembly
    validators/        URL/alias/email/password validation, reserved aliases
    useragent/         Coarse device/browser/OS parsing, referrer domain
    apperror/, httpx/  Typed errors and JSON helpers
frontend/
  src/
    components/        UI kit, forms, tables, charts, modals
    pages/             Landing, auth, dashboard, links, link detail, analytics, settings, public stats
    layouts/ routes/   Public/dashboard layouts, route table, auth guards
    context/ hooks/    Auth + toast providers, data-fetching and utility hooks
    services/          Axios client (token refresh) and API wrappers
    utils/ types/      Formatting, validation, error helpers, API types
  nginx.conf.template  Web server + reverse proxy (rendered with envsubst at container start)
infra/                 AWS CDK app (CloudFront, ECS Fargate, RDS, ElastiCache), cdk-nag, smoke test
docs/aws-deployment.md AWS architecture, costs, deploy and operations guide
docker-compose.yml     Postgres, Redis, API, frontend
```

---

## API

The full contract is in [`backend/api/openapi.yaml`](backend/api/openapi.yaml), and you can browse it in Swagger UI at `/api/docs`. All JSON endpoints live under `/api/v1`.

| Method | Path | Auth | Description |
|---|---|---|---|
| POST | `/auth/register` | — | Create an account; returns an access token and sets the refresh cookie |
| POST | `/auth/login` | — | Log in |
| POST | `/auth/refresh` | cookie | Rotate the refresh token, issue a new access token |
| POST | `/auth/logout` | optional | Revoke the session; denylist the access token |
| GET / PATCH | `/auth/me` | ✔ | Current user / update the name |
| PUT | `/auth/password` | ✔ | Change the password (revokes all other sessions) |
| POST | `/urls` | optional | Shorten (guests: basic links with an enforced expiry) |
| GET | `/urls` | ✔ | List: `search`, `status` (`all`, `active`, `inactive`, `expired`), `sort` (`created_at`, `click_count`), `order` (`asc`, `desc`), `page`, `page_size` |
| GET / PUT / DELETE | `/urls/{id}` | ✔ | Read / partial update / delete (owner only) |
| GET | `/analytics/overview?days=30` | ✔ | Account-wide analytics |
| GET | `/analytics/urls/{id}?days=30` | ✔ | Per-link analytics |
| GET | `/analytics/urls/{id}/clicks` | ✔ | Paginated click log |
| GET | `/qr/{code}?size=256&download=1` | — | QR code PNG |
| GET | `/public/stats/{code}` | — | Public stats (only for links that opted in) |
| GET | `/{code}` (root) | — | Redirect |
| GET | `/health`, `/ready` (root) | — | Liveness; readiness (Postgres required, Redis reported) |

In `PUT /urls/{id}`, a field you leave out is unchanged and an explicit `null` clears it. For example, `"expires_at": null` removes the expiry.

Errors share one envelope:

```json
{ "error": { "code": "validation_error", "message": "please correct the highlighted fields",
             "fields": { "url": "only http and https URLs are allowed" } } }
```

Status codes:
- `401` unauthenticated;
- `404` not found, including other users' links, so ownership is not revealed;
- `409` alias or email taken;
- `410` link gone;
- `413` body too large;
- `422` validation;
- `429` rate limited, with `Retry-After`.

5xx responses never include internal details. The details are logged with the request ID.

Example:

```bash
curl -s -X POST http://localhost:3000/api/v1/urls \
  -H 'Content-Type: application/json' \
  -d '{"url":"https://example.com/some/long/path"}'
```

---

## Redirects and caching

```mermaid
sequenceDiagram
    participant C as Client
    participant A as API
    participant R as Redis
    participant P as Postgres
    C->>A: GET /abc1234
    A->>R: GET url:abc1234
    alt cache hit
        R-->>A: link snapshot
    else miss / Redis down
        A->>P: SELECT by short_code
        A->>R: SET url:abc1234 (TTL ≤ link expiry)
    end
    A->>A: check deleted / inactive / expired / click limit
    A-->>C: 302 Location (Cache-Control: no-store)
    A-)P: record click (async queue)
```

How the cache works:
- **Cache-aside.** Each key `url:<code>` holds a snapshot of the link. Its TTL is `CACHE_TTL`, cut down to the link's remaining lifetime when that is shorter.
- **Negative cache.** Unknown codes are cached for `NEGATIVE_CACHE_TTL`, so a burst of lookups for a missing code does not reach Postgres.
- **Invalidation.** Create, update (both the old and the new code) and delete remove the cached entry.
- **Fallback.** Any Redis error falls back to Postgres; redirects keep working with Redis down.
- **Responses.** Redirects are `302` with `no-store`, so every click reaches the server and is counted.
  - Unknown codes get `404`.
  - Deleted, inactive, expired or limit-reached links get `410` with a reason.
  - Both are shown as a small HTML page.
- **Click limits.** These use an atomic conditional `UPDATE`, so a limit is never exceeded under concurrency.
- **Click recording.** Clicks go to a bounded in-memory queue and are written by worker goroutines.
  - If the queue is full, the click is written synchronously instead.
  - On shutdown, the queue is drained.
  - A failure to record analytics never breaks a redirect.

---

## Authentication

```
login/register ──► access JWT (15 min, in memory only)  +  refresh token (7 days, HTTP-only cookie)
API call ──► Authorization: Bearer <JWT> ──► 401? ──► POST /auth/refresh (cookie) ──► retry once
```

**Passwords**
- Passwords are hashed with bcrypt (cost 12).
- Logins for unknown emails still run a dummy bcrypt comparison, so response timing does not reveal whether an account exists.

**Access tokens**
- Access tokens are HS256 JWTs with `iss`, `aud`, `exp` and `jti`, plus a session ID.
- The frontend keeps them **in memory only**, never in `localStorage`.

**Refresh tokens**
- Refresh tokens are random, opaque values, and only their SHA-256 hash is stored.
- They live in an `HttpOnly`, `SameSite=Strict` cookie scoped to `/api/v1/auth`, with `Secure` set by configuration.
- Every refresh **rotates** the token. Reusing an old token revokes the whole token family, which detects theft.

**Logout** revokes the session and adds the access token's `jti` to a Redis denylist until the token expires.

**Frontend**
- The Axios interceptor refreshes once on a `401`, and concurrent requests share a single refresh.
- If the refresh fails, the user is sent to the login page and returned to the page they were on after logging in.

---

## Analytics and privacy

Each click stores only:
- the timestamp;
- the **referrer domain**, not the full referrer URL;
- the **device type**, **browser family** and **OS family**, parsed from the User-Agent, which is then discarded.

IP addresses, full user agents and cookies are **never stored**. Rate limiting uses IPs in memory only.

Daily and weekly series are computed in UTC with `generate_series`, so days with no clicks show as zero. Public stats are off by default and only aggregate data is shown.

---

## Security

- All SQL uses parameters. Sort columns come from an allow-list, and `LIKE` wildcards in searches are escaped.
- Strict JSON decoding:
  - unknown fields are rejected;
  - only a single JSON object is accepted;
  - bodies are limited to 1 MB.
- Request timeouts and graceful shutdown.
- Link targets are restricted (only `http`/`https`, no private or loopback hosts, no self-links, a domain blocklist). This prevents open-redirect abuse and probing of internal networks.
- Security headers on API responses: `nosniff`, `X-Frame-Options: DENY`, `Referrer-Policy` and `Cross-Origin-Opener-Policy`. nginx adds the first three to the SPA.
- CORS is limited to the configured origins and allows credentials.
- Per-IP rate limits. Behind nginx, the client IP header is **overwritten**, never appended, so it cannot be spoofed.
- Containers run as non-root users. The API is not exposed to the host in Compose.
- Users can only reach their own links. Other users' links return `404`.

---

## Database and migrations

Migrations are embedded SQL files in `backend/migrations`, applied by a small migrator. It takes a Postgres advisory lock so concurrent starts are safe, runs each migration in its own transaction, and records them in `schema_migrations`.

| Table | Purpose |
|---|---|
| `users` | Accounts (case-insensitive unique email) |
| `urls` | Links; `short_code` unique; soft delete via `deleted_at` keeps codes reserved |
| `refresh_tokens` | Hashed refresh tokens with family IDs for rotation and reuse detection |
| `click_events` | Privacy-preserving click records |

Indexes:
- per-user listing by date and by clicks (partial indexes that skip deleted links);
- a trigram GIN index for search;
- `(url_id, clicked_at)` for analytics.

---

## Testing

```powershell
cd backend
go test ./...
```

These are unit and HTTP tests and need no external services: they use in-memory repositories and miniredis.

To also run the PostgreSQL integration tests, use a disposable database, because the tests **wipe** it:

```powershell
$env:TEST_DATABASE_URL = "postgres://USER:PASSWORD@localhost:5432/urlshortener_test?sslmode=disable"
go test -p 1 ./...
```

```powershell
cd frontend
npm test
```

The frontend tests use Vitest with Testing Library. Run `npm run lint` and `npm run typecheck` as well.

What the tests cover:
- **Backend**
  - Validators, JWT and bcrypt.
  - The Redis cache: hits, misses, TTLs and the denylist.
  - Code generation and collision retries.
  - Link lifecycle, authorization and guest rules.
  - Redirect states: cache hit and miss, Redis down, click limits, analytics failures.
  - Refresh rotation and reuse detection.
  - HTTP flows, including cookies, `413`, rate limits and CORS.
  - Migrations up, down and up again, plus SQL behaviour against real Postgres.
- **Frontend**
  - Utilities.
  - The Axios refresh logic, including concurrent `401`s.
  - Route guards.
  - The shorten form, the auth pages, the dashboard and the links page (search, filter, sort, pagination, edit, disable, delete).

---

## Known limitations

- **Rate limits are in memory and per instance.** With several API replicas, each enforces its own limits. A shared store such as Redis would be needed for global limits.
- **Pagination uses offsets.** This is fine for per-user link lists, but very deep pages get slower.
- **Analytics are bucketed in UTC.** Charts do not adjust days to the viewer's time zone.
- **Logout while Redis is down.** The refresh token is still revoked in Postgres, but the denylist cannot be written. The current access token then stays valid until it expires, at most `ACCESS_TOKEN_TTL`.
- **Click counts are eventually consistent.** Clicks are recorded asynchronously, so counts may lag a redirect by a moment. Click-limited links are counted synchronously.
- **User-Agent parsing is heuristic and coarse.** This is on purpose.
- **Swagger UI loads its assets from a CDN** (unpkg), so the docs page needs internet access.
- **The Compose setup is for a single host.** To deploy, see [docs/render-deployment.md](docs/render-deployment.md) (Render + Supabase, free tier) or [docs/aws-deployment.md](docs/aws-deployment.md) (CloudFront, ECS Fargate, RDS, ElastiCache).

---

## Troubleshooting

- **`set JWT_SECRET in .env`**: copy `.env.example` to `.env` and fill in the secrets.
- **The API container restarts.** Run `docker compose logs backend`. Config validation errors are printed at startup.
- **Logged out after a reload.** Check that the app is reached through one origin (port 3000 in Docker, 5173 in development). Also check that `COOKIE_SECURE` matches the scheme you use: `false` for plain HTTP.
- **`localhost` links are rejected.** Shortening private or local addresses is blocked by default. Set `ALLOW_PRIVATE_TARGETS=true` for local experiments only.
- **Port 3000 is already in use.** Set `APP_PORT` in `.env`.
