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

-- Cairn task queue: persisted work orders that execute real orchestrator actions.
CREATE TABLE IF NOT EXISTS tasks (
    id bigserial PRIMARY KEY,
    project_id bigint NOT NULL REFERENCES projects(id) ON DELETE CASCADE,
    title text NOT NULL,
    description text NOT NULL DEFAULT '',
    action text NOT NULL DEFAULT 'pipeline',
    status text NOT NULL DEFAULT 'pending',
    priority int NOT NULL DEFAULT 3,
    pinned boolean NOT NULL DEFAULT false,
    result text NOT NULL DEFAULT '',
    error text NOT NULL DEFAULT '',
    run_id bigint,
    approval_id bigint,
    previous_status text NOT NULL DEFAULT '',
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    started_at timestamptz,
    finished_at timestamptz
);

-- Optional LLM agent roles. Built-in agents are real prompt definitions that
-- call the configured OpenAI-compatible provider when invoked.
CREATE TABLE IF NOT EXISTS agents (
    id bigserial PRIMARY KEY,
    key text NOT NULL UNIQUE,
    name text NOT NULL,
    description text NOT NULL DEFAULT '',
    system_prompt text NOT NULL,
    enabled boolean NOT NULL DEFAULT true,
    builtin boolean NOT NULL DEFAULT false,
    max_tokens int NOT NULL DEFAULT 512,
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS agent_runs (
    id bigserial PRIMARY KEY,
    agent_key text NOT NULL,
    project_id bigint REFERENCES projects(id) ON DELETE SET NULL,
    skill_key text NOT NULL DEFAULT '',
    input text NOT NULL DEFAULT '',
    output text NOT NULL DEFAULT '',
    model text NOT NULL DEFAULT '',
    total_tokens int NOT NULL DEFAULT 0,
    status text NOT NULL DEFAULT 'completed',
    error text NOT NULL DEFAULT '',
    created_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS skills (
    id bigserial PRIMARY KEY,
    key text NOT NULL UNIQUE,
    name text NOT NULL,
    description text NOT NULL DEFAULT '',
    content text NOT NULL DEFAULT '',
    enabled boolean NOT NULL DEFAULT true,
    builtin boolean NOT NULL DEFAULT false,
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS mcp_servers (
    id bigserial PRIMARY KEY,
    name text NOT NULL UNIQUE,
    transport text NOT NULL,
    command text NOT NULL DEFAULT '',
    args jsonb NOT NULL DEFAULT '[]'::jsonb,
    env jsonb NOT NULL DEFAULT '{}'::jsonb,
    url text NOT NULL DEFAULT '',
    enabled boolean NOT NULL DEFAULT true,
    tools jsonb NOT NULL DEFAULT '[]'::jsonb,
    last_error text NOT NULL DEFAULT '',
    last_refreshed_at timestamptz,
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS custom_tools (
    id bigserial PRIMARY KEY,
    key text NOT NULL UNIQUE,
    name text NOT NULL,
    description text NOT NULL DEFAULT '',
    method text NOT NULL DEFAULT 'GET',
    url text NOT NULL,
    headers jsonb NOT NULL DEFAULT '{}'::jsonb,
    body_template text NOT NULL DEFAULT '',
    enabled boolean NOT NULL DEFAULT true,
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS idx_tasks_status ON tasks(status, pinned DESC, id DESC);
CREATE INDEX IF NOT EXISTS idx_agent_runs_agent ON agent_runs(agent_key, id DESC);
CREATE INDEX IF NOT EXISTS idx_agent_runs_project ON agent_runs(project_id, id DESC);

-- User-managed model connections (mirrors Klen's LLM profiles). API keys are
-- stored server-side and never returned by the API; only a short hint is shown.
CREATE TABLE IF NOT EXISTS llm_profiles (
    id bigserial PRIMARY KEY,
    name text NOT NULL,
    format text NOT NULL DEFAULT 'openai',
    base_url text NOT NULL DEFAULT '',
    model text NOT NULL,
    api_key text NOT NULL DEFAULT '',
    api_key_hint text NOT NULL DEFAULT '',
    max_tokens int NOT NULL DEFAULT 0,
    is_active boolean NOT NULL DEFAULT false,
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now()
);
CREATE UNIQUE INDEX IF NOT EXISTS uq_llm_profile_active ON llm_profiles(is_active) WHERE is_active;

-- Autonomous coding runs: a persisted brief drives a bounded model loop that
-- writes real files inside the project workspace, then stops at the human
-- publish approval gate.
CREATE TABLE IF NOT EXISTS coding_runs (
    id bigserial PRIMARY KEY,
    project_id bigint NOT NULL REFERENCES projects(id) ON DELETE CASCADE,
    goal text NOT NULL,
    instructions text NOT NULL DEFAULT '',
    status text NOT NULL DEFAULT 'queued',
    max_steps int NOT NULL DEFAULT 6,
    steps_used int NOT NULL DEFAULT 0,
    model text NOT NULL DEFAULT '',
    profile_name text NOT NULL DEFAULT '',
    total_tokens int NOT NULL DEFAULT 0,
    files_changed int NOT NULL DEFAULT 0,
    summary text NOT NULL DEFAULT '',
    error text NOT NULL DEFAULT '',
    run_id bigint,
    approval_id bigint,
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    started_at timestamptz,
    finished_at timestamptz
);
CREATE UNIQUE INDEX IF NOT EXISTS uq_coding_run_active ON coding_runs(project_id) WHERE status IN ('queued','running');
CREATE INDEX IF NOT EXISTS idx_coding_runs_project ON coding_runs(project_id, id DESC);
CREATE INDEX IF NOT EXISTS idx_coding_runs_approval ON coding_runs(approval_id) WHERE approval_id IS NOT NULL;

CREATE TABLE IF NOT EXISTS coding_steps (
    id bigserial PRIMARY KEY,
    coding_run_id bigint NOT NULL REFERENCES coding_runs(id) ON DELETE CASCADE,
    step_no int NOT NULL,
    kind text NOT NULL DEFAULT 'implement',
    model text NOT NULL DEFAULT '',
    reply text NOT NULL DEFAULT '',
    actions jsonb NOT NULL DEFAULT '[]'::jsonb,
    files_changed jsonb NOT NULL DEFAULT '[]'::jsonb,
    diff text NOT NULL DEFAULT '',
    tokens int NOT NULL DEFAULT 0,
    status text NOT NULL DEFAULT 'completed',
    error text NOT NULL DEFAULT '',
    created_at timestamptz NOT NULL DEFAULT now()
);
ALTER TABLE coding_steps ADD COLUMN IF NOT EXISTS diff text NOT NULL DEFAULT '';
CREATE INDEX IF NOT EXISTS idx_coding_steps_run ON coding_steps(coding_run_id, step_no);

-- Website builder draft: one structured brief per project plus the real files
-- last generated from it, so regeneration can remove stale pages safely.
CREATE TABLE IF NOT EXISTS project_sites (
    project_id bigint PRIMARY KEY REFERENCES projects(id) ON DELETE CASCADE,
    brief jsonb NOT NULL DEFAULT '{}'::jsonb,
    generated_files jsonb NOT NULL DEFAULT '[]'::jsonb,
    generated_at timestamptz,
    updated_at timestamptz NOT NULL DEFAULT now()
);
