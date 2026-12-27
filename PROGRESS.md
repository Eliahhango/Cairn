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
