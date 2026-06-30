# T7: Admin Reporting

## Overview

Implement the four admin reporting endpoints: reservations by date range, revenue per movie/showtime, realtime seat occupancy, and top movies by reservations or revenue.

**Spec reference:** spec:9229a043-b382-45a5-9501-826e25179dbb/94da7fe7-f913-40b6-b066-d2714bbd3291 — Reporting Queries (Admin)

**Depends on:** `ticket:T6`

## Scope

**In:**

- `internal/repository/report_repo.go` — dedicated repository with aggregation queries:
  - Reservations list: filter by `start_date`, `end_date`, `movie_id`, `showtime_id`; join showtime + movie + user; paginated
  - Revenue: `SUM(rs.price_at_booking)` grouped by movie or showtime, for confirmed reservations only; optionally include cancelled amounts as a separate field
  - Occupancy: per showtime — `COUNT(active reservation_seats) / COUNT(screen seats)` as a ratio
  - Top movies: `COUNT(reservations)` or `SUM(revenue)` grouped by movie, confirmed only, ordered DESC, limit N (default 10)
- `internal/service/report_service.go` — thin orchestration layer, delegates to report_repo
- Route wiring under `/admin/reports/*` (all require JWT + RequireAdmin):
  - `GET /admin/reports/reservations?start_date=&end_date=&movie_id=&showtime_id=&page=&limit=`
  - `GET /admin/reports/revenue?group_by=movie|showtime`
  - `GET /admin/reports/occupancy?showtime_id=` (or all showtimes if omitted)
  - `GET /admin/reports/top-movies?rank_by=reservations|revenue&limit=10`

**Out:**

- No user-facing reporting
- No export/download functionality

## Acceptance Criteria

- Revenue report returns net confirmed revenue by default; cancelled amounts appear in a separate `cancelled_revenue` field when present
- Occupancy report returns a ratio (e.g., `0.75`) and absolute counts (`booked_seats`, `total_seats`) per showtime
- Top-movies report ranks by confirmed data only; cancelled reservations do not inflate rankings
- All report endpoints return 403 for non-admin users
- Date-range filter on reservations report correctly bounds results by `reservations.created_at`
- All list-style reports support offset/limit pagination