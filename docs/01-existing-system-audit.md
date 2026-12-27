# Existing System Audit — Klen (`/home/eliah/Desktop/zeus-main`)

**Audit date:** 2026-12-27  
**Mode:** Read-only code and runtime evidence review. No source files in `zeus-main` were modified for this audit.  
**Evidence convention:** “Verified” means directly observed in source, routes, schema, or live HTTP responses. “Assumption/recommendation” is labeled explicitly.

## 1. Executive summary

Klen is a self-hosted, single-tenant, AI-assisted **security research / penetration-testing / CTF orchestration console**. It is not a general full-stack website engineering platform:

- **Backend:** Go 1.26 HTTP server with an embedded Next.js static UI and PostgreSQL 16 storage.
- **Agent model:** event-driven planner → concurrent workers → human-facing main/chat agents, built on `github.com/Autumn-27/norma v0.4.3`; real LLM provider required for task execution (no simulation mode).
- **Core strength:** explicit scope/guard/intercept safety chain, evidence-backed findings, persistent task/exploration graph, provider budget/fallback handling, and a large skill/MCP ecosystem (232 bundled skills).
- **Major gaps for Cairn’s purpose:** no first-class full-stack app generation/build/test/deploy loop, no container/OS-level sandbox for tool execution, single-admin authentication with query-string JWT support, and only heuristic/LLM-mediated destructive-action controls.

Verified scale (non-`third_party`): 22 Go packages, 584 Go files / ~133,520 lines, 278 Go test files; 243 web source files / ~73,660 lines, 14 frontend `.test.mjs` files; 232 skill directories; 56 database tables in `db/schema.sql`.

## 2. Technology and layout (verified)

| Area | Evidence |
|---|---|
| Go module | `go.mod`: `github.com/Eliahhango/Klen`, Go 1.26.x |
| Server entry | `cmd/klen/main.go` |
| HTTP/API | `server/*.go`; routes registered in `server/server.go`; `/api/*` wrapped by `withLocale(cors(requireAuth(mux)))` at `server/server.go:1020-1026` |
| DB | `db/schema.sql` (56 tables), `db/*.go` |
| Agent runtime | `agent/` using Norma `llm`, `harness`, `actool`, transcript packages |
| Safety | `guard/` (`guard.go`, `scope.go`, `cmdcache.go`), `intercept/` (`intercept.go`, `fastpath.go`, `cache.go`, `prompt.go`, `trace.go`) |
| Skills/MCP/tools | `skills/` 232 dirs with `SKILL.md`; `mcp/` Python servers; `tools/` helpers; DB `tools`, `mcp_servers`, `agent_visibility` |
| Frontend | `web/` Next.js `16.4.3`, React `19.3.0`, Tailwind `4.3.3`, Zustand `5.0.14`, zod `4.4.3`, Biome `2.5.1`; embedded via `embedui` build path |
| Deployment | `Dockerfile` (multi-stage Node build → Go binary), `docker-compose.yml` (postgres, klen, oast, ollama), compose overrides for CTF/bench |
| CI | `.github/workflows/ci.yml`, `e2e.yml` (branch policy, adapter e2e, Go/web checks) |

## 3. Backend and data model (verified)

`db/schema.sql` defines tables for: companies, assets, scope, exploration graph (`explorations`, `exploration_nodes`, `exploration_edges`, `exploration_anchors`), task constraints/activity/sessions/settings, LLM profiles and health, task categories/archives/templates/relations/asset links, tasks and per-task scope/LLM profiles, agents/prompts/variables, MCP servers/tool cache, agent and skill visibility, skill/tool usage, custom tools, conversations and activities, triggers and scheduler state, intercept rules/pending, findings/retests/traffic evidence snapshots/bindings, server logs, side questions, notification channels/events/deliveries, and chat control/transcript/history/context tables.

Migration style is idempotent `CREATE TABLE IF NOT EXISTS` / `ALTER TABLE ... ADD COLUMN IF NOT EXISTS` as required by `AGENTS.md`.

### API surface (selected verified routes)

