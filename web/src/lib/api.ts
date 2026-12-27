export interface Project {
  id: number;
  slug: string;
  name: string;
  description: string;
  template: string;
  status: string;
  created_at: string;
  updated_at: string;
}

export interface Run {
  id: number;
  project_id: number;
  status: string;
  steps_used: number;
  max_steps: number;
  error: string;
  approval_id?: number;
  artifact_path: string;
  created_at: string;
  finished_at?: string;
}

export interface Finding {
  id: number;
  project_id: number;
  rule_id: string;
  severity: string;
  title: string;
  path: string;
  line: number;
  excerpt: string;
  recommendation: string;
  created_at: string;
}

export interface Approval {
  id: number;
  project_id: number;
  run_id: number;
  action: string;
  payload: string;
  status: string;
  note: string;
  requested_at: string;
  decided_at?: string;
}

export interface Artifact {
  id: number;
  project_id: number;
  run_id: number;
  version: number;
  path: string;
  sha256: string;
  size_bytes: number;
  file_count: number;
  verified: boolean;
  manifest?: unknown;
  created_at: string;
}

export interface AuditEntry {
  id: number;
  ts: string;
  actor: string;
  action: string;
  project_id?: number;
  target: string;
  detail: unknown;
  prev_hash: string;
  hash: string;
}

export interface ProjectDetail {
  project: Project;
  findings: Finding[];
  artifacts: Artifact[];
  runs: Run[];
  files: string[];
}

export interface ProviderInfo {
  provider: {
    configured: boolean;
    provider: string;
    model: string;
    base_url: string;
    max_calls: number;
    max_tokens: number;
    calls_used: number;
    tokens_used: number;
  };
  usage: {
    calls: number;
    total_tokens: number;
    failed_calls: number;
  };
}

export interface ProviderResult {
  content: string;
  total_tokens: number;
  model: string;
  calls_used: number;
  tokens_used: number;
}

const TOKEN_KEY = "cairn.token";

export class HTTPError extends Error {
  status: number;
  data: unknown;
  constructor(message: string, status: number, data: unknown) {
    super(message);
    this.name = "HTTPError";
    this.status = status;
    this.data = data;
  }
}

export const auth = {
  getToken(): string | null {
    if (typeof window === "undefined") return null;
    return localStorage.getItem(TOKEN_KEY);
  },
  setToken(token: string): void {
    if (typeof window === "undefined") return;
    localStorage.setItem(TOKEN_KEY, token);
  },
  clearToken(): void {
    if (typeof window === "undefined") return;
    localStorage.removeItem(TOKEN_KEY);
  },
  getCurrentUser() {
    return {
      id: "1",
      name: "admin",
      username: "admin",
      email: "self-hosted",
      avatar: "",
      role: "operator",
    };
  },
};

async function request<T>(
  path: string,
  init?: RequestInit,
  options: { skipAuthRedirect?: boolean } = {},
): Promise<T> {
  const token = auth.getToken();
  const r = await fetch(`/api${path}`, {
    ...init,
    credentials: "same-origin",
    headers: {
      ...(init?.body ? { "Content-Type": "application/json" } : {}),
      ...(token ? { Authorization: `Bearer ${token}` } : {}),
      ...(init?.headers as Record<string, string> | undefined),
    },
  });

  let payload: any = null;
  try {
    payload = await r.json();
  } catch {
    payload = null;
  }

  if (!r.ok) {
    const message =
      payload && typeof payload.error === "string" && payload.error.trim()
        ? payload.error.trim()
        : `${init?.method ?? "GET"} ${path} failed (HTTP ${r.status})`;
    if (r.status === 401 && !options.skipAuthRedirect) {
      auth.clearToken();
      if (typeof window !== "undefined" && !window.location.pathname.startsWith("/login")) {
        window.location.href = "/login";
      }
    }
    throw new HTTPError(message, r.status, payload);
  }
  if (r.status === 204) return undefined as T;
  return payload as T;
}

function jsonBody(body: unknown): string {
  return JSON.stringify(body ?? {});
}

export const api = {
  health: () => request<{ ok: boolean; service: string; db: string }>("/health", undefined, { skipAuthRedirect: true }),

  authStatus: () =>
    request<{ initialized: boolean }>("/auth/status", undefined, { skipAuthRedirect: true }),

  initPassword: (password: string) =>
    request<{ ok: boolean }>("/auth/init", { method: "POST", body: jsonBody({ password }) }, { skipAuthRedirect: true }),

  login: (password: string) =>
    request<{ token: string; expires_in: number }>(
      "/auth/login",
      { method: "POST", body: jsonBody({ password }) },
      { skipAuthRedirect: true },
    ),

  logout: () => request<{ ok: boolean }>("/auth/logout", { method: "POST", body: jsonBody({}) }, { skipAuthRedirect: true }),

  listProjects: () => request<{ projects: Project[] }>("/projects"),
  createProject: (input: { slug: string; name: string; description: string; template: string }) =>
    request<{ project: Project }>("/projects", { method: "POST", body: jsonBody(input) }),
  getProject: (id: number) => request<ProjectDetail>(`/projects/${id}`),
  generate: (id: number) =>
    request<{ files: string[]; project: Project }>(`/projects/${id}/generate`, { method: "POST", body: jsonBody({}) }),
  audit: (id: number) =>
    request<{ findings: Finding[]; files_scanned: number }>(`/projects/${id}/audit`, {
      method: "POST",
      body: jsonBody({}),
    }),
  runPipeline: (id: number) =>
    request<{ run: Run; approval?: Approval }>(`/projects/${id}/run`, { method: "POST", body: jsonBody({}) }),
  requestDelete: (id: number) =>
    request<{ approval: Approval }>(`/projects/${id}/delete-request`, { method: "POST", body: jsonBody({}) }),

  listFindings: (id: number) => request<{ findings: Finding[] }>(`/projects/${id}/findings`),
  listArtifacts: (id: number) => request<{ artifacts: Artifact[] }>(`/projects/${id}/artifacts`),
  listRuns: (id: number) => request<{ runs: Run[] }>(`/projects/${id}/runs`),
  listFiles: (id: number) => request<{ files: string[] }>(`/projects/${id}/files`),

  listApprovals: (status?: string) =>
    request<{ approvals: Approval[] }>(`/approvals${status ? `?status=${encodeURIComponent(status)}` : ""}`),
  decideApproval: (id: number, approve: boolean, note: string) =>
    request<{ approval: Approval }>(`/approvals/${id}/decide`, {
      method: "POST",
      body: jsonBody({ approve, note }),
    }),

  listAudit: (limit = 200) => request<{ entries: AuditEntry[] }>(`/audit-log?limit=${limit}`),
  providerStatus: () => request<ProviderInfo>("/provider/status"),
  testProvider: (prompt: string) =>
    request<{ result: ProviderResult }>("/provider/test", { method: "POST", body: jsonBody({ prompt }) }),
};

export function notifyRefresh() {
  if (typeof window !== "undefined") {
    window.dispatchEvent(new Event("cairn:refresh"));
  }
}
