# Movie Reservation System — Technical Plan

## Problem & Context

This project builds a backend REST API for a multi-theater movie reservation service. The system must handle user authentication with role-based access control, movie and showtime management by admins, and seat reservation by regular users — including concurrent-safe seat booking to prevent overbooking.

The core complexity lives in three areas: (1) the seat reservation flow, which must be race-condition-safe under concurrent load; (2) the data model, which must correctly represent the theater → screen → seat → showtime → reservation chain; and (3) the reporting layer, which must aggregate across that chain efficiently.

The system is a greenfield Go project (`module movie-reservation-system`, Go 1.26) with no existing code. All architectural decisions are being made from scratch.

**Key constraints:**

- PostgreSQL as the single datastore — no cache layer, no message queue
- Pessimistic locking (`SELECT FOR UPDATE`) for reservation safety
- JWT-based auth (15-min access + 7-day refresh tokens)
- Layered architecture: Handler → Service → Repository

## Technical Approach

### Architectural Approach

**Layered architecture (Handler → Service → Repository)** is the chosen pattern. Each layer has a single responsibility:

| Layer | Responsibility |
| --- | --- |
| `handler` | Parse HTTP request, validate input, call service, write response |
| `service` | Business logic, orchestration, transaction management |
| `repository` | GORM queries, no business logic |
| `model` | GORM structs, domain types |
| `middleware` | JWT validation, role enforcement |
| `config` | Env loading, app configuration |

**Key architectural decisions and trade-offs:**

1. **Chi router** — stdlib-compatible, composable middleware, no magic. Route groups cleanly separate public, authenticated, and admin routes.
2. **GORM with auto-migrate** — reduces migration boilerplate for a learning project. Trade-off: less control over exact SQL than sqlc, but faster iteration. Auto-migrate runs at startup.
3. **Pessimistic locking for reservations** — `SELECT FOR UPDATE` on the target seat rows within a transaction. This serializes concurrent reservation attempts for the same seats. Trade-off: higher lock contention vs. optimistic locking, but simpler conflict resolution (the second transaction simply waits, then fails with "seat already taken").
4. **JWT stateless access + DB-stored refresh tokens** — access tokens are validated by signature only (no DB lookup). Refresh tokens are stored in a `refresh_tokens` table and invalidated on use (rotation) or logout. This allows token revocation without a cache layer.
5. **Transactions owned by the service layer** — the repository layer accepts an optional `*gorm.DB` parameter (or a `WithTx` pattern) so the service can pass a transaction handle across multiple repository calls. This keeps transaction boundaries explicit and testable.
6. **Offset/limit pagination** — applied uniformly to all list endpoints via a shared `PaginationParams` struct parsed in handlers.

### Data Model

#### Entity Relationship Overview

```mermaid
erDiagram
    USER {
        uuid id PK
        string email
        string password_hash
        string role
        timestamp created_at
    }
    REFRESH_TOKEN {
        uuid id PK
        uuid user_id FK
        string token_hash
        timestamp expires_at
        bool revoked
    }
    THEATER {
        uuid id PK
        string name
        string location
    }
    SCREEN {
        uuid id PK
        uuid theater_id FK
        string name
        string seat_type
    }
    SEAT {
        uuid id PK
        uuid screen_id FK
        string row
        int number
    }
    MOVIE {
        uuid id PK
        string title
        string description
        string poster_url
        string[] genres
    }
    SHOWTIME {
        uuid id PK
        uuid movie_id FK
        uuid screen_id FK
        timestamp start_time
        timestamp end_time
        decimal vip_price
        decimal standard_price
    }
    RESERVATION {
        uuid id PK
        uuid user_id FK
        uuid showtime_id FK
        decimal total_price
        string status
        timestamp created_at
    }
    RESERVATION_SEAT {
        uuid id PK
        uuid reservation_id FK
        uuid seat_id FK
        decimal price_at_booking
    }

    USER ||--o{ REFRESH_TOKEN : has
    USER ||--o{ RESERVATION : makes
    THEATER ||--o{ SCREEN : contains
    SCREEN ||--o{ SEAT : has
    SCREEN }o--|| SHOWTIME : hosts
    MOVIE ||--o{ SHOWTIME : schedules
    RESERVATION }o--|| SHOWTIME : for
    RESERVATION ||--o{ RESERVATION_SEAT : includes
    RESERVATION_SEAT }o--|| SEAT : references
```

#### Key Design Decisions

**`Screen.seat_type`** — each screen is tagged as `VIP` or `Standard`. All seats in that screen inherit the same type. The showtime stores `vip_price` and `standard_price` separately, so the price for any seat is determined by `screen.seat_type` + `showtime.{vip|standard}_price`.

**`RESERVATION_SEAT.price_at_booking`** — price is snapshotted at reservation time. This ensures historical revenue reporting remains accurate even if showtime prices are later edited.

**`RESERVATION.status`** — values: `confirmed`, `cancelled`. Cancelled reservations are soft-deleted (status change only), preserving the record for reporting while releasing the seats.

