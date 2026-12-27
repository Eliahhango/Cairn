# Cairn

Self-hosted, evidence-first full-stack project generator, autonomous bounded coder, static auditor, and approval-gated publisher. Built with the same core stack as the Klen reference: **Go 1.26 + PostgreSQL (pgx/v5) + embedded Next.js 16 static UI**.

## What is real in this build

- **Real project generation** — three templates (`landing`, `webapp`, `fullstack`) write actual files into a confined workspace directory.
- **Real static audit** — scans actual files and records findings with `path:line` and excerpt evidence; rescanning replaces stale findings. No hardcoded/seeded findings.
- **Bounded pipeline** — `generate → audit → approval gate → publish`; persisted run rows, step budget, error capture; no auto-publish.
- **Human approval gates** — publish and delete require a pending approval decided through the API/UI; decisions are persisted and audited.
- **Verified local artifact publish** — copies files into `deployments/<slug>-v<version>`, verifies destination SHA-256 hashes and non-empty `index.html`, and marks `verified` only after checks pass. This is a local artifact deployment, not a cloud deploy claim.
- **Hash-chained audit log** — append-only records serialized with a PostgreSQL advisory lock; `prev_hash`/`hash` chain verifiable.
- **Model connections (multi-format)** — persisted `llm_profiles` managed from the LLM page with provider presets, model discovery, connection test, instant activation with no restart, and server-side API keys that are never serialized back to the browser. Supports OpenAI-compatible `/chat/completions`, OpenAI Responses, Anthropic Messages, and keyless local Ollama/local endpoints; `CAIRN_LLM_*` environment variables remain a fallback when no saved connection is active. Each coding/agent run gets an independent bounded call/token budget, every call is recorded in `provider_usage`, and unconfigured calls return explicit errors. Core generate/audit/publish workflows still work without a model.
- **Autonomous coding runs** — a persisted, bounded model loop (`coding_runs`/`coding_steps`) reads a real workspace snapshot, asks the connected model for a structured JSON action plan (`write`/`delete` only), validates every path and byte limit before touching disk, applies changes through confined workspace helpers, records real before/after SHA-256 hashes and unified diffs, runs the real static audit, and stops at a human publish approval gate. Cancellation, concurrent-run conflicts, malformed plans, timeouts, and interrupted restarts fail visibly with persisted reasons. No shell execution, no auto-publish, no simulated progress.
- **Website maker** — a persisted structured brief per project (`project_sites`) generates a real, dependency-free multi-page static site (`index.html` plus optional `about.html`, `services.html`, `contact.html`, `styles.css`, `site.js`, `favicon.svg`) inside the confined workspace. Supports style/accent/mode/font presets, XSS-escaped copy, automatic stale-page cleanup from the persisted manifest, authenticated live iframe preview served from real files with strict CSP and no-store headers, a bounded source-file editor (root-level `.html`/`.css`/`.js`, 512 KB cap), and the same human publish-approval gate used by coding runs. No external assets, no fake form submissions, no auto-publish.
- **Security basics** — bcrypt admin password (with verified change-password endpoint), HS256 JWT (Bearer/HttpOnly cookie only), workspace path/symlink confinement, strict JSON decoding and body caps, no shell execution in project workflows.
- **Tasks** — persisted project work orders that execute real orchestrator actions (`generate`, `audit`, `pipeline`, `delete_request`) with run/approval links, pin/archive/restore/cancel/delete controls, and audit events.
- **Agents & Skills** — built-in and custom prompt-defined agents plus persisted skill instruction packages; real bounded runs include the selected skill and bounded project file snapshot, record `agent_runs` and provider usage, and return HTTP 503 when the optional provider is unconfigured.
- **MCP** — persisted HTTP/stdio MCP server configs with a bounded JSON-RPC client (`initialize` + `tools/list`) that refreshes the real advertised tool cache; stdio commands run directly without a shell and time out after 15s.
- **Tools** — built-in backend capability registry plus persisted custom HTTP tool templates with real bounded test requests and audit events.
- **Logs** — bounded in-memory log ring fed by real server/API/orchestrator events, exposed via `/api/logs`, `/api/logs/history`, and `/api/logs/stream` (SSE) with a live filterable UI.
- **System settings** — persisted settings (`pipeline.max_steps`, `default_project_template`) applied by the orchestrator, runtime/security status, and admin password change without exposing hashes.

## Quick start

Requirements: Go 1.26+, PostgreSQL 16+ reachable via DSN.

```bash
cd "/home/eliah/Desktop/cairn"
export CAIRN_PG_DSN='postgres://USER@/cairn?host=/path/to/pg-run&port=55432&sslmode=disable'
export CAIRN_BASE_DIR="$PWD"
export CAIRN_LISTEN_ADDR='127.0.0.1:8790'
go run ./cmd/cairn
```

Or build/run the binary:

```bash
go build -o cairn ./cmd/cairn
./cairn
```

Open `http://127.0.0.1:8790`, set the admin password (first run), create a project, then generate/audit/run pipeline. The `webui/dist` directory contains the embedded Next.js static export (already built and embedded in the binary).

### Configuration

JSON file at `CAIRN_CONFIG` or `<base_dir>/config.json`; env overrides:

