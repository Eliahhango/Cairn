# Cairn Development Progress

## Project naming and stack decision (2026-12-27)
- Renamed from earlier draft "NEXUSFORGE AI" to **Cairn**; removed the Python draft directory.
- Stack aligned with Klen reference: Go 1.26 + PostgreSQL 16 (pgx/v5) + embedded Next.js 16.4.3 / React 19.3.0 static UI.
- New repository target: `/home/eliah/Desktop/cairn`; remote `https://github.com/Eliahhango/Cairn.git`.

## Stage status
- [x] Stage 1 — Existing Klen codebase discovery and audit (docs/01, docs/02, docs/04).
- [x] Stage 2 — Existing architecture, agents, delegation, skills, UI/workflows documented (docs/02).
- [x] Stage 3 — Cairn technical blueprint/PRD/roadmap (docs/03).
- [x] Stage 4 — Project tree created (cmd, config, db, security, scaffold, audit, orchestrator, provider, server, web, webui, docs).
- [x] Stage 5 — Foundational architecture: config JSON+env, PostgreSQL schema/migrations (8 tables), pgx stores, bcrypt+JWT auth, hash-chained audit log, path/symlink confinement, REST API, tests.
- [x] Stage 6 — Bounded orchestration + approvals + optional provider boundary with call/token budget and usage ledger (no simulated agents).
- [x] Stage 7 — Real full-stack scaffold generation (landing/webapp/fullstack), real static audit with evidence, verified local artifact publish.
- [x] Stage 8 — Integration tests, embedded Next.js UI, live smoke test, README/Dockerfile/compose, docs.

## Stage 9 — Klen-pattern UI redesign (2026-12-27)
- Replaced the initial generic dark-blue single-page UI with a Klen-style Next.js UI: Tailwind CSS v4 tokens and presets (`default`, `brutalist`, `soft-pop`, `tangerine`), Geist/Geist Mono local fonts, shadcn/radix component primitives, `PreferencesProvider` + `ThemeBootScript`.
- Added authenticated app shell with left sidebar (`SidebarProvider`, grouped `NavMain` with pending-approvals badge, `NavUser`), header (`SidebarTrigger`, tool search dialog, health indicator, layout controls, theme switcher, account menu), and split-screen `/login` and `/setup` pages using Cairn-branded SVG assets.
- Added real API-backed pages: Dashboard, Projects + project detail (generate, audit, pipeline, deletion request, findings/runs/artifacts/files tabs), Findings, Approvals (review dialog with approve/reject and note), Workspace, Provider, Audit log.
- Updated embedded static handler to resolve directory routes via `index.html` for `trailingSlash: true`, preserve SPA fallback for unknown non-asset paths, and keep strict security headers/CSP.
- Verification: static export built (`NEXT_EXPORT=1 next build --webpack`), copied to `webui/dist`; `gofmt -l .` clean; `go vet ./...` PASS; `go build -o cairn ./cmd/cairn` PASS; `CAIRN_TEST_DSN` full `go test ./... -count=1` PASS; live disposable smoke verified all UI routes/assets return 200 and the real create → pipeline → approval → verified publish flow plus provider 503 when unconfigured.

## Verified checks (2026-12-27)
- `gofmt -l ...` — no output (formatted).
- `go vet ./...` — PASS (`vet-ok`).
- `go build -o cairn ./cmd/cairn` — PASS (`build-ok`).
- `go test ./... -count=1` with `CAIRN_TEST_DSN` pointing at disposable `cairn_test` — PASS:
  - `audit`, `config`, `provider`, `scaffold`, `security`, `server` all `ok`; packages without tests shown as `[no test files]`.
  - Server integration tests include auth/project lifecycle, real-content audit/dedup/clearing, reject/delete approvals, publish verification failure, audit hash chain, provider unconfigured honesty, strict JSON validation.
