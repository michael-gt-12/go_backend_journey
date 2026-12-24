# LLM Gateway

An internal LLM Gateway built in Go with PostgreSQL and Redis following Clean Architecture.

> **Full SRS:** [spec.md](./spec.md)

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

## Known Limits

- Concurrent requests near the monthly token quota can overshoot slightly because tokens are recorded after the provider call completes.
