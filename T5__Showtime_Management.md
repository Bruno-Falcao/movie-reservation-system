# T5: Showtime Management

## Overview

Implement admin CRUD for showtimes (with overlap prevention and pricing) and the user-facing endpoints for browsing showtimes and available seats.

**Spec reference:** spec:9229a043-b382-45a5-9501-826e25179dbb/94da7fe7-f913-40b6-b066-d2714bbd3291 — Showtime Management, Available Seats Query

**Depends on:** `ticket:T4`

## Scope

**In:**

- `internal/repository/showtime_repo.go` — create/update/delete showtime; find by movie + date; overlap check query; available-seats query using `NOT EXISTS`
- `internal/service/showtime_service.go` — create showtime (check screen overlap before insert); update/delete (block delete if confirmed reservations exist); list showtimes for a movie on a given date
- `internal/handler/` — route wiring:
  - `POST /admin/showtimes` — create with `movie_id`, `screen_id`, `start_time`, `end_time`, `ticket_price`
  - `PUT /admin/showtimes/:id` — update (price, times)
  - `DELETE /admin/showtimes/:id` — blocked if confirmed reservations exist
  - `GET /movies/:id/showtimes?date=YYYY-MM-DD` — user-facing, returns showtimes with screen info and ticket price
  - `GET /showtimes/:id/seats` — returns all seats for the showtime's screen, annotated with availability status

**Out:**

- Reservation creation/cancellation (T6)

## Available Seats Query

```sql
SELECT s.* FROM seats s
WHERE s.screen_id = $1
AND NOT EXISTS (
  SELECT 1 FROM reservation_seats rs
  WHERE rs.showtime_id = $2
    AND rs.seat_id = s.id
    AND rs.released_at IS NULL
)
```

## Acceptance Criteria

- Admin cannot create two overlapping showtimes on the same screen; returns 422
- Admin cannot delete a showtime that has confirmed reservations; returns 422
- `GET /movies/:id/showtimes?date=2026-06-01` returns only showtimes starting on that date
- `GET /showtimes/:id/seats` returns all seats with an `available: true/false` flag
- Cancelled reservations do not affect seat availability (seats with `released_at IS NOT NULL` are treated as free)