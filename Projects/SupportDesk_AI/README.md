# SupportDesk AI

An AI-powered customer support ticket triage backend built in Go following Clean Architecture.

> **Full SRS:** [spec.md](./spec.md)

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

## Quick Start

```bash
cp .env.example .env
docker compose up --build
go test -race ./...
```

## LLM Provider Note

All automated tests and CI run with `LLM_PROVIDER=fake` (`FakeClient`). Local runs support `LLM_PROVIDER=ollama` (`OllamaClient`), and hosted runs support `LLM_PROVIDER=gemini` (`GeminiClient`).

