# T6: Seat Reservation & Cancellation

## Overview

Implement the core reservation flow: selecting and booking specific seats for a showtime (with pessimistic locking and DB-level uniqueness), viewing a user's reservations, and cancelling upcoming ones.

**Spec reference:** spec:9229a043-b382-45a5-9501-826e25179dbb/94da7fe7-f913-40b6-b066-d2714bbd3291 — Reservation Flow, Failure Modes & Recovery

**Depends on:** `ticket:T3`, `ticket:T5`

## Scope

**In:**

- `internal/repository/reservation_repo.go` — create reservation + reservation_seats (within transaction); find by user (paginated); find by ID with ownership check; cancel (update status + set `released_at` on seats)
- `internal/service/reservation_service.go`:
  - Pre-lock validation: reject duplicate seat IDs in request; validate all seat IDs belong to the showtime's screen
  - Transaction: `SELECT FOR UPDATE` on seat rows → check `reservation_seats` for active bookings → insert reservation + reservation_seats with `showtime_id` and `price_at_booking` snapshotted from showtime
  - Cancellation: verify reservation belongs to requesting user; verify showtime hasn't started yet; update status to `cancelled`; set `released_at` on all related `reservation_seats`
- `internal/handler/reservation_handler.go` — route wiring:
  - `POST /reservations` — `{showtime_id, seat_ids[]}`
  - `GET /reservations` — user's own reservations, paginated
  - `DELETE /reservations/:id` — cancel

**Out:**

- Admin reservation reporting (T7)

## Reservation Flow

```mermaid
sequenceDiagram
    participant Client
    participant ReservationService
    participant DB

    Client->>ReservationService: Reserve(userID, showtimeID, seatIDs)
    ReservationService->>ReservationService: Validate no duplicates, seats belong to screen
    ReservationService->>DB: BEGIN TRANSACTION
    ReservationService->>DB: SELECT seats FOR UPDATE
    ReservationService->>DB: Check active reservation_seats
    alt Conflict
        ReservationService-->>Client: 409 Conflict
    else Available
        ReservationService->>DB: INSERT reservation + reservation_seats
        ReservationService->>DB: COMMIT
        ReservationService-->>Client: 201 Created
    end
```

## Acceptance Criteria

- Two concurrent requests for the same seat: exactly one succeeds (201), the other gets 409
- Duplicate seat IDs in a single request return 422 before any DB access
- Seat IDs not belonging to the showtime's screen return 422
- `total_price` on the reservation equals `ticket_price × number of seats`
- `price_at_booking` on each `reservation_seat` is snapshotted at booking time
- `GET /reservations` returns only the authenticated user's reservations
- `DELETE /reservations/:id` on a past showtime returns 422
- `DELETE /reservations/:id` on another user's reservation returns 403
- After cancellation, the cancelled seats appear as available in `GET /showtimes/:id/seats`