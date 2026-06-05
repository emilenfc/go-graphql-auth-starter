# Go GraphQL User Management Starter

A production-ready starter kit for user management in Go with GraphQL.

## Features

- JWT authentication with role-aware access (`user`, `admin`)
- Bcrypt password hashing
- Password reset via secure one-time tokens + HTML email (Zoho SMTP ready)
- Admin operations: activate/deactivate, delete, change role
- Paginated user list with total count
- PostgreSQL with startup SQL migrations
- Structured JSON logging (`log/slog`)
- Graceful shutdown on SIGINT/SIGTERM
- `/health` endpoint with live DB ping

## Project structure

```
config/     — environment loading and validation
models/     — domain structs, role constants, SQL migrations
services/   — business logic (auth, mailer)
handlers/   — GraphQL resolvers
schema/     — GraphQL types and operations
utils/      — DB connection, JWT middleware
main.go     — wiring and server lifecycle
```

## Quick start

```bash
cp .env.example .env
# fill in DB credentials and JWT_SECRET
go mod tidy
go run .
```

Endpoints:
- `GET/POST /graphql` — GraphQL API (GraphiQL UI when `ENABLE_GRAPHIQL=true`)
- `GET /health` — liveness check with DB ping

## Environment variables

| Variable | Default | Required |
|---|---|---|
| `DB_HOST` | — | yes |
| `DB_USER` | — | yes |
| `DB_PASSWORD` | — | yes |
| `DB_NAME` | — | yes |
| `JWT_SECRET` | — | yes |
| `SERVER_PORT` | `8080` | |
| `APP_ENV` | `development` | |
| `ENABLE_GRAPHIQL` | `true` | |
| `DB_PORT` | `5432` | |
| `DB_SSLMODE` | `disable` | |
| `JWT_ISSUER` | `user-mgmt-starter` | |
| `JWT_TTL_MINUTES` | `60` | |
| `PASSWORD_RESET_TTL_MINUTES` | `30` | |
| `PASSWORD_RESET_BASE_URL` | `http://localhost:3000/reset-password` | |
| `MAIL_HOST` | — | if using email |
| `MAIL_PORT` | `587` | |
| `MAIL_USERNAME` | — | if using email |
| `MAIL_PASSWORD` | — | if using email |
| `MAIL_SENDER_NAME` | `Support` | |

## GraphQL operations

### Auth

```graphql
mutation {
  register(input: { email: "user@example.com", name: "Jane", password: "secret123" }) {
    accessToken
    user { id email name role }
  }
}

mutation {
  login(email: "user@example.com", password: "secret123") {
    accessToken
    user { id email role }
  }
}
```

### Authenticated (send `Authorization: Bearer <token>`)

```graphql
query { me { id email name role isActive emailVerified createdAt } }

mutation { updateProfile(input: { name: "New Name" }) { id name } }

mutation { changePassword(oldPassword: "old", newPassword: "new12345") }
```

### Password reset

```graphql
mutation { requestPasswordReset(email: "user@example.com") }

mutation { resetPassword(token: "token-from-email", newPassword: "newpass123") }
```

### Admin (role: "admin" required)

```graphql
query {
  users(limit: 20, offset: 0) {
    total
    users { id email name role isActive createdAt }
  }
}

mutation { deactivateUser(id: "42") { id isActive } }
mutation { activateUser(id: "42") { id isActive } }
mutation { changeUserRole(id: "42", role: "admin") { id role } }
mutation { deleteUser(id: "42") }
```

## Adding a new resource

1. Add struct + migration query in `models/`
2. Add business logic in `services/`
3. Add resolvers in `handlers/`
4. Register GraphQL types and fields in `schema/schema.go`

## Scalability notes

- Stateless JWT supports horizontal scaling without shared session state
- DB connection pool is tuned in `utils/db.go` (default: 25 open, 25 idle)
- Business logic is isolated in `services/` — swap DB or add caching without touching handlers
- Password reset tokens are SHA-256 hashed before storage — raw token is only in the email

## Recommended next enhancements

- Refresh token rotation with a `refresh_tokens` table
- Rate limiting on login and password-reset endpoints
- Email verification flow (`email_verified` column is already in the schema)
- Service-layer unit tests (mock the DB with an interface)
- Request ID middleware for log correlation
