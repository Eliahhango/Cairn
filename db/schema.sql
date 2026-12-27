-- Cairn schema. Idempotent migrations (CREATE TABLE IF NOT EXISTS).
CREATE TABLE IF NOT EXISTS settings (
    key text PRIMARY KEY,
    value text NOT NULL,
    updated_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS projects (
    id bigserial PRIMARY KEY,
    slug text NOT NULL UNIQUE,
    name text NOT NULL,
    description text NOT NULL DEFAULT '',
    template text NOT NULL DEFAULT 'landing',
    status text NOT NULL DEFAULT 'created',
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS runs (
    id bigserial PRIMARY KEY,
    project_id bigint NOT NULL REFERENCES projects(id) ON DELETE CASCADE,
    status text NOT NULL,
    steps_used int NOT NULL DEFAULT 0,
    max_steps int NOT NULL DEFAULT 20,
    error text NOT NULL DEFAULT '',
    approval_id bigint,
    artifact_path text NOT NULL DEFAULT '',
    created_at timestamptz NOT NULL DEFAULT now(),
    finished_at timestamptz
);

CREATE TABLE IF NOT EXISTS findings (
    id bigserial PRIMARY KEY,
    project_id bigint NOT NULL REFERENCES projects(id) ON DELETE CASCADE,
    rule_id text NOT NULL,
    severity text NOT NULL,
    title text NOT NULL,
    path text NOT NULL,
    line int NOT NULL,
    excerpt text NOT NULL,
    recommendation text NOT NULL DEFAULT '',
    created_at timestamptz NOT NULL DEFAULT now(),
    UNIQUE (project_id, rule_id, path, line, excerpt)
);

CREATE TABLE IF NOT EXISTS approvals (
    id bigserial PRIMARY KEY,
    project_id bigint NOT NULL REFERENCES projects(id) ON DELETE CASCADE,
    run_id bigint NOT NULL REFERENCES runs(id) ON DELETE CASCADE,
    action text NOT NULL,
    payload text NOT NULL DEFAULT '{}',
    status text NOT NULL DEFAULT 'pending',
    note text NOT NULL DEFAULT '',
    requested_at timestamptz NOT NULL DEFAULT now(),
    decided_at timestamptz
);

CREATE TABLE IF NOT EXISTS artifacts (
    id bigserial PRIMARY KEY,
    project_id bigint NOT NULL REFERENCES projects(id) ON DELETE CASCADE,
    run_id bigint NOT NULL,
    version int NOT NULL,
    path text NOT NULL,
    sha256 text NOT NULL,
    size_bytes bigint NOT NULL,
    file_count int NOT NULL,
    verified boolean NOT NULL,
    manifest jsonb NOT NULL DEFAULT '{}'::jsonb,
    created_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS audit_log (
    id bigserial PRIMARY KEY,
    ts timestamptz NOT NULL DEFAULT now(),
    actor text NOT NULL,
    action text NOT NULL,
    project_id bigint,
    target text NOT NULL DEFAULT '',
    detail text NOT NULL DEFAULT '{}',
    prev_hash text NOT NULL DEFAULT '',
    hash text NOT NULL
);

CREATE TABLE IF NOT EXISTS provider_usage (
    id bigserial PRIMARY KEY,
    ts timestamptz NOT NULL DEFAULT now(),
    provider text NOT NULL,
    model text NOT NULL,
    total_tokens int NOT NULL DEFAULT 0,
    ok boolean NOT NULL DEFAULT true,
    error text NOT NULL DEFAULT ''
);

CREATE INDEX IF NOT EXISTS idx_runs_project_id ON runs(project_id, id DESC);
CREATE INDEX IF NOT EXISTS idx_findings_project_id ON findings(project_id, severity);
CREATE INDEX IF NOT EXISTS idx_approvals_status ON approvals(status, id);
CREATE INDEX IF NOT EXISTS idx_audit_log_project_id ON audit_log(project_id, id DESC);
