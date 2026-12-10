CREATE TABLE IF NOT EXISTS triage_results (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    ticket_id UUID NOT NULL REFERENCES tickets(id) ON DELETE CASCADE,
    category TEXT CHECK (category IN ('billing', 'technical', 'account', 'feature_request', 'other')),
    priority TEXT CHECK (priority IN ('low', 'medium', 'high', 'urgent')),
    summary TEXT,
    suggested_reply TEXT,
    confidence REAL CHECK (confidence >= 0 AND confidence <= 1),
    prompt_version TEXT,
    model TEXT,
    latency_ms INT,
    final_category TEXT CHECK (final_category IN ('billing', 'technical', 'account', 'feature_request', 'other')),
    final_priority TEXT CHECK (final_priority IN ('low', 'medium', 'high', 'urgent')),
    final_reply TEXT,
    review_action TEXT CHECK (review_action IN ('accept', 'edit')),
    reviewed_by UUID REFERENCES users(id),
    reviewed_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS idx_triage_results_ticket_id ON triage_results (ticket_id);

