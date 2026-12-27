"use client";

import { useCallback, useEffect, useMemo, useState } from "react";

const TOKEN_KEY = "cairn.token";

async function api(path, { method = "GET", token = "", body } = {}) {
  const headers = {};
  if (body !== undefined) headers["Content-Type"] = "application/json";
  if (token) headers.Authorization = `Bearer ${token}`;
  const res = await fetch(path, {
    method,
    headers,
    body: body === undefined ? undefined : JSON.stringify(body),
  });
  let data = null;
  try {
    data = await res.json();
  } catch {
    data = null;
  }
  if (!res.ok) {
    const msg = data && data.error ? data.error : `Request failed (HTTP ${res.status})`;
    const err = new Error(msg);
    err.status = res.status;
    err.data = data;
    throw err;
  }
  return data;
}

function fmtTime(v) {
  if (!v) return "—";
  const d = new Date(v);
  return Number.isNaN(d.getTime()) ? v : d.toLocaleString();
}

function Badge({ children, tone = "" }) {
  return <span className={`badge ${tone}`}>{children}</span>;
}

export default function Home() {
  const [booting, setBooting] = useState(true);
  const [initialized, setInitialized] = useState(true);
  const [token, setToken] = useState("");
  const [password, setPassword] = useState("");
  const [confirm, setConfirm] = useState("");
  const [authError, setAuthError] = useState("");
  const [authBusy, setAuthBusy] = useState(false);

  const [tab, setTab] = useState("projects");
  const [projects, setProjects] = useState([]);
  const [selectedId, setSelectedId] = useState(null);
  const [detail, setDetail] = useState(null);
  const [approvals, setApprovals] = useState([]);
  const [auditEntries, setAuditEntries] = useState([]);
  const [providerInfo, setProviderInfo] = useState(null);
  const [providerResult, setProviderResult] = useState(null);
  const [error, setError] = useState("");
  const [notice, setNotice] = useState("");
  const [busy, setBusy] = useState("");
  const [createForm, setCreateForm] = useState({
    slug: "",
    name: "",
    description: "",
    template: "landing",
  });
  const [decisionNotes, setDecisionNotes] = useState({});

  const logoutLocal = useCallback(async () => {
    try {
      await api("/api/auth/logout", { method: "POST", body: {} });
    } catch {
      // best effort cookie clear
    }
    localStorage.removeItem(TOKEN_KEY);
    setToken("");
    setDetail(null);
    setSelectedId(null);
    setProjects([]);
    setApprovals([]);
    setAuditEntries([]);
    setProviderInfo(null);
    setProviderResult(null);
    setError("");
    setNotice("");
    setTab("projects");
  }, []);

  const handleApiError = useCallback(
    async (err) => {
      if (err && err.status === 401) {
        await logoutLocal();
        setAuthError("Session expired. Please sign in again.");
        return;
      }
      setError(err.message || "Request failed");
    },
    [logoutLocal],
  );

  const refreshProjects = useCallback(
    async (tok = token) => {
      if (!tok) return;
      const data = await api("/api/projects", { token: tok });
      setProjects(data.projects || []);
    },
    [token],
  );

  const refreshDetail = useCallback(
    async (id, tok = token) => {
      if (!tok || !id) return;
      const data = await api(`/api/projects/${id}`, { token: tok });
      setDetail(data);
    },
    [token],
  );

  const refreshApprovals = useCallback(
    async (tok = token) => {
      if (!tok) return;
      const data = await api("/api/approvals", { token: tok });
      setApprovals(data.approvals || []);
    },
    [token],
  );

  const refreshAudit = useCallback(
    async (tok = token) => {
      if (!tok) return;
      const data = await api("/api/audit-log?limit=200", { token: tok });
      setAuditEntries(data.entries || []);
    },
    [token],
  );

  const refreshProvider = useCallback(
    async (tok = token) => {
      if (!tok) return;
      const data = await api("/api/provider/status", { token: tok });
      setProviderInfo(data);
    },
    [token],
  );

  const loadWorkspaceData = useCallback(
    async (tok) => {
      await Promise.all([
        refreshProjects(tok),
        refreshApprovals(tok),
        refreshAudit(tok),
        refreshProvider(tok),
      ]);
    },
    [refreshProjects, refreshApprovals, refreshAudit, refreshProvider],
  );

  useEffect(() => {
    let cancelled = false;
    (async () => {
      try {
        const st = await api("/api/auth/status");
        if (cancelled) return;
        setInitialized(Boolean(st.initialized));
        const stored = localStorage.getItem(TOKEN_KEY) || "";
        if (stored) {
          try {
            await loadWorkspaceData(stored);
            if (!cancelled) setToken(stored);
          } catch {
            localStorage.removeItem(TOKEN_KEY);
          }
        }
      } catch (e) {
        if (!cancelled) setAuthError(e.message);
      } finally {
        if (!cancelled) setBooting(false);
      }
    })();
    return () => {
      cancelled = true;
    };
  }, [loadWorkspaceData]);

  async function submitAuth(e) {
    e.preventDefault();
    setAuthError("");
    setAuthBusy(true);
    try {
      if (!initialized) {
        if (password.length < 8) throw new Error("Password must contain at least 8 characters.");
        if (password !== confirm) throw new Error("Passwords do not match.");
        await api("/api/auth/init", { method: "POST", body: { password } });
        setInitialized(true);
      }
      const data = await api("/api/auth/login", { method: "POST", body: { password } });
      localStorage.setItem(TOKEN_KEY, data.token);
      setToken(data.token);
      setPassword("");
      setConfirm("");
      await loadWorkspaceData(data.token);
    } catch (e2) {
      setAuthError(e2.message);
    } finally {
      setAuthBusy(false);
    }
  }

  async function runAction(label, fn) {
    setBusy(label);
    setError("");
    setNotice("");
    try {
      await fn();
    } catch (e) {
      await handleApiError(e);
    } finally {
      setBusy("");
    }
  }

  async function createProject(e) {
    e.preventDefault();
    await runAction("create", async () => {
      const data = await api("/api/projects", { method: "POST", token, body: createForm });
      setNotice(`Created project ${data.project.name}.`);
      setCreateForm({ slug: "", name: "", description: "", template: "landing" });
      await Promise.all([refreshProjects(), refreshAudit()]);
      setSelectedId(data.project.id);
      await refreshDetail(data.project.id);
    });
  }

  async function openProject(id) {
    setSelectedId(id);
    setError("");
    setNotice("");
    setBusy("open");
    try {
      await refreshDetail(id);
    } catch (e) {
      await handleApiError(e);
    } finally {
      setBusy("");
    }
  }

  async function projectAction(id, action, label) {
    await runAction(label, async () => {
      if (action === "generate") {
        const data = await api(`/api/projects/${id}/generate`, { method: "POST", token, body: {} });
        setNotice(`Generated ${data.files.length} files.`);
      } else if (action === "audit") {
        const data = await api(`/api/projects/${id}/audit`, { method: "POST", token, body: {} });
        setNotice(`Audited ${data.files_scanned} files: ${data.findings.length} finding(s).`);
      } else if (action === "run") {
        const data = await api(`/api/projects/${id}/run`, { method: "POST", token, body: {} });
        setNotice(
          `Run #${data.run.id} reached ${data.run.status}. Approval #${data.approval.id} is required before publish.`,
        );
      } else if (action === "delete-request") {
        const data = await api(`/api/projects/${id}/delete-request`, { method: "POST", token, body: {} });
        setNotice(`Delete approval #${data.approval.id} created. Approve it in the Approvals tab.`);
      }
      await Promise.all([refreshDetail(id), refreshProjects(), refreshApprovals(), refreshAudit()]);
    });
  }

  async function decide(approval, approve) {
    const note = decisionNotes[approval.id] || "";
    await runAction(`decide-${approval.id}`, async () => {
      await api(`/api/approvals/${approval.id}/decide`, {
        method: "POST",
        token,
        body: { approve, note },
      });
      setNotice(`Approval #${approval.id} ${approve ? "approved" : "rejected"}.`);
      setDecisionNotes((prev) => ({ ...prev, [approval.id]: "" }));
      await Promise.all([
        refreshApprovals(),
        refreshProjects(),
        refreshAudit(),
        approval.project_id ? refreshDetail(approval.project_id).catch(() => {}) : Promise.resolve(),
      ]);
    });
  }

  async function testProvider() {
    await runAction("provider", async () => {
      setProviderResult(null);
      try {
        const data = await api("/api/provider/test", { method: "POST", token, body: {} });
        setProviderResult({ ok: true, data });
        setNotice("Provider responded with real output.");
      } catch (e) {
        if (e.status === 401) {
          await handleApiError(e);
          return;
        }
        setProviderResult({ ok: false, error: e.message });
      }
      await refreshProvider();
      await refreshAudit();
    });
  }

  const pendingApprovals = useMemo(
    () => approvals.filter((a) => a.status === "pending"),
    [approvals],
  );

  if (booting) {
    return (
      <main className="auth-wrap">
        <div className="auth-card">
          <div className="brand">
            CAIRN<span>.</span>
          </div>
          <p className="muted">Checking server state…</p>
        </div>
      </main>
    );
  }

  if (!token) {
    return (
      <main className="auth-wrap">
        <form className="auth-card stack" onSubmit={submitAuth}>
          <div>
            <div className="brand">
              CAIRN<span>.</span>
            </div>
            <p className="muted small">
              Generate full-stack projects, audit real source files, and publish only after human approval.
            </p>
          </div>
          {authError ? <div className="alert error">{authError}</div> : null}
          <div>
            <label htmlFor="password">Admin password</label>
            <input
              id="password"
              type="password"
              autoComplete={initialized ? "current-password" : "new-password"}
              value={password}
              onChange={(e) => setPassword(e.target.value)}
              required
            />
          </div>
          {!initialized ? (
            <div>
              <label htmlFor="confirm">Confirm password</label>
              <input
                id="confirm"
                type="password"
                autoComplete="new-password"
                value={confirm}
                onChange={(e) => setConfirm(e.target.value)}
                required
              />
            </div>
          ) : null}
          <button type="submit" disabled={authBusy}>
            {authBusy ? "Working…" : initialized ? "Sign in" : "Set password & sign in"}
          </button>
          <p className="muted small">
            {initialized
              ? "First-run setup is complete. Enter the admin password."
              : "No password has been configured yet. Choose an 8+ character admin password."}
          </p>
        </form>
      </main>
    );
  }

  return (
    <main className="shell">
      <header className="topbar">
        <div>
          <div className="brand">
            CAIRN<span>.</span>
          </div>
          <div className="muted small">Build · audit · approve · verify</div>
        </div>
        <div className="row">
          <Badge tone="ok">self-hosted</Badge>
          <button className="secondary" onClick={logoutLocal}>
            Sign out
          </button>
        </div>
      </header>

      <nav className="tabs">
        {[
          ["projects", "Projects"],
          ["approvals", `Approvals${pendingApprovals.length ? ` (${pendingApprovals.length})` : ""}`],
          ["audit", "Audit log"],
          ["provider", "Provider"],
        ].map(([key, label]) => (
          <button
            key={key}
            className={tab === key ? "active" : ""}
            onClick={() => setTab(key)}
          >
            {label}
          </button>
        ))}
      </nav>

      {error ? <div className="alert error">{error}</div> : null}
      {notice ? <div className="alert ok">{notice}</div> : null}

      {tab === "projects" && !selectedId ? (
        <div className="grid">
          <section className="card">
            <h2 className="section-title">New project</h2>
            <form className="stack" onSubmit={createProject}>
              <div className="grid two">
                <div>
                  <label htmlFor="slug">Slug (workspace folder)</label>
                  <input
                    id="slug"
                    placeholder="my-site"
                    value={createForm.slug}
                    onChange={(e) => setCreateForm({ ...createForm, slug: e.target.value })}
                    required
                  />
                </div>
                <div>
                  <label htmlFor="name">Name</label>
                  <input
                    id="name"
                    placeholder="My Site"
                    value={createForm.name}
                    onChange={(e) => setCreateForm({ ...createForm, name: e.target.value })}
                    required
                  />
                </div>
                <div>
                  <label htmlFor="template">Template</label>
                  <select
                    id="template"
                    value={createForm.template}
                    onChange={(e) => setCreateForm({ ...createForm, template: e.target.value })}
                  >
                    <option value="landing">landing — static site</option>
                    <option value="webapp">webapp — task list app</option>
                    <option value="fullstack">fullstack — Go API + static UI</option>
                  </select>
                </div>
                <div>
                  <label htmlFor="description">Description</label>
                  <input
                    id="description"
                    placeholder="Optional short description"
                    value={createForm.description}
                    onChange={(e) => setCreateForm({ ...createForm, description: e.target.value })}
                  />
                </div>
              </div>
              <div>
                <button type="submit" disabled={busy === "create"}>
                  {busy === "create" ? "Creating…" : "Create project"}
                </button>
              </div>
            </form>
          </section>

          <section>
            <div className="row between" style={{ marginBottom: "0.6rem" }}>
              <h2 className="section-title" style={{ margin: 0 }}>
                Projects
              </h2>
              <span className="muted small">{projects.length} project(s)</span>
            </div>
            {projects.length === 0 ? (
              <div className="card muted">No projects yet. Create one above to generate real files.</div>
            ) : (
              <div className="grid two">
                {projects.map((p) => (
                  <article
                    key={p.id}
                    className="card project-card"
                    onClick={() => openProject(p.id)}
                  >
                    <div className="row between">
                      <strong>{p.name}</strong>
                      <Badge>{p.status}</Badge>
                    </div>
                    <div className="muted small">
                      {p.slug} · {p.template}
                    </div>
                    {p.description ? <p className="small">{p.description}</p> : null}
                    <div className="muted small">Created {fmtTime(p.created_at)}</div>
                  </article>
                ))}
              </div>
            )}
          </section>
        </div>
      ) : null}

      {tab === "projects" && selectedId ? (
        <div className="stack">
          <div className="row between">
            <button className="secondary" onClick={() => { setSelectedId(null); setDetail(null); refreshProjects(); }}>
              ← Back to projects
            </button>
            <button
              className="secondary"
              onClick={() => runAction("refresh", async () => {
                await refreshDetail(selectedId);
                await refreshProjects();
              })}
            >
              Refresh
            </button>
          </div>
          {!detail ? (
            <div className="card muted">Loading project…</div>
          ) : (
            <>
              <section className="card stack">
                <div className="row between">
                  <div>
                    <h2 style={{ margin: 0 }}>{detail.project.name}</h2>
                    <div className="muted small">
                      slug: <code>{detail.project.slug}</code> · template:{" "}
                      <code>{detail.project.template}</code>
                    </div>
                  </div>
                  <Badge tone={detail.project.status === "published" ? "ok" : ""}>
                    {detail.project.status}
                  </Badge>
                </div>
                <div className="actions">
                  <button className="secondary" disabled={Boolean(busy)} onClick={() => projectAction(selectedId, "generate", "generate")}>
                    {busy === "generate" ? "Generating…" : "Generate files"}
                  </button>
                  <button className="secondary" disabled={Boolean(busy)} onClick={() => projectAction(selectedId, "audit", "audit")}>
                    {busy === "audit" ? "Auditing…" : "Run static audit"}
                  </button>
                  <button disabled={Boolean(busy)} onClick={() => projectAction(selectedId, "run", "run")}>
                    {busy === "run" ? "Running pipeline…" : "Run pipeline (approval-gated publish)"}
                  </button>
                  <button className="danger" disabled={Boolean(busy)} onClick={() => projectAction(selectedId, "delete-request", "delete")}>
                    Request delete…
                  </button>
                </div>
                <p className="muted small">
                  Publishing never happens automatically. A pipeline run stops at a pending approval; only an explicit
                  approval copies and verifies the deployment artifact.
                </p>
              </section>

              <div className="grid two">
                <section className="card">
                  <h3 className="section-title">Workspace files ({detail.files.length})</h3>
                  {detail.files.length === 0 ? (
                    <p className="muted small">No files yet. Run generate.</p>
                  ) : (
                    <ul className="list">
                      {detail.files.map((f) => (
                        <li key={f}>
                          <code>{f}</code>
                        </li>
                      ))}
                    </ul>
                  )}
                </section>

                <section className="card">
                  <h3 className="section-title">Runs ({detail.runs.length})</h3>
                  {detail.runs.length === 0 ? (
                    <p className="muted small">No pipeline runs yet.</p>
                  ) : (
                    <ul className="list">
                      {detail.runs.map((r) => (
                        <li key={r.id}>
                          <div className="row between">
                            <strong>Run #{r.id}</strong>
                            <Badge tone={r.status === "completed" ? "ok" : r.status === "failed" || r.status === "rejected" ? "fail" : ""}>
                              {r.status}
                            </Badge>
                          </div>
                          <div className="muted small">
                            steps {r.steps_used}/{r.max_steps}
                            {r.approval_id ? ` · approval #${r.approval_id}` : ""}
                            {r.artifact_path ? ` · artifact ${r.artifact_path}` : ""}
                          </div>
                          {r.error ? <div className="small" style={{ color: "var(--danger)" }}>{r.error}</div> : null}
                        </li>
                      ))}
                    </ul>
                  )}
                </section>
              </div>

              <section className="card">
                <h3 className="section-title">Findings ({detail.findings.length})</h3>
                {detail.findings.length === 0 ? (
                  <p className="muted small">No findings recorded. Run the audit to scan actual workspace files.</p>
                ) : (
                  <div style={{ overflowX: "auto" }}>
                    <table>
                      <thead>
                        <tr>
                          <th>Severity</th>
                          <th>Rule</th>
                          <th>Location</th>
                          <th>Evidence / recommendation</th>
                        </tr>
                      </thead>
                      <tbody>
                        {detail.findings.map((f) => (
                          <tr key={f.id}>
                            <td>
                              <Badge tone={f.severity}>{f.severity}</Badge>
                            </td>
                            <td>
                              <div>{f.title}</div>
                              <code className="muted">{f.rule_id}</code>
                            </td>
                            <td>
                              <code>
                                {f.path}:{f.line}
                              </code>
                            </td>
                            <td>
                              <code>{f.excerpt}</code>
                              <div className="muted small">{f.recommendation}</div>
                            </td>
                          </tr>
                        ))}
                      </tbody>
                    </table>
                  </div>
                )}
              </section>

              <section className="card">
                <h3 className="section-title">Artifacts ({detail.artifacts.length})</h3>
                {detail.artifacts.length === 0 ? (
                  <p className="muted small">No verified deployment artifact yet. Approve a publish pipeline run.</p>
                ) : (
                  <div style={{ overflowX: "auto" }}>
                    <table>
                      <thead>
                        <tr>
                          <th>Version</th>
                          <th>Verified</th>
                          <th>Path</th>
                          <th>Files / size</th>
                          <th>SHA-256</th>
                        </tr>
                      </thead>
                      <tbody>
                        {detail.artifacts.map((a) => (
                          <tr key={a.id}>
                            <td>v{a.version}</td>
                            <td>
                              <Badge tone={a.verified ? "ok" : "fail"}>{a.verified ? "verified" : "unverified"}</Badge>
                            </td>
                            <td>
                              <code>{a.path}</code>
                            </td>
                            <td>
                              {a.file_count} files · {a.size_bytes} B
                            </td>
                            <td>
                              <code title={a.sha256}>{a.sha256.slice(0, 16)}…</code>
                            </td>
                          </tr>
                        ))}
                      </tbody>
                    </table>
                  </div>
                )}
              </section>
            </>
          )}
        </div>
      ) : null}

      {tab === "approvals" ? (
        <section className="card">
          <div className="row between" style={{ marginBottom: "0.6rem" }}>
            <h2 className="section-title" style={{ margin: 0 }}>
              Human approvals
            </h2>
            <button className="secondary" onClick={() => runAction("refresh-approvals", () => refreshApprovals())}>
              Refresh
            </button>
          </div>
          {approvals.length === 0 ? (
            <p className="muted small">No approval requests recorded yet.</p>
          ) : (
            <div className="stack">
              {approvals.map((a) => (
                <article key={a.id} className="card" style={{ background: "var(--panel-2)" }}>
                  <div className="row between">
                    <strong>
                      Approval #{a.id} · {a.action} · project #{a.project_id}
                    </strong>
                    <Badge tone={a.status === "approved" ? "ok" : a.status === "rejected" ? "fail" : "medium"}>
                      {a.status}
                    </Badge>
                  </div>
                  <div className="muted small">
                    run #{a.run_id} · requested {fmtTime(a.requested_at)}
                    {a.decided_at ? ` · decided ${fmtTime(a.decided_at)}` : ""}
                  </div>
                  <pre>{a.payload}</pre>
                  {a.note ? <div className="small">Note: {a.note}</div> : null}
                  {a.status === "pending" ? (
                    <div className="stack" style={{ marginTop: "0.7rem" }}>
                      <div>
                        <label htmlFor={`note-${a.id}`}>Decision note</label>
                        <input
                          id={`note-${a.id}`}
                          placeholder="Optional reason recorded in the audit log"
                          value={decisionNotes[a.id] || ""}
                          onChange={(e) =>
                            setDecisionNotes((prev) => ({ ...prev, [a.id]: e.target.value }))
                          }
                        />
                      </div>
                      <div className="actions">
                        <button
                          className="ok"
                          disabled={Boolean(busy)}
                          onClick={() => decide(a, true)}
                        >
                          Approve & execute
                        </button>
                        <button
                          className="danger"
                          disabled={Boolean(busy)}
                          onClick={() => decide(a, false)}
                        >
                          Reject
                        </button>
                      </div>
                    </div>
                  ) : null}
                </article>
              ))}
            </div>
          )}
        </section>
      ) : null}

      {tab === "audit" ? (
        <section className="card">
          <div className="row between" style={{ marginBottom: "0.6rem" }}>
            <h2 className="section-title" style={{ margin: 0 }}>
              Append-only audit log
            </h2>
            <button className="secondary" onClick={() => runAction("refresh-audit", () => refreshAudit())}>
              Refresh
            </button>
          </div>
          {auditEntries.length === 0 ? (
            <p className="muted small">No audit entries yet.</p>
          ) : (
            <div style={{ overflowX: "auto" }}>
              <table>
                <thead>
                  <tr>
                    <th>Time</th>
                    <th>Actor</th>
                    <th>Action</th>
                    <th>Target</th>
                    <th>Detail</th>
                    <th>Hash</th>
                  </tr>
                </thead>
                <tbody>
                  {auditEntries.map((e2) => (
                    <tr key={e2.id}>
                      <td className="small">{fmtTime(e2.ts)}</td>
                      <td>{e2.actor}</td>
                      <td>
                        <code>{e2.action}</code>
                      </td>
                      <td className="small">{e2.target}</td>
                      <td>
                        <code className="small">{JSON.stringify(e2.detail)}</code>
                      </td>
                      <td>
                        <code className="small" title={e2.hash}>
                          {String(e2.hash).slice(0, 10)}…
                        </code>
                      </td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
          )}
        </section>
      ) : null}

      {tab === "provider" ? (
        <div className="grid two">
          <section className="card stack">
            <h2 className="section-title" style={{ margin: 0 }}>
              Optional LLM provider
            </h2>
            {providerInfo ? (
              <dl className="kv">
                <dt>Configured</dt>
                <dd>
                  <Badge tone={providerInfo.provider.configured ? "ok" : ""}>
                    {providerInfo.provider.configured ? "yes" : "no"}
                  </Badge>
                </dd>
                <dt>Provider</dt>
                <dd>{providerInfo.provider.provider}</dd>
                <dt>Model</dt>
                <dd>{providerInfo.provider.model || "—"}</dd>
                <dt>Base URL</dt>
                <dd>{providerInfo.provider.base_url || "—"}</dd>
                <dt>Process budget</dt>
                <dd>
                  calls {providerInfo.provider.calls_used}/{providerInfo.provider.max_calls} · tokens{" "}
                  {providerInfo.provider.tokens_used}/{providerInfo.provider.max_tokens}
                </dd>
                <dt>Recorded usage</dt>
                <dd>
                  {providerInfo.usage.calls} call(s) · {providerInfo.usage.total_tokens} token(s) ·{" "}
                  {providerInfo.usage.failed_calls} failure(s)
                </dd>
              </dl>
            ) : (
              <p className="muted small">Loading provider status…</p>
            )}
            <p className="muted small">
              Configure via <code>CAIRN_LLM_BASE_URL</code>, <code>CAIRN_LLM_MODEL</code>, and{" "}
              <code>CAIRN_LLM_API_KEY</code>. Core generation, auditing, and publishing run without an LLM; nothing is
              simulated when unconfigured.
            </p>
            <div>
              <button disabled={Boolean(busy)} onClick={testProvider}>
                {busy === "provider" ? "Calling provider…" : "Send real test request"}
              </button>
            </div>
            {providerResult ? (
              providerResult.ok ? (
                <div className="alert ok">
                  <div className="small">Model: {providerResult.data.result.model}</div>
                  <pre>{providerResult.data.result.content}</pre>
                  <div className="small">
                    tokens: {providerResult.data.result.total_tokens} · calls used:{" "}
                    {providerResult.data.result.calls_used}
                  </div>
                </div>
              ) : (
                <div className="alert error">{providerResult.error}</div>
              )
            ) : null}
          </section>
          <section className="card">
            <h3 className="section-title">Honesty guarantees</h3>
            <ul className="list small">
              <li>Generation writes real files into a confined workspace directory.</li>
              <li>Audit findings come from scanning actual file content, with path/line/excerpt evidence.</li>
              <li>Publish requires a pending human approval and verifies copied files by SHA-256 before marking an artifact verified.</li>
              <li>Every sensitive transition is written to a hash-chained audit log.</li>
              <li>No fake agent turns, no placeholder deployment success.</li>
            </ul>
          </section>
        </div>
      ) : null}
    </main>
  );
}
