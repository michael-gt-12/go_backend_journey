# DocuAsk

An AI-powered RAG (Retrieval-Augmented Generation) backend built in Go with PostgreSQL + `pgvector` following Clean Architecture.

> **Full SRS:** [spec.md](./spec.md)

## Problem & Solution

Answers to operational and policy questions are often buried in long `.pdf`, `.docx`, and `.txt` documents, while plain chatbots hallucinate facts that are not in the source material. **DocuAsk**:

1. Accepts uploaded documents (`.txt`, `.pdf`, `.docx`) into a **workspace-isolated** store.
2. Extracts text per page, splits it into rune-safe overlapping chunks (supporting English and Amharic), and stores **768-dimensional embeddings** in PostgreSQL (`pgvector`).
3. Performs **cosine similarity search** scoped strictly by `workspace_id` and `embed_model`.
4. Answers questions **only** from retrieved chunks with **verified citations** (or refuses when no context meets `ASK_MIN_SCORE`), supporting **SSE streaming** and **follow-up conversation history**.
5. Evaluates retrieval (`hit-rate@3`), grounding (`grounded rate`), and refusal accuracy (`correct refusal rate`) via `cmd/eval`.

**Non-goals (v1.0):** Web frontend (beyond an optional SSE demo page), OCR for scanned PDFs, multi-user workspace invites, hybrid keyword search, local Ollama models, or Redis rate limiting.

## Users

| Actor            | What they do                                                         | Auth              |
| ---------------- | -------------------------------------------------------------------- | ----------------- |
| Member           | Uploads documents, searches, asks questions, reads own conversations | JWT               |
| Ingestion worker | Extracts, chunks, and embeds documents in the background             | None (in-process) |

## Entity Relationship Diagram (ERD)

```mermaid
erDiagram
    workspaces ||--o{ users : contains
    workspaces ||--o{ documents : owns
    documents ||--o{ chunks : splits_into
    users ||--o{ refresh_tokens : has
    users ||--o{ conversations : starts
    conversations ||--o{ messages : contains

    workspaces {
        uuid id PK
        text name
        timestamptz created_at
    }

    users {
        uuid id PK
        uuid workspace_id FK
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

    documents {
        uuid id PK
        uuid workspace_id FK
        uuid uploaded_by FK
        text filename
        text stored_path
        text content_type
        bigint size_bytes
        text sha256
        text status
        text error
        int page_count
        int chunk_count
        timestamptz claimed_at
        timestamptz created_at
        timestamptz updated_at
    }

    chunks {
        uuid id PK
        uuid document_id FK
        uuid workspace_id FK
        int page
        int position
        text content
        vector_768 embedding
        text embed_model
        timestamptz created_at
    }

    conversations {
        uuid id PK
        uuid user_id FK
        text title
        timestamptz created_at
    }

    messages {
        uuid id PK
        uuid conversation_id FK
        text role
        text content
        text standalone_question
        jsonb retrieved
        jsonb citations
        text warning
        text prompt_version
        text llm_model
        text embed_model
        int retrieval_ms
        int llm_ms
        timestamptz created_at
    }
```

## API Endpoints

| Method | Path                 | Auth          | Success             | Errors                  |
| ------ | -------------------- | ------------- | ------------------- | ----------------------- |
| GET    | `/healthz`           | none          | 200                 | 503                     |
| POST   | `/register`          | none          | 201                 | 400, 409                |
| POST   | `/login`             | none          | 200                 | 400, 401                |
| POST   | `/refresh`           | refresh token | 200                 | 400, 401                |
| POST   | `/logout`            | refresh token | 204                 | 400                     |
| POST   | `/documents`         | JWT           | 202 (200 duplicate) | 400, 401, 413, 415      |
| GET    | `/documents`         | JWT           | 200                 | 400, 401                |
| GET    | `/documents/:id`     | JWT           | 200                 | 401, 404                |
| DELETE | `/documents/:id`     | JWT           | 204                 | 401, 404                |
| GET    | `/search`            | JWT           | 200                 | 400, 401                |
| POST   | `/ask`               | JWT           | 200                 | 400, 401, 404, 502, 503 |
| POST   | `/ask/stream`        | JWT           | 200 (SSE)           | 400, 401, 404           |
| GET    | `/conversations`     | JWT           | 200                 | 400, 401                |
| GET    | `/conversations/:id` | JWT           | 200                 | 401, 404                |

Error format everywhere: `{"error": "message"}`.

## Vector Index Choice (HNSW vs IVFFlat)

`chunks.embedding` uses an **HNSW** index (`vector_cosine_ops`) rather than IVFFlat:
- HNSW works immediately on an empty table and grows incrementally without needing a separate training step (`lists`) or periodic re-indexing as documents are added.
- IVFFlat requires enough initial rows to build representative cluster centroids, making it less suitable for per-workspace incremental document uploads.
- Changing the embedding model or `EMBED_DIM` requires a new migration and re-embedding all chunks.

## Quick Start

```bash
cp .env.example .env
docker compose up --build
go test -race ./...
```

## Provider Note

All automated tests and CI run with `EMBED_PROVIDER=fake` and `LLM_PROVIDER=fake`. Hosted/real runs use Gemini (`gemini-embedding-001` at 768 dimensions and `gemini-3.5-flash-lite`).
