CREATE TABLE IF NOT EXISTS chunks (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    document_id UUID NOT NULL REFERENCES documents(id) ON DELETE CASCADE,
    workspace_id UUID NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
    page INT NOT NULL,
    position INT NOT NULL,
    content TEXT NOT NULL,
    embedding vector(768) NOT NULL,
    embed_model TEXT NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS idx_chunks_embedding_hnsw ON chunks USING hnsw (embedding vector_cosine_ops);
CREATE INDEX IF NOT EXISTS idx_chunks_workspace_id ON chunks (workspace_id);
CREATE INDEX IF NOT EXISTS idx_chunks_document_position ON chunks (document_id, position);
