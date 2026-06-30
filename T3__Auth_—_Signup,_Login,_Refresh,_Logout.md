# T3: Auth — Signup, Login, Refresh, Logout

## Overview

Implement the full authentication flow: user registration, login with JWT issuance, refresh-token rotation, and logout. This covers the complete handler → service → repository stack for auth.

**Spec reference:** spec:9229a043-b382-45a5-9501-826e25179dbb/94da7fe7-f913-40b6-b066-d2714bbd3291 — Auth Flow, Failure Modes & Recovery

**Depends on:** `ticket:T2`

## Scope

**In:**

- `internal/repository/user_repo.go` — `FindByEmail`, `Create`
- `internal/repository/` refresh-token repo — `CreateSession`, `FindActiveSessionByHash`, `RotateCurrentSession`, `RevokeSession`
- `internal/service/auth_service.go` — signup (bcrypt hash), login (compare hash, issue JWT + refresh token), refresh (SHA-256 hash lookup, rotate session), logout (revoke session)
- `internal/handler/auth_handler.go` — request/response DTOs, route wiring:
  - `POST /auth/signup`
  - `POST /auth/login`
  - `POST /auth/refresh`
  - `POST /auth/logout` (requires JWT middleware)
- JWT access token: signed with HMAC-SHA256, claims include `user_id` and `role`, TTL from config
- Refresh token: cryptographically random bytes, stored as SHA-256 hash, TTL from config

**Out:**

- Admin user promotion (that's part of T4's admin user management)
- No other domain endpoints

## Sequence

```mermaid
sequenceDiagram
    participant Client
    participant AuthHandler
    participant AuthService
    participant UserRepo
    participant RefreshTokenRepo

    Client->>AuthHandler: POST /auth/login
    AuthHandler->>AuthService: Login(email, password)
    AuthService->>UserRepo: FindByEmail(email)
    AuthService->>AuthService: bcrypt.CompareHashAndPassword
    AuthService->>RefreshTokenRepo: CreateSession(userID, hash, expiresAt)
    AuthService-->>AuthHandler: accessToken, refreshToken
    AuthHandler-->>Client: 200 {access_token, refresh_token}

    Client->>AuthHandler: POST /auth/refresh
    AuthHandler->>AuthService: Refresh(token)
    AuthService->>RefreshTokenRepo: FindActiveSessionByHash(sha256(token))
    AuthService->>RefreshTokenRepo: RotateCurrentSession(id, newHash)
    AuthService-->>AuthHandler: new tokens
    AuthHandler-->>Client: 200 {access_token, refresh_token}
```

## Acceptance Criteria

- `POST /auth/signup` creates a user with bcrypt-hashed password; duplicate email returns 409
- `POST /auth/login` returns valid access + refresh tokens; wrong password returns 401
- `POST /auth/refresh` rotates the session and returns new tokens; expired or already-rotated token returns 401
- `POST /auth/logout` revokes the current refresh-token session; subsequent refresh with that token returns 401
- Raw refresh token is never stored in the DB — only its SHA-256 hash
- Access token is validated correctly by the JWT middleware from T1