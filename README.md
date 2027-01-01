![CI](https://github.com/michael-gt-12/go_backend_journey/actions/workflows/ci.yml/badge.svg)

# go_backend_journey

Repo: https://github.com/michael-gt-12/go_backend_journey

My public learning log for a **65-day Go backend + AI backend track**, running from **Sun Oct 18, 2026 to Sun Jan 3, 2027**. I'm Michael, a 4th-year Software Engineering student at Adama Science & Technology University (ASTU), and I'm building this in public so every claim is backed by code, tests and commits.

**Goal:** go from Go basics to deployed, tested backend services, including four AI-powered backend projects, and finish with a portfolio I can point recruiters to.

## How I work

- About 3 focused hours a day: 30-45 min learning, about 2 hrs building, 15 min to commit, update this README and write the LinkedIn post.
- Every day has a "Done when" line that acts as my acceptance test. I push only when it is true.
- Sundays are buffer days for slipped work, the weekly check-in and the weekly recap post.
- Mid-exam week (Nov 23-27) is maintenance only. The plan resumes Sat Nov 28.
- Post format: `Day N/65 - what I built - what I learned - what is next - repo link`.

## The plan

| Block                                     | Days  | Dates           | Output                                                              |
| ----------------------------------------- | ----- | --------------- | ------------------------------------------------------------------- |
| Go foundations + Tasks 1-2                | 1-4   | Oct 18 - Oct 21 | Tour of Go, functions with tests, console library system            |
| Gin REST API + Postman (Task 3)           | 5-8   | Oct 22 - Oct 26 | Task Manager API, documented in Postman                             |
| MongoDB persistence (Task 4)              | 9-12  | Oct 27 - Oct 30 | API backed by MongoDB with the Go driver                            |
| JWT auth and roles (Task 5)               | 13-15 | Oct 31 - Nov 3  | Register/login, middleware, role-based access                       |
| Clean Architecture refactor (Task 6)      | 16-19 | Nov 4 - Nov 7   | Delivery / Domain / Infrastructure / Repositories / Usecases        |
| Testing with testify and mockery (Task 7) | 20-22 | Nov 9 - Nov 11  | Usecase and controller tests with mocks and suites                  |
| Concurrency + reminders (Task 8)          | 23-27 | Nov 12 - Nov 17 | Worker pool, scheduler, graceful shutdown, race-free tests          |
| PostgreSQL migration (Task 9)             | 28-33 | Nov 18 - Nov 30 | Migrations, pgx repositories, pagination, SKIP LOCKED, transactions |
| Docker + Compose (Task 10)                | 34-36 | Dec 1 - Dec 3   | Multi-stage image, one-command stack with healthchecks              |
| Redis (Task 11)                           | 37-39 | Dec 4 - Dec 7   | Cache-aside, Redis rate limiter, refresh-token rotation             |
| CI + Render deployment (Task 12)          | 40-41 | Dec 8 - Dec 9   | Green CI, live API on Render with smoke test                        |
| AI Project 1: SupportDesk AI              | 42-46 | Dec 10 - Dec 15 | Webhooks, queue, structured LLM triage, evals                       |
| AI Project 2: DocuAsk (RAG)               | 47-52 | Dec 16 - Dec 22 | Ingestion, pgvector, cited answers, streaming, eval                 |
| AI Project 3: LLM Gateway                 | 53-57 | Dec 23 - Dec 28 | Quotas, fallbacks, caching, metrics                                 |
| AI Project 4: OpsAgent                    | 58-62 | Dec 29 - Jan 2  | Tool-calling agent with guardrails, approvals, audit log            |
| Final buffer                              | -     | Sun Jan 3       | Finish anything unfinished, review, plan the next phase             |

## The four AI backend projects

1. **SupportDesk AI:** receives support tickets through signed webhooks, triages them with an LLM (category, priority, summary, suggested reply) and lets an agent review the result.
2. **DocuAsk:** upload documents and ask questions answered only from them, with citations (RAG over PDF/DOCX using Postgres + pgvector).
3. **LLM Gateway:** one internal API in front of LLM providers, with API keys, per-tenant quotas, retries, fallbacks, caching and Prometheus metrics.
4. **OpsAgent:** a tool-calling agent that looks things up and proposes actions safely, with prompt-injection defences, human approval and an audit log.

## Repository layout

```
go_backend_journey/
├── go.mod              # one module for the daily exercises
├── README.md
├── Days/               # one folder per day: Day_1, Day_2, ...
├── Tasks/              # Task_1, Task_2, then task_manager (Tasks 3-12 grow in one codebase)
└── Projects/           # the four AI backend projects, one folder each
```

Folders under `Tasks/` and `Projects/` that have their own `go.mod` are separate Go modules. Later, the Task Manager API and each AI project may move into their own repos for CI and deployment.

## Tech

Go, Gin, MongoDB, PostgreSQL (pgx, pgvector), Redis, Docker and Compose, GitHub Actions, Render, Prometheus, testify and mockery.

## Progress

| Day    | Date         | Topic                                                                                                  | Code                                                           |
| ------ | ------------ | ------------------------------------------------------------------------------------------------------ | -------------------------------------------------------------- |
| 1      | Oct 18       | Environment setup, Go basics, hello-world, FizzBuzz CLI                                                | `Days/Day_1`                                                   |
| 2      | Oct 19       | Structs, methods, interfaces, custom errors, generics                                                  | `Days/Day_2`                                                   |
| 3      | Oct 20, 2026 | Task 1 (word frequency, palindromes) + Task 2 skeleton                                                 | `Tasks/Task_1`, `Tasks/Task_2/library_management`              |
| 4      | Oct 21, 2026 | Task 2: Console Library Management System (interfaces, maps, errors)                                   | `Tasks/Task_2/library_management`                              |
| 5      | Oct 22, 2026 | Gin REST API basics: routing, JSON, handlers, request binding                                          | [Days/Day_5/gin-albums](Days/Day_5/gin-albums)                 |
| 6      | Oct 23       | Task 3: Gin project structure, in-memory store with mutex, task endpoints                              | [Tasks/Task_3/task_manager_api](Tasks/Task_3/task_manager_api) |
| 7      | Oct 24, 2026 | Task 3: POST/PUT/DELETE endpoints, validation, consistent errors                                       | Tasks/Task_3/task_manager                                      |
| 8      | Oct 26       | Postman API documentation, Task 3 finished                                                             | Tasks/Task_3/                                                  |
| 9      | Oct 27       | MongoDB fundamentals (documents, collections, ObjectID, CRUD, filters)                                 | [Days/Day_9](Days/Day_9)                                       |
| 10     | Oct 28, 2026 | MongoDB Go driver: connect, context, CRUD                                                              | [Days/Day_10](Days/Day_10)                                     |
| 11     | Oct 29       | MongoDB in the Task Manager API: connect, GetAll, GetByID, Create                                      | Tasks/Task_4                                                   |
| 12     | Oct 30, 2026 | Task 4 finished: update/delete with MongoDB, error handling, config                                    | Tasks/Task_4                                                   |
| 13     | Oct 31       | Authentication vs authorization, bcrypt password hashing, JWT structure                                | Days/Day_13                                                    |
| 14     | Nov 2        | Registration & login (Task 5, part 1): bcrypt + JWT                                                    | Tasks/Task_5                                                   |
| 15     | Nov 3, 2026  | Task 5: JWT middleware and role-based access control                                                   | Days/Day_15                                                    |
| 16     | Nov 4, 2026  | Clean Architecture: layers, dependency rule, Task 5 → Task 6 mapping                                   | Tasks/Task_6                                                   |
| 17     | Nov 5        | Clean Architecture: Domain and Usecases                                                                | [Tasks/Task_6/task_manager](Tasks/Task_6/task_manager)         |
| 18     | Nov 6        | Task 6 part 2: Clean Architecture, repositories, infrastructure and delivery layers with manual DI     | [Tasks/Task_6/task_manager](Tasks/Task_6/task_manager)         |
| 19     | Sat Nov 7    | Task 6 wrap-up: regression check, architecture docs, service tests                                     | Tasks/Task_6/task_manager                                      |
| 20     | Nov 9        | Testify (assert/require, table-driven tests, suites, mocks) + generating mocks with mockery            | [Days/Day_20](Days/Day_20)                                     |
| 21     | Nov 10       | Unit-testing usecases with Testify suites and mocks                                                    | Tasks/Task_7/task_manager                                      |
| 22     | Nov 11       | Controller tests with mocked usecases + httptest (Task 7 complete)                                     | Tasks/Task_7/task_manager                                      |
| 23     | Nov 12       | Concurrency Lab 1: goroutines, channels, select, WaitGroup, Mutex, race detector                       | [Days/Day_23](Days/Day_23)                                     |
| 24     | Nov 13       | Worker pools, context cancellation/timeouts, time.Ticker, goleak (concurrency lab 2)                   | [Days/Day_24/concurrency-lab-2](Days/Day_24/concurrency-lab-2) |
| 25     | Sat Nov 14   | Task 8 part 1: reminders in Clean Architecture (ReminderStatus, atomic claim, Notifier, retry usecase) | [Tasks/Task_8/task_manager](Tasks/Task_8/task_manager)         |
| 26     | Nov 16       | Task 8 part 2: reminder scheduler + worker pool                                                        | Tasks/Task_8/task_manager                                      |
| 27     | Nov 17       | Task 8 part 3: graceful shutdown, race-free tests for the scheduler and worker pool                    | Tasks/Task_8/task_manager                                      |
| 28     | Nov 18       | PostgreSQL basics: SQL, relational modelling, constraints                                              | Days/Day_28                                                    |
| 29     | Nov 19       | PostgreSQL migrations, indexes and query performance                                                   | Tasks/Task_9                                                   |
| 30     | Nov 20       | PostgreSQL with pgx and pgxpool, swapping the user repository behind an interface                      | Tasks/Task_9/task_manager                                      |
| 31     | Nov 21       | Task 9 part 4: Postgres task repository, pagination, ownership, index and pagination benchmarks        | Tasks/Task_9/task_manager                                      |
| 32     | Nov 29       | Task 9 part 5: Postgres reminder claiming with FOR UPDATE SKIP LOCKED                                  | Tasks/Task_9/task_manager                                      |
| 33     | Nov 30       | SQL transactions: atomic POST /tasks/reassign + Postgres integration tests (Task 9)                    | Tasks/Task_9/task_manager                                      |
| 34     | Dec 1        | Docker: images, layers, multi-stage builds, /healthz                                                   | Tasks/Task_10/task_manager                                     |
| 35     | Dec 2        | Task 10 (2/3): Docker Compose, healthchecks, volumes                                                   | Tasks/Task_10/task_manager                                     |
| 36     | Dec 3        | Docker Compose: migrations, graceful shutdown, clean-clone test (Task 10 done)                         | [Task_10](Tasks/Task_10/task_manager)                          |
| 37     | Dec 4        | Redis caching: cache-aside with a repository decorator, fail-open (Task 11, part 1)                    | [Task_11](Tasks/Task_11/task_manager)                          |
| 38     | Dec 5        | Redis: version-key cache invalidation and fixed-window rate limiting (Task 11, part 2)                 | [Task_11](Tasks/Task_11/task_manager)                          |
| 39     | Dec 7        | Redis refresh-token rotation and testing with miniredis                                                | Tasks/Task_11/task_manager                                     |
| 40     | Dec 08, 2026 | CI/CD, Docker, Render Deployment & Database Migrations                                                 | Tasks/Task_12/task_manager                                     |
| 41     | Dec 9        | Task 12: Live deploy on Render, smoke test, deployment docs                                            | Tasks/Task_12/task_manager                                     |
| 42     | Dec 10       | SupportDesk AI: spec, data model, LLM interface                                                        | Projects/SupportDesk_AI                                        |
| 43     | Fri, Dec 11  | AI Project 1 (SupportDesk AI): signed webhooks, idempotency, job queue                                 | [Projects/SupportDesk_AI](./Projects/SupportDesk_AI)           |
| Day 44 | Sat Dec 12   | SupportDesk AI: LLM triage worker with validated output                                                | [Projects/SupportDesk_AI](Projects/SupportDesk_AI)             |
| 45     | Mon Dec 14   | LLM evaluation with a golden dataset + auth endpoints                                                  | [Projects/SupportDesk_AI](Projects/SupportDesk_AI)             |
| 46     | Dec 15       | SupportDesk AI: review API, tests, deploy on Render (Project 1 shipped)                                | Projects/SupportDesk_AI                                        |
| 47     | Dec 16       | DocuAsk: spec, ERD, pgvector and embeddings                                                            | Projects/DocuAsk                                               |
| 48     | Dec 17       | DocuAsk part 2: auth, document upload, text extraction, chunking, ingestion worker                     | Projects/DocuAsk                                               |
| 49     | Fri Dec 18   | DocuAsk part 3: Gemini embeddings and vector search with pgvector                                      | `Projects/DocuAsk/`                                            |
| 50     | Sat Dec 19   | DocuAsk: grounded answers with citations (POST /ask)                                                   | Projects/DocuAsk                                               |
| 51     | Dec 21       | DocuAsk part 5: SSE streaming and conversation history                                                 | Projects/DocuAsk                                               |
| 52     | Dec 22       | DocuAsk: workspace isolation and RAG evaluation                                                        | `Projects/DocuAsk`                                             |
| 53     | Wed Dec 23   | LLM Gateway part 1: provider adapters and API keys                                                     | [Projects/LLM_Gateway](Projects/LLM_Gateway)                   |
| 54     | Thu Dec 24   | LLM Gateway part 2: rate limits, quotas and usage metering                                             | [Projects/LLM_Gateway](Projects/LLM_Gateway)                   |
| 55     | Fri Dec 25   | LLM Gateway: retries, fallback and circuit breaker                                                     | Projects/LLM_Gateway                                           |
| 56     | Sat Dec 26   | LLM Gateway: response caching and cost control                                                         | Projects/LLM_Gateway                                           |
| 57     | Mon Dec 28   | LLM Gateway part 5: Prometheus metrics, slog logging, ship v1.0                                        | [Projects/LLM_Gateway](Projects/LLM_Gateway)                   |
| 58     | Dec 29, 2026 | OpsAgent: tool registry and first agent loop                                                           | [Projects/OpsAgent](./Projects/OpsAgent)                       |
| 59     | Wed Dec 30   | OpsAgent: real agent loop, auth and chat                                                               | Projects/OpsAgent                                              |
| 60     | Dec 31       | OpsAgent: prompt injection defences and least privilege                                                | `Projects/OpsAgent`                                            |
| 61     | Fri Jan 1    | OpsAgent: human approval for refunds and audit log                                                     | `Projects/OpsAgent`                                            |

## Day 1 (Oct 18)

- Installed Go and set up the editor
- Initialised this repo with `go mod init`
- Hello-world and a small FizzBuzz CLI
- Tour of Go: Basics

## Day 2 - interfaces, errors and generics

Built in `Days/Day_2`, each piece with table-driven tests:

- **`shape.go`**: a `Shape` interface (`Area`, `Perimeter`) implemented by `Rectangle` and `Circle`. Types satisfy interfaces implicitly, and a compile-time check (`var _ Shape = Rectangle{}`) guards it.
- **`errors.go`**: a custom `ValidationError` type and `ValidateAge`. Tests use `errors.As` to recover the concrete error type.
- **`generics.go`**: generic `Map[T, U]` and `Filter[T]`.
  What I learned: interfaces are satisfied implicitly, errors are just values with an `Error() string` method, and generics let one function work across types without losing type safety.

## Day 3: Task 1 and the Task 2 skeleton

**What I built**

- `WordFrequency`: case-insensitive word counts that ignore punctuation (`strings.FieldsFunc` plus `unicode` checks).
- `IsPalindrome`: ignores spaces, punctuation and case. It works on runes, so Amharic text is handled correctly.
- Table-driven tests (empty string, punctuation only, mixed case, digits, Amharic, accents).
- The Task 2 `library_management` skeleton: required folder structure, `Book` and `Member` models, and the 6-method `LibraryManager` interface.

**What I learned**

- A Go string is bytes, not characters. Ranging over it gives runes, which is what makes Unicode text safe.
- `strings.FieldsFunc` is more flexible than `strings.Fields` because I decide what a separator is.
- Designing the interface before the implementation shows what the service must do.

**How to run**

```bash
cd Tasks/Task_1 && go test -cover ./...
cd Tasks/Task_2/library_management && go run .
```

## Day 4 — Task 2: Library Management System

### What I built

A console-based library system. A `LibraryManager` interface defines six
operations, implemented by a `Library` service that stores books and members
in maps. A menu loop (built with `bufio`) lets the user add and remove books,
borrow and return them, list available books, and list the books a member has
borrowed.

### What I learned

- Go interfaces are implemented implicitly; `var _ LibraryManager = (*Library)(nil)`
  makes the compiler verify it.
- Maps hold copies of structs, so updated values must be written back.
- Errors are values: sentinel errors give clear, testable failure cases
  (book not found, member not found, already borrowed, not borrowed by member).
- Validate console input before using it.

### How to run

```bash
cd Tasks/Task_2/library_management
go run main.go
```

### How to test

```bash
go test ./...
```

See `docs/documentation.md` for the folder structure and error cases.

## Day 5 – Gin REST API basics (Oct 22, 2026)

### What I built

An albums REST API with Go and Gin, in `Days/Day_5/gin-albums`, following the official Go + Gin tutorial and extending it myself:

| Method | Endpoint      | Description                        | Status codes |
| ------ | ------------- | ---------------------------------- | ------------ |
| GET    | `/albums`     | List all albums                    | 200          |
| GET    | `/albums/:id` | Get one album                      | 200, 404     |
| POST   | `/albums`     | Add an album from a JSON body      | 201, 400     |
| DELETE | `/albums/:id` | Delete an album (my own extension) | 200, 404     |

Missing albums return a JSON body: `{"message": "album not found"}`. Data is stored in an in-memory slice, so it resets when the server restarts.

### What I learned

- How Gin routes requests and reads URL parameters with `c.Param("id")`.
- How `BindJSON` turns a request body into a struct, and how struct tags (`json:"title"`) control JSON field names.
- Which status code fits which result: 200 OK, 201 Created, 404 Not Found.
- Deleting from a slice with `append(albums[:i], albums[i+1:]...)`. The `...` is required.
- On Windows PowerShell, `curl` is an alias for `Invoke-WebRequest`. Use `curl.exe` to get the real curl (`-X`, `-i`, `-d`).

### How to run

```bash
cd Days/Day_5/gin-albums
go mod tidy
go run .          # server starts on localhost:8000
```

Test it from a second terminal:

```powershell
curl.exe http://localhost:8000/albums
curl.exe http://localhost:8000/albums/2
curl.exe -i http://localhost:8000/albums/99
curl.exe -X DELETE http://localhost:8000/albums/1
curl.exe -i -X POST http://localhost:8000/albums -H "Content-Type: application/json" -d "@album.json"
```

## Day 6 - Oct 23: Task Manager API (Task 3, structure)

### What I built

- Set up the Task 3 project layout: `models/`, `data/`, `controllers/`, `router/`, `docs/` and a `main.go` that only starts the app
- A `Task` model with ID, Title, Description, DueDate and Status
- An in-memory store (a map protected by `sync.RWMutex`) with seeded sample tasks and server-generated IDs
- A data layer that holds the business logic and returns values or errors, and a controller layer that turns them into HTTP responses
- Endpoints: `GET /tasks`, `GET /tasks/:id`, plus `POST`, `PUT` and `DELETE` (started early), with a 404 and `{"error": "..."}` for missing tasks
- Tested every endpoint in Postman

### What I learned

1. Keep layers separate: the data layer should not know about Gin, it returns `(Task, error)` and the controller picks the status code.
2. Go maps store copies of structs, so a changed task must be written back into the map. Map order is also random, so I sort before returning a list.
3. A mutex protects shared data when requests arrive at the same time: `RLock` for reads, `Lock` for writes.
4. `go mod verify` can reveal a corrupted module cache, and `go clean -modcache` followed by `go mod tidy` fixes it.

### How to run

```bash
cd Tasks/Task_3/task_manager_api
go run .
```

The server starts on `http://localhost:8080`. Try `GET /tasks`, `GET /tasks/1` and `GET /tasks/999` (404).

## Day 7 - Task Manager API: Create, Update, Delete + Validation

### What I built

- `POST /tasks` creates a task and returns `201 Created`
- `PUT /tasks/:id` updates a task and returns `200 OK` with the updated task
- `DELETE /tasks/:id` deletes a task (returns 204 No Content)
- Request validation with Gin binding tags:
  - `title` is required
  - `due_date` must be a valid RFC 3339 date
  - `status` must be one of `pending`, `in_progress` or `done`
- One consistent error format everywhere: `{"error": "message"}`
- `400` for invalid input and `404` when the task does not exist
- Thread-safe in-memory storage (`map` + `sync.RWMutex`) with a sentinel `ErrTaskNotFound` error

### What I learned

1. `ShouldBindJSON` lets me control the error response, while `BindJSON` writes its own plain-text 400.
2. Validation rules live in struct tags (`binding:"required,oneof=..."`), so handlers stay short.
3. A shared `respondError` helper keeps every error response identical, which makes the API easier to document and test.
4. Write operations need `mu.Lock()`, while reads can use `RLock()`.

### How to run

cd Tasks/Task_3/task_manager
go run main.go

Create a task (on Windows PowerShell use `curl.exe`):

curl.exe -X POST http://localhost:8080/tasks -H "Content-Type: application/json" -d "{\"title\":\"Study Go\",\"description\":\"Gin\",\"due_date\":\"2026-11-01T10:00:00Z\",\"status\":\"pending\"}"

Update: curl.exe -X PUT http://localhost:8080/tasks/1 -H "Content-Type: application/json" -d "@body.json"
Delete: curl.exe -X DELETE http://localhost:8080/tasks/1

### Day 8 – Oct 26: Postman documentation (Task 3 complete)

**What I built**

- A Postman collection for all 5 Task Manager endpoints (GET all, GET by ID, POST, PUT, DELETE)
- Saved example responses for the success, 400 and 404 cases
- A description for every request and an overview for the collection
- Published public API docs: `https://documenter.getpostman.com/view/57227945/2sBYHUULJ5`
- `docs/api_documentation.md` with the payloads, responses, status codes and run instructions

**What I learned**

1. Good API docs let someone use the API without reading the code.
2. Saved examples in Postman double as documentation and as a regression test.
3. Keeping one error format (`{"error": "message"}`) makes the docs simpler and the API predictable.

**How to run**

```bash
cd Tasks/Task_3
go run main.go
```

The server runs on `http://localhost:8080`. See `docs/api_documentation.md` or the Postman link for all endpoints.

## Day 9 — MongoDB Fundamentals

### What I built

- Installed MongoDB Community Server and mongosh locally and connected through Compass
- Created the `taskmanager` database with a `tasks` collection holding 10 sample documents
- Ran 5 queries by hand: filter by status, sort by due date, count by status (aggregation), update many, delete one
- Wrote `mongo-notes.md` documenting each query, its result, and the ObjectID vs string ID difference

### What I learned

1. A document is one record (like one `Task`), and a collection is a group of documents
2. `_id` is an auto-generated `ObjectId`, not a string, so lookups by ID need a conversion
3. Filters choose which documents are affected, and `$set` changes only the fields I name

### How to run

1. Make sure the MongoDB server is running (the MongoDB Server service on Windows)
2. Open the shell in Compass (or run `mongosh`) and connect to `mongodb://localhost:27017`
3. Switch to the database with `use taskmanager`
4. Run the commands from `Days/Day_9/mongo-notes.md` one at a time

## Day 10 - MongoDB Go Driver (Oct 28, 2026)

**Folder:** `Days/Day_10/mongo-scratch`

### What I built

- A scratch Go program that connects to a local MongoDB and runs the full CRUD cycle on the `taskmanager.tasks` collection.
- `Connect` + `Ping` to confirm the server is reachable.
- `InsertOne`, `FindOne`, `Find` (with a filter), `UpdateOne` (with `$set`) and `DeleteOne`.
- A `Task` struct with `bson` tags, and a helper that gives every database call its own 5-second `context.WithTimeout`.
- The connection string is read from the `MONGO_URI` env var. `.env` is git-ignored and `.env.example` is committed.

### What I learned

1. `Connect` alone doesn't prove the database is reachable, so `Ping` is needed to fail fast.
2. `Find` returns a cursor, not a slice, so it must be read with `cursor.All` and closed with `defer cursor.Close(ctx)`.
3. `MatchedCount` and `DeletedCount` tell me whether anything actually changed, which is how the API will return 404 in Task 4.
4. `_id` is an `ObjectID`, not a string, so IDs from URLs need `primitive.ObjectIDFromHex`.

### How to run

```bash
cd Days/Day_10/mongo-scratch
cp .env.example .env        # PowerShell: Copy-Item .env.example .env
go mod tidy
go run .
```

## Day 11 (Oct 29): Task 4 part 1, MongoDB in the Task Manager API

### What I built

- Copied the Task 3 project into `Tasks/Task_4` and replaced the in-memory storage with MongoDB, keeping the same folder structure.
- `data.Connect`: connects with a timeout and runs `Ping`, so the app exits immediately if the database is unreachable (fail fast).
- Configuration from environment variables (`MONGO_URI`, `DB_NAME`, `PORT`) with `.env` git-ignored and a `.env.example` committed.
- Task model with `bson` tags and `primitive.ObjectID` as the `_id`.
- `GET /tasks` (always returns `[]`, never `null`), `GET /tasks/:id` (400 for an invalid ObjectID, 404 when not found) and `POST /tasks` (the database generates the ID).
- PUT and DELETE return 501 for now; they come on Day 12.

### What I learned

1. `mongo.Connect` doesn't prove the server is reachable; `Ping` does.
2. An invalid ObjectID (400) and a missing document (404) are different errors and need different responses.
3. Putting the ObjectID in the model keeps the API response shape unchanged, so Task 3 clients still work.

### How to run

```bash
cd Tasks/Task_4
cp .env.example .env      # set MONGO_URI, DB_NAME, PORT
go mod tidy
go run main.go
```

Then try:

```bash
curl.exe http://localhost:8000/tasks
curl.exe -X POST http://localhost:8000/tasks -H "Content-Type: application/json" -d "{\"title\":\"Test\",\"description\":\"d\",\"due_date\":\"2026-11-10T10:00:00Z\",\"status\":\"pending\"}"
```

## Day 12 - Oct 30, 2026: Finishing Task 4 (MongoDB persistence)

### What I built

- `UpdateTask` (PUT /tasks/:id) using `UpdateOne` with `$set`; returns the updated task.
- `DeleteTask` (DELETE /tasks/:id) using `DeleteOne`; returns 200 with `{"message": "task deleted"}`.
- Separate error handling for each failure type through sentinel errors (`ErrInvalidID`, `ErrNotFound`, `ErrEmptyUpdate`, `ErrTimeout`, `ErrDBUnavailable`) and one `respondError` helper in the controller:
  - invalid ObjectID or bad body: 400
  - task not found: 404
  - database timeout: 504
  - database unreachable: 503
  - anything else: 500 with a generic message (details only in server logs)
- Configuration from environment variables (`MONGO_URI`, `PORT`) with a `.env.example`.
- Updated `docs/api_documentation.md` with the MongoDB setup, connection settings, error table and a Task 3 to Task 4 change list.
- Extended the Postman collection with update/delete cases (success, 400, 404, DB down).

### What I learned

1. `MatchedCount` and `ModifiedCount` mean different things. Updating a task with identical values modifies nothing but is still a success, so the 404 check must use `MatchedCount == 0`. For deletes, use `DeletedCount == 0`.
2. Network errors, database errors and validation errors should be different responses. A DB timeout (504) is not the same as a bad request (400), and driver error details should never reach the client.
3. Configuration belongs in environment variables (12-factor). Real secrets are never committed; a `.env.example` documents what is needed.

### How to run

1. Start MongoDB (local `mongod` or an Atlas cluster).
2. Copy `.env.example` to `.env` and set `MONGO_URI` and `PORT`.
3. From `Tasks/Task_4`:
   ```bash
   go mod tidy
   go run main.go
   ```
4. Import the Postman collection, set `baseUrl`, and run the requests in order.

## Day 13 – Authentication, Password Hashing and JWT (Oct 31)

### What I built

- `auth-scratch/main.go`: a scratch program that
  - hashes and verifies passwords with bcrypt (and shows the same password gives different hashes),
  - creates an HS256 JWT with custom claims (user ID, username, role) and a 15-minute expiry,
  - parses and validates the token,
  - shows three rejected cases: an expired token, a tampered token (role changed to admin) and a token checked with the wrong secret.
- `docs/auth-notes.md`: notes on authentication vs authorization, password hashing, JWT structure, the secret and token expiry.

### What I learned

1. Authentication (who you are, 401) and authorization (what you can do, 403) are different checks.
2. bcrypt salts every hash automatically, so the same password produces a different hash each time, and it is slow on purpose.
3. A JWT is `header.payload.signature`. The payload is readable by anyone, but the signature stops anyone from changing it without the secret.

### How to run

```bash
cd Days/Day_13/auth-scratch
go mod tidy
# PowerShell
$env:JWT_SECRET="some-long-random-secret-for-testing"
go run .
```

## Day 14 - Registration & Login (Task 5, part 1)

### What I built

- User model: ID, Username (unique index in MongoDB), Password (bcrypt hash only), Role (admin/user)
- `POST /register`: validates username and password, hashes the password with bcrypt, stores the user
- `POST /login`: verifies credentials and returns a signed JWT
- Duplicate username returns 409; wrong password returns 401 with a generic message
- The password hash is never returned in any response

### What I learned

1. Passwords are hashed with bcrypt and never stored in plaintext. Hashing lives in the data layer.
2. A generic 401 message on login stops attackers from discovering which usernames exist.
3. A unique index in MongoDB enforces unique usernames, so the check is safe even under concurrent requests.

### How to run

```bash
cd Tasks/Task_5
cp .env.example .env   # set MONGO_URI, JWT_SECRET, PORT
go run main.go

# register
curl.exe -X POST http://localhost:<PORT>/register -H "Content-Type: application/json" -d "{\"username\":\"michael\",\"password\":\"secret123\"}"

# login
curl.exe -X POST http://localhost:<PORT>/login -H "Content-Type: application/json" -d "{\"username\":\"michael\",\"password\":\"secret123\"}"
```

## Day 15: JWT Middleware and Role-Based Access (Nov 3, 2026)

**What I built**

- `middleware/auth_middleware.go`: reads the `Authorization: Bearer <token>` header and validates the signature and expiry. It puts the user (ID, username, role) in the Gin context.
- An admin-only check in the middleware.
- Access rules:
  - Any logged-in user can `GET` tasks.
  - Only admins can `POST`, `PUT` and `DELETE` tasks.
  - Only admins can call `POST /promote/:id`.
- Postman tests with and without a token, with the token stored in a variable.
- Updated `docs/api_documentation.md` with registration, login, protected endpoints and request/response formats.

**What I learned**

1. How Gin middleware works: `c.Next()`, `c.Abort()` and passing data through `c.Set()` / `c.Get()`.
2. 401 vs 403: 401 means "I don't know who you are" (missing or invalid token), and 403 means "I know who you are, but you can't do this" (wrong role).
3. Always validate the token's signing method and expiry, and never trust the role from anywhere except the verified claims.

**How to run**

```bash
cd Tasks/Task_5
export JWT_SECRET=your_secret   # PowerShell: $env:JWT_SECRET="your_secret"
go run main.go
```

1. `POST /register`, then `POST /login` to get a token.
2. Send the token as `Authorization: Bearer <token>`.
3. Without a token, protected routes return 401. With a non-admin token, write routes return 403.

### Day 16: Clean Architecture planning (Nov 4, 2026)

**What I built**

- Reviewed my Task 5 Task Manager API file by file and mapped every piece to its Clean Architecture layer
- Wrote `docs/architecture.md` with the target folder structure, the dependency rule, a Task 5 → Task 6 mapping table, and a list of problems in the current design

**What I learned**

- The dependency rule: imports only point inward, so Domain imports nothing and Usecases import only Domain
- Dependency inversion: usecases define interfaces (like a task repository) and the Mongo code implements them
- My Task 5 code mixed layers: Mongo queries sat next to business rules, bcrypt ran inside storage code, and the controller generated JWTs

**Where to look**
`Tasks/Task_6/task_manager_api/docs/architecture.md`

This is a planning day, so there is nothing to run yet. The code refactor starts on Day 17.

### Day 17: Clean Architecture, Domain and Usecases (Task 6)

**What I built**

- `Domain/domain.go`: the `Task` and `User` entities, role constants and shared domain errors (`ErrNotFound`, `ErrInvalidInput`, `ErrUsernameTaken`, `ErrInvalidCredentials`)
- `Repositories/task_repository.go` and `user_repository.go`: repository interfaces only (the Mongo implementations come on Day 18)
- `Usecases/task_usecases.go`: `TaskUsecase` with validation (title, due date, status) and not-found handling
- `Usecases/user_usecases.go`: `UserUsecase` with register (first user becomes admin), login (same error for wrong password and unknown user) and promote
- `PasswordService` and `TokenService` interfaces, so hashing and JWT stay out of the business layer

**What I learned**

1. Usecases depend only on interfaces, so they know nothing about Gin or MongoDB.
2. Domain errors let the controller map a business failure to an HTTP status without the usecase knowing about HTTP.
3. A missing `go.mod` makes every `module/package` import fail, so `go mod init` comes first.

**How to run**

```
cd Tasks/Task_6/task_manager
go build ./Domain/... ./Repositories/... ./Usecases/...
```

The layers have no `main` yet; Day 18 wires everything together.

## Day 18 - Clean Architecture: repositories, infrastructure and delivery (Task 6, part 2)

**What I built**

- Mongo implementations of `TaskRepository` and `UserRepository`, each in the same file as its interface (`Repositories/`), with a `taskDoc`/`userDoc` mapping so bson details stay out of `Domain`.
- A unique index on `username` and mapping of duplicate-key errors to `Domain.ErrUsernameTaken`.
- Infrastructure services: `password_service.go` (bcrypt), `jwt_service.go` (HS256 token generation and validation with user ID, username and role claims) and `auth_middleWare.go` (Bearer token check and an admin-only guard).
- Delivery layer: `controllers/controller.go` calls only the usecase interfaces and maps domain errors to HTTP status codes, `routers/router.go` sets up public, logged-in and admin-only routes, and `main.go` wires everything by hand.

**What I learned**

- Manual dependency injection: `main.go` is the only place that knows the concrete types. It builds repositories, then usecases, then the controller, then the router.
- Defining `PasswordService` and `TokenService` interfaces in the usecase layer lets Infrastructure implement them without Usecases importing Infrastructure.
- Keeping `bson` and `ObjectID` inside the repository layer keeps `Domain` and `Usecases` free of framework imports.

**How to run**

```bash
cd Tasks/Task_6/task_manager
cp .env.example .env        # set MONGO_URI, MONGO_DB, PORT, JWT_SECRET
go mod tidy
go run ./Delivery
```

Routes: `POST /register`, `POST /login`, `GET /tasks`, `GET /tasks/:id`, and admin-only `POST /tasks`, `PUT /tasks/:id`, `DELETE /tasks/:id`, `POST /promote/:id`.

### Day 19: Task 6 wrap-up (Sat Nov 7)

**What I built**

- Final `docs/architecture.md`: layer diagram, dependency rule, folder tree, request flow, design decisions, and a guide for adding a feature
- Unit tests for `password_service` (hash, verify, wrong password, salting) and `jwt_service` (valid, expired, tampered, wrong secret)
- Re-ran the Task 5 Postman collection against the refactored API to confirm identical behaviour
- Tagged `v0.3`

**What I learned**

- The dependency rule: Domain imports nothing, and Usecases depend only on interfaces
- Moving the interfaces into Domain is what lets the database, bcrypt and JWT be swapped without touching business rules
- A refactor is only proven when the old tests pass unchanged

**How to run**
cd Tasks/Task_6/task_manager
go test ./Infrastructure/...
go run ./Delivery

## Day 20 - Testify and Mockery (Mon, Nov 9)

### What I built

- Scratch exercises in `Days/Day_20` covering:
  - `assert` vs `require` on a small `Divide` function
  - a table-driven test using `t.Run`
  - a suite that embeds `suite.Suite` and uses `SetupTest`
  - a mocked `TaskRepository` with `mock.On(...).Return(...)` and `AssertExpectations`
- The four mocks for Task 7, generated with mockery into `Tasks/Task_7/task_manager/Mocks/`:
  - `TaskRepositoryMock.go`
  - `UserRepositoryMock.go`
  - `TaskUsecaseMock.go`
  - `UserUsecaseMock.go`
- Confirmed the layers talk only through the four interfaces, and that `go build ./...` passes with the mocks.

### What I learned

1. `require` stops the test on failure and `assert` keeps going, so I use `require` for preconditions like `err` checks and `assert` for independent checks.
2. A suite with `SetupTest` gives every test fresh mocks, and `AssertExpectations` catches the case where the code never calls the dependency it should.
3. Mockery generates mocks from interfaces, so after an interface changes I regenerate the mock instead of editing it by hand.

### How to run

\`\`\`bash

#### scratch exercises

cd Days/Day_20
go test -v ./...

#### regenerate a mock (example)

cd Tasks/Task_7/task_manager
mockery --name=TaskRepository --dir=Repositories --output=Mocks --outpkg=Mocks --filename=TaskRepositoryMock.go --structname=TaskRepositoryMock
\`\`\`

### Day 21 (Nov 10): Unit-testing usecases with Testify suites

**What I built**

- Usecases/task_usecases_test.go: a suite covering GetAllTasks, GetTaskByID, CreateTask, UpdateTask and DeleteTask
- Usecases/user_usecases_test.go: a suite covering Register, Login and Promote
- 32 table-driven subtests with mocked repositories (no database), at 98.3% coverage

**What I learned**

1. A suite's SetupTest gives every test fresh mocks, so no state leaks between cases.
2. A mock panics on any unexpected call, so a passing "rejected" case proves the repository was never touched.
3. Because usecases depend only on interfaces, I can test every failure path (not found, duplicate username, wrong password, hashing and token errors) in milliseconds.

**How to run**
cd Tasks/Task_7/task_manager
go test ./Usecases -v
go test ./Usecases -cover

### Day 22 – Nov 11: Testing controllers with mocked usecases

**What I built**

- Delivery/controllers/controller_test.go: a Testify suite that injects TaskUsecaseMock and UserUsecaseMock into the controllers and sends requests through the real Gin router (with the real JWT middleware) using httptest.
- 36 table-driven subtests covering success, invalid JSON/input (400), unauthorized (401), forbidden (403), conflict (409) and usecase errors mapped to 404/500.
- Every test checks the parsed request, the usecase call and its arguments, and the status code, and finishes with AssertExpectations.
- GitHub Actions workflow that runs go vet and go test -race on every push.

**What I learned**

1. httptest lets me test HTTP handlers without a real server or database.
2. Because controllers depend only on usecase interfaces, mocks make the tests fast and isolated: Clean Architecture paying off.
3. Testing through the real router also tests the middleware, so 401 and 403 are verified end to end.

**How to run**
cd Tasks/Task_7/task_manager
go test ./...
go test -cover ./... # controllers 100%, usecases 98.3%

## Day 23: Concurrency Lab 1 (Nov 12)

### What I built

A `concurrency-lab` module with four small programs and a notes file:

- `fetch`: 5 URLs fetched sequentially (4.494s), concurrently with a `sync.WaitGroup` (1.164s) and through a results channel (1.163s)
- `prodcons`: producer/consumer over unbuffered and buffered channels
- `race` and `race-fixed`: 1000 goroutines incrementing one counter; the buggy version lost increments (982, 972, 973, 995, 991 instead of 1000) and `go run -race` reported the data race; the Mutex version always gives 1000 with no warning
- `selecttimeout`: `select` with `time.After` so a slow job times out instead of blocking forever
- `notes.md`: channels vs mutexes, data races, goroutine leaks, buffered vs unbuffered channels, who closes a channel

### What I learned

- Concurrent time is about the slowest task, sequential time is the sum of all tasks
- `counter++` is read, add, write, so two goroutines can overwrite each other; the race detector points at the exact lines
- Unbuffered channels make sender and receiver meet at every handoff; buffered channels let the producer run ahead until the buffer is full (backpressure)
- Only the sender closes a channel, and a goroutine blocked forever on a send is a leak

### How to run

```bash
cd Days/Day_23/concurrency-lab
go run ./fetch
go run ./prodcons
go run ./selecttimeout
go run ./race        # prints a wrong total
go run ./race-fixed  # always 1000
```

The race detector needs cgo and a C compiler. On my Windows machine I run it in Docker (Docker Desktop must be running):

```bash
docker run --rm -v "${PWD}:/app" -w /app golang:latest go run -race ./race
docker run --rm -v "${PWD}:/app" -w /app golang:latest go run -race ./race-fixed
```

## Day 24 - Concurrency lab 2: worker pools, context and tickers

**What I built**

- `workerpool`: 5 workers processing 20 jobs through buffered channels, with a `WaitGroup` closing the results channel.
- `ctxcancel`: workers that stop on `context` cancel, with a per-job `context.WithTimeout`.
- `ticker`: a `time.Ticker` producer that enqueues a job every second until the context ends.
- `leak`: a pool tested with `goleak`, plus a deliberate leak that goleak catches.

**What I learned**

1. Only the sender closes a channel, and `results` can only be closed after every worker is done.
2. Cancelling a context does nothing unless each goroutine checks `ctx.Done()` in a `select`. When two cases are ready, Go picks one at random.
3. Every goroutine needs a way to stop. goleak proves that none are left behind.

**How to run**

```bash
cd Days/Day_24/concurrency-lab-2
go run ./workerpool
go run ./ctxcancel
go run ./ticker
go test ./leak -v
# see goleak fail on purpose (PowerShell)
$env:LEAK_DEMO="1"; go test ./leak -run TestDeliberateLeak -v
# race detector via Docker (Docker Desktop must be running)
docker run --rm -v "${PWD}:/app" -w /app golang:latest go test -race ./leak -v
```

Notes: [notes.md](Days/Day_24/concurrency-lab-2/notes.md)

## Day 25: Task 8 part 1, reminders in Clean Architecture

**What I built** (in `Tasks/Task_8/task_manager`, copied from Task 7):

- `Domain`: `ReminderStatus` on `Task` (`pending`, `queued`, `sent`, `failed`). New tasks always start `pending`, and a PUT that moves the due date into the future resets it to `pending`. Clients can't set it themselves.
- `Repositories`: `ClaimDueTasks` moves tasks from `pending` to `queued` atomically with `FindOneAndUpdate`, so two overlapping ticks can never claim the same task. It also includes overdue tasks. `SetReminderStatus` updates a task's status.
- `Usecases/reminder_usecases.go`: the `Notifier` and `ReminderUsecase` interfaces. `Deliver` retries up to `maxAttempts` times with `retryDelay` between attempts, then records `sent` or `failed`. The wait stops immediately when the context is cancelled.
- `Infrastructure/log_notifier.go`: `LogNotifier` writes the task ID, title and due date to the log.
- `Mocks`: new `NotifierMock`, and `TaskRepositoryMock` updated with the two new methods.
- Tests: a Testify suite for the reminder usecase (first try, second try, failure after all attempts, context cancelled during the wait, save error), plus new task usecase tests for the reminder-status rules.

**What I learned:**

1. Claiming work with one atomic database operation is what stops duplicate reminders. Checking first and then updating is not safe.
2. A retry loop needs a `select` on `ctx.Done()`. A plain `time.Sleep` can't be cancelled.
3. Tests with a huge retry delay (one hour) and a cancelled context prove cancellation without sleeping in the test.

**How to run:**

```bash
cd Tasks/Task_8/task_manager
go test ./... -cover
go test ./Usecases/... -v
```

Usecases coverage is 95.1% and controllers coverage is 100%.

## Day 26 (Nov 16): Task 8 part 2, scheduler + worker pool

**What I built**

- `Delivery/workers/scheduler.go`: a `Scheduler` that runs a `time.Ticker`, ticks once immediately, claims due tasks through the reminder usecase and sends them into a buffered `jobs` channel. If the channel is full it waits for space or for context cancellation. It is the only sender, so it closes the channel exactly once when `Run` returns.
- `Delivery/workers/worker_pool.go`: a `WorkerPool` with N goroutines that `range` over the jobs channel and call `Deliver`. Each job gets its own context from `context.Background()` with a timeout, not from the shutdown context, so an in-flight job can finish during shutdown.
- `Delivery/config.go`: validated env config with defaults: `REMINDER_INTERVAL` (30s), `REMINDER_WINDOW` (10m), `REMINDER_WORKERS` (3), `REMINDER_QUEUE_SIZE` (100). Invalid values stop the app at startup with a clear message.
- `Delivery/main.go`: wires the notifier, reminder usecase, jobs channel, scheduler and pool. Graceful shutdown comes on Day 27.

**What I learned**

- The channel's sender should be the one to close it. Closing from a worker would panic if the scheduler sent again.
- Worker job contexts must not derive from the shutdown context, or Ctrl+C would cancel the delivery already in progress.
- The atomic claim (pending to queued) in the repository is what stops the same reminder being sent twice, even when ticks overlap.
- Overdue tasks are included in the claim, so reminders are not lost if the app was down.

**How to run**

```powershell
cd Tasks\Task_8\task_manager
$env:REMINDER_INTERVAL="5s"; $env:REMINDER_WINDOW="3m"; $env:REMINDER_WORKERS="3"
go run ./Delivery
```

Create tasks due in about 2 minutes through `POST /tasks` (admin token). Within one tick the logs show `worker N: delivering task ...` followed by the `REMINDER` line, and `reminder_status` goes pending, queued, sent in MongoDB.

### Day 27 (Nov 17): Task 8 part 3, graceful shutdown and concurrency tests

**What I built**

- `Delivery/workers/scheduler.go` and `worker_pool.go`: a ticker-driven scheduler that sends claimed tasks into a buffered channel and a pool of workers that deliver them.
- Graceful shutdown in `Delivery/main.go` with `signal.NotifyContext` and a manual `http.Server`. Shutdown order: HTTP server, scheduler (closes the channel), workers finish in-flight jobs, then MongoDB disconnects.
- `Delivery/workers/workers_test.go`: tests for exactly-once delivery, channel closing on cancel, and a blocked send, with goleak checking for leaked goroutines.
- `docs/concurrency.md` with the flow diagram, shutdown order, config table and the known limitation.

**What I learned**

1. Only the sender closes a channel, so the scheduler closes `jobs` and the workers just `range` over it.
2. Worker jobs get a context from `context.Background()`, not the shutdown context, so Ctrl+C does not cancel a job that is already running.
3. Concurrency tests should synchronise with channels instead of sleeping. `-race` runs in Docker on my Windows machine, and `-count=20` exposes flaky tests.

**How to run**

```bash
cd Tasks/Task_8/task_manager
go run ./Delivery                      # needs MONGO_URI and JWT_SECRET in .env
go test ./...                          # unit tests
docker run --rm -v "${PWD}:/app" -w /app golang:latest go test -race -count=20 ./Delivery/workers/...
```

Optional settings: `REMINDER_INTERVAL`, `REMINDER_WINDOW`, `REMINDER_WORKERS`, `REMINDER_QUEUE_SIZE`.

## Day 28 - PostgreSQL fundamentals (Task 9 part 1)

**What I built**

- Installed PostgreSQL locally and worked in `psql`
- Created the `users` and `tasks` tables by hand, with a foreign key from `tasks.user_id` to `users.id`
- Added NOT NULL, UNIQUE and CHECK constraints (role, status, reminder_status)
- Seeded 3 users and 10 tasks, with one user having no tasks
- Tested the constraints on purpose: a duplicate username (`23505`) and an invalid status (`23514`)
- Wrote a query that lists each user with their number of tasks
- Documented the schema and the reason for each constraint in `docs/schema.md`

**What I learned**

- A LEFT JOIN keeps users with zero tasks, and a plain JOIN drops them
- The database can enforce rules itself (unique usernames, allowed status values) and report them with SQL error codes
- Relational modelling is different from MongoDB: tasks reference their owner by a foreign key, and ON DELETE CASCADE removes a user's tasks with them

**How to run**

1. Create a database and open it in `psql`
2. Run `Days/Day_28/schema.sql` to create the tables, insert the test data and run the queries
3. Check the result of the per-user task count query: bob 6, alice 4, carol 0

## Day 29 - PostgreSQL migrations and indexing (Task 9 part 2)

**What I built**

- Ran PostgreSQL 18 in Docker and connected to it through the project's Docker network
- Created database migrations using `golang-migrate`:
  - `0001_create_users`
  - `0002_create_tasks`
  - `0003_indexes`
- Tested the migration lifecycle by running migrations up, rolling them all back, and applying them again
- Seeded the database with 20 users and 10,000 tasks using PostgreSQL's `generate_series`
- Ran `ANALYZE` to update database statistics before measuring query performance
- Used `EXPLAIN ANALYZE` to measure the task-list query before and after adding the composite index on `(user_id, due_date)`
- Documented the execution plans, timings, and indexing trade-offs in `docs/performance.md`

**What I learned**

- Database migrations provide a version-controlled way to manage schema changes and safely move between database versions
- `golang-migrate` supports applying migrations (`up`) and reversing them (`down`)
- Without the composite index, PostgreSQL used a Sequential Scan followed by a Sort to retrieve a user's tasks
- After adding the index, PostgreSQL used an Index Scan followed by an Incremental Sort
- The best execution time across three runs improved from **0.948 ms to 0.079 ms**, approximately a **12× speed-up**
- Indexes can significantly improve read performance, but they also consume storage and add overhead to inserts and updates

**How to run**

1. Start the PostgreSQL Docker container and make sure it is connected to the project's Docker network.
2. Navigate to `Tasks/Task_9/task_manager`, where the migration files are located.
3. Run the migrations using `golang-migrate`.
4. Seed the database with 10,000 tasks and run `ANALYZE`.
5. Run the task-list query with `EXPLAIN ANALYZE` before and after applying the index migration.
6. Compare the execution plans and timings in `docs/performance.md`.

## Day 30: PostgreSQL with pgx (Task 9, part 3)

### What I built

- Split the user repository into three files: `user_repository.go` (interface only), `user_repository_mongo.go` (the existing Mongo code) and `user_repository_postgres.go` (new, using pgx)
- `Infrastructure/postgres.go`: a `pgxpool` connection pool built from `DATABASE_URL`, with pool size from `DB_MAX_CONNS` and a startup ping so the app fails fast if the database is unreachable
- A `DB_DRIVER=postgres|mongo` switch in `Delivery/main.go`, the only place that knows which database is used
- Postgres error mapping: no rows becomes `ErrNotFound`, and SQLSTATE `23505` becomes `ErrUsernameTaken` (409)
- Postgres pool closed in the graceful shutdown sequence, after the workers finish

### What I learned

1. With Clean Architecture, swapping a database means writing one new repository file and changing one line in `main.go`. Usecases and controllers did not change.
2. Check the pgx error code (`23505`) instead of the error text, so duplicate usernames are detected reliably.
3. A pool should be created once, pinged at startup and closed on shutdown.

### How to run

1. Create the database and run the migrations:
   psql -U postgres -c "CREATE DATABASE taskmanager;"
   migrate -path migrations -database "$DATABASE_URL" up
2. Set `.env`: `DB_DRIVER=postgres`, `DATABASE_URL=postgres://postgres:PASSWORD@localhost:5432/taskmanager?sslmode=disable`, `MONGO_URI`, `JWT_SECRET`
3. Start MongoDB (tasks still use it until Day 31), then run:
   go run ./Delivery
4. Test with curl.exe:
   - `POST /register` returns the new user, and the first user gets the `admin` role
   - registering the same username again returns `username already taken` (409)
   - `POST /login` with a wrong password returns `invalid username or password`, and the correct password returns a JWT
5. Confirm the data in Postgres:
   psql -U postgres -d taskmanager -c "SELECT id, username, role FROM users;"
6. Set `DB_DRIVER=mongo` to confirm the old behaviour still works

## Day 31 (Nov 21): Postgres task repository, pagination and ownership

**What I built**

- `Repositories/task_repository_postgres.go`: Create, GetByID, Update, Delete, List, ClaimDueTasks (`FOR UPDATE SKIP LOCKED`) and SetReminderStatus with pgx, parameterised queries and pgx error mapping.
- Split the Mongo code into `task_repository_mongo.go`; `task_repository.go` is now the interface plus `TaskFilter`.
- `GET /tasks` supports `?page=`, `?limit=` and `?status=`, validates them (400 on bad values) and returns `X-Total-Count`, `X-Page` and `X-Limit` headers while the body stays an array.
- Ownership: every task has an owner. Users see and change only their own tasks, admins see all, and another user's task returns 404.
- `DB_DRIVER` now switches both users and tasks in `main.go`.
- Updated the router, mocks, controller and usecase tests and `docs/api_documentation.md`; all tests pass.
- Checked it by hand with two users and an admin (404 for other users' tasks, headers, 400 on bad query values).
- `docs/performance.md`: benchmarks on 10,000 seeded tasks.
  - The `(user_id, due_date)` index took the list query from 1.268 ms to 0.132 ms (about 9.6x, 197 to 13 buffers).
  - Keyset pagination took a deep page from 5.321 ms to 0.071 ms compared with OFFSET.

**What I learned**

- The task owner must come from the token, never from the request body.
- Return 404 instead of 403 for someone else's task, so the API does not reveal that it exists.
- `EXPLAIN ANALYZE` shows what the planner really does. On a tiny table it correctly ignores the index, and OFFSET at a deep page did a full scan and sort.

**How to run**

```bash
cd Tasks/Task_9/task_manager
migrate -path migrations -database "$DATABASE_URL" up
DB_DRIVER=postgres go run ./Delivery
go test ./... -cover
```

## Day 32 - SKIP LOCKED: safe reminder claiming on Postgres (Nov 29)

**What I built**

- Confirmed `ClaimDueTasks` in `Repositories/task_repository_postgres.go` is one atomic statement: `UPDATE ... WHERE id IN (SELECT ... FOR UPDATE SKIP LOCKED) RETURNING ...`
- `scanTask` now converts due dates to UTC, so responses show `Z` instead of `+03:00`
- Integration tests in `Repositories/postgres_claim_test.go`:
  - 5 goroutines race to claim 30 due tasks, and every task is claimed exactly once
  - done, future and already-queued tasks are never claimed
- Manual check: seeded 3 tasks due in 2 minutes and ran the scheduler. Each reminder was sent exactly once, all 3 rows ended as `sent`, and Ctrl+C shut down cleanly

**What I learned**

- `FOR UPDATE SKIP LOCKED` skips rows another transaction has locked, so concurrent claimers never wait on each other or take the same row
- Putting the claim in a single `UPDATE ... RETURNING` means "find" and "mark as queued" can't be separated by another process
- Running the test with `-count=20` is how I check that a concurrency test isn't flaky

**How to run**

```powershell
# one-time: separate test database with migrations applied
migrate -path migrations -database "<test db url>" up
$env:TEST_DATABASE_URL="<test db url>"
go test ./Repositories -run ClaimDueTasks -v -count=20
```

Try it: `curl.exe -i "http://localhost:8080/tasks?page=1&limit=5&status=pending" -H "Authorization: Bearer <token>"`

## Day 33 - Nov 30 - SQL transactions and integration tests (Task 9)

**What I built**

- `POST /tasks/reassign` (admin only): moves all tasks from one user to another inside ONE database transaction
- `reassignTasks` in the Postgres repository: BEGIN -> check both users exist (`FOR SHARE`) -> UPDATE tasks -> COMMIT, with a deferred ROLLBACK
- Usecase rules: admin only, valid UUIDs, source and target must differ
- Handler error mapping: 400 invalid input or same user, 403 not admin, 404 unknown user, 500 with no SQL details leaked
- Unit tests with Testify mocks (usecase and controller suites)
- Integration tests against a separate Postgres test database, including a rollback test

**What I learned**

1. A transaction is all-or-nothing: if any step fails, the deferred Rollback undoes the UPDATE.
2. To prove a rollback you must make a step fail on purpose, so I added a test hook that fails after the UPDATE and then checked that nothing changed.
3. Integration tests need their own database, so the suite refuses to run unless the database name contains "test".

**How to run**

- Unit tests: `go test ./Usecases/... ./Delivery/... ./Mocks/...`
- Integration tests:
  `$env:TEST_DATABASE_URL = "postgres://USER:PASSWORD@localhost:5432/taskmanager_test"`
  `go test ./Repositories/... -v`
- Manual test: log in as an admin, then
  `POST /tasks/reassign` with `{"from_user_id":"<uuid>","to_user_id":"<uuid>"}`

## Day 34 - Docker: multi-stage build (Task 10, part 1)

**What I built**

- `GET /healthz` (public): returns 200 `{"status":"ok"}` only if the database answers a Ping within 2 seconds, otherwise 503. It works with both Postgres and MongoDB, and the driver error is logged, never sent to the client. Unit tested.
- `Dockerfile.naive`: single stage on the full golang image (kept to measure the difference).
- `Dockerfile`: multi-stage. The build stage copies go.mod/go.sum first and runs `go mod download` so dependencies are cached as their own layer, then builds a static binary (`CGO_ENABLED=0`, `-ldflags="-s -w"`). The final stage is alpine with only the binary, a non-root user and an exec-form `ENTRYPOINT`.
- `.dockerignore` so `.git`, `.env`, docs and test data never enter the build context.

**Image size**

| Image       | Disk usage | Content size |
| ----------- | ---------- | ------------ |
| naive       | 2.17 GB    | 545 MB       |
| multi-stage | 52.6 MB    | 14.3 MB      |

**What I learned**

- Inside a container, `localhost` is the container itself. To reach Postgres on my Windows host I used `host.docker.internal`.
- Layer order matters: copying go.mod before the source keeps the dependency layer cached.
- With the exec form, the Go process receives SIGTERM directly, so `docker stop` triggers my graceful shutdown (HTTP, scheduler, workers, DB pool).

**How to run**

```powershell
cd Tasks/Task_10/task_manager
docker build -t taskmanager:multistage .
docker run --rm -p 8080:8080 `
  -e JWT_SECRET="<at-least-32-chars>" `
  -e DATABASE_URL="postgres://USER:PASSWORD@host.docker.internal:5432/DBNAME?sslmode=disable" `
  taskmanager:multistage
curl.exe -i http://localhost:8080/healthz
```

## Day 35: Docker Compose (Task 10, part 2)

**What I built**

- `docker-compose.yml` with two services:
  - `db`: postgres:17-alpine, named volume `pgdata`, `pg_isready` healthcheck, no published port
  - `api`: built from my multi-stage Dockerfile, waits for `db` with `depends_on: condition: service_healthy`, has its own healthcheck on `/healthz`
- `.env.example` with every variable; the real `.env` is git-ignored
- Checked the stack end to end: register and login work through Compose
- Persistence check: data survives `docker compose down`, and `docker compose down -v` wipes it

**What I learned**

1. `service_healthy` waits for the database to be ready, not just started.
2. Containers reach each other by service name (`db`), not `localhost`.
3. A healthy database can still be empty. Migrations are Day 36.

**How to run**
copy .env.example .env
docker compose up --build
curl.exe http://localhost:8080/healthz

## Day 36: Migrations in the stack and clean-clone test

**What I built**

- A `migrate` service in Docker Compose that runs the SQL migrations before the API starts
- A graceful shutdown check with `docker compose stop api`
- A clean-clone test and Docker documentation

**What I learned**

- `service_healthy` and `service_completed_successfully` control start-up order
- Inside Compose, services reach each other by service name (`db`), not `localhost`
- Compose project names affect which volumes get reused

**How to run** (from `Tasks/Task_10/task_manager`)

```powershell
copy .env.example .env
docker compose up --build -d
curl.exe -i http://localhost:8080/healthz
```

## Day 37: Redis cache-aside (Task 11, part 1)

**What I built**

- A Redis service in Docker Compose with a healthcheck, configured through `REDIS_URL`
- A small `Cache` interface and its go-redis implementation
- A cached task repository (decorator) for get-by-ID and per-user lists with a 60s TTL
- Fail-open behaviour: if Redis is down, the API falls back to PostgreSQL

**What I learned**

- Cache-aside: check the cache, on a miss read the database, then store the result
- A decorator adds caching without changing the usecases
- Fail-open also needs short timeouts: my first outage test took 21s, and about 0.2s after the fix

**How to run** (from `Tasks/Task_11/task_manager`)

```powershell
copy .env.example .env
docker compose up --build -d
docker compose logs -f api
```

Send the same `GET /tasks` twice as a non-admin user: the logs show `cache MISS`, then `cache HIT`. Updates may take up to 60s to appear until cache invalidation is added.

## Day 38: Cache invalidation and rate limiting (Task 11, part 2)

**What I built**

- Cache invalidation on create, update, delete, reassign and reminder status changes
- Per-user version keys for cached lists
- A Redis fixed-window rate limiter: 60/min on task routes, 5/min per IP on login and register
- 429 responses with `Retry-After` and rate limit headers, failing open if Redis is down
- A latency comparison: 8.10ms average on a miss, 4.52ms on a hit

**What I learned**

- Bumping a version number invalidates every cached page without scanning keys
- A reassign must invalidate both users and every moved task
- `INCR` plus `EXPIRE` is enough for a fixed window, but bursts can slip through at window boundaries

**How to run** (from `Tasks/Task_11/task_manager`)

```powershell
copy .env.example .env   # skip if you already have .env
go test ./...
docker compose up --build -d
docker compose logs -f api
```

## Day 39 - Redis refresh-token rotation (Task 11 part 3)

**What I built**

- Implemented refresh-token authentication using Redis
- Configured login to return a short-lived access token (15 minutes) and a refresh token (7 days)
- Stored only the hash of each refresh token in Redis, with a TTL matching its validity period
- Implemented the `/refresh` endpoint to rotate refresh tokens by deleting the old token and issuing a new one
- Implemented the `/logout` endpoint to delete the stored refresh token
- Added tests using `miniredis` for the Redis rate limiter, cache, and token store
- Updated the README and Postman collection
- Documented what happens to Redis data when the server restarts and how persistence is configured

**What I learned**

- Refresh tokens allow clients to obtain new access tokens without requiring users to log in again every time an access token expires
- Refresh-token rotation improves security by invalidating the previous token whenever a new one is issued
- Storing only token hashes in Redis reduces the risk of exposing usable refresh tokens if the Redis data is accessed
- Redis TTL automatically expires stored tokens after their configured lifetime
- `miniredis` makes it possible to test Redis-dependent functionality without running a real Redis server
- Redis persistence matters because data stored only in memory can be lost when Redis restarts

**How to run**

1. Start the application dependencies, including PostgreSQL and Redis, using Docker Compose.
2. Configure the required environment variables.
3. Start the Go API.
4. Use the login endpoint to obtain an access token and refresh token.
5. Call `/refresh` with the refresh token and verify that a new token is issued and the old one is rejected.
6. Call `/logout` and verify that the old refresh token can no longer be used.
7. Run the test suite with `go test ./...` to verify the cache, rate limiter, and token store.

---

## Day 40 - CI/CD Pipeline & Production Deployment

### What I built

- Configured a GitHub Actions CI pipeline to automate code validation and testing.
- Integrated `go vet`, race-enabled Go tests, Docker image builds, and vulnerability checks into CI.
- Deployed the Go Task Manager API to Render using Docker.
- Configured Render PostgreSQL and Redis connections through environment variables.
- Integrated automatic database migrations using `golang-migrate` and embedded SQL migration files.
- Ensured database migrations execute before repositories, workers, and scheduled jobs start.
- Configured the application to use Render's `PORT` environment variable.
- Added and verified the `/healthz` health-check endpoint.
- Created a Postman collection to test registration, authentication, task creation, and task retrieval.
- Verified that task data persists in PostgreSQL after restarting the deployed service.

### What I learned

1. How to build a CI pipeline for a Go backend using GitHub Actions.
2. How to build and deploy a Go application using a multi-stage Dockerfile.
3. How to configure a production application using environment variables.
4. How to automate PostgreSQL database migrations during application startup.
5. Why database migrations must complete before background workers and scheduled jobs begin executing.
6. How to perform API smoke tests against a production deployment.
7. How to verify database persistence independently of application restarts.

### How to run

1. Clone the repository:

   ```bash
   git clone `https://github.com/michael-gt-12/go_backend_journey/tree/main/Tasks/Task_12/task_manager`
   cd task_manager
   ```

2. Configure your local environment variables in `.env`.

3. Start the application and its dependencies:

   ```bash
   docker compose up --build
   ```

4. Check the API health endpoint:

   ```text
   http://localhost:8080/healthz
   ```

5. Use the Postman collection to test the API endpoints.

### Production Deployment

- **Platform:** Render
- **Containerization:** Docker
- **Database:** PostgreSQL
- **Cache:** Redis
- **Migration Tool:** golang-migrate
- **CI/CD:** GitHub Actions
- **Production API:** https://go-backend-journey.onrender.com
- **Health Check:** https://go-backend-journey.onrender.com/healthz

### Verification

- [x] GitHub Actions CI pipeline passes.
- [x] Docker image builds successfully.
- [x] Application deploys successfully to Render.
- [x] PostgreSQL migrations execute automatically.
- [x] API health check returns HTTP 200.
- [x] Postman registration and login tests pass.
- [x] Authenticated task creation and retrieval work.
- [x] Task data persists after restarting the service.

## Day 41 (Dec 9): Task 12, live deploy, smoke test and docs

**What I built**

- `scripts/smoke_test.sh`: a bash smoke test that waits for `/healthz` (up to 2 minutes for cold starts), then registers a unique user, logs in, creates a task, lists tasks, refreshes the token, checks that the old refresh token is rejected (401), and logs out. It exits non-zero on any unexpected status.
- Ran it against the live API at https://go-backend-journey.onrender.com and it passed end to end.
- Confirmed Render deploys only after CI checks pass (Auto-Deploy: After CI Checks Pass).
- `docs/deployment.md`: Render setup (Docker web service, Postgres and Key Value in Frankfurt, all on the free plan), environment variables, migrations at startup, rollback, logs, free-tier limits and the security checklist.
- Added a Task 12 section to the README with the live URL, CI badge and pipeline diagram.

**What I learned**

- Free Render services sleep after 15 minutes idle, so a smoke test must retry `/healthz` instead of failing on the first cold request.
- Gating auto-deploy on CI means a red build can never reach production.
- Free Postgres expires 30 days after creation, and Key Value is lost on restart, so I documented both and planned for them.

**How to run**
bash scripts/smoke_test.sh https://go-backend-journey.onrender.com

## Day 42: SupportDesk AI, spec, data model and LLM interface

**What I built**

- SRS for an AI support-ticket triage service
- ERD and API endpoint table
- Project scaffold with Clean Architecture, Docker Compose and Postgres migrations
- `LLMClient` interface with a `FakeClient` and an `OllamaClient`
- A triage usecase tested through the `FakeClient`
- CI workflow for the project

**What I learned**

- Putting the LLM behind an interface keeps usecases independent of the provider
- A fake client makes tests fast and repeatable, with no real model needed
- Writing requirements first makes the scope and the daily tasks clear

**How to run**

```bash
cd Projects/SupportDesk_AI
go test ./...
docker compose up --build
```

## Day 43: SupportDesk AI, signed webhooks and idempotency (Dec 11)

**Folder:** `Projects/SupportDesk_AI`

### What I built

- `POST /webhooks/tickets` with HMAC-SHA256 signature verification over the raw body
- Timestamp check that rejects requests more than 5 minutes off
- Payload validation and a 64 KB body limit
- Idempotent intake: the event and ticket are saved in one transaction (202 for new, 200 for a replay)
- A Postgres job queue claim query using `FOR UPDATE SKIP LOCKED`
- A PowerShell script to sign and send test webhooks
- Tests for bad signature, tampered body, stale timestamp and replay

### What I learned

- The signature must be checked on the raw bytes, before parsing the JSON
- Signatures are compared in constant time (`hmac.Equal`) to avoid timing attacks
- Webhooks can arrive more than once, so a unique `event_id` stops duplicate tickets

### How to run

```bash
cd Projects/SupportDesk_AI
cp .env.example .env   # set JWT_SECRET and WEBHOOK_SECRET
docker compose up --build
```

Run the tests:

```bash
go test ./...
```

## Day 44: SupportDesk AI, LLM Triage Worker

**What I built**

- A versioned prompt (`prompts/triage_v1.txt`) that asks for JSON only and isolates ticket text in `<ticket>` tags
- A worker pool that claims `received` tickets, calls the LLM and saves the result with prompt version, model and latency
- Strict output validation with one retry, then `needs_human`
- Backoff on provider errors, recovery of stuck tickets and graceful shutdown
- A Gemini client with request pacing and 429 handling
- A first golden dataset of 10 hand-labelled tickets (`testdata/golden.json`)

**What I learned**

- LLM output is untrusted input and must be validated before it reaches the database
- A rate limit (429) is not a failed attempt, so the ticket is requeued without using one up
- Ticket text should be treated as data, never as instructions, to reduce prompt-injection risk

**How to run**

Set `LLM_PROVIDER=gemini` and `GEMINI_API_KEY` in `.env` (never commit it), and start Docker Desktop.

```powershell
cd Projects\SupportDesk_AI
docker compose up --build -d
.\scripts\send_webhook.ps1 -EventId "evt_demo_1" -Subject "Charged twice" -Body "Two charges on my card."

# check the triage result
docker compose exec db psql -U support -d supportdesk -c "SELECT t.subject, t.status, tr.category, tr.priority, tr.model, tr.latency_ms FROM tickets t LEFT JOIN triage_results tr ON tr.ticket_id = t.id ORDER BY t.created_at DESC LIMIT 5;"

# tests with the race detector
docker run --rm -v "${PWD}:/src" -w /src golang:1.26 go test -race ./...
```

## Day 45: Evaluating the LLM triage (SupportDesk AI)

**What I built**

- Auth endpoints (carried over from the buffer day): register, login, refresh token rotation and logout
- A golden dataset of 32 invented, labelled tickets, covering two-issue tickets, angry tone, non-English words and a prompt-injection attempt
- `cmd/eval`, which reports category accuracy, priority accuracy, invalid JSON rate and average latency
- A second triage prompt (`prompts/triage_v2.txt`), now used by the app

**Results** (gemini-3.5-flash-lite, 32 tickets)

| Prompt | Category | Priority | Invalid JSON | Avg latency |
| ------ | -------- | -------- | ------------ | ----------- |
| v1     | 90.6%    | 78.1%    | 3.1%         | 5964 ms     |
| v2     | 93.8%    | 87.5%    | 3.1%         | 5958 ms     |

v2 was written after seeing the v1 results and scored on the same tickets, so it may do less well on new ones.

**What I learned**

- A golden dataset turns "this prompt seems better" into a number I can compare
- Clear category boundaries and priority rules in the prompt improved the scores, especially priority
- Single-use refresh tokens need the delete and insert in one transaction

**How to run**

```powershell
cd Projects\SupportDesk_AI

# Evaluate both prompts (needs GEMINI_API_KEY in .env)
go run ./cmd/eval -provider gemini

# Start the app
docker compose up --build -d

# Run all tests with the race detector (truncates the dev database tables)
docker run --rm --network supportdesk_ai_default --env-file .env -v "${PWD}:/src" -w /src golang:1.26 go test -race -v ./...
```

## Day 46 (Dec 15): SupportDesk AI review API, tests and deployment

**What I built**

- JWT-protected `/tickets` endpoints (401 without a valid token).
- `GET /tickets` with `status`, `category` and `priority` filters, `page` and `limit`, and the `X-Total-Count`, `X-Page` and `X-Limit` headers.
- `GET /tickets/:id` returns the ticket with its triage result (404 if unknown).
- `PATCH /tickets/:id` to accept or edit the AI suggestion. The original model output is never overwritten; agent edits go in separate `final_*` columns. Tickets that are not triaged yet return 409.
- Usecase unit tests plus an integration test for webhook, worker and result using `FakeClient`.
- Deployed on Render (Docker web service, Free plan) at https://go-backend-journey-1.onrender.com/healthz
- Migrations now run at app startup, because the free tier has no pre-deploy command and the tables were missing on the first deploy.
- Release tag: `supportdesk-v1.0`

**What I learned**

1. A health check that only pings the database can report healthy while the schema is missing. Running migrations at startup fixes this.
2. Keeping the model's output and the agent's edits in separate columns keeps the data usable for the next evaluation.
3. On Render's free tier the workers sleep with the service, so tickets stay `received` until it wakes up.

**Eval results (prompt v1 → v2)**

- Category accuracy: 90.6% → 93.8%
- Priority accuracy: 78.1% → 87.5%
- Invalid JSON rate: 3.1% for both

**How to run**

```bash
cd Projects/SupportDesk_AI
cp .env.example .env      # set JWT_SECRET and WEBHOOK_SECRET
docker compose up --build
curl.exe http://localhost:8080/healthz
```

**Live demo:** https://go-backend-journey-1.onrender.com (the demo uses `LLM_PROVIDER=gemini`; the first request after 15 minutes idle takes about a minute to wake up).

## Day 47 - DocuAsk: spec, ERD, pgvector and embeddings

Started Project 2: DocuAsk, a service where you upload documents (PDF, DOCX, TXT) and ask questions that are answered only from those documents, with citations.

### What I built

- Spec (`Projects/DocuAsk/spec.md`, v0.2): requirements, non-goals, configuration and the day-by-day plan.
- `Projects/DocuAsk/README.md` with the ERD, the endpoint table and the reason for choosing HNSW over IVFFlat.
- Project scaffold on my Clean Architecture layout, with a minimal `/healthz` and graceful shutdown.
- Docker Compose with `pgvector/pgvector:pg17`, a migrate service, the API and an uploads volume.
- Five migrations: `CREATE EXTENSION vector`, then workspaces/users/refresh_tokens, documents, chunks (`vector(768)` with an HNSW index on cosine distance) and conversations/messages.
- `Embedder` interface in Domain and a `FakeEmbedder`: deterministic, L2-normalized 768-dim vectors that also work on Amharic text.
- A vector store that saves chunks and returns the nearest neighbours by cosine distance, scoped by workspace and embedding model, with a test against a real pgvector database.
- CI (`.github/workflows/docuask-ci.yml`): pgvector service container, `go vet`, `go test -race`, `govulncheck` and `docker build`.
- Added the two test documents (English PDF and Amharic) and confirmed `gemini-embedding-001` returns 768 dimensions, for single texts and for batches.

### What I learned

- An embedding is a list of numbers that captures meaning. Similar texts end up close together, and cosine distance measures how close.
- The vector size is fixed in the table definition, so the embedding model's output size (768) has to match the migration.
- `govulncheck` in CI caught a vulnerable dependency (`quic-go`, pulled in through Gin). Upgrading it to v0.59.1 fixed the build.

### How to run

```powershell
cd Projects/DocuAsk
copy .env.example .env
docker compose up -d
go test ./...
```

`go test -race` does not work on my Windows machine, so the race detector runs in CI (or in a Docker container).

## Day 48 (Dec 17): DocuAsk, upload, extraction and chunking

### What I built

- **Auth and workspaces:** register creates a user and their own workspace in one transaction. Login, refresh (single-use rotation, only the SHA-256 hash is stored) and logout all work. The JWT carries `user_id` and `workspace_id`.
- **Document upload:** `POST /documents` accepts `.txt`, `.pdf` and `.docx`. The type is checked by extension and by sniffing the first bytes (415 on mismatch). Oversized files return 413 and empty files return 400. A duplicate SHA-256 in the same workspace returns 200 with the existing document.
- **Object storage:** files go to Cloudinary under a generated public ID, so they survive Render restarts. A local store is kept for tests and CI. The backend is chosen with `STORAGE_PROVIDER=cloudinary|local`.
- **Text extraction:** per page for PDF (`ledongthuc/pdf`) and DOCX (`lu4p/cat`), and a plain read for TXT. Scanned PDFs and garbled text (more than 10% replacement or non-printable characters) end as `failed` with a clear message.
- **Rune-safe chunker:** 500-800 runes per chunk with 80-rune overlap. It splits on paragraphs, then sentences (`.`, `!`, `?`, `።`), then spaces. Each chunk keeps its page and position.
- **Ingestion worker:** claims documents with `FOR UPDATE SKIP LOCKED` (uploaded, processing, ready or failed). A document stuck in `processing` for over 10 minutes goes back to `uploaded`.
- **Endpoints:** `GET /documents` (paginated), `GET /documents/:id` and `DELETE /documents/:id`. All are workspace-scoped, and another workspace's document returns 404.

### Results

| Document           | Pages | Chunks | Notes                                       |
| ------------------ | ----- | ------ | ------------------------------------------- |
| The risk of AI.pdf | 4     | 12     | Pages 1-4 in order, 232-773 runes per chunk |
| Amharic.pdf        | 8     | 19     | Clean Ethiopic text, no mid-character cuts  |

Chunks never cross page boundaries, so the last chunk on a page can be shorter than 500 runes.

### What I learned

1. Count runes, not bytes, or Amharic text gets cut mid-character.
2. A worker must recover its own stuck jobs, or one crash leaves a document in `processing` forever.
3. Cloudinary's unsigned raw URLs return 401. The worker needs the signed `raw/download` endpoint with `type=upload`.

### How to run

```bash
cd Projects/DocuAsk
cp .env.example .env        # fill in the secrets; use EMBED_PROVIDER=fake and LLM_PROVIDER=fake for now
docker compose up --build -d
curl.exe -F "file=@testdata/docs/The risk of AI.pdf" -H "Authorization: Bearer <token>" http://localhost:8080/documents
curl.exe -H "Authorization: Bearer <token>" http://localhost:8080/documents
```

Run the tests (the race detector needs Docker on Windows):

```bash
go test ./...
docker run --rm -v "${PWD}:/app" -w /app golang:1.26 go test -race ./...
```

## Day 49 – DocuAsk part 3: embeddings and vector search

**What I built**

- `GeminiEmbedder` (`gemini-embedding-001`, 768 dimensions) with batching, retries and exponential backoff. It paces requests with `GEMINI_RPM` and waits and retries on HTTP 429.
- Two Gemini task types: `RETRIEVAL_DOCUMENT` for chunks and `RETRIEVAL_QUERY` for search queries.
- `EMBED_PROVIDER` switch (`fake` or `gemini`). `FakeEmbedder` is still used for tests and CI.
- A startup dimension check: the service reads the size of the `chunks.embedding vector(N)` column and refuses to start if it doesn't match the embedder.
- `GET /search?q=&k=&min_score=` (JWT required). It is scoped by `workspace_id` and `embed_model`, and only searches chunks of `ready` documents.
- Chunks are stored with pgvector-go and an HNSW index on `embedding vector_cosine_ops`.
- `testdata/eval.json`: 22 questions (10 English, 6 Amharic, 6 out of scope). I checked every `expected_page` by hand.

**Why HNSW:** it works on an empty table and grows incrementally as documents are uploaded, with no training step and no re-indexing. IVFFlat has to build its clusters from existing data, which doesn't suit a corpus that keeps growing. Details are in the "Vector Index Choice" section above.

**Result** (Gemini embeddings, `GET /search?k=3`, both test PDFs, 16 answerable questions)

| Set                            | Hit@3 | Right page at rank 1 |
| ------------------------------ | ----- | -------------------- |
| English (_The risk of AI.pdf_) | 10/10 | 10/10                |
| Amharic (_Amharic.pdf_)        | 6/6   | 6/6                  |
| Total                          | 16/16 | 16/16                |

Top scores ranged from 0.645 to 0.833. This is a small corpus (2 documents, 31 chunks), so it is a first check and not a final quality measure. The Day 52 evaluation adds the out-of-scope questions.

**What I learned**

- Document and query embeddings use different task types, and the vector size is fixed in the database column, so it has to be checked at startup.
- Free-tier rate limits are part of the design: pacing and 429 handling belong in the embedder.
- Hand-checking the expected pages in the eval set now saves debugging on evaluation day.

**How to run**

1. In `.env`, set `EMBED_PROVIDER=gemini` and `GEMINI_API_KEY=<your key>`.
2. Start the stack:
   ```
   docker compose up --build -d
   ```
3. Register, log in, and upload a PDF to `POST /documents`. Wait until its status is `ready`.
4. Search (use `curl.exe` on PowerShell):
   ```
   curl.exe -H "Authorization: Bearer <access_token>" "http://localhost:8080/search?q=what%20are%20hallucinations&k=3"
   ```
5. Run the tests:
   ```
   go vet ./...
   go test ./...
   ```
   The `-race` tests run in Docker against `pgvector/pgvector:pg17`.

## Day 50 - Grounded answers with citations (DocuAsk part 4)

### What was built

- prompts/ask_v1.txt: versioned prompt that answers only from numbered context [1], [2], ..., cites sources, replies with the exact refusal sentence when the answer is not in the documents, answers in the question's language and treats <context> and <question> as data
- LLMClient implementations: FakeClient (tests, CI) and GeminiClient (RPM-paced, retries on 429, rate-limit errors become 503 with Retry-After)
- POST /ask (JWT): validates the question (1-1000 chars), retrieves the top ASK_TOP_K chunks scoped by workspace, skips the LLM and refuses when no chunk reaches ASK_MIN_SCORE
- Strict JSON validation of {"answer", "cited"} with one retry; still invalid means 502 and nothing is saved
- Citation check: out-of-range numbers are dropped; a non-refusal answer with no valid citation is returned with "warning": "ungrounded" and an empty citation list
- Conversations and messages saved with retrieved chunk IDs and scores, citations, warning, prompt_version, llm_model, embed_model, retrieval_ms and llm_ms; a conversation owned by another user returns 404
- Tests with FakeClient: valid cited answer, malformed JSON (retry then 502), no-context refusal, invalid citation dropped, ungrounded warning
- Live check with Gemini (gemini-embedding-001 + gemini-3.5-flash-lite): an English question about AI.pdf and an Amharic question about Amharic.pdf both returned grounded answers with page citations; an out-of-scope question was refused

### What I learned

1. A model's output is untrusted input: the answer is validated and the citations are checked in code against the chunks that were actually retrieved
2. The cheapest correct refusal is the one that never calls the model: no relevant chunk means no LLM call
3. Saving the retrieved chunks and scores with every answer makes wrong answers debuggable and gives the Day 52 eval its data

### How to run

Set LLM_PROVIDER=gemini, EMBED_PROVIDER=gemini and GEMINI_API_KEY in .env (or leave both as fake for canned answers), then:

docker compose up --build

Log in to get a token, upload a document, wait until its status is ready, then ask (PowerShell, body in a file):

curl.exe -X POST http://localhost:8080/login -H "Content-Type: application/json" -d "@login.json"
curl.exe -X POST http://localhost:8080/ask -H "Authorization: Bearer <access_token>" -H "Content-Type: application/json" -d "@ask.json"

ask.json: {"question": "What are hallucinations in AI tools?"}

Tests: go test ./... and, in Docker, go test -race ./...

## Day 51 - DocuAsk part 5: streaming answers and conversation history

**What was built**

- `POST /ask/stream`: answers as `text/event-stream` with `token`, `citations` (validated list plus `warning`) and `done` events. The server flushes after every event.
- `LLMClient.Stream`, implemented in `GeminiClient` (`streamGenerateContent?alt=sse`) and in `FakeClient` (with a `TokenDelay` for slow-stream tests).
- Client-disconnect cancellation: the request context is passed to the model call, so it stops when the client leaves. A fake slow-stream test proves it.
- Citations are validated after the full answer is assembled, and the message is saved with its warning.
- `GET /conversations` (paginated) and `GET /conversations/:id` (messages). Another user's conversation returns 404.
- Follow-up questions: the last `HISTORY_MESSAGES` (6) messages go to the model, and retrieval uses a rewritten standalone question (`prompts/rewrite_v1.txt`), saved as `standalone_question`.
- `web/demo.html`, served at `GET /demo`, to watch tokens arrive.
- Tests: usecases, controllers, the Gemini client and the conversation repository. `go vet`, `go test` and `go test -race` in Docker (pgvector/pgvector:pg17) all pass.

**What I learned**

- SSE is plain HTTP with a flush after every event, so the client sees tokens as they are produced.
- Cancelling the request context is what stops the model call, so a closed tab does not keep paying for tokens.
- A follow-up like "which is the most serious?" cannot be searched as written, so it is rewritten into a standalone question before retrieval.

**How to run**

```powershell
cd Projects\DocuAsk
docker compose up --build -d
# register once, then log in and keep the token
Invoke-RestMethod -Method Post http://localhost:8080/register -ContentType "application/json" -Body '{"username":"demo_user","password":"password123"}'
$login = Invoke-RestMethod -Method Post http://localhost:8080/login -ContentType "application/json" -Body '{"username":"demo_user","password":"password123"}'
$tok = $login.access_token
# upload a document
curl.exe -X POST http://localhost:8080/documents -H "Authorization: Bearer $tok" -F "file=@testdata/docs/The risk of AI.pdf"
# stream an answer
curl.exe -N -X POST http://localhost:8080/ask/stream -H "Authorization: Bearer $tok" -H "Content-Type: application/json" -d '{\"question\":\"What are the risks of AI?\"}'
# or open http://localhost:8080/demo and paste the token
```

## Day 52 (Dec 22): DocuAsk isolation, evaluation and wrap-up

### What I built

- End-to-end test proving User B cannot list, read, delete, search, ask against or read conversations belonging to User A
- Startup migrations with golang-migrate, including the pgvector extension
- `cmd/eval`, which runs 22 English and Amharic questions against two chunk sizes
- `docs/evals.md`, an architecture diagram and an eval table

| Chunk size (runes) | hit@3 | Grounded | Correct refusal |
| ------------------ | ----- | -------- | --------------- |
| 500–800            | 16/16 | 15/16    | 5/6             |
| 312–500            | 16/16 | 13/16    | 6/6             |

Some misses were temporary Gemini 503 errors, so these results don't show which chunk size is better.

### What I learned

- Workspace isolation needs a test for every data endpoint, not just search
- Good retrieval and good answers are different things and should be measured separately
- API failures should be counted separately from wrong answers in an eval

### How to run

```bash
cd Projects/DocuAsk
cp .env.example .env        # add your Gemini API key and other settings
docker compose up --build   # then open the /demo page
go test ./...
go run ./cmd/eval           # needs Postgres with pgvector and a Gemini key
```

## Day 53: LLM Gateway (part 1)

**What I built**

- Project spec and ERD for an internal LLM gateway
- Docker Compose stack: API, Postgres, Redis, migrations and Prometheus
- Database migrations with seeded providers, models and aliases (`chat-fake`, `chat-default`)
- `LLMClient` adapters: a deterministic Fake client and a Gemini client with token counts and typed errors (retryable vs permanent)
- Admin endpoints to create tenants, issue API keys and revoke them
- API-key middleware that stores only a SHA-256 hash and a short prefix
- `POST /v1/chat`, routed to the first target of the requested alias
- CI workflow (`llmgateway-ci.yml`)

**What I learned**

- A gateway keeps provider keys, access control and routing in one place instead of in every app
- An API key should be shown once and stored only as a hash
- Postgres creates its user only when the data volume is first initialized, so changing `.env` later can break migrations

**How to run** (PowerShell)

```powershell
cd Projects/LLM_Gateway
Copy-Item .env.example .env
docker compose up --build -d
Invoke-RestMethod http://localhost:8080/healthz
```

Create a tenant with `POST /admin/tenants`, issue a key with `POST /admin/tenants/:id/keys`, then call `POST /v1/chat` with `"model": "chat-fake"`.

## Day 54: LLM Gateway (part 2)

**What I built**

- Redis fixed-window rate limiter per API key (`RATE_LIMIT_RPM`), returning 429 with `Retry-After`
- Fail-open behaviour with a 200 ms Redis timeout and a warning log
- Monthly token quota per tenant (UTC calendar month), checked before any provider call
- A `usage_events` row for every authenticated `/v1/chat` request, with cost in millionths of a dollar
- `GET /usage` for a tenant and `GET /admin/usage` across tenants
- Unit and integration tests against Postgres and Redis

**What I learned**

- A rate limiter needs a clear failure policy: here a Redis outage must not take down the gateway
- Tokens are only known after the call, so concurrent requests can overshoot a quota slightly
- Storing cost as an integer avoids floating-point rounding errors

**How to run** (PowerShell)

```powershell
cd Projects/LLM_Gateway
docker compose up --build -d

$admin = @{ Authorization = "Bearer change-me-admin-token" }   # your ADMIN_TOKEN
$tenant = Invoke-RestMethod -Method Post http://localhost:8080/admin/tenants -Headers $admin -ContentType "application/json" -Body '{"name":"quota-demo","monthly_token_quota":1,"cache_ttl_seconds":0}'
$key = (Invoke-RestMethod -Method Post "http://localhost:8080/admin/tenants/$($tenant.id)/keys" -Headers $admin).key

$auth = @{ Authorization = "Bearer $key" }
$body = '{"model":"chat-fake","messages":[{"role":"user","content":"hello"}]}'
Invoke-RestMethod -Method Post http://localhost:8080/v1/chat -Headers $auth -ContentType "application/json" -Body $body   # succeeds
Invoke-RestMethod -Method Post http://localhost:8080/v1/chat -Headers $auth -ContentType "application/json" -Body $body   # 429, quota exceeded
```

Usage totals are available at `GET /usage?from=&to=` with the same API key.

## Day 55 - LLM Gateway: Reliability

**What I built**

- Typed errors: timeouts, 429 and 5xx are retryable; other 4xx are permanent
- Retries with exponential backoff and jitter, up to `MAX_ATTEMPTS` per target
- Fallback chain across the ordered targets of a model alias
- Circuit breaker per provider and model (closed, open, half-open), with state changes logged through `slog`
- `REQUEST_TIMEOUT` for the whole request, with cancellation on client disconnect
- 503 with `Retry-After` when all targets fail; 400 without fallback for a permanent request error
- `FlakyClient` and tests for retries, fallback, breaker opening and recovery, and timeouts

**What I learned**

- Only transient errors are worth retrying; retrying a bad request just repeats the failure
- A circuit breaker skips a failing target immediately instead of waiting on it every time
- A failing test client makes outage behavior testable without a real provider

**How to run**

```powershell
cd Projects\LLM_Gateway
docker compose up --build
```

Run the tests with the race detector:

```powershell
docker compose up -d db redis migrate
docker run --rm --network llm_gateway_default --env-file .env -v "${PWD}:/src" -w /src golang:1.26 go test -race ./...
```

## Day 56: LLM Gateway, response caching and cost control

### What I built

- A tenant-isolated Redis response cache, used only when `temperature` is 0 and the tenant's `cache_ttl_seconds` is above 0
- Cache key `cache:{tenant_id}:{sha256(alias, messages, temperature, max_tokens)}`, with messages trimmed and line endings normalised
- An `X-Cache: HIT` or `MISS` response header
- Cache hits recorded with 0 tokens and 0 cost: they skip the monthly quota but still count against the rate limit
- Fail-open behaviour: if Redis is unavailable, the gateway logs a warning (200ms timeout) and carries on
- A prompt-size limit (`MAX_PROMPT_CHARS`, counted in runes) that returns 413
- A worst-case cost limit (`MAX_REQUEST_COST_USD`) that returns 400
- Tests for cache hits, bypass cases, tenant isolation and both limits

### What I learned

- The tenant ID must be part of the cache key, or one tenant could receive another's answer
- A monthly quota limits total usage, but one large request still needs its own cost ceiling
- Counting runes instead of bytes treats Amharic and other multi-byte text fairly

### Live verification

Run against Docker Compose (`api`, `db`, `redis`), sending the same request twice:

| Request | X-Cache | Status    | Input tokens | Output tokens | Cost (microUSD) |
| ------- | ------- | --------- | ------------ | ------------- | --------------- |
| 1st     | MISS    | success   | 4            | 10            | 0               |
| 2nd     | HIT     | cache_hit | 0            | 0             | 0               |

`GET /usage` reported 2 requests and 1 cache hit.

### How to run

From `Projects/LLM_Gateway`, set up `.env` from `.env.example`, then:

```powershell
docker compose up --build
```

Create a tenant and an API key with the admin endpoints (`POST /admin/tenants`, then `POST /admin/tenants/:id/keys`). Give the tenant a `cache_ttl_seconds` above 0.

Save this as `body.json`:

```json
{
  "model": "chat-fake",
  "temperature": 0,
  "messages": [{ "role": "user", "content": "What is a circuit breaker?" }]
}
```

Send it twice. The first response should show `X-Cache: MISS` and the second `X-Cache: HIT`.

```powershell
curl.exe -i -X POST http://localhost:8080/v1/chat -H "Authorization: Bearer <YOUR_KEY>" -H "Content-Type: application/json" -d "@body.json"
```

Run the tests with `go test ./...`

## Day 57: LLM Gateway, Observability and Ship

**What was built**

- `GET /metrics` endpoint protected by `ADMIN_TOKEN`, exposing requests, latency, tokens, cache hits, circuit breaker state and fallbacks
- Structured JSON request logging with `slog`, including a `request_id` on every request log
- Tests for the metrics, the endpoint auth and secret redaction in logs
- Architecture diagram and failure-handling table in the project README

**What I learned**

- Counters track totals, histograms track latency distribution, and gauges track current state such as a circuit breaker
- A request ID connects a client's response to the matching server log
- Logs must never contain API keys, tokens, prompts or answers, and a test can check this

**How to run**

```bash
cd Projects/LLM_Gateway
cp .env.example .env    # set ADMIN_TOKEN, and GEMINI_API_KEY for real calls
docker compose up --build -d
curl -H "Authorization: Bearer <ADMIN_TOKEN>" http://localhost:8080/metrics
```

Prometheus runs at http://localhost:9090 (try the query `llmgateway_requests_total`). If you change `ADMIN_TOKEN`, update `credentials` in `prometheus.yml` to match. On Windows PowerShell, use `curl.exe`.

## Day 58: OpsAgent, Part 1 (Tool Calling)

**What I built**

- Project scaffold with Docker Compose and a GitHub Actions workflow
- SQL migrations and seed data: 10 products and 20 orders, one with a prompt-injection note for later security tests
- A tool registry with schema validation, unknown-field rejection, role checks and a startup failure on duplicate names
- Two read-only tools, `get_order` and `get_stock`, using fixed parameterised queries
- A scripted `FakeClient` and the first agent loop

**What I learned**

- The model only asks for a tool call; my Go code decides whether and how to run it
- Arguments from a model are untrusted input and need validation before a handler runs
- A scripted fake model makes the whole agent loop testable without a real provider

**How to run**

```bash
cd Projects/OpsAgent
cp .env.example .env
docker compose up -d db migrate
go vet ./...
go test -v ./...
```

## Day 59: OpsAgent, the real agent loop

**What I built**

- `POST /register` and `POST /login` with bcrypt and JWT (first user is `manager`, later users are `staff`)
- `POST /chat` and an owner-only `GET /conversations/:id`, with a history limit and a message size limit
- `GeminiClient` with function calling, keeping thought signatures unchanged between turns and retrying on 429/5xx
- Run limits on steps, tokens and time, plus detection of repeated tool calls
- Tool errors returned to the model so it can recover
- Every tool call saved to the `tool_calls` table

**What I learned**

1. An agent loop needs hard limits, because the model may not stop by itself.
2. Gemini rejected `additionalProperties: false` in a tool schema with a 400. I now remove it from what I send to Gemini and still reject unknown fields in my own registry.
3. Tests with a fake model are not enough; the live run caught a problem they missed.

**How to run**

```bash
cd Projects/OpsAgent
cp .env.example .env   # set JWT_SECRET, LLM_PROVIDER=gemini and GEMINI_API_KEY
docker compose up --build
```

Register, log in, then send this to `POST /chat` with the header `Authorization: Bearer <token>`:

```json
{ "message": "Where is order 1042 and is SKU-101 in stock?" }
```

The agent calls `get_order` and `get_stock`, then answers with the order status and stock level.

Checks: `go vet ./...` and `go test ./...`

## Day 60: OpsAgent Security (Dec 31)

### What I built

- A read-only PostgreSQL role (`ops_readonly`) with `SELECT` only on `orders`, `order_items` and `products`
- Tool results wrapped in `<untrusted_tool_data>` blocks, so the model receives them as data, separate from the system rules
- 10 prompt injection cases in `testdata/injection.json`, covering order notes and user messages
- Tests where `FakeClient` obeys the malicious instruction and the server still blocks the damage
- A test proving the read-only role cannot write or read sensitive tables
- `docs/security.md` with the guardrails and the results of a live Gemini check

### What I learned

- A prompt is not a security boundary. The limits have to be enforced by the server and the database.
- Testing with a model that obeys the attacker shows what happens when the prompt defences fail.
- A least-privilege database role limits the damage even if a tool has a bug.

### How to run

```bash
cd Projects/OpsAgent
cp .env.example .env    # TOOLS_DATABASE_URL must use the ops_readonly role
docker compose up --build -d

# tests (DATABASE_URL and TOOLS_DATABASE_URL must point at a running Postgres)
go vet ./...
go test -v ./...
```

## Day 61: OpsAgent Approvals and Audit Log (Jan 1)

### What I built

- A `draft_refund` tool that only creates a pending action and never executes a refund
- A check that a draft cannot exceed the order total minus earlier refunds
- Manager-only endpoints: `GET /approvals`, `POST /approvals/:id/approve` and `POST /approvals/:id/reject`
- Approval in one transaction with row locks, so a refund cannot be decided twice
- A rule that blocks managers from approving their own requests
- An append-only audit log, protected by a database trigger, with `GET /audit` for managers
- Tests for the full approval flow, partial refunds and an 11th prompt injection case
- A limited `ops_app` database role that cannot update or delete audit entries, with migrations run separately as `postgres`
- An audit trail that follows a refund from the question to its execution, filtered by conversation

### What I learned

- The model can propose an action, but a person should decide whether money moves.
- Checks made when drafting must be repeated at approval, because the data can change in between.
- A PostgreSQL superuser ignores `REVOKE`, so permissions only work with a limited application role.

### How to run

```bash
cd Projects/OpsAgent
cp .env.example .env
docker compose up --build -d
curl http://localhost:8080/healthz
```

The first registered user is the manager. Register a second user to request a refund, then approve it as the manager.

## Follow along

I post a short update on LinkedIn every day under the format above. Feel free to open an issue if you spot a mistake or have a better resource.