- Auth: `/api/auth/status`, `/api/auth/init`, `/api/auth/login`, change-password; exempt in `requireAuth` except re-auth check.
- Tasks: lifecycle control (`pause|resume|cancel` in `server/task_control.go`; delete in server handlers), goals, constraints, scope, findings, traffic, workspace file manager, conversations/chat, agents/skills/MCP/tools, LLM profiles/records/settings, notifications, logs/update.
- Streaming: SSE with `text/event-stream` and `Flusher` (`server/server.go:3081-3096`, `:3137-3173`).
- Workspace file manager: `server/workspace.go` confines paths inside `s.m.dir` via `wsResolve`; read limit 2 MiB, upload limit 512 MiB (`server/workspace.go:18-62`).
- Custom tools: DB tools with kinds `command | script | http | shell`; test endpoint executes arbitrary command/script/http/shell on the server (`server/customtool.go:26-176`); process-group timeout logic in `server/procgroup_unix.go` / `_windows.go`.

### Auth and config (verified)

- Single admin password: bcrypt hash stored in `settings` under `auth.password_hash` (`server/auth.go`); password min 8 runes/max 72 bytes.
- JWT: HS256, 7-day TTL, subject `Klen` with legacy `ZEUS` accepted; signing key 32 chars from `jwt.key` outside workspace (`server/auth.go:22-105`).
- Token extraction accepts `Authorization: Bearer`, `klen_token` cookie, or `?token=` query parameter (`server/auth.go:107-121`) — query tokens can leak into logs/history.
- Config: JSON file plus env precedence through `KLEN_*` and silent legacy `ZEUS_*` aliases (`config/config.go:82-172`, `config/llm.go`); no built-in PostgreSQL DSN fallback.

## 4. Agent architecture and delegation (verified)

- **Engine** (`server/engine.go`): event-driven loop. On graph/activity changes (debounced) it wakes the planner; N concurrent workers claim intents. Comment states: “There is no simulation mode — an LLM provider is required.” Worker retries distinguish model errors and route around task LLM runtime errors (`server/engine.go:152-175`).
- **Planner** (`agent/planner.go`): sole intent generator; claims task, reads context, emits up to 4 intents per round with parent/asset/phase lineage; planner delta/prompt design uses watermark so later rounds render delta rather than full history (`agent/planner_delta.go`, tests `agent/planner_delta_test.go`).
- **Worker** (`agent/worker.go`): claims one intent, runs a bounded tool/LLM loop with real tools, records facts/findings. Tool list excludes certain default tools via `defaultToolsExcept` (`agent/worker.go:178-185`).
- **MainAgent** (`agent/mainagent.go`): human chat steering interface with tools such as `observe`, `steer_work`, `add_intent`, `set_goals`, `set_constraints` and default tools (`agent/mainagent.go:103-118`).
- **ChatAgent** (`agent/chat.go`): operator assistant built on Norma `DefaultTools` (Bash/Read/Write/Edit/LS/Glob/Grep) plus visible skills/MCP (`agent/chat.go:23-135`); server chat modules handle admission, queueing, context, compaction, recovery, shutdown (`server/chat_*.go`).
- **Finding/report path:** `report_finding` persistence, evidence tables, auto-retest (`server/finding_autoretest.go`), reporter localizations (`server/reporter_locale.go`, `_zh_hans.go`). A previous transaction-abort bug on asset-backed findings was fixed and pushed as `989024a`.
- **Stagnation/verification:** `agent/stagnation.go` delegates settlement tools through the inner hook chain; `agent/finding_verification.go` validates concrete evidence (JSON markers, HTTP/TCP/network markers, localized labels).
- **Triggers/scheduler** (`server/scheduler.go`): interval, on-finding, on-goal-met, on-task-timeout, on-task-create, on-tool-call triggers; persisted watermarks prevent historical replay; triggered runs queue per-agent.

### Agent tool sets

- Built-in tool seeds (`agent/toolcatalog.go`, `agent/tools_insert.go`): `report_finding`, `goal_met`, `set_goals`, `set_constraints`, `add_hint`, `add_intent`, `expand_digest`, `kill_work`, `prove_goal`, `record_fact`, `steer_work`, plus Norma defaults.
- Host/orchestration/custom tools: `server/orchestration.go` (`hostTools`, `orchestrationTools`), `server/platform_tools.go`, `server/customtool.go`; DB `tools` rows filter/override built-ins; skill-gated MCP servers use deferred schema/unlock in `server/assembly.go`.
- MCP support: stdio/HTTP transport configuration in `mcp_servers`; Python MCP servers under `mcp/` (Shodan, FOFA, Gmail, tunnels, skill search, etc. — verify each server before enabling).

