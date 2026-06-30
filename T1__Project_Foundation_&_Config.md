# T1: Project Foundation & Config

## Overview

Bootstrap the Go project structure, wire up the Chi router, connect to PostgreSQL via GORM, and load all configuration from environment variables. This is the skeleton every other ticket builds on.

**Spec reference:** spec:9229a043-b382-45a5-9501-826e25179dbb/94da7fe7-f913-40b6-b066-d2714bbd3291 — Architectural Approach, Configuration, Project Layout

## Scope

**In:**

- `go.mod` dependencies: `chi`, `gorm`, `gorm/driver/postgres`, `golang-jwt/jwt`, `golang.org/x/crypto`, `google/uuid`
- `internal/config/` — load and validate all env vars (`DATABASE_URL`, `JWT_SECRET`, `ACCESS_TOKEN_TTL`, `REFRESH_TOKEN_TTL`, `PORT`, `SEED_ADMIN_EMAIL`, `SEED_ADMIN_PASSWORD`) with sensible defaults
- `cmd/api/main.go` — entrypoint: load config, open DB connection, run auto-migrate, build router, start HTTP server
- Chi router skeleton with route group placeholders: `/auth`, `/movies`, `/showtimes`, `/reservations`, `/admin`
- `internal/middleware/auth.go` — JWT validation middleware (parse and validate access token, inject user claims into context)
- `internal/middleware/role.go` — `RequireAdmin` middleware (reads role from context, returns 403 if not admin)
- Shared `PaginationParams` struct (page, limit) parsed in handlers
- Health check endpoint `GET /health` returning 200

**Out:**

- No actual route handlers yet (just stubs or empty groups)
- No GORM models yet (that's T2)

## Acceptance Criteria

- `go run ./cmd/api` starts without error when `DATABASE_URL` and `JWT_SECRET` are set
- `GET /health` returns `200 OK`
- JWT middleware correctly rejects requests with missing or invalid tokens with `401`
- `RequireAdmin` middleware correctly rejects non-admin users with `403`
- Config fails fast with a clear error if required env vars are missing