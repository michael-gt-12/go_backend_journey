# SupportDesk AI

An AI-powered customer support ticket triage backend built in Go following Clean Architecture.

> **Full SRS:** [spec.md](./spec.md) · **Live Demo:** https://go-backend-journey-1.onrender.com (`LLM_PROVIDER=gemini`, `gemini-3.5-flash-lite`)

## Architecture

```mermaid
flowchart LR
    Source["Source System"] -->|"POST /webhooks/tickets (HMAC-SHA256)"| API["Gin API"]
    API -->|"Tx: webhook_events + tickets (received)"| DB[("PostgreSQL")]
    DB -->|"FOR UPDATE SKIP LOCKED"| Workers["Triage Worker Pool"]
    Workers -->|"LLMClient (Fake | Ollama | Gemini)"| LLM["LLM Provider"]
    LLM -->|"Validated JSON / needs_human"| Workers
    Workers -->|"triage_results"| DB
    Agent["Agent / Admin"] -->|"JWT: GET/PATCH /tickets"| API
    API --> DB
```

## Problem & Solution

Support teams receive high volumes of unsorted tickets, causing urgent issues to wait behind routine questions. **SupportDesk AI**:

1. Receives tickets from external systems via **HMAC-SHA256 signed webhooks** with idempotency.
2. Enqueues them in PostgreSQL (`FOR UPDATE SKIP LOCKED`) and runs an **LLM triage worker pool** (`FakeClient`, `OllamaClient`, or `GeminiClient`) behind a `Domain.LLMClient` interface.
3. Validates structured JSON output (`category`, `priority`, `summary`, `suggested_reply`, `confidence`) before persisting, falling back to `needs_human` on invalid output.
4. Lets support agents **review, accept, or edit** suggestions via a JWT-protected API, preserving original model outputs for future evals.
5. Measures prompt quality (`v1` vs `v2`) against a hand-labelled golden dataset (`cmd/eval`).

**Non-goals (v1.0):** Web frontend, outbound customer email/chat sending, Redis rate limiting, multi-tenancy, file attachments, or model fine-tuning.

## Users

| Actor         | What they do                                   | Auth              |
| ------------- | ---------------------------------------------- | ----------------- |
| Source system | Sends new tickets                              | HMAC-SHA256       |
| Agent         | Lists, reads, and reviews tickets              | JWT               |
| Admin         | Everything an agent can do, plus creates users | JWT               |
| Triage worker | Internal worker pool calling the LLM           | None (in-process) |

## Entity Relationship Diagram (ERD)

```mermaid
erDiagram
    users ||--o{ refresh_tokens : has
    users ||--o{ triage_results : reviews
    tickets ||--o{ triage_results : produces
    tickets ||--o{ webhook_events : triggered_by

    users {
        uuid id PK
        text username UK
        text password_hash
        text role
        timestamptz created_at
    }

    refresh_tokens {
        text token_hash PK
        uuid user_id FK
        timestamptz expires_at
        timestamptz created_at
    }

    tickets {
        uuid id PK
        text subject
        text body
        text customer_email
        text status
        int attempts
        timestamptz claimed_at
        timestamptz created_at
        timestamptz updated_at
    }

    webhook_events {
        text event_id PK
        uuid ticket_id FK
        timestamptz received_at
    }

    triage_results {
        uuid id PK
        uuid ticket_id FK
        text category
        text priority
        text summary
        text suggested_reply
        real confidence
        text prompt_version
        text model
        int latency_ms
        text final_category
        text final_priority
        text final_reply
        text review_action
        uuid reviewed_by FK
        timestamptz reviewed_at
        timestamptz created_at
    }
```

## API Endpoints

| Method | Path                | Auth                            | Success             | Errors             |
| ------ | ------------------- | ------------------------------- | ------------------- | ------------------ |
| GET    | `/healthz`          | none                            | 200                 | 503                |
| POST   | `/register`         | none for first user, then admin | 201                 | 400, 401, 403, 409 |
| POST   | `/login`            | none                            | 200                 | 400, 401           |
| POST   | `/refresh`          | refresh token                   | 200                 | 400, 401           |
| POST   | `/logout`           | refresh token                   | 204                 | 400                |
| POST   | `/webhooks/tickets` | HMAC                            | 202 new, 200 replay | 400, 401, 413      |
| GET    | `/tickets`          | JWT                             | 200                 | 400, 401           |
| GET    | `/tickets/:id`      | JWT                             | 200                 | 401, 404           |
| PATCH  | `/tickets/:id`      | JWT                             | 200                 | 400, 401, 404, 409 |

Error format everywhere: `{"error": "message"}`.

## Prompt Evaluation (`cmd/eval`)

Evaluated on 32 hand-labelled tickets ([testdata/golden.json](./testdata/golden.json)) using `gemini-3.5-flash-lite` (see full report in [docs/evals.md](./docs/evals.md)):

| Prompt | Model | Tickets | Category Accuracy | Priority Accuracy | Invalid JSON Rate | Avg Latency |
| ------ | ----- | ------- | ----------------- | ----------------- | ----------------- | ----------- |
| `v1` (`prompts/triage_v1.txt`) | `gemini-3.5-flash-lite` | 32 | 90.6% (29/32) | 78.1% (25/32) | 3.1% (1/32) | 5,964 ms |
| **`v2` (`prompts/triage_v2.txt`)** | `gemini-3.5-flash-lite` | 32 | **93.8% (30/32)** | **87.5% (28/32)** | 3.1% (1/32) | 5,958 ms |

Selected prompt in production: **`v2`**.

## Quick Start

```bash
cp .env.example .env
docker compose up --build
go test -race ./...
```

## LLM Provider Note

All automated tests and CI run with `LLM_PROVIDER=fake` (`FakeClient`). Local runs support `LLM_PROVIDER=ollama` (`OllamaClient`), and the live Render demo (`https://go-backend-journey-1.onrender.com`) runs with `LLM_PROVIDER=gemini` (`GeminiClient` with `gemini-3.5-flash-lite`).