## 5. Skills system (verified)

- Filesystem directories under `skills/<name>/` with `SKILL.md` (and some `EXTRACTION.md`/scripts). Directory count: 232.
- Compared with `/home/eliah/Desktop/klen-upstream` (227 skills): all upstream skills are present; current extras are `ctf-crypto`, `ctf-forensics`, `ctf-privesc-ad`, `ctf-pwn`, `ctf-re`.
- Skills are loaded as a Norma Skill meta-tool for visible agents; skill-gated MCP servers unlock schemas only after the relevant skill is active (`server/assembly.go`).
- Skill search and usage are persisted (`skill_usage`, BM25-style search per project tracker notes); `deploy/specialists.json` and `deploy/taxonomy.json` reference bundled skills with repo-relative paths after path cleanup.
- Content focus is overwhelmingly offensive security/CTF techniques and tooling; there is no bundled full-stack product-generation workflow comparable to Cairn requirements.

## 6. Safety model (verified)

1. **Guard hooks** (`guard/guard.go`): PreToolUse/PostToolUse on tool calls; final allow audit is recorded after intercept/cache checks; blocked calls return through `g.block` with localized message.
2. **Scope policy** (`guard/scope.go`): immutable allowlist built from domains, wildcard domains, IPs, CIDRs, OAST hosts; loopback and configured OAST hosts always allowed while active; `ExtractTargets` extracts targets from structured args/commands and blocks out-of-scope targets. Scope policy refreshes before planner rounds and after scope edits (uncommitted fix set).
3. **Intercept layer** (`intercept/`): rule match, deterministic fastpath for safe read-only inspection, verdict cache (cache key includes localized judge prompt/config), LLM judge with configurable `fail_action` and ask timeout/action, pending human approvals (`intercept_pending`), audit log rows for allow/deny decisions, command cache. Fastpath rejects relative paths when no run dir is present.
4. **Human approval:** `ask` creates pending row and blocks until user decision/timeout/cancel; approvals page + API `/api/intercept/pending/{id}/decide`; timeout default is deny for ask.
5. **CTF flag scanner:** per-guard compiled flag regex (no process-global mutation); discovering a flag records finding and cancels sibling workers while keeping capturing worker alive.

**Limits / risks (verified):**
- Tools (including shell/Bash, Python custom scripts, HTTP custom tools) run as the server OS user in the server process environment — no container, seccomp, namespace, filesystem jail, or capability drop around execution (`grep` for sandbox/container/seccomp/namespace/bubblewrap found no execution sandbox implementation). Process-group cleanup is a reliability fix, not a security boundary.
- LLM judge and scope extraction are heuristic; a prompt-injected or novel tool argument could evade extraction. Fail-action is operator-configurable and defaults may allow on judge failure in some paths (`intercept/intercept.go:327-384`).
- `permission.ModeBypass` is used for agent runs; safety depends on hooks rather than SDK permission prompts.
- Single-user admin model; no RBAC/multi-tenant isolation.
- Query-string JWT accepted for SSE; no rate limiting on auth endpoints observed; CORS sets `Access-Control-Allow-Origin: *` at `server/server.go:4044-4046` for one handler path — review origin policy in deployment.
- Secrets/config: `.env`/`config.json`/keys live outside git but file manager, custom tools, and shell have broad host access; workspace path confinement does not constrain Bash/script tools.

## 7. UI / UX (verified)

Next.js App Router pages (27 under `web/src/app`):

