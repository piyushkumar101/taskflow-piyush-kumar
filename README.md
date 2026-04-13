# TaskFlow Backend

## 1. Overview
TaskFlow is a backend implementation of the Zomato engineering take-home assignment. It provides JWT-based authentication, project and task management, PostgreSQL-backed persistence, schema migrations, seed data, Dockerized local setup, and a Postman collection for manual API review.

Tech stack:

- Go 1.21
- `chi` for HTTP routing
- `pgx` with raw SQL repositories
- PostgreSQL 16
- `golang-migrate` for explicit schema migrations
- `slog` for structured logging
- Docker Compose for local orchestration

Implemented bonus items:

- Pagination on list endpoints
- `GET /projects/:id/stats`
- 4 HTTP-level integration tests against real PostgreSQL

## 2. Architecture Decisions
I kept the backend intentionally boring and reviewable:

- `cmd/api` contains only process startup and graceful shutdown wiring.
- `internal/service` owns validation and authorization rules.
- `internal/repository` owns all SQL and database access.
- `internal/httpapi` owns request parsing, response shaping, middleware, and routing.
- `db/migrations` contains explicit up/down SQL; there is no ORM or auto-migrate behavior.

Key decisions and tradeoffs:

- I added `creator_id` to `tasks`. The assignment requires delete permission for project owners or task creators, so the schema needs to track who created a task.
- I modeled project access as: project owner or a user assigned to a task in that project. That fits the assignment language without inventing a separate membership table.
- I allowed assignees to update only task `status`; project owners and task creators can update all mutable task fields. This keeps the rules practical and easy to explain.
- Migrations and seed SQL are embedded into the Go binary so `docker compose up` can bootstrap the database automatically with no extra commands.
- `docker-compose.yml` includes safe defaults, while still allowing overrides via `.env`.

Intentional omissions:

- No frontend, because this submission targets the backend role.
- No refresh tokens, rate limiting, or background jobs; those would be good follow-up improvements but felt outside the assignment's core scope.
- No generic collaborator model. If the product grew, I would add explicit project memberships and role-based permissions.

## 3. Running Locally
From a clean machine with Docker installed:

```bash
git clone https://github.com/piyushkumar101/taskflow-piyush-kumar.git
cd taskflow-piyush-kumar
docker compose up --build
```

Services:

- API: [http://localhost:8080](http://localhost:8080)
- Health check: [http://localhost:8080/healthz](http://localhost:8080/healthz)

Zero-manual-step startup behavior:

- PostgreSQL starts first
- the API waits for database connectivity
- migrations run automatically
- seed data runs automatically
- the API begins serving requests

Environment configuration:

- `docker compose up --build` works out of the box because the Compose file provides sensible defaults.
- If you want to override credentials or ports, copy `.env.example` to `.env` and edit the values before starting the stack.

## 4. Running Migrations
Migrations run automatically on API startup, both in Docker and when the Go binary starts locally.

If you want to run the API locally without Docker Compose, set the same environment variables from `.env.example`, start PostgreSQL, then run:

```bash
cd backend
go run ./cmd/api
```

## 5. Test Credentials
Seed credentials:

```text
Email:    test@example.com
Password: password123
```

Additional seeded user:

```text
Email:    alex@example.com
Password: password123
```

## 6. API Reference
Postman collection:

- [docs/taskflow.postman_collection.json](docs/taskflow.postman_collection.json)

Core endpoints:

- `POST /auth/register`
- `POST /auth/login`
- `GET /projects`
- `POST /projects`
- `GET /projects/:id`
- `PATCH /projects/:id`
- `DELETE /projects/:id`
- `GET /projects/:id/tasks`
- `POST /projects/:id/tasks`
- `GET /projects/:id/stats`
- `PATCH /tasks/:id`
- `DELETE /tasks/:id`

Response behavior:

- Validation failures return `400` with `{ "error": "validation failed", "fields": { ... } }`
- Missing or invalid auth returns `401`
- Forbidden actions return `403`
- Missing resources return `404`
- All successful non-empty responses are JSON

Useful manual checks:

```bash
curl -X POST http://localhost:8080/auth/login \
  -H "Content-Type: application/json" \
  -d '{"email":"test@example.com","password":"password123"}'
```

```bash
curl http://localhost:8080/projects \
  -H "Authorization: Bearer <token>"
```

## 7. What I'd Do With More Time
- Add a first-class collaborator model instead of inferring project access from task assignments.
- Add OpenAPI generation plus request/response examples sourced directly from tests.
- Add more integration coverage around validation failures, project deletion cascades, and JWT expiry boundaries.
- Add request IDs and log correlation fields to improve production debugging.
- Add CI to run `go test ./...`, build the image, and validate Compose on every push.

## Verification Notes
What I ran in this environment:

- `go build ./...`
- `go test ./...`
- `docker compose up --build -d`
- `docker compose ps`

Live Docker validation that passed on this machine:

- `POST /auth/register`
- `POST /auth/login`
- `GET /projects` with and without auth (`401` verified)
- `GET /projects/:id`
- `GET /projects/:id/tasks?status=todo`
- `GET /projects/:id/stats`
- `PATCH /projects/:id` as a non-owner (`403` verified)
- `POST /projects`
- `PATCH /projects/:id`
- `POST /projects/:id/tasks`
- `PATCH /tasks/:id`
- `GET /projects/:id/tasks?assignee=...`
- `DELETE /tasks/:id`
- `DELETE /projects/:id`
- `GET /projects/:id` after deletion (`404` verified)

The integration suite prefers Docker + PostgreSQL when Docker is available and falls back to embedded PostgreSQL otherwise, so `go test ./...` remains runnable while still exercising real database-backed HTTP flows.