- Frontend build: `NEXT_EXPORT=1 next build --webpack` — PASS, static export copied to `webui/dist` (30 files); embedded binary built to `./cairn`.
- Live smoke test on `127.0.0.1:8790` against disposable `cairn_test` + temp workspace:
  - `GET / -> 200 (5112 bytes)`, embedded JS asset `200 (203721 bytes, text/javascript; charset=utf-8)`.
  - Project create -> pipeline run `awaiting_approval` -> no artifacts before approval -> approve -> `published`, artifact `deployments/smoke-1798378109-v1`, `verified=True`, 4 files, sha256 prefix `40117d8684d3`.
  - Provider unconfigured `/api/provider/test -> 503` explicit not-configured error.

## Environment limitations recorded
- `npm` is not installed in this environment; Next.js build used the local Node v24.22.3 binary and the Klen reference `node_modules` via a temporary symlink (removed afterward). Source `web/` has its own `package.json`; reproducibility requires `npm install` in `web/`.
- Docker CLI is not installed, so `docker compose config -q` could not be executed here.
- Next.js 16.4.3 CLI emitted a security-advisory reminder during build; no upgrade was performed because npm is unavailable and the reference project uses the same pinned version.

## Explicit non-goals for this increment (not faked)
- Cloud deployments, autonomous git pushes, multi-tenant RBAC, containerized command sandbox, LLM-driven code synthesis/generation. Provider test endpoint is real when configured; otherwise explicit not-configured error.


## Stage 10 — Full sidebar modules (2026-12-27)
- Added idempotent schema + stores for `tasks`, `agents`, `agent_runs`, `skills`, `mcp_servers`, `custom_tools`, with seeded built-in agents (`code_reviewer`, `release_reviewer`, `docs_writer`) and skills (`static-audit-triage`, `approval-gate-review`).
- Added real backend packages `mcp` (bounded HTTP/SSE/stdio JSON-RPC initialize + tools/list) and `logbuf` (bounded log ring + writer + SSE subscriptions) with unit tests.
- Added API routes/handlers for tasks lifecycle, agents CRUD/run/runs, skills CRUD, MCP CRUD/refresh/tools, tools builtin+custom CRUD/test, logs/list/history/stream, settings/password, provider usage; wired persisted `pipeline.max_steps` and `default_project_template` into the orchestrator; request logging emits API events into the log ring.
- Rebuilt sidebar/navigation to match the requested Klen layout: Operations (Dashboard, Tasks, Projects, Findings, Approvals, Workspace) and System (LLM, Agents, MCP, Skills, Tools, Logs, System settings, Audit log).
- Added frontend pages for Tasks, LLM, Agents, MCP, Skills, Tools, Logs, System settings; redesigned Dashboard Klen-style with real stats, task/finding/approval/run tables, 7-day provider token chart, system health, and audit activity. `/provider` redirects to `/llm`.
- Added `server/admin_test.go` covering real task pipeline execution, agent run with skill + project snapshot via fake provider, unconfigured agent 503 + persisted failure, MCP refresh + custom tool test against httptest, settings default template + logs + password change.

## Stage 10 verification (2026-12-27)
- Frontend build `NEXT_EXPORT=1 next build --webpack`: PASS (21 static routes incl. agents, llm, logs, mcp, settings, skills, tasks, tools, provider).
- `gofmt -l .`: clean; `go vet ./...`: PASS; `go build -o cairn ./cmd/cairn`: PASS.
- Full `go test ./... -count=1` against fresh disposable `cairn_test`: PASS (audit, config, logbuf, mcp, provider, scaffold, security, server all ok).