- Auth: `(auth)/login`, `(auth)/setup`.
- Main: dashboard, chat, function pages (`assets`, `commands`, `findings`, `findings/detail`, `llm-records`, `sync`, `tasks`, `tasks/detail`, `traffic`, `workspace`), system pages (`agents`, `agents/detail`, `intercept`, `intercept/approvals`, `intercept/assets`, `llm`, `logs`, `mcp`, `notify`, `settings`, `skills`, `tools`), plus external landing page.
- Sidebar navigation groups with localized titles (`web/src/navigation/sidebar/sidebar-items.ts`), lucide icons, responsive/theme support, graph components, evidence/retest panels, chat context/queue/approval focus, transcript, asset DSL search.
- I18n has en/ko/zh-Hans message catalogs with pinned counts (`web/src/i18n/i18n.test.mjs` 3272, `server/locale_test.go` 2004) and dedicated tests.
- Observations: task detail is split into tabs (overview, assets, graph, coverage, broadcast, intercept, findings, report, retests, sessions); dense security-console UX. Full-stack engineering flows (code editor, preview iframe, build/deploy controls) are absent — workspace page is a generic file editor, no integrated app preview/build pipeline.

## 8. Performance and reliability (verified)

- Provider layer: per-profile rate limiter/shared provider instance (`server/server.go:636`), streaming→non-streaming fallback (`agent/stream_fallback.go`), task LLM routing/fallback, token/USD budget tracker (`agent/budget.go`, `TokenBudgetTracker` with atomics, soft/hard limits), pricing configured per profile (never invented). Budget accounting is once per logical call at outer `streamFallbackProvider`, zero-usage attempts skipped.
- Heavy tool gating (`agent/heavytools.go`): semaphore limits concurrent heavy tools; tokenizer detects nested wrapper/quoted commands and npm packages; nil tools skipped; init/reset mutex-protected.
- Context management: chat/worker compaction, cold digest (`agent/compaction.go`, `agent/tools_digest.go`, `agent/noa.go`), planner delta streaming with byte caps preserving watermark.
- Reliability: process-group wait/kill descendant handling on Unix, Windows goroutine leak fix, auto-retest via background runner, findings scheduler dedup fix parsing trailing JSON instead of substring matching.
- Frontend: large page/component files exist (`tasks/page.tsx`, `chat/page.tsx` etc.), i18n runtime, 14 test files; Node 22.14 environment lacks `node:module.registerHooks` needed by two web tests (environment limitation, not app defect).

## 9. Strengths, weaknesses, and gaps for Cairn

### Strengths to carry forward
- Explicit evidence-backed findings and provenance (activity, traffic snapshots, findings/retests).
- Immutable scope policy + hook-based intercept + pending human approval + audit rows.
- Real planner/worker separation with lineage and durable state.
- Provider resilience: fallback, budget caps, usage ledger, pricing operator-configured.
- Rich skill/MCP loading with skill-gated tool unlocking and custom tools.
- Strong localization discipline across EN/KO/ZH-Hans.

### Weaknesses to avoid or fix in new platform
- No OS/container sandbox for executed commands/scripts; filesystem confinement only for file-manager API.
- No full-stack generation/build/test/deploy lifecycle; no git/build preview/deployment verification.
- Single-admin auth, query token support, broad CORS, no auth rate limit.
- Large monolithic files (`agent/tools.go` ~2080 lines, `server/server.go` >4000 lines) increase change risk.
- Heuristic safety extraction/judge can miss novel tool misuse; fail-open defaults need strict policy.
- No per-action approval for destructive filesystem commands beyond intercept heuristics; no signed deployment/rollback workflow.
- Test environment limitations for some web tests; Docker unavailable in this environment for compose verification.

## 10. Recommendations for Cairn (derived)

1. Build a **real** local-first backend with SQLite (zero external service dependency for MVP), explicit project workspace root with canonical path confinement, and an append-only audit log.
2. Make **provider boundary optional**: when no LLM credentials are configured, run deterministic real generators/scanners; never synthesize agent/model output or pretend deployment succeeded.
3. Implement **bounded orchestration**: persisted task DAG, per-run step/token/call budgets, retry caps, cancellation; no unbounded loops.
4. Make **sandboxing and approvals first-class**: no `shell=True`, subprocess timeout/stdout caps, workspace confinement; sensitive actions (publish/deploy, delete, arbitrary command) require recorded human approval.
5. Provide **real full-stack generation + audit + local deployment verification**: scaffold actual files, scan actual outputs with file/line evidence, publish versioned artifact only after real verification (HTTP check/checksums), mark status accurately.
6. Keep **UI honest**: show actual API data, empty states, errors, audit records; no placeholder metrics or fake progress.
7. Maintain EN/KO/ZH-Hans UI strings from the start (new platform has its own catalogs; no legacy Klen brand leakage).
