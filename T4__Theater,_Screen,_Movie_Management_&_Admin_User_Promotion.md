# T4: Theater, Screen, Movie Management & Admin User Promotion

## Overview

Implement all admin CRUD for theaters, screens (with seat grid generation), and movies, plus the admin user-promotion endpoint. Covers the full handler → service → repository stack for these domains.

**Spec reference:** spec:9229a043-b382-45a5-9501-826e25179dbb/94da7fe7-f913-40b6-b066-d2714bbd3291 — Admin Theater/Screen/Movie Management, Admin User Management

**Depends on:** `ticket:T2`

## Scope

**In:**

- `internal/repository/theater_repo.go` — CRUD for theaters and screens; seat bulk-insert
- `internal/repository/movie_repo.go` — CRUD for movies; paginated list with genre filter
- `internal/repository/user_repo.go` (extend) — `FindByID`, `UpdateRole`
- `internal/service/theater_service.go` — create theater; create screen (auto-generate seat rows from input grid definition: e.g., `rows: ["A","B","C"], seats_per_row: 10`); update/delete with guard (block delete if active showtimes exist)
- `internal/service/movie_service.go` — create/update/delete movie; block delete if future showtimes exist
- `internal/handler/admin_handler.go` — route wiring under `/admin/*` (all require JWT + RequireAdmin):
  - `POST/PUT/DELETE /admin/theaters`
  - `POST /admin/theaters/:id/screens`, `PUT/DELETE /admin/screens/:id`
  - `POST/PUT/DELETE /admin/movies`
  - `GET /admin/users` (paginated)
  - `PUT /admin/users/:id/promote`
- User-facing read endpoints (no admin required):
  - `GET /movies` (paginated, genre filter)
  - `GET /movies/:id`

**Out:**

- Showtime management (T5)
- Reservation endpoints (T6)

## Acceptance Criteria

- Admin can create a theater and add screens with a seat grid; seats are auto-generated in the DB
- Admin can CRUD movies; deleting a movie with future showtimes returns 422
- Admin can delete a screen; deleting a screen with active showtimes returns 422
- `GET /movies` returns paginated results; genre filter works correctly
- `PUT /admin/users/:id/promote` promotes a user to admin; only admins can call it
- All admin endpoints return 403 for non-admin JWT holders