# Task Manager API Documentation

A RESTful API for managing tasks, built with Go, Gin, PostgreSQL (or MongoDB) and JWT authentication. It also runs a background reminder system (see section 6).

- **Base URL (local):** `http://localhost:8080`
- **Content type:** all request and response bodies are JSON (`Content-Type: application/json`)
- **Data storage:** PostgreSQL by default, MongoDB optional (selected with `DB_DRIVER`). Data survives server restarts.
- **Authentication:** short-lived JWT access tokens plus rotating refresh tokens (see section 3)

---

## 1. Prerequisites and Setup

### Requirements

- Go 1.21 or newer
- PostgreSQL 13 or newer (the default database), or MongoDB if you set `DB_DRIVER=mongo`
- The `migrate` CLI ([golang-migrate](https://github.com/golang-migrate/migrate)) to create the PostgreSQL schema
- Postman or `curl` for testing

### PostgreSQL setup (default)

1. Install PostgreSQL and create a database, for example `taskmanager`.
2. Set `DATABASE_URL`, for example `postgres://postgres:<password>@localhost:5432/taskmanager?sslmode=disable`.
3. Create the schema with the versioned migrations in `migrations/` (the app never creates tables by itself):

```bash
migrate -path migrations -database "$DATABASE_URL" up
```

To undo the last migration: `migrate -path migrations -database "$DATABASE_URL" down 1`.

### MongoDB setup (only when `DB_DRIVER=mongo`)

1. Install MongoDB Community Server (default `mongodb://localhost:27017`) or create a free MongoDB Atlas cluster.
2. Set `MONGO_URI` and optionally `MONGO_DB`.
3. The `users` collection gets a unique index on `username`, created automatically at startup.

### Configuration

| Variable              | Description                                                       | Example                                           |
| --------------------- | ----------------------------------------------------------------- | ------------------------------------------------- |
| `DB_DRIVER`           | Storage for users and tasks: `postgres` (default) or `mongo`      | `postgres`                                        |
| `DATABASE_URL`        | PostgreSQL connection string (required when `DB_DRIVER=postgres`) | `postgres://user:pass@localhost:5432/taskmanager` |
| `MONGO_URI`           | MongoDB connection string (required when `DB_DRIVER=mongo`)       | `mongodb://localhost:27017`                       |
| `MONGO_DB`            | MongoDB database name (default `taskmanager`)                     | `taskmanager`                                     |
| `PORT`                | Port the HTTP server listens on (default `8080`)                  | `8080`                                            |
| `JWT_SECRET`          | Secret used to sign JWTs (required, at least 32 characters)       | a long random string                              |
| `REMINDER_INTERVAL`   | Time between reminder scheduler ticks (default `30s`)             | `30s`                                             |
| `REMINDER_WINDOW`     | How far ahead a task counts as "due soon" (default `10m`)         | `10m`                                             |
| `REMINDER_WORKERS`    | Number of reminder worker goroutines (default `3`)                | `3`                                               |
| `REMINDER_QUEUE_SIZE` | Buffer size of the reminder jobs channel (default `100`)          | `100`                                             |
| `REDIS_URL`           | Redis for cache, rate limits and refresh tokens                   | `redis://redis:6379/0`                            |
| `ACCESS_TOKEN_TTL`    | Lifetime of the JWT access token (default `15m`)                  | `15m`                                             |
| `REFRESH_TOKEN_TTL`   | Lifetime of a refresh token (default `168h` = 7 days)             | `168h`                                            |
| `RATE_LIMIT_PER_MINUTE`      | Requests per minute per user on protected routes (default `60`) | `60`                                      |
| `RATE_LIMIT_AUTH_PER_MINUTE` | Requests per minute per IP on `/login` and `/register` (default `5`) | `5`                                  |

- Copy `.env.example` to `.env` and fill in your values. The `.env` file is git-ignored and must never be committed.
- On startup the server connects to the selected database and pings it. If the database is unreachable, `JWT_SECRET` is missing, `DB_DRIVER` is invalid, or a `REMINDER_*` value is invalid, the server exits with an error message (fail fast).
- On Ctrl+C (SIGINT) or SIGTERM the server shuts down gracefully (see section 6.4).

### Run the API

```bash
go mod tidy
go run ./Delivery
```

---

## 2. Data Models

### Task

| Field             | Type   | Description                                                                                                                      |
| ----------------- | ------ | -------------------------------------------------------------------------------------------------------------------------------- |
| `id`              | string | Generated by the server (a UUID in PostgreSQL, a 24-character ObjectID hex string in MongoDB); ignored if sent in a request      |
| `owner_id`        | string | **New in Task 9.** ID of the user who owns the task. Set by the server from the authenticated user; ignored if sent in a request |
| `title`           | string | Task title (required)                                                                                                            |
| `description`     | string | Task details                                                                                                                     |
| `due_date`        | string | Due date in RFC 3339 format, e.g. `2026-12-01T10:00:00Z`                                                                         |
| `status`          | string | One of `pending`, `in_progress`, `done`                                                                                          |
| `reminder_status` | string | One of `pending`, `queued`, `sent`, `failed`. Managed by the server (see section 6); returned in responses                       |

Example:

```json
{
  "id": "0b7b1f0e-6f7e-4f43-9a2c-5c1d2b1a9e10",
  "owner_id": "5f0c3b8e-1d2a-4c55-8d0e-3a7b9c1e2f40",
  "title": "Write Day 31 code",
  "description": "Postgres task repository",
  "due_date": "2026-12-01T10:00:00Z",
  "status": "pending",
  "reminder_status": "pending"
}
```

### User

| Field      | Type   | Description                                                           |
| ---------- | ------ | --------------------------------------------------------------------- |
| `id`       | string | Generated by the server (UUID in PostgreSQL, ObjectID hex in MongoDB) |
| `username` | string | Unique username, 3 to 32 characters                                   |
| `password` | string | Stored only as a bcrypt hash. It is never returned in any response    |
| `role`     | string | `admin` or `user`                                                     |

Example response (the password hash is never included):

```json
{
  "id": "5f0c3b8e-1d2a-4c55-8d0e-3a7b9c1e2f40",
  "username": "michael",
  "role": "admin"
}
```

---

## 3. Authentication and Authorization

Task endpoints require a JSON Web Token (JWT). Register, log in, then send the **access token** in the `Authorization` header of every protected request:

```
Authorization: Bearer <access_token>
```

Login returns two tokens:

| Token | Lifetime | Used for | Stored on the server |
| --- | --- | --- | --- |
| `access_token` (JWT) | 15 minutes (`ACCESS_TOKEN_TTL`) | `Authorization` header on every protected request | No, it is checked by its signature |
| `refresh_token` (random string) | 7 days (`REFRESH_TOKEN_TTL`) | Only `POST /refresh` and `POST /logout` | Yes, as a SHA-256 hash in Redis |

When the access token expires (401 `invalid or expired token`), the client calls `POST /refresh` to get a new pair instead of asking for the password again.

### Roles and access rules

| Method | Path           | Access              | Description                                    | Success status |
| ------ | -------------- | ------------------- | ---------------------------------------------- | -------------- |
| POST   | `/register`    | public              | Create a user                                  | 201            |
| POST   | `/login`       | public              | Log in and get an access + refresh token       | 200            |
| POST   | `/refresh`     | public (refresh token in body) | Swap a refresh token for a new pair | 200            |
| POST   | `/logout`      | public (refresh token in body) | Revoke a refresh token              | 204            |
| GET    | `/tasks`       | any logged-in user  | List your tasks (admins: all tasks), paginated | 200            |
| GET    | `/tasks/:id`   | task owner or admin | Get one task by ID                             | 200            |
| POST   | `/tasks`       | any logged-in user  | Create a task owned by you                     | 201            |
| PUT    | `/tasks/:id`   | task owner or admin | Update a task                                  | 200            |
| DELETE | `/tasks/:id`   | task owner or admin | Delete a task                                  | 200            |
| POST   | `/promote/:id` | admin only          | Promote a user to admin                        | 200            |

- The **first registered user becomes `admin`**. Every user registered after that is a normal `user`.
- An admin can promote other users with `POST /promote/:id`.
- A promoted user needs a **new access token**, because the role is stored inside the token. Calling `POST /refresh` is enough: it reloads the user, so the new token carries the new role.

### Task ownership (new in Task 9)

- Every task belongs to the user who created it. The owner is taken from the token; an `owner_id` in a request body is ignored.
- A normal user can list, read, update and delete **only their own tasks**. An admin can access **all** tasks.
- When a normal user requests a task that belongs to someone else, the API answers **404 `task not found`**, exactly as if the task did not exist, so it does not reveal that the task exists.
- Updating a task never changes its owner.

### 3.1 POST /register

Creates a new user. The password is hashed with bcrypt before it is stored.

**Request body**

```json
{
  "username": "michael",
  "password": "secret123"
}
```

Rules: `username` is 3 to 32 characters and must be unique; `password` is 8 to 72 characters.

**Response 201**

```json
{
  "id": "5f0c3b8e-1d2a-4c55-8d0e-3a7b9c1e2f40",
  "username": "michael",
  "role": "admin"
}
```

**Errors**

| Status      | When                                       | Body                                                                                  |
| ----------- | ------------------------------------------ | ------------------------------------------------------------------------------------- |
| 400         | Invalid JSON, or username/password invalid | `{"error": "username (3-32 characters) and password (8-72 characters) are required"}` |
| 409         | Username already exists                    | `{"error": "username already taken"}`                                                 |
| 500/503/504 | Database problem                           | see section 5                                                                         |

### 3.2 POST /login

Verifies the credentials and returns an access token and a refresh token.

**Request body**: same shape as `/register`.

**Response 200**

```json
{
  "access_token": "eyJhbGciOiJIUzI1NiIsInR5cCI6IkpXVCJ9...",
  "refresh_token": "ghmryZd272jVMJkmwsKmeBgXIMeST2XiOMi6UxiWdO0",
  "expires_in": 900,
  "token": "eyJhbGciOiJIUzI1NiIsInR5cCI6IkpXVCJ9..."
}
```

- `expires_in` is the access token lifetime in seconds.
- `token` is the same value as `access_token`. It is **deprecated** and only kept so clients written for Task 10 and earlier keep working.
- The access token carries these claims: `user_id`, `username`, `role`, issued-at and expiry. It is signed with HS256 using `JWT_SECRET`.
- The refresh token is 32 random bytes (base64url). It means nothing by itself; only the server knows which user it belongs to.

**Errors**

| Status      | When                                   | Body                                              |
| ----------- | -------------------------------------- | ------------------------------------------------- |
| 400         | Invalid JSON or missing fields         | `{"error": "username and password are required"}` |
| 401         | Unknown username **or** wrong password | `{"error": "invalid username or password"}`       |
| 429         | More than 5 login/register calls per minute from one IP | `{"error": "too many requests"}` (see section 5.1) |
| 500/503/504 | Database or Redis problem              | see section 5                                     |

An unknown username and a wrong password return exactly the same response, so an attacker cannot find out which usernames exist.

### 3.3 POST /promote/:id (admin only)

Promotes the user with the given ID to `admin`.

**Response 200**

```json
{
  "message": "user promoted to admin"
}
```

**Errors**

| Status      | When                              | Body                                 |
| ----------- | --------------------------------- | ------------------------------------ |
| 400         | `:id` is not a valid ID           | `{"error": "invalid user id"}`       |
| 401         | Missing, invalid or expired token | see section 3.4                      |
| 403         | The caller is not an admin        | `{"error": "admin access required"}` |
| 404         | No user has this ID               | `{"error": "user not found"}`        |
| 500/503/504 | Database problem                  | see section 5                        |

### 3.4 401 vs 403

| Status | Meaning                             | Example                                                       |
| ------ | ----------------------------------- | ------------------------------------------------------------- |
| 401    | The caller is **not authenticated** | No token, malformed header, wrong signature, or expired token |
| 403    | Authenticated, but **not allowed**  | A normal `user` calls `POST /promote/:id`                     |

401 bodies:

```json
{ "error": "missing or malformed Authorization header" }
```

```json
{ "error": "invalid or expired token" }
```

403 body:

```json
{ "error": "admin access required" }
```

### 3.5 POST /refresh

Trades a refresh token for a **new** access token and a **new** refresh token (rotation). The old refresh token is deleted in the same step, so it works only once. No `Authorization` header is needed.

**Request body**

```json
{ "refresh_token": "ghmryZd272jVMJkmwsKmeBgXIMeST2XiOMi6UxiWdO0" }
```

**Response 200**

```json
{
  "access_token": "eyJhbGciOiJIUzI1NiIsInR5cCI6IkpXVCJ9...",
  "refresh_token": "9qYnBsfwXFUaR-FwoK-TvKSnQoOpY6byEN6IbBku-GI",
  "expires_in": 900
}
```

The client must replace **both** stored tokens with the new ones.

**Errors**

| Status | When | Body |
| --- | --- | --- |
| 400 | Missing `refresh_token` | `{"error": "refresh_token is required"}` |
| 401 | Unknown, already used, logged out or expired token | `{"error": "invalid or expired refresh token"}` |
| 429 | Rate limit exceeded | see section 5.1 |
| 500 | Redis unavailable | `{"error": "internal server error"}` |

### 3.6 POST /logout

Deletes the refresh token, so it can no longer be used. Calling it again with the same token still returns 204.

**Request body**

```json
{ "refresh_token": "9qYnBsfwXFUaR-FwoK-TvKSnQoOpY6byEN6IbBku-GI" }
```

**Response 204** (no body)

**Errors:** 400 when `refresh_token` is missing, 500 when Redis is unavailable.

### 3.7 Why the access token is short-lived

The access token is a self-contained JWT: the server checks its signature and expiry and never looks it up, which makes every request fast. The downside is that the server **cannot revoke it**. After logout, or after a token is stolen, it keeps working until it expires.

Keeping its lifetime at 15 minutes limits that window. The refresh token is the long-lived credential, and because it is stored in Redis it can be revoked (logout) and is replaced on every use (rotation). A stolen refresh token stops working as soon as either the thief or the real user uses it once.

---

## 4. Task Endpoints

All task endpoints require a valid token (see section 3) and follow the ownership rules in section 3. Every task in a response includes the `owner_id` and `reminder_status` fields (see section 2).

### 4.1 GET /tasks

Returns one page of tasks, ordered by `due_date` ascending and then by `id`. A normal user gets only their own tasks; an admin gets the tasks of all users. If there are no tasks, the response is an empty array `[]`, never `null`.

**Query parameters**

| Parameter | Default | Rules                                        |
| --------- | ------- | -------------------------------------------- |
| `page`    | `1`     | Integer, 1 or higher                         |
| `limit`   | `10`    | Integer from 1 to 100                        |
| `status`  | (none)  | Filter by `pending`, `in_progress` or `done` |

An invalid value returns 400.

**Response headers**

| Header          | Meaning                                               |
| --------------- | ----------------------------------------------------- |
| `X-Total-Count` | Total number of tasks matching the filter (all pages) |
| `X-Page`        | The page that was returned                            |
| `X-Limit`       | The page size that was used                           |

The response body is still a plain array of tasks, so existing clients keep working. Example: `GET /tasks?page=2&limit=5&status=done`.

**Response 200**

```json
[
  {
    "id": "0b7b1f0e-6f7e-4f43-9a2c-5c1d2b1a9e10",
    "owner_id": "5f0c3b8e-1d2a-4c55-8d0e-3a7b9c1e2f40",
    "title": "Write Day 31 code",
    "description": "Postgres task repository",
    "due_date": "2026-12-01T10:00:00Z",
    "status": "pending",
    "reminder_status": "pending"
  }
]
```

**Errors**

| Status      | When                                   | Body                                |
| ----------- | -------------------------------------- | ----------------------------------- |
| 400         | `page`, `limit` or `status` is invalid | `{"error": "<validation message>"}` |
| 401         | Missing or invalid token               | see section 3.4                     |
| 500/503/504 | Database problem                       | see section 5                       |

### 4.2 GET /tasks/:id

Returns one task (yours, or any task if you are an admin).

**Response 200**: a single task object (see section 2).

**Errors**

| Status      | When                                               | Body                           |
| ----------- | -------------------------------------------------- | ------------------------------ |
| 400         | `:id` is not a valid ID                            | `{"error": "invalid task id"}` |
| 401         | Missing or invalid token                           | see section 3.4                |
| 404         | No task has this ID, or it belongs to another user | `{"error": "task not found"}`  |
| 500/503/504 | Database problem                                   | see section 5                  |

### 4.3 POST /tasks

Creates a task owned by the logged-in user. The server generates the `id` and sets `owner_id` from the token; any `id` or `owner_id` in the body is ignored. A new task always starts with `reminder_status` = `pending`.

**Request body**

```json
{
  "title": "Write Day 31 code",
  "description": "Postgres task repository",
  "due_date": "2026-12-01T10:00:00Z",
  "status": "pending"
}
```

**Response 201**: the created task, including its new `id`, `owner_id` and `reminder_status`.

**Errors**

| Status      | When                                     | Body                                |
| ----------- | ---------------------------------------- | ----------------------------------- |
| 400         | Invalid JSON or a field fails validation | `{"error": "<validation message>"}` |
| 401         | Missing or invalid token                 | see section 3.4                     |
| 500/503/504 | Database problem                         | see section 5                       |

### 4.4 PUT /tasks/:id

Updates the editable fields of an existing task (`title`, `description`, `due_date`, `status`). Allowed for the task owner and for admins. The `id` and `owner_id` cannot be changed; values sent for them are ignored.

If `due_date` is changed to a time in the future, the task's `reminder_status` is reset to `pending`, so a new reminder will be sent for the new due date.

**Request body**

```json
{
  "title": "Updated title",
  "description": "Edited through PUT",
  "due_date": "2026-12-05T10:00:00Z",
  "status": "in_progress"
}
```

**Response 200**: the updated task.

**Errors**

| Status      | When                                               | Body                                |
| ----------- | -------------------------------------------------- | ----------------------------------- |
| 400         | `:id` is not a valid ID                            | `{"error": "invalid task id"}`      |
| 400         | Invalid JSON or a field fails validation           | `{"error": "<validation message>"}` |
| 401         | Missing or invalid token                           | see section 3.4                     |
| 404         | No task has this ID, or it belongs to another user | `{"error": "task not found"}`       |
| 500/503/504 | Database problem                                   | see section 5                       |

### 4.5 DELETE /tasks/:id

Deletes a task permanently. Allowed for the task owner and for admins.

**Response 200**

```json
{
  "message": "task deleted"
}
```

**Errors**

| Status      | When                                                                       | Body                           |
| ----------- | -------------------------------------------------------------------------- | ------------------------------ |
| 400         | `:id` is not a valid ID                                                    | `{"error": "invalid task id"}` |
| 401         | Missing or invalid token                                                   | see section 3.4                |
| 404         | No task has this ID, it belongs to another user, or it was already deleted | `{"error": "task not found"}`  |
| 500/503/504 | Database problem                                                           | see section 5                  |

---

# Reassign tasks (admin only)

## POST /tasks/reassign

Moves **all** tasks owned by one user to another user. The whole operation runs in a
single database transaction: either every task is moved, or nothing changes.

**Auth:** `Authorization: Bearer <admin token>` (role `admin` only)

**Body**

```json
{ "from_user_id": "<uuid>", "to_user_id": "<uuid>" }
```

**Responses**

| Status | When                                                   | Body                                          |
| ------ | ------------------------------------------------------ | --------------------------------------------- |
| 200    | Tasks moved (can be 0)                                 | `{"moved": 3}`                                |
| 400    | Missing/invalid body, ids are not UUIDs, or from == to | `{"error": "..."}`                            |
| 401    | Missing or invalid token                               | `{"error": "..."}`                            |
| 403    | Caller is not an admin                                 | `{"error": "only admins can reassign tasks"}` |
| 404    | `from_user_id` or `to_user_id` does not exist          | `{"error": "user not found"}`                 |
| 500    | Unexpected database error (no SQL details returned)    | `{"error": "internal server error"}`          |

**How atomicity works:** `BEGIN` -> check both users exist (`SELECT ... FOR SHARE`) ->
`UPDATE tasks SET user_id = to WHERE user_id = from` -> `COMMIT`. Any failure triggers
`ROLLBACK`. The integration test `TestReassignRollsBackWhenLaterStepFails` proves it.

**Available only with `DB_DRIVER=postgres`.** With Mongo the route is not registered.

## 5. Error Handling

Every error uses the same format:

```json
{ "error": "message" }
```

Errors are grouped by cause, so clients can react correctly:

| Type             | Status | Message                                                                                                 | Meaning                                                                                |
| ---------------- | ------ | ------------------------------------------------------------------------------------------------------- | -------------------------------------------------------------------------------------- |
| Validation       | 400    | `invalid task id`, `invalid user id`, a `page`/`limit`/`status` message, or the binding message         | The request is wrong; fix it and retry                                                 |
| Unauthenticated  | 401    | `missing or malformed Authorization header`, `invalid or expired token`, `invalid username or password`, `invalid or expired refresh token` | The caller must log in, refresh, or send a valid token |
| Forbidden        | 403    | `admin access required`                                                                                 | The caller is logged in but their role is not allowed                                  |
| Not found        | 404    | `task not found`, `user not found`                                                                      | Nothing has this ID, or (for tasks) it belongs to another user                         |
| Conflict         | 409    | `username already taken`                                                                                | The username already exists                                                            |
| Rate limited     | 429    | `too many requests`                                                                                     | Too many requests in the current minute; wait `Retry-After` seconds (section 5.1)     |
| Database timeout | 504    | `database timed out, please try again`                                                                  | The database did not answer in 5 seconds                                               |
| Network/DB down  | 503    | `database unavailable, please try again later`                                                          | The server cannot reach the database                                                   |
| Other DB error   | 500    | `failed to <fetch/create/update/delete> task`                                                           | Unexpected failure; details are logged on the server only and never sent to the client |

### 5.1 Rate limiting (429)

Requests are counted in Redis per **fixed one-minute window** (the window starts at the top of each minute).

| Routes | Limit | Counted per |
| --- | --- | --- |
| `POST /login`, `POST /register` | 5 per minute (`RATE_LIMIT_AUTH_PER_MINUTE`) | client IP |
| All routes that need a token | 60 per minute (`RATE_LIMIT_PER_MINUTE`) | user ID from the token |
| `POST /refresh`, `POST /logout` | 60 per minute | client IP |

Every limited response has these headers:

| Header | Meaning |
| --- | --- |
| `X-RateLimit-Limit` | Requests allowed in the window |
| `X-RateLimit-Remaining` | Requests left in the current window |
| `Retry-After` | Only on 429: seconds until the window resets |

**Response 429**

```json
{ "error": "too many requests" }
```

If Redis is unavailable the limiter **fails open**: requests are allowed and a warning is logged, so a Redis outage never blocks the whole API. Details in `docs/redis.md`.

---

## 6. Background Reminders (Task 8)

The server runs a reminder system in the background, in the same process as the HTTP API. It has no endpoints of its own; you see its effect through the `reminder_status` field on tasks and in the server logs.

### 6.1 How it works

1. Every `REMINDER_INTERVAL` (and once immediately at startup) a scheduler looks for tasks that are due within `REMINDER_WINDOW` (overdue tasks are included), whose `status` is not `done` and whose `reminder_status` is `pending`.
2. It atomically marks them `queued` and puts them in a buffered channel. In PostgreSQL this uses `UPDATE ... FOR UPDATE SKIP LOCKED`, so two scheduler instances never claim the same task.
3. `REMINDER_WORKERS` worker goroutines take tasks from the channel and deliver a reminder. For now, delivery means writing a log line with the task ID, title and due date.
4. Delivery is tried up to 3 times with a short wait between attempts. The task becomes `sent` on success, or `failed` after the last attempt.

### 6.2 reminder_status values

| Value     | Meaning                                                   |
| --------- | --------------------------------------------------------- |
| `pending` | No reminder has been sent yet (the default for new tasks) |
| `queued`  | Claimed by the scheduler, waiting to be delivered         |
| `sent`    | The reminder was delivered                                |
| `failed`  | Every delivery attempt failed                             |

A reminder is never sent twice for the same task, even when scheduler ticks overlap. Changing `due_date` to a future time through `PUT /tasks/:id` resets the status to `pending`.

### 6.3 Known limitation

If the server crashes after a task is claimed (`queued`) but before the reminder is delivered, that task stays `queued` and is not reminded again. See `docs/concurrency.md`.

### 6.4 Graceful shutdown

On SIGINT (Ctrl+C) or SIGTERM the server stops in this order, logging each step: HTTP server (10 second timeout), reminder scheduler, reminder workers (in-flight reminders finish), then the database connection. Details are in `docs/concurrency.md`.

---

## 7. Change log

### Task 10 to Task 11 (Redis)

- **Login response (changed):** `POST /login` now returns `access_token`, `refresh_token` and `expires_in`. The old `token` field is still returned (same value as `access_token`) but is deprecated.
- **Access token lifetime (changed):** 15 minutes instead of 24 hours (`ACCESS_TOKEN_TTL`).
- **New endpoints:** `POST /refresh` (rotation) and `POST /logout`.
- **Rate limiting:** 429 responses and `X-RateLimit-*` / `Retry-After` headers (section 5.1).
- **Caching:** `GET /tasks` and `GET /tasks/:id` are cached in Redis for up to 60s; writes invalidate the cache, so responses look the same as before.
- **New variables:** `REDIS_URL`, `ACCESS_TOKEN_TTL`, `REFRESH_TOKEN_TTL`, `RATE_LIMIT_PER_MINUTE`, `RATE_LIMIT_AUTH_PER_MINUTE`.

### Task 8 to Task 9

- **Storage:** PostgreSQL is now the default database for users and tasks, created through versioned migrations in `migrations/`. MongoDB still works with `DB_DRIVER=mongo`.
- **Ownership (changed rule):** every task has an owner (`owner_id`). Normal users now create, read, update and delete **their own tasks**; admins can access all tasks. This replaces the Task 5 rule that only admins could create, update or delete tasks. Another user's task returns 404.
- **Pagination and filtering:** `GET /tasks` accepts `page`, `limit` and `status`, and returns `X-Total-Count`, `X-Page` and `X-Limit` headers. The body is still an array.
- **IDs:** task and user IDs are UUID strings in PostgreSQL (ObjectID hex strings in MongoDB).
- **New fields and variables:** `owner_id` in task responses; `DB_DRIVER` and `DATABASE_URL`.
- **Unchanged:** all endpoint paths, request bodies and the reminder system.

### Earlier change log

**Task 7 to Task 8**

- New `reminder_status` field and background reminders with graceful shutdown.
- A task whose `due_date` is moved to the future gets `reminder_status` = `pending` again.
- New optional `REMINDER_*` environment variables. Invalid values stop the server at startup.

**Task 4 to Task 5**

- New `POST /register`, `POST /login` and `POST /promote/:id`.
- Every task endpoint requires `Authorization: Bearer <token>` and returns 401 without it.
- New `users` store with a unique `username`, and the required `JWT_SECRET` variable.

---

## 8. Testing with Postman

1. Import the Postman collection (the "Task Manager API") from this link:
   `https://documenter.getpostman.com/view/57227945/2sBYHVxeyv`
2. Set the `baseUrl` variable to `http://localhost:8080`.
3. Run **Register**, then **Login**. The Login request has this script in its **Scripts > Post-response** tab, which saves both tokens (the **Refresh** request has the same script):

   ```js
   const body = pm.response.json();
   pm.collectionVariables.set("accessToken", body.access_token);
   pm.collectionVariables.set("refreshToken", body.refresh_token);
   ```

4. Set the collection's Authorization to **Bearer Token** with the value `{{accessToken}}`. **Refresh** and **Logout** have Auth set to **No Auth** and send the body `{"refresh_token": "{{refreshToken}}"}`.
5. Run **Create task** first. It saves the new ID in the `taskId` variable for the other requests.
6. Check these cases:
   - no token gives 401;
   - a duplicate username gives 409 and a wrong password gives 401;
   - register a second user and log in as them: `GET /tasks/<first user's task id>` gives 404 and their `GET /tasks` list is empty;
   - an admin token can read, update and delete that same task;
   - `GET /tasks?page=1&limit=5` returns the three `X-` headers; `?page=0`, `?limit=101` and `?status=foo` each give 400.
   - **Refresh** returns new tokens; sending the **previous** refresh token again gives 401;
   - **Logout** gives 204, then **Refresh** with the same token gives 401;
   - calling **Login** 6 times within one minute gives 429 with a `Retry-After` header.
7. In `psql` (or MongoDB Compass) check that the `users` table stores a bcrypt hash (starting with `$2a$`) and never the plain password.
8. To check reminders: create a task due in about 2 minutes, start the server with `REMINDER_INTERVAL=5s` and `REMINDER_WINDOW=3m`, and watch `reminder_status` change from `pending` to `queued` to `sent`.
9. Run the whole collection once with `DB_DRIVER=postgres` and once with `DB_DRIVER=mongo` to confirm both work.

Example `curl` commands (on Windows PowerShell use `curl.exe`):

```bash
# register
curl -X POST http://localhost:8080/register -H "Content-Type: application/json" \
  -d '{"username":"michael","password":"secret123"}'

# login
curl -X POST http://localhost:8080/login -H "Content-Type: application/json" \
  -d '{"username":"michael","password":"secret123"}'

# create a task (any logged-in user; you become the owner)
curl -X POST http://localhost:8080/tasks -H "Content-Type: application/json" \
  -H "Authorization: Bearer <access_token>" \
  -d '{"title":"Demo","description":"test","due_date":"2026-12-01T10:00:00Z","status":"pending"}'

# list your tasks, page 1, 5 per page, only pending (-i shows the X- headers)
curl -i "http://localhost:8080/tasks?page=1&limit=5&status=pending" -H "Authorization: Bearer <access_token>"

# swap a refresh token for a new pair (the old one stops working)
curl -X POST http://localhost:8080/refresh -H "Content-Type: application/json" \
  -d '{"refresh_token":"<refresh_token>"}'

# log out (204)
curl -i -X POST http://localhost:8080/logout -H "Content-Type: application/json" \
  -d '{"refresh_token":"<refresh_token>"}'

# promote a user (admin only)
curl -X POST http://localhost:8080/promote/<user_id> -H "Authorization: Bearer <access_token>"
```