**`SEAT`**** table** — seats are pre-created when a screen is created (admin defines rows and count). This makes the "available seats" query a simple set-difference: all seats for the screen minus seats already in `RESERVATION_SEAT` for confirmed reservations of that showtime.

**`SHOWTIME`**** overlap prevention** — the service layer checks for overlapping showtimes on the same screen before creating a new one (a screen can't host two movies at the same time).

**`REFRESH_TOKEN.token_hash`** — the raw token is never stored; only its SHA-256 hash. On refresh, the incoming token is hashed and looked up.

### Component Architecture

#### Project Layout

```
movie-reservation-system/
├── cmd/
│   ├── api/main.go          # Server entrypoint: config, DB, router, server
│   └── seed/main.go         # Seeds initial admin user
├── internal/
│   ├── config/              # Env loading (DB DSN, JWT secret, token TTLs, port)
│   ├── model/               # GORM models (User, Theater, Screen, Seat, Movie,
│   │                        #   Showtime, Reservation, ReservationSeat, RefreshToken)
│   ├── repository/          # One file per aggregate root
│   │   ├── user_repo.go
│   │   ├── theater_repo.go
│   │   ├── movie_repo.go
│   │   ├── showtime_repo.go
│   │   └── reservation_repo.go
│   ├── service/             # Business logic, transaction orchestration
│   │   ├── auth_service.go
│   │   ├── theater_service.go
│   │   ├── movie_service.go
│   │   ├── showtime_service.go
│   │   └── reservation_service.go
│   ├── handler/             # Chi handlers, request/response DTOs
│   │   ├── auth_handler.go
│   │   ├── movie_handler.go
│   │   ├── showtime_handler.go
│   │   ├── reservation_handler.go
│   │   └── admin_handler.go
│   ├── middleware/
│   │   ├── auth.go          # JWT validation, inject user into context
│   │   └── role.go          # RequireAdmin middleware
│   └── dto/                 # Request/response structs (separate from models)
└── go.mod
```

#### Key Component Interactions

**Auth Flow:**

```mermaid
sequenceDiagram
    participant Client
    participant AuthHandler
    participant AuthService
    participant UserRepo
    participant RefreshTokenRepo

    Client->>AuthHandler: POST /auth/login {email, password}
    AuthHandler->>AuthService: Login(email, password)
    AuthService->>UserRepo: FindByEmail(email)
    AuthService->>AuthService: bcrypt.CompareHashAndPassword
    AuthService->>RefreshTokenRepo: Create(userID, hash, expiresAt)
    AuthService-->>AuthHandler: accessToken, refreshToken
    AuthHandler-->>Client: 200 {access_token, refresh_token}

    Client->>AuthHandler: POST /auth/refresh {refresh_token}
    AuthHandler->>AuthService: Refresh(token)
    AuthService->>RefreshTokenRepo: FindByHash(sha256(token))
    AuthService->>RefreshTokenRepo: Revoke(id)
    AuthService->>RefreshTokenRepo: Create(new token)
    AuthService-->>AuthHandler: new accessToken, new refreshToken
    AuthHandler-->>Client: 200 {access_token, refresh_token}
```

**Reservation Flow (with pessimistic locking):**

```mermaid
sequenceDiagram
    participant Client
    participant ReservationHandler
    participant ReservationService
    participant DB

    Client->>ReservationHandler: POST /reservations {showtime_id, seat_ids[]}
    ReservationHandler->>ReservationService: Reserve(userID, showtimeID, seatIDs)
    ReservationService->>DB: BEGIN TRANSACTION
    ReservationService->>DB: SELECT * FROM seats WHERE id IN (...) FOR UPDATE
    ReservationService->>DB: SELECT * FROM reservation_seats WHERE seat_id IN (...) AND showtime confirmed
    alt Seats already taken
        ReservationService-->>ReservationHandler: ErrSeatsUnavailable
        ReservationHandler-->>Client: 409 Conflict
    else Seats available
        ReservationService->>DB: INSERT reservation
        ReservationService->>DB: INSERT reservation_seats
        ReservationService->>DB: COMMIT
        ReservationService-->>ReservationHandler: Reservation
        ReservationHandler-->>Client: 201 Created
    end
```

**Available Seats Query:**

The "available seats for a showtime" query is a set-difference:

```sql
SELECT s.* FROM seats s
WHERE s.screen_id = $1
AND s.id NOT IN (
  SELECT rs.seat_id FROM reservation_seats rs
  JOIN reservations r ON r.id = rs.reservation_id
  WHERE r.showtime_id = $2 AND r.status = 'confirmed'
)
```

#### Middleware Chain

```
Chi Router
├── /auth/*              → public (no middleware)
├── /movies/*            → JWTAuth middleware (authenticated users)
├── /showtimes/*         → JWTAuth middleware
├── /reservations/*      → JWTAuth middleware
└── /admin/*             → JWTAuth + RequireAdmin middleware
```

#### Reporting Queries (Admin)

All reporting is done via aggregation queries in the repository layer, surfaced through a dedicated `ReportRepository`:

| Report | Core Query Strategy |
| --- | --- |
| Reservations by date range | Filter `reservations.created_at` between dates, join showtime + movie |
| Revenue per movie/showtime | `SUM(reservation_seats.price_at_booking)` grouped by movie/showtime |
| Occupancy per showtime | `COUNT(confirmed reservation_seats) / COUNT(screen seats)` |
| Top movies | `COUNT(reservations)` or `SUM(revenue)` grouped by movie, ordered DESC, limit N |

#### Transaction Pattern

Services that span multiple repository calls use a `WithTx` helper:

```go
// service calls db.Transaction(func(tx *gorm.DB) error { ... })
// repositories accept tx *gorm.DB (falls back to db if nil)
```

This keeps transaction boundaries in the service layer without leaking DB concerns into handlers.

### API Reference

#### Auth

| Method | Path | Auth | Description |
| --- | --- | --- | --- |
| POST | `/auth/signup` | Public | Register new user |
| POST | `/auth/login` | Public | Login, get tokens |
| POST | `/auth/refresh` | Public | Rotate refresh token |
| POST | `/auth/logout` | JWT | Revoke refresh token |

#### Movies (User-facing)

| Method | Path | Auth | Description |
| --- | --- | --- | --- |
| GET | `/movies` | JWT | List movies (paginated, filter by genre) |
| GET | `/movies/:id` | JWT | Get movie detail |
| GET | `/movies/:id/showtimes` | JWT | Showtimes for a movie on a given date |

#### Showtimes

| Method | Path | Auth | Description |
| --- | --- | --- | --- |
| GET | `/showtimes/:id/seats` | JWT | Available seats for a showtime |

#### Reservations

| Method | Path | Auth | Description |
| --- | --- | --- | --- |
| POST | `/reservations` | JWT | Reserve seats for a showtime |
| GET | `/reservations` | JWT | User's own reservations (paginated) |
| DELETE | `/reservations/:id` | JWT | Cancel upcoming reservation |

#### Admin — Movie Management

| Method | Path | Auth | Description |
| --- | --- | --- | --- |
| POST | `/admin/movies` | Admin | Create movie |
| PUT | `/admin/movies/:id` | Admin | Update movie |
| DELETE | `/admin/movies/:id` | Admin | Delete movie |

#### Admin — Theater & Screen Management

| Method | Path | Auth | Description |
| --- | --- | --- | --- |
| POST | `/admin/theaters` | Admin | Create theater |
| PUT | `/admin/theaters/:id` | Admin | Update theater |
| DELETE | `/admin/theaters/:id` | Admin | Delete theater |
| POST | `/admin/theaters/:id/screens` | Admin | Add screen (with seat grid definition) |
| PUT | `/admin/screens/:id` | Admin | Update screen |
| DELETE | `/admin/screens/:id` | Admin | Delete screen |

#### Admin — Showtime Management

| Method | Path | Auth | Description |
| --- | --- | --- | --- |
| POST | `/admin/showtimes` | Admin | Create showtime (with prices) |
| PUT | `/admin/showtimes/:id` | Admin | Update showtime |
| DELETE | `/admin/showtimes/:id` | Admin | Delete showtime |

#### Admin — User Management

| Method | Path | Auth | Description |
| --- | --- | --- | --- |
| GET | `/admin/users` | Admin | List users (paginated) |
| PUT | `/admin/users/:id/promote` | Admin | Promote user to admin |

#### Admin — Reporting

| Method | Path | Auth | Description |
| --- | --- | --- | --- |
| GET | `/admin/reports/reservations` | Admin | All reservations (filter by date, movie, showtime) |
| GET | `/admin/reports/revenue` | Admin | Revenue per movie / showtime |
| GET | `/admin/reports/occupancy` | Admin | Seat occupancy per showtime |
| GET | `/admin/reports/top-movies` | Admin | Top movies by reservations or revenue |

### Configuration (Environment Variables)

| Variable | Description | Default |
| --- | --- | --- |
| `DATABASE_URL` | PostgreSQL DSN | — |
| `JWT_SECRET` | HMAC signing key | — |
| `ACCESS_TOKEN_TTL` | Access token duration | `15m` |
| `REFRESH_TOKEN_TTL` | Refresh token duration | `168h` (7d) |
| `PORT` | HTTP server port | `8080` |
| `SEED_ADMIN_EMAIL` | Initial admin email | `admin@example.com` |
| `SEED_ADMIN_PASSWORD` | Initial admin password | — |

### Failure Modes & Recovery

| Scenario | Behavior |
| --- | --- |
| Two users book the same seat simultaneously | `SELECT FOR UPDATE` serializes; second transaction sees seat taken, returns 409 |
| Showtime overlap on same screen | Service checks for overlap before insert; returns 422 |
| Expired access token | Middleware returns 401; client uses refresh token |
| Expired/revoked refresh token | Returns 401; user must log in again |
| Cancel a past reservation | Service checks `showtime.start_time > now()`; returns 422 if past |
| Delete a screen with active showtimes | Service blocks deletion; returns 422 |
| Delete a movie with future showtimes | Service blocks deletion; returns 422 |