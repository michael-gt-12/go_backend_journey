# LLM Gateway

An internal LLM Gateway built in Go with PostgreSQL and Redis following Clean Architecture.

> **Full SRS:** [spec.md](./spec.md)

## Architecture

```mermaid
flowchart LR
    Client["Client App"] -->|Bearer gw_...| API["Gin API + Request ID & slog"]
    API --> Auth["API Key Auth (SHA-256)"]
    Auth --> RL["Redis Rate Limiter (200ms, fail-open)"]
    RL --> Ceilings["Prompt Size & Worst-Case Cost Checks"]
    Ceilings --> Cache["Redis Cache (temp=0, per-tenant)"]
    Cache -->|HIT| Resp["200 X-Cache: HIT (0 tokens)"]
    Cache -->|MISS| Quota["Monthly Quota Check (Postgres)"]
    Quota --> Router["Alias Router -> Breaker -> Retry + Jitter"]
    Router --> Providers["FakeClient | GeminiClient"]
    Providers --> Usage["usage_events & Prometheus /metrics"]
    Prom["Prometheus (:9090)"] -->|ADMIN_TOKEN| Usage
```

## Entity Relationship Diagram (ERD)

```mermaid
erDiagram
    tenants ||--o{ api_keys : owns
    tenants ||--o{ usage_events : records
    api_keys ||--o{ usage_events : authenticates
    providers ||--o{ models : provides
    models ||--o{ alias_targets : maps_to

    tenants {
        uuid id PK
        text name UK
        bigint monthly_token_quota
        int cache_ttl_seconds
        timestamptz created_at
    }

    api_keys {
        uuid id PK
        uuid tenant_id FK
        text key_hash UK
        text prefix
        timestamptz revoked_at
        timestamptz created_at
    }

    providers {
        uuid id PK
        text name UK
        boolean enabled
    }

    models {
        uuid id PK
        uuid provider_id FK
        text name
        numeric input_price_per_mtok
        numeric output_price_per_mtok
    }

    alias_targets {
        text alias PK
        int position PK
        uuid model_id FK
    }

    usage_events {
        uuid id PK
        text request_id
        uuid tenant_id FK
        uuid key_id FK
        text alias
        text provider
        text model
        int input_tokens
        int output_tokens
        bigint cost_microusd
        int latency_ms
        text status
        boolean cache_hit
        timestamptz created_at
    }
```

## Quick Start

```bash
cp .env.example .env
docker compose up --build -d
go test -race ./...
```

## Endpoints (v1.0)

| Method | Path                      | Auth    | Description                      |
| ------ | ------------------------- | ------- | -------------------------------- |
| GET    | `/healthz`                | none    | Health check                     |
| POST   | `/v1/chat`                | API key | Routed chat completion           |
| GET    | `/usage`                  | API key | Caller tenant usage report       |
| POST   | `/admin/tenants`          | admin   | Create tenant                    |
| POST   | `/admin/tenants/:id/keys` | admin   | Issue API key (returned once)    |
| DELETE | `/admin/keys/:id`         | admin   | Revoke API key                   |
| GET    | `/admin/usage`            | admin   | Cross-tenant usage report        |
| GET    | `/metrics`                | admin   | Prometheus metrics               |

## Failure Handling

| Failure Mode                     | Gateway Behaviour                                                                    | HTTP Status / Headers              |
| -------------------------------- | ------------------------------------------------------------------------------------ | ---------------------------------- |
| Unknown or revoked API key       | Constant rejection message without leaking revocation state                          | `401`                              |
| Key rate limit exceeded          | Blocked before provider call; recorded as `rate_limited`                             | `429` + `Retry-After`              |
| Redis unreachable / >200 ms      | Rate limiter fails open (`slog.Warn`), cache treated as miss; service stays up       | Normal response (`200`)            |
| Monthly token quota reached      | Blocked before provider call; recorded as `quota_exceeded`                           | `429`                              |
| Prompt > `MAX_PROMPT_CHARS`      | Rejected before provider call                                                        | `413`                              |
| Worst-case cost > ceiling        | Rejected before provider call                                                        | `400`                              |
| Permanent upstream `4xx`         | Not retried, no fallback, breaker untouched                                          | `400`                              |
| Retryable error (`429`/`5xx`/net)| Exponential backoff + jitter up to `MAX_ATTEMPTS`, then falls back to next target    | Succeeds or falls through          |
| Breaker open (`BREAKER_FAILURES`)| Open target skipped immediately; half-open trial after `BREAKER_COOLDOWN`            | Fallback or `503`                  |
| All targets failed / skipped     | Recorded as `failed`                                                                 | `503` + `Retry-After`              |

## Known Limits

- Concurrent requests near the monthly token quota can overshoot slightly because tokens are recorded after the provider call completes.