| Env | Description | Default |
|---|---|---|
| `CAIRN_LISTEN_ADDR` | HTTP listen address | `127.0.0.1:8790` |
| `CAIRN_PG_DSN` | PostgreSQL DSN (required) | none |
| `CAIRN_BASE_DIR` | Base dir for config/keys/workspaces | current dir |
| `CAIRN_WORKSPACE_ROOT` | Project/deployment workspace root | `<base_dir>/workspaces` |
| `CAIRN_JWT_KEY_PATH` | JWT signing key path (0600) | `<base_dir>/jwt.key` |
| `CAIRN_MAX_STEPS` | Max pipeline steps per run | `20` |
| `CAIRN_LLM_BASE_URL` / `CAIRN_LLM_MODEL` / `CAIRN_LLM_API_KEY` | Optional provider fallback (saved active profile wins) | unconfigured |
| `CAIRN_MAX_CALLS_PER_RUN` / `CAIRN_MAX_TOKENS_PER_RUN` | Provider budget guardrails | `4` / `8000` |

## Tests

Unit tests (no database):

```bash
go test ./config ./security ./scaffold ./audit ./provider ./coding -count=1
```

PostgreSQL-backed API tests against a disposable database:

```bash
export CAIRN_TEST_DSN='postgres://USER@/cairn_test?host=/path/to/pg-run&port=55432&sslmode=disable'
go test ./... -count=1
```

Never point `CAIRN_TEST_DSN` at a live database; the suite truncates Cairn tables.

## Embedded UI

The Next.js static UI follows the Klen application pattern: a left sidebar with grouped development and system tools, a top header with sidebar trigger, tool search, layout/theme controls, theme mode switcher, and account menu, plus split-screen login/setup pages. Theme mode (light/dark/system), preset (`default`, `brutalist`, `soft-pop`, `tangerine`), layout width, navbar style, and sidebar variant/collapse preferences are applied before hydration and stored in cookies.

Pages are wired only to real backend APIs: Dashboard (Klen-style compact stats, tasks, coding runs, findings, usage chart, health, approvals/runs, audit activity), Tasks, Projects (create/generate/audit/run/delete-request), project detail (findings, runs, artifacts, files, website/coding entry), Website maker (create site project, structured brief builder with live preview/device widths/page switch, source file editor, approval-gated publish request), Coding (start bounded coding runs, live persisted step/diff inspection, cancel, approval link), Findings, Approvals (publish/delete decisions), Workspace, LLM (saved model connections with presets/add/edit/activate/delete/test/model discovery plus usage ledger and test completion), Agents (CRUD, run with project snapshot/skill, run history), MCP (server CRUD, real tool refresh), Skills (CRUD, enable/disable), Tools (built-in registry, custom HTTP CRUD + real test request), Logs (live SSE with filters), System settings (persisted settings, runtime status, password change), and Audit log (`/provider` redirects to `/llm`). There is no simulated agent activity, hardcoded findings, or placeholder deployment status.

## Frontend build

`web/` is a Next.js 16 (React 19) static export. Build output is copied to `webui/dist` and embedded by Go:

```bash
cd web
npm install
NEXT_EXPORT=1 next build --webpack
rm -rf ../webui/dist && cp -R out ../webui/dist
cd .. && go build -o cairn ./cmd/cairn
```

## HTTP API (all except health/auth require Bearer token or cookie)

- `GET /api/health`
- `GET /api/auth/status`, `POST /api/auth/init`, `POST /api/auth/login`, `POST /api/auth/logout`
- `GET|POST /api/projects`
- `GET /api/projects/{id}`, `POST /api/projects/{id}/generate`, `POST /api/projects/{id}/audit`, `POST /api/projects/{id}/run`, `POST /api/projects/{id}/delete-request`
- `GET /api/projects/{id}/findings|artifacts|runs|files`
- `GET /api/approvals`, `POST /api/approvals/{id}/decide` (`{"approve":true|false,"note":"..."}`)
- `GET /api/audit-log?limit=200`
- `GET /api/provider/status`, `POST /api/provider/test`, `GET /api/provider/usage`
- `GET|POST /api/llm/profiles`, `PUT|DELETE /api/llm/profiles/{id}`, `POST /api/llm/profiles/{id}/activate`
- `POST /api/llm/test`, `POST /api/llm/models`
- `GET /api/coding/runs`, `POST /api/projects/{id}/coding-runs`, `GET /api/coding/runs/{id}`, `POST /api/coding/runs/{id}/cancel`
- `GET|PUT /api/projects/{id}/site`, `POST /api/projects/{id}/site/generate`, `GET /api/projects/{id}/site/files`, `GET|PUT /api/projects/{id}/site/file`, `POST /api/projects/{id}/site/publish-request`, `GET /api/projects/{id}/site/preview/{path...}`

## Docs and honesty

- Existing-system audit: `docs/01-existing-system-audit.md`
- Architecture/agents/skills/UI reference: `docs/02-architecture-agents-skills-ui.md`
- Blueprint/PRD/roadmap: `docs/03-blueprint-prd-roadmap.md`
- Source evidence index: `docs/04-source-evidence.md`
- Progress and verification output: `PROGRESS.md`
