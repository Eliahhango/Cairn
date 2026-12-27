# Existing Architecture, Agents, Skills, and UI Reference

This document records the verified architecture of Klen as a reference model. Cairn is independent and does **not** import or modify Klen source.

## 1. Runtime topology

```
Browser (Next.js embedded static UI)
        | Bearer JWT / SSE / REST
        v
Go HTTP server (net/http mux, middleware: locale -> CORS -> JWT)
        |-- PostgreSQL 16 (schema.sql, 56 tables, idempotent migrations)
        |-- Agent Engine: Planner loop + N Worker goroutines
        |     |-- Norma LLM providers (OpenAI/Anthropic/Ollama-compatible)
        |     |-- ToolSet: Norma defaults + host/orchestration + custom + MCP
        |     |-- Guard PreToolUse/PostToolUse -> Intercept (rules/fastpath/cache/judge/pending)
        |-- MITM capture proxy / traffic evidence / OAST integration
        |-- Scheduler (interval/finding/goal/timeout/task-create/tool-call triggers)
        |-- Skills filesystem (232 SKILL.md dirs) + Python MCP servers + tools/
        |-- Workspace file manager confined to work dir
        `-- Reporter/finding/retest workflow
```

## 2. Request and streaming flow

1. Auth middleware validates JWT from header/cookie/query; `/api/auth/*` and `/api/health` exempt (`server/auth.go:115-133`).
2. REST handlers decode JSON, call DB stores, emit JSON; locale middleware resolves response language.
3. SSE endpoints set `text/event-stream` and flush JSON `data:` frames (`server/server.go:3081-3096`, `:3137-3173`).
4. Chat/task execution uses background goroutines started through `s.goBackground` for lifecycle-safe shutdown; chat admission/queue controls serialize runs (chat_control_* tables).

## 3. Agent ecosystem

| Agent | Role | Tools / behavior | Verified location |
|---|---|---|---|
| Planner | Sole intent generator; reads task/asset/graph state; emits ≤4 intents per round with lineage | Planner tools incl. `add_hint`, `add_intent`, `set_goals`, `set_constraints`, `record_fact`, `prove_goal`, `steer_work`, `kill_work`; delta rendering after first round | `agent/planner.go`, `agent/planner_delta.go` |
| Worker | Claims one intent, executes real tool loop, writes facts/findings | Norma defaults minus restricted set + orchestration/finding tools; heavy-tool semaphore; compaction | `agent/worker.go`, `agent/heavytools.go` |
| MainAgent | Human chat steering of a running task | `observe`, `steer_work`, `add_intent`, `set_goals`, `set_constraints`, defaults | `agent/mainagent.go` |
| ChatAgent | Operator assistant | Norma defaults + visible skills/MCP + DB tool overrides; compaction/context | `agent/chat.go`, `server/chat_*.go` |
| Reporter | Triggered by `report_finding`; maintains finding reports with evidence version | `get_finding_traffic`, `update_finding_report`, traffic verification/binding | `server/reporter_*.go`, `agent/finding_*.go` |
| Retester | Auto-retests findings and records results | `server/finding_autoretest.go`, `db` retest tables |

**Delegation contract:** users steer goals/constraints/hints through MainAgent; planner converts state into intents; workers execute and feed back facts/findings; engine wakes planner on graph/activity change (debounced). Scope policy is passed to every worker/planner and refreshed on scope edits.

## 4. Tools and skills

- **Norma defaults:** Bash, Read, Write, Edit, MultiEdit, LS, Glob, Grep.
- **Custom DB tools:** kinds command/script/http/shell; command renders template + reuses Bash; script writes temp Python file, JSON stdin + `TOOL_*` env; http makes proxied requests; shell is a Bash description hint. Test endpoint executes before save.
- **MCP:** DB-configured stdio/HTTP servers; visible/gated visibility per agent; tool names `mcp__<server>__<tool>`; deferred schemas unlock after skill activation.
- **Skills:** `skills/<name>/SKILL.md` (232 bundled). Loaded into Norma Skill meta-tool. Skill usage tracked. Extra CTF skills vs upstream: ctf-crypto, ctf-forensics, ctf-privesc-ad, ctf-pwn, ctf-re.
- **Language support:** EN/KO/ZH-Hans server locale registrations and frontend message catalogs with count regressions tests.

## 5. Safety architecture

PreToolUse chain order (from code):
1. Guard scope/target extraction (`guard/scope.go`).
2. Intercept rule match/fastpath/cache (`intercept/intercept.go`, `fastpath.go`, `cache.go`).
3. LLM judge fallback with review context; `allow|deny|ask`; `ask` creates pending row and waits; cache stores allow/deny.
4. Audit record to `intercept_pending` (already-decided row) or pending table; returns block message to model on denial.
5. PostToolUse evidence/flag checks.

CTF mode compiles per-guard flag regex and scans tool outputs; on flag discovery records finding, notifies, cancels siblings.

## 6. Frontend information architecture

- Auth shell: login/setup with theme and locale support.
- Main shell: grouped sidebar (operations, security, system) with localized labels.
- Task detail tabs: overview, assets, graph, coverage, broadcast, intercept, findings, report, retests, sessions.
- Chat workspace: conversation sidebar, message transcript, context/queue/approval panels, agent mentions, attachments, SSE streaming.
- Findings/traffic: filters, retest panel, traffic evidence viewer, approval focus, asset DSL search.
- System: agents, skills, MCP servers, tools, LLM profiles, intercept rules/approvals/assets, notifications, logs, settings.
- State: Zustand stores + custom API client (`web/src/lib/api.ts`), zod validation, Tailwind 4 + UI kit components, lucide icons.
- Landing page: standalone HTML/CSS/JS separate from backend.

## 7. Deployment and operations

- `Dockerfile`: Node 22 frontend build → Go build; binary serves embedded webassets.
- `docker-compose.yml`: postgres, klen, oast, ollama; overrides for CTF/bench.
- Runtime artifacts: `config.json`, `jwt.key`, `data/`, binary in repo root (gitignored); repo-local PG socket at `data/pg-run` port 55432 in current dev environment.
- CI: `.github/workflows/ci.yml` + `e2e.yml`; branch policy check; adapter e2e with PG service; Node/Go checks. Docker/config compose check could not be run here because `docker` is not installed.
