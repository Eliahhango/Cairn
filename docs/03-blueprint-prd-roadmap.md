# Cairn — Technical Blueprint, PRD, and Roadmap

**Status:** Blueprint authored after the existing-system audit. Project name: **Cairn** (durable evidence marker; replaces the earlier draft name "NEXUSFORGE").  
**Independence:** New project lives at `/home/eliah/Desktop/cairn`. It does not import, modify, or depend on `/home/eliah/Desktop/zeus-main` at runtime.

## 1. Product definition (PRD)

### Vision
A self-hosted, **honest and auditable** platform for full-stack website/app engineering and security auditing. Users describe a project, Cairn generates real source files, runs real static audits with file-and-line evidence, requests human approval for sensitive actions, publishes verified local artifact builds, and records every action in an append-only, hash-chained audit log.

### Primary users
- Developers who want a reproducible project generator plus automated security review.
- Security reviewers who need evidence-backed findings and approval trails.
- Operators who need bounded, sandbox-conscious automation without fake agent output.

### Non-negotiable requirements
- No fake agent activity, simulated execution results, hardcoded audit findings, or placeholder deployment success.
- Real backend functionality; secure sandboxing/permissions; audit logs; human approval for sensitive actions; tests; recovery; bounded tokens/loops.
- Development progress document maintained.
- Only operate within authorized scope (for audit targets and generated-code scanning).

### MVP scope
- Project CRUD with workspace root confinement and strict slug validation.
- Real full-stack scaffold generator (`landing`, `webapp`, `fullstack`) writing actual files.
- Real static audit engine: scans actual workspace files for concrete patterns (hardcoded secrets, `eval`, `innerHTML`, `document.write`, Python `shell=True`, insecure HTTP URLs, `target=_blank` without `noopener`), each finding with rule ID, severity, path, line, excerpt, recommendation. Findings are recomputed from actual content, never seeded.
- Bounded pipeline (`generate → audit → approval gate → publish`) with persisted runs, step budget, error capture.
- Approval workflow: publishing and deletion create pending approval rows; execution stops until human approve/reject; decisions are audited. No direct publish/delete bypass endpoint.
- Local publish/deploy: copies verified artifact into versioned directory, computes per-file and aggregate SHA-256, verifies required entrypoint exists, destination hashes match, content is non-empty; marks `verified` only from real checks. Labeled local artifact deployment (no claim of external cloud deployment).
- Optional OpenAI-compatible provider boundary with per-process call/token budgets and a usage ledger. Without configuration, provider endpoints return explicit 503/not-configured; generation/audit/publish remain fully functional and no LLM turn is simulated.
- Append-only, hash-chained audit log API + UI.
- Embedded Next.js static UI (EN) served by Go, showing real API data and empty/error states.

## 2. Architecture

### Stack choice (aligned with Klen reference)
- **Backend:** Go 1.26, `net/http` Go 1.22+ method routing, `github.com/jackc/pgx/v5` PostgreSQL 16 store (same driver family as Klen), `github.com/golang-jwt/jwt/v5` + `golang.org/x/crypto/bcrypt` auth.
- **Frontend:** Next.js 16.4.3 + React 19.3.0, static export (`NEXT_EXPORT=1 next build --webpack`), embedded into the Go binary via `//go:embed dist` in `webui/`.
- **Storage:** PostgreSQL schema in `db/schema.sql` (idempotent `CREATE TABLE IF NOT EXISTS`, 8 tables) applied at startup; workspace files under `CAIRN_WORKSPACE_ROOT` (default `<base_dir>/workspaces`).
- **Config:** JSON file (`CAIRN_CONFIG` or `<base_dir>/config.json`) with `CAIRN_*` environment overrides (mirrors Klen config pattern); DSN has no hidden fallback.
- **Runtime artifacts:** `config.json`, `jwt.key`, `workspaces/`, compiled binary are gitignored.
- **Tests:** Go `testing`; unit tests for config/security/scaffold/audit/provider; PostgreSQL-backed API integration tests enabled with disposable `CAIRN_TEST_DSN`.

### Module layout
```
cairn/
├── cmd/cairn/main.go          # HTTP server entry, startup migrations, graceful shutdown
├── config/                    # JSON + CAIRN_* env config
├── db/                        # pgxpool, embedded schema, stores, audit chain
├── security/                  # slug/name validation, path/symlink confinement
├── scaffold/                  # real project file generator (3 templates)
├── audit/                     # real static scanner with file:line evidence
├── orchestrator/              # bounded pipeline, approvals, verified publish
├── provider/                  # optional OpenAI-compatible boundary + budgets
├── server/                    # auth, REST handlers, API integration tests
├── web/                       # Next.js 16 app source (React 19)
├── webui/                     # //go:embed dist (built Next.js static export)
├── docs/                      # audit, architecture, blueprint, source evidence
├── Dockerfile / docker-compose.yml
├── README.md / PROGRESS.md
└── go.mod / go.sum
```

