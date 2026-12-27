# Source Evidence Index (Existing Klen System)

All references are in `/home/eliah/Desktop/zeus-main` unless noted. Lines verified during this audit; line numbers may shift after future edits.

## Runtime and backend
- Go module: `go.mod` (`github.com/Eliahhango/Klen`; Go 1.26.x).
- API middleware chain: `server/server.go:1020-1026` — `/api/*` via `withLocale(cors(s.requireAuth(mux)))`; embedded UI at `/`.
- Auth: `server/auth.go:22-105` (constants, bcrypt hash key, JWT key creation 0600 outside workspace, 7-day HS256 JWT `Klen`); `:107-121` token extractor header/cookie/query; `:115-133` `requireAuth` exemptions `/api/auth/*`, `/api/health`; `:135-205` auth status/init handlers.
- Config prefix precedence: `config/config.go:82-172` (`KLEN_*` with silent legacy alias; no PG DSN fallback); `config/llm.go:25-69` local-LLM-only policy env.
- SSE: `server/server.go:3081-3096` and `:3137-3173`.
- CORS header path: `server/server.go:4044-4046`.
- Workspace confinement: `server/workspace.go:18-62` limits 2 MiB read / 512 MiB upload and `wsResolve`.
- Custom tool kinds/execution: `server/customtool.go:26-176` (`command|script|http|shell`, test executes arbitrary command/script/http/shell); `:254-300` shell hints vs callable tools; `:350-520` command/script/http executors, proxy transport, shell quoting.
- Process groups: `server/procgroup_unix.go`, `server/procgroup_windows.go`, regression `server/procgroup_unix_test.go`.
- Task control: `server/task_control.go:97-147`, `:183-258` (`pause|resume|cancel`).
- Scheduler triggers: `server/scheduler.go:16-20`, `:119-134` interval/finding/goal/timeout/task-create/tool-call dispatch; watermarks `:152-344`.

## Schema
- `db/schema.sql`: 56 `CREATE TABLE IF NOT EXISTS` tables (companies/assets/company_scope/explorations/exploration_nodes/edges/anchors/task_constraints/activity/main_sessions/settings/llm_profiles/llm_profile_health/task_categories/tasks/task_archives/task_templates/task_relations/task_asset_links/task_llm_profiles/task_scope/agents/agent_prompts/agent_prompt_vars/mcp_servers/mcp_tools_cache/agent_visibility/agent_skill_visibility/skill_usage/tool_usage/tools/conversations/conversation_activities/agent_triggers/scheduler_state/intercept_rules/intercept_pending/findings/finding_retests/traffic_evidence_snapshots/finding_traffic_bindings/server_logs/side_question_sessions/side_question_requests/asset_intercept_rules/task_intercept_rules/notification_channels/notification_events/notification_deliveries/chat_control_gates/chat_control_sessions/chat_control_inputs/chat_control_runs/chat_transcript_revisions/chat_history_changes/chat_context_changes).

## Agents
- Engine lifecycle and no-simulation comment: `server/engine.go:152-175`.
- Planner: `agent/planner.go`; delta/watermark: `agent/planner_delta.go`, tests `agent/planner_delta_test.go`.
- Worker defaults restriction: `agent/worker.go:178-185`.
- MainAgent: `agent/mainagent.go:21-118` (recorded tools/steer work/default tool composition).
- ChatAgent: `agent/chat.go:23-135` (Norma DefaultTools Bash/Read/Write/Edit/LS/Glob/Grep + visible skills/MCP/DB overrides).
- Budget tracker: `agent/budget.go:18-45` (atomic totals, token/USD budgets, operator pricing only).
- Stagnation: `agent/stagnation.go`; verification: `agent/finding_verification.go`; heavy tool gating: `agent/heavytools.go`.
- Built-in tool seeds: `agent/tools_insert.go`, `agent/toolcatalog.go` (`report_finding`, `goal_met`, `set_goals`, `set_constraints`, `add_hint`, `add_intent`, `expand_digest`, `kill_work`, `prove_goal`, `record_fact`, `steer_work`).
- Tool assembly / skill-gated MCP: `server/assembly.go` (incl. `wireAgentAugment` per project docs), `server/orchestration.go:43-139` (`hostTools`, `orchestrationTools`), `server/platform_tools.go`.
- Reporter localization: `server/reporter_locale.go`, `server/reporter_zh_hans.go`.

## Guard / intercept
- Guard hooks: `guard/guard.go` (`PreToolUse`/`PostToolUse`, block path, audit after intercept/cache).
- Scope policy: `guard/scope.go:22-180` (immutable allowlist; wildcard/domain/IP/CIDR/OAST; loopback/OAST exceptions; `Enforce` fail-closed; localized violation message).
- Intercept: `intercept/intercept.go:5-9` decision semantics allow/deny/ask; `:131-176` interceptor; `:296-343` Decision/JudgeConfig; `:349-432` judge config parsing/defaults (fail action default allow in `defaultJudgeFailAction`);
  `:474-558` judge; `:576-602` rule match; `:635-737` audit log/pending ask/wait/timeout; `:739` decide.
- Fastpath/cache: `intercept/fastpath.go:19-339`; `intercept/cache.go:20-170`; `intercept/prompt.go`, `intercept/review_context.go`, `intercept/trace.go`.

## Skills and frontend
- 232 skill directories, each `skills/<name>/SKILL.md` (e.g. `skills/browser-automation/SKILL.md`, `skills/ctf-pwn/SKILL.md`).
- Upgrade vs upstream `/home/eliah/Desktop/klen-upstream` (227): extras `ctf-crypto`, `ctf-forensics`, `ctf-privesc-ad`, `ctf-pwn`, `ctf-re`.
- Frontend pages: 27 `web/src/app/**/page.tsx` listed in audit.
- Sidebar: `web/src/navigation/sidebar/sidebar-items.ts`.
- API client: `web/src/lib/api.ts`; app config `web/src/config/app-config.ts`.
- i18n: `web/src/i18n/messages/interface.ts`, `providers.ts`; test `web/src/i18n/i18n.test.mjs` count 3272; backend pin `server/locale_test.go` 2004.

## Deployment / CI / docs
- `Dockerfile` multi-stage Node→Go; `docker-compose.yml` services postgres/klen/oast/ollama; overrides `docker-compose.override.yml`, `.ctf.yml`, `.bench.yml`.
- `.github/workflows/ci.yml` (branch policy, adapter e2e with Postgres 16 service), `.github/workflows/e2e.yml`.
- Product/design docs: `DESIGN.md`, `PRODUCT.md`, `README.md`, `CONTRIBUTING.md`, `AGENTS.md`, `docs/VERIFICATION.md`, `docs/llm-providers.md`, `docs/traffic-evidence.md`.
- Test counts verified: 278 Go `_test.go` files (excluding `third_party`), 14 web `.test.mjs`.

## Checks and limitations recorded during audit
- Docker CLI is not installed in this environment, so `docker compose config -q` could not be executed during audit.
- Node 22.14 in this environment lacks `node:module.registerHooks`, so `company-scope.test.mjs` and `mock-judge-usage.test.mjs` could not run.
- Live Klen proxy/task changes from earlier work remain in the working tree; this audit did not revert or commit them.
