# T2: Data Models & Auto-Migration

## Overview

Define all GORM models, register them for auto-migration, and create the seed script for the initial admin user. This establishes the full database schema before any feature work begins.

**Spec reference:** spec:9229a043-b382-45a5-9501-826e25179dbb/94da7fe7-f913-40b6-b066-d2714bbd3291 — Data Model, Entity Relationship Overview, Key Design Decisions

**Depends on:** `ticket:T1`

## Scope

**In:**

- All GORM models in `internal/model/`:
  - `User` — id (uuid), email (unique), password_hash, role (`user`/`admin`), created_at
  - `RefreshToken` — id, user_id (FK), token_hash, expires_at, revoked
  - `Theater` — id, name, location
  - `Screen` — id, theater_id (FK), name, seat_type (`VIP`/`Standard`)
  - `Seat` — id, screen_id (FK), row (string), number (int)
  - `Movie` — id, title, description, poster_url, genres (PostgreSQL array or JSON)
  - `Showtime` — id, movie_id (FK), screen_id (FK), start_time, end_time, ticket_price (decimal)
  - `Reservation` — id, user_id (FK), showtime_id (FK), total_price, status (`confirmed`/`cancelled`), created_at
  - `ReservationSeat` — id, reservation_id (FK), showtime_id (FK), seat_id (FK), price_at_booking, released_at
- Auto-migrate all models at startup (called from `cmd/api/main.go`)
- Composite indexes:
  - `(screen_id, start_time, end_time)` on showtimes
  - `(user_id, created_at)` on reservations
  - `(showtime_id, seat_id)` on reservation_seats (partial unique where `released_at IS NULL` — created via raw SQL in a migration hook or GORM `AfterMigrate`)
- `cmd/seed/main.go` — reads `SEED_ADMIN_EMAIL` and `SEED_ADMIN_PASSWORD` from env, creates admin user if not already present (idempotent)

**Out:**

- No repository or service layer yet
- No HTTP handlers

## Acceptance Criteria

- `go run ./cmd/api` creates all tables in PostgreSQL on first run
- `go run ./cmd/seed` creates the admin user; running it twice does not create a duplicate
- The partial unique index `UNIQUE (showtime_id, seat_id) WHERE released_at IS NULL` exists on `reservation_seats`
- All FK relationships are enforced at the DB level
- `genres` field on `Movie` stores and retrieves multiple values correctly