### Data model (PostgreSQL)
- `projects(id, slug UNIQUE, name, description, template, status, timestamps)`
- `runs(id, project_id, status, steps_used, max_steps, error, approval_id, artifact_path, created_at, finished_at)`
- `findings(id, project_id, rule_id, severity, title, path, line, excerpt, recommendation, created_at, UNIQUE(project_id, rule_id, path, line, excerpt))`
- `approvals(id, project_id, run_id, action, payload, status, note, requested_at, decided_at)`
- `artifacts(id, project_id, run_id, version, path, sha256, size_bytes, file_count, verified, manifest, created_at)`
- `audit_log(id, ts, actor, action, project_id, target, detail text, prev_hash, hash)` — serialized with `pg_advisory_xact_lock`, SHA-256 chain over previous hash + canonical fields.
- `provider_usage(id, ts, provider, model, total_tokens, ok, error)`
- `settings(key, value, updated_at)`

### Auth and HTTP boundary
- Single admin password stored as bcrypt hash in `settings`; 8+ chars, max 72 bytes; first-run `/api/auth/init` only when unset.
- HS256 JWT, 7-day TTL, subject `Cairn`; signing key 32 random chars at `jwt.key` (0600, outside workspace).
- Token accepted from `Authorization: Bearer` or `HttpOnly` cookie only (no query-string tokens).
- `/api/auth/*` and `/api/health` exempt; all other `/api/*` protected; JSON body limit 1 MiB; unknown JSON fields rejected.
- Logout clears cookie; frontend clears local token.

### Bounded orchestration
- `RunPipeline`: `generate` → `audit` → create pending `publish_project` approval → status `awaiting_approval`. Each step consumes from `max_steps` (default 20); errors mark run `failed` with real error; no auto-approval.
- `DecideApproval`: pending-only transition; approve executes action; reject marks run `rejected`. Unknown/duplicate decisions conflict.
- Publish: copy project files (skipping symlinks) into `deployments/<slug>-v<version>`, compute per-file SHA-256 and aggregate hash, verify destination hashes + non-empty `index.html`, cleanup on failure, persist artifact only after verification.
- Delete: `delete-request` creates pending `delete_project` approval; approval removes workspace dir (validated within root) and DB project (cascades).
- Provider budgets: process-wide max calls and tokens (`CAIRN_MAX_CALLS_PER_RUN` default 4, `CAIRN_MAX_TOKENS_PER_RUN` default 8000); every attempt recorded in `provider_usage`.

### Security design
- Workspace confinement via `security.SafeJoin` / `WriteFileWithin` / `ReadFileWithin`: rejects absolute paths, `..`, and symlink escapes by resolving nearest existing ancestor.
- Validation: slug regex `^[a-z0-9][a-z0-9-]{1,47}$` with no `--`/trailing hyphen; HTML escaping of project names in generated templates.
- No subprocess/shell execution in the MVP workflow; generation is pure Go file writes; publish is Go file copy/hash. No `shell=True`, no user-controlled command execution.
- Sensitive actions gated by human approval; all decisions/audit events recorded in hash-chained log.
- Provider API key read only from env `CAIRN_LLM_API_KEY`; never stored or returned. Error messages returned to client; internal panic recovered with generic 500.
- Static scanner never transmits code externally.

## 3. Roadmap and stages

- **Stage 1 — Discovery/audit:** complete (`01-existing-system-audit.md`, `02-architecture-agents-skills-ui.md`, `04-source-evidence.md`).
- **Stage 2 — Existing architecture/agents/delegation/skills/UI/workflows:** complete in docs.
- **Stage 3 — New platform technical blueprint:** this document.
- **Stage 4 — Create project tree:** complete (Go packages, Next.js web, docs, deployment files).
- **Stage 5 — Foundational architecture:** complete (config, PostgreSQL schema/migrations, pgx stores, auth/JWT, audit chain, security helpers, API skeleton, tests).
- **Stage 6 — Agent ecosystem:** bounded pipeline orchestrator, approval gates, optional provider boundary with budgets/usage ledger (no fake agents).
- **Stage 7 — Full-stack generation/auditing:** complete for MVP templates and static audit rules; verified publish artifact.
- **Stage 8 — Integration/testing/security/deployment:** complete with Go tests, live server smoke test, embedded UI build, README/PROGRESS; Docker compose file provided (Docker unavailable to run compose config in this environment).

### Explicitly out of scope (not claimed/faked)
- Cloud deployment providers (Vercel/AWS/etc.), autonomous git push, multi-tenant RBAC, containerized command sandbox, LLM-driven code synthesis/generation beyond optional provider test endpoint.
- Future work: these can be added as real modules with their own approvals, audits, and tests.