## Stage 11 — Model connections and autonomous coding (2026-12-27)
- Diagnosed why Cairn users could not connect models the way Klen allows: Cairn only had a fixed OpenAI `/chat/completions` client driven by `CAIRN_LLM_*` environment variables, with no UI to save providers, no Anthropic/Responses/Ollama protocol support, and no keyless local endpoint path; a single process budget also blocked use after a few calls.
- Added persisted `llm_profiles` (idempotent schema + store), API key never serialized (hint/last-4 only), first connection auto-activates, editing with a blank key preserves the stored key, active profiles cannot be deleted, and activation hot-reloads the running provider without restart. Added multi-format provider (`openai`, `anthropic`, `openai-responses`, `ollama`) with conditional auth headers, keyless local Ollama/local endpoints, bounded model discovery, and per-run cloned budgets for coding runs, agent runs, and provider tests. Environment variables remain a silent fallback.
- Added autonomous coding backend: new `coding` package (structured JSON plan parser, project-relative path/traversal/symlink/reserved-directory/binary/size validation, confined write/delete application, real SHA-256 change records, unified diffs, bounded prompt) and `coding_runs`/`coding_steps` persistence. New async runner executes up to 1–8 bounded model steps, persists each real step/diff/error, runs the real static audit, and opens a `publish_project` approval through the orchestrator without regenerating template files; approval decisions update the coding run to `published`/`rejected`/`failed`. Cancel, duplicate active-run conflict (409), malformed reply failure, missing-model 503, and interrupted-run recovery on restart are honest and persisted.
- Added frontend: redesigned `/llm` model connection manager (provider presets, add/edit/test/activate/delete, model discovery, key hints, env fallback explanation, usage chart/ledger), new `/coding` page with run history, start dialog, live polling of persisted steps/diffs, cancel, and approval links; added Coding under Operations in the sidebar, dashboard coding/model cards, and project detail coding entry.
- Added tests: `coding/coding_test.go` (parser/path validation/symlink/traversal/size/diff/prompt), `provider/manager_test.go` (env fallback, profile hot-switch, clone budget isolation, keyless Ollama), `server/coding_test.go` (LLM profile lifecycle/key secrecy/model discovery/hot reload, coding apply→audit→approval→verified publish, rejected approval, malformed plan, unconfigured 503, duplicate conflict, cancel, per-run budgets across agents/provider test).
- Klen reference report-backfill fix verified separately: `db/report_backfill_test.go` passed against disposable `klen_test_report_fix`; `go build ./cmd/klen ./server ./db ./locale` and `go test ./locale` passed; new Klen binary restarted on `:8787` (previous live DB preserved) and scheduler leased the 6 empty-report findings for recovery.


## Stage 12 — Website maker with live confined preview (2026-12-27)
- Added `website` package: brief validation/sanitization (bounded copy, valid email/hex accent, supported style/mode/font/pages, 1–8 service cards, honest requirements for enabled services/contact pages), deterministic multi-page HTML/CSS/JS/SVG generator with HTML escaping, no external URLs, and stale generated-page cleanup driven by the persisted manifest.
- Added idempotent `project_sites` schema/store and `orchestrator/site.go` (state, save, generate, confined read/write, publish approval request reusing the existing publish gate). Generates real files into the project workspace and updates project status/audit events.
- Added server routes/handlers for site get/save/generate/files/file editor/publish-request and an authenticated preview stream that serves only root-level site files with strict CSP (`default-src 'none'`), nosniff, no-referrer, and no-store; traversal and non-site paths return 404/400.
- Added `/website` builder page: project selector + create website dialog, brief form (brand, contact, style/accent/mode/font, pages, services), save/generate, live iframe preview with desktop/tablet/mobile widths, page switch, reload, open-in-new-tab, source file editor, AI coding-run link, and approval-gated publish request. Added Website maker to the sidebar and project detail entry points.
- Added tests: `website/website_test.go` (validation, escaping, full page generation, stale cleanup, hostile manifest safety, confinement, size/UTF-8 limits) and `server/site_test.go` (full API lifecycle including auth-required preview, CSP/CSS, traversal rejection, live file edit reflected in preview, approval-gated verified publish).
- Verification: frontend static export built (23 routes incl. `/website`), copied to `webui/dist`; `gofmt -l .` clean; `go vet ./...` PASS; full `CAIRN_TEST_DSN` `go test ./... -count=1` PASS (incl. `website` and `server`).
