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

export interface Task {
  id: number;
  project_id: number;
  title: string;
  description: string;
  action: string;
  status: string;
  priority: number;
  pinned: boolean;
  result: string;
  error: string;
  run_id?: number;
  approval_id?: number;
  previous_status: string;
  created_at: string;
  updated_at: string;
  started_at?: string;
  finished_at?: string;
}

export interface Agent {
  id: number;
  key: string;
  name: string;
  description: string;
  system_prompt: string;
  enabled: boolean;
  builtin: boolean;
  max_tokens: number;
  created_at: string;
  updated_at: string;
}

export interface AgentRun {
  id: number;
  agent_key: string;
  project_id?: number;
  skill_key: string;
  input: string;
  output: string;
  model: string;
  total_tokens: number;
  status: string;
  error: string;
  created_at: string;
}

export interface Skill {
  id: number;
  key: string;
  name: string;
  description: string;
  content: string;
  enabled: boolean;
  builtin: boolean;
  created_at: string;
  updated_at: string;
}

export interface MCPServer {
  id: number;
  name: string;
  transport: string;
  command: string;
  args: string[];
  env: Record<string, string>;
  url: string;
  enabled: boolean;
  tools: MCPTool[];
  last_error: string;
  last_refreshed_at?: string;
  created_at: string;
  updated_at: string;
}

export interface MCPTool {
  name: string;
  description?: string;
  inputSchema?: unknown;
}

export interface BuiltinTool {
  key: string;
  name: string;
  category: string;
  description: string;
  method: string;
  endpoint: string;
  route: string;
}

export interface CustomTool {
  id: number;
  key: string;
  name: string;
  description: string;
  method: string;
  url: string;
  headers: Record<string, string>;
  body_template: string;
  enabled: boolean;
  created_at: string;
  updated_at: string;
}

export interface ToolTestResult {
  status: number;
  content_type: string;
  duration_ms: number;
  body: string;
  truncated: boolean;
}

export interface LogLine {
  seq: number;
  ts: string;
  level: string;
  tag: string;
  text: string;
}

export interface SiteService {
  title: string;
  description: string;
}

export interface SiteBrief {
  name: string;
  tagline: string;
  summary: string;
  about: string;
  cta: string;
  email: string;
  location: string;
  accent: string;
  style: string;
  mode: string;
  font: string;
  footer: string;
  pages: string[];
  services: SiteService[];
}

export interface SiteFile {
  path: string;
  size: number;
  editable: boolean;
}

export interface SiteState {
  brief: SiteBrief;
  saved: boolean;
  files: SiteFile[];
  generated_at?: string;
  has_index: boolean;
}

export interface Settings {
  pipeline_max_steps: number;
  default_project_template: string;
  templates: string[];
  workspace_root: string;
  listen_addr: string;
  max_body_bytes: number;
  llm_configured: boolean;
  llm_model: string;
  auth_initialized: boolean;
}

export interface ProviderUsageRecord {
  id: number;
  ts: string;
  provider: string;
  model: string;
  total_tokens: number;
  ok: boolean;
  error: string;
}

export interface ProviderStatus {
  configured: boolean;
  provider: string;
  format: string;
  model: string;
  base_url: string;
  max_calls: number;
  max_tokens: number;
  calls_used: number;
  tokens_used: number;
  has_api_key: boolean;
  key_optional: boolean;
  source: string;
  profile_name: string;
}

export interface ProviderInfo {
  provider: ProviderStatus;
  usage: {
    calls: number;
    total_tokens: number;
    failed_calls: number;
  };
}

export type LLMFormat = "openai" | "anthropic" | "openai-responses" | "ollama";

export interface LLMProfile {
  id: number;
  name: string;
  format: LLMFormat | string;
  base_url: string;
  model: string;
  api_key_hint: string;
  max_tokens: number;
  is_active: boolean;
  created_at: string;
  updated_at: string;
}

export interface LLMProfileInput {
  name: string;
  format: LLMFormat | string;
  base_url: string;
  model: string;
  api_key?: string;
  clear_api_key?: boolean;
  max_tokens: number;
  activate?: boolean;
}

export interface LLMConnectionInput {
  profile_id?: number;
  format?: string;
  base_url?: string;
  model?: string;
  api_key?: string;
  prompt?: string;
}

export interface CodingAction {
  op: string;
  path: string;
}

export interface CodingChange {
  path: string;
  op: string;
  bytes_before: number;
  bytes_after: number;
  sha256_before: string;
  sha256_after: string;
}

export interface CodingRun {
  id: number;
  project_id: number;
  project_name?: string;
  project_slug?: string;
  goal: string;
  instructions: string;
  status: string;
  max_steps: number;
  steps_used: number;
  model: string;
  profile_name: string;
  total_tokens: number;
  files_changed: number;
  summary: string;
  error: string;
  run_id?: number;
  approval_id?: number;
  created_at: string;
  updated_at: string;
  started_at?: string;
  finished_at?: string;
}

export interface CodingStep {
  id: number;
  coding_run_id: number;
  step_no: number;
  kind: string;
  model: string;
  reply: string;
  actions: CodingAction[];
  files_changed: CodingChange[];
  diff: string;
  tokens: number;
  status: string;
  error: string;
  created_at: string;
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

  listTasks: (params?: { status?: string; project_id?: number; limit?: number }) => {
    const qs = new URLSearchParams();
    if (params?.status) qs.set("status", params.status);
    if (params?.project_id) qs.set("project_id", String(params.project_id));
    if (params?.limit) qs.set("limit", String(params.limit));
    const q = qs.toString();
    return request<{ tasks: Task[] }>(`/tasks${q ? `?${q}` : ""}`);
  },
  createTask: (input: {
    title: string;
    description: string;
    project_id: number;
    action: string;
    priority: number;
  }) => request<{ task: Task }>("/tasks", { method: "POST", body: jsonBody(input) }),
  updateTask: (id: number, input: { title?: string; description?: string; priority?: number; pinned?: boolean }) =>
    request<{ task: Task }>(`/tasks/${id}`, { method: "PATCH", body: jsonBody(input) }),
  runTask: (id: number) => request<{ task: Task }>(`/tasks/${id}/run`, { method: "POST", body: jsonBody({}) }),
  cancelTask: (id: number) => request<{ task: Task }>(`/tasks/${id}/cancel`, { method: "POST", body: jsonBody({}) }),
  archiveTask: (id: number) => request<{ task: Task }>(`/tasks/${id}/archive`, { method: "POST", body: jsonBody({}) }),
  restoreTask: (id: number) => request<{ task: Task }>(`/tasks/${id}/restore`, { method: "POST", body: jsonBody({}) }),
  deleteTask: (id: number) => request<{ ok: boolean }>(`/tasks/${id}`, { method: "DELETE" }),

  listAgents: () => request<{ agents: Agent[] }>("/agents"),
  createAgent: (input: {
    key: string;
    name: string;
    description: string;
    system_prompt: string;
    max_tokens: number;
    enabled: boolean;
  }) => request<{ agent: Agent }>("/agents", { method: "POST", body: jsonBody(input) }),
  updateAgent: (
    key: string,
    input: { name: string; description: string; system_prompt: string; max_tokens: number; enabled: boolean },
  ) => request<{ agent: Agent }>(`/agents/${encodeURIComponent(key)}`, { method: "PUT", body: jsonBody(input) }),
  deleteAgent: (key: string) =>
    request<{ ok: boolean }>(`/agents/${encodeURIComponent(key)}`, { method: "DELETE" }),
  runAgent: (key: string, input: { project_id?: number; skill_key?: string; input?: string }) =>
    request<{ run: AgentRun }>(`/agents/${encodeURIComponent(key)}/run`, { method: "POST", body: jsonBody(input) }),
  listAgentRuns: (key: string) =>
    request<{ runs: AgentRun[] }>(`/agents/${encodeURIComponent(key)}/runs`),
  listAllAgentRuns: (limit = 50) => request<{ runs: AgentRun[] }>(`/agent-runs?limit=${limit}`),

  listSkills: () => request<{ skills: Skill[] }>("/skills"),
  createSkill: (input: { key: string; name: string; description: string; content: string; enabled: boolean }) =>
    request<{ skill: Skill }>("/skills", { method: "POST", body: jsonBody(input) }),
  updateSkill: (key: string, input: { name: string; description: string; content: string; enabled: boolean }) =>
    request<{ skill: Skill }>(`/skills/${encodeURIComponent(key)}`, { method: "PUT", body: jsonBody(input) }),
  deleteSkill: (key: string) =>
    request<{ ok: boolean }>(`/skills/${encodeURIComponent(key)}`, { method: "DELETE" }),

  listMCP: () => request<{ servers: MCPServer[] }>("/mcp"),
  createMCP: (input: {
    name: string;
    transport: string;
    command: string;
    args: string[];
    env: Record<string, string>;
    url: string;
    enabled: boolean;
  }) => request<{ server: MCPServer }>("/mcp", { method: "POST", body: jsonBody(input) }),
  updateMCP: (
    id: number,
    input: {
      name: string;
      transport: string;
      command: string;
      args: string[];
      env: Record<string, string>;
      url: string;
      enabled: boolean;
    },
  ) => request<{ server: MCPServer }>(`/mcp/${id}`, { method: "PUT", body: jsonBody(input) }),
  deleteMCP: (id: number) => request<{ ok: boolean }>(`/mcp/${id}`, { method: "DELETE" }),
  refreshMCP: (id: number) =>
    request<{ server: MCPServer; tools: MCPTool[] }>(`/mcp/${id}/refresh`, { method: "POST", body: jsonBody({}) }),

  listTools: () => request<{ builtin: BuiltinTool[]; custom: CustomTool[] }>("/tools"),
  createCustomTool: (input: {
    key: string;
    name: string;
    description: string;
    method: string;
    url: string;
    headers: Record<string, string>;
    body_template: string;
    enabled: boolean;
  }) => request<{ tool: CustomTool }>("/tools/custom", { method: "POST", body: jsonBody(input) }),
  updateCustomTool: (
    key: string,
    input: {
      name: string;
      description: string;
      method: string;
      url: string;
      headers: Record<string, string>;
      body_template: string;
      enabled: boolean;
    },
  ) => request<{ tool: CustomTool }>(`/tools/custom/${encodeURIComponent(key)}`, { method: "PUT", body: jsonBody(input) }),
  deleteCustomTool: (key: string) =>
    request<{ ok: boolean }>(`/tools/custom/${encodeURIComponent(key)}`, { method: "DELETE" }),
  testCustomTool: (key: string, params: Record<string, unknown>) =>
    request<{ result: ToolTestResult }>(`/tools/custom/${encodeURIComponent(key)}/test`, {
      method: "POST",
      body: jsonBody({ params }),
    }),

  listLogs: (limit = 500) => request<{ lines: LogLine[]; latest_seq: number }>(`/logs?limit=${limit}`),
  logsHistory: (before: number, limit = 200) =>
    request<{ items: LogLine[]; has_more: boolean }>(`/logs/history?before=${before}&limit=${limit}`),

  getSettings: () => request<Settings>("/settings"),
  updateSettings: (input: { pipeline_max_steps?: number; default_project_template?: string }) =>
    request<Settings>("/settings", { method: "PUT", body: jsonBody(input) }),
  changePassword: (current_password: string, new_password: string) =>
    request<{ ok: boolean }>("/settings/password", {
      method: "POST",
      body: jsonBody({ current_password, new_password }),
    }),

  providerStatus: () => request<ProviderInfo>("/provider/status"),
  providerUsage: (limit = 100) => request<{ usage: ProviderUsageRecord[] }>(`/provider/usage?limit=${limit}`),
  testProvider: (prompt: string) =>
    request<{ result: ProviderResult }>("/provider/test", { method: "POST", body: jsonBody({ prompt }) }),

  listLLMProfiles: () =>
    request<{ profiles: LLMProfile[]; active_id: number; provider: ProviderStatus }>("/llm/profiles"),
  createLLMProfile: (input: LLMProfileInput) =>
    request<{ profile: LLMProfile; provider: ProviderStatus }>("/llm/profiles", {
      method: "POST",
      body: jsonBody(input),
    }),
  updateLLMProfile: (id: number, input: LLMProfileInput) =>
    request<{ profile: LLMProfile; provider: ProviderStatus }>(`/llm/profiles/${id}`, {
      method: "PUT",
      body: jsonBody(input),
    }),
  deleteLLMProfile: (id: number) =>
    request<{ ok: boolean }>(`/llm/profiles/${id}`, { method: "DELETE" }),
  activateLLMProfile: (id: number) =>
    request<{ profile: LLMProfile; provider: ProviderStatus }>(`/llm/profiles/${id}/activate`, {
      method: "POST",
      body: jsonBody({}),
    }),
  testLLMConnection: (input: LLMConnectionInput) =>
    request<{ result: ProviderResult }>("/llm/test", { method: "POST", body: jsonBody(input) }),
  listLLMModels: (input: LLMConnectionInput) =>
    request<{ models: string[] }>("/llm/models", { method: "POST", body: jsonBody(input) }),

  listCodingRuns: (params?: { project_id?: number; limit?: number }) => {
    const qs = new URLSearchParams();
    if (params?.project_id) qs.set("project_id", String(params.project_id));
    if (params?.limit) qs.set("limit", String(params.limit));
    const q = qs.toString();
    return request<{ runs: CodingRun[] }>(`/coding/runs${q ? `?${q}` : ""}`);
  },
  startCodingRun: (projectId: number, input: { goal: string; instructions: string; max_steps: number }) =>
    request<{ run: CodingRun }>(`/projects/${projectId}/coding-runs`, {
      method: "POST",
      body: jsonBody(input),
    }),
  getCodingRun: (id: number) => request<{ run: CodingRun; steps: CodingStep[] }>(`/coding/runs/${id}`),
  cancelCodingRun: (id: number) =>
    request<{ run: CodingRun }>(`/coding/runs/${id}/cancel`, { method: "POST", body: jsonBody({}) }),

  getSite: (projectId: number) => request<SiteState>(`/projects/${projectId}/site`),
  saveSite: (projectId: number, brief: SiteBrief) =>
    request<{ brief: SiteBrief }>(`/projects/${projectId}/site`, {
      method: "PUT",
      body: jsonBody({ brief }),
    }),
  generateSite: (projectId: number, brief?: SiteBrief) =>
    request<SiteState>(`/projects/${projectId}/site/generate`, {
      method: "POST",
      body: jsonBody(brief ? { brief } : {}),
    }),
  listSiteFiles: (projectId: number) => request<{ files: SiteFile[] }>(`/projects/${projectId}/site/files`),
  readSiteFile: (projectId: number, path: string) =>
    request<{ path: string; content: string; size: number }>(
      `/projects/${projectId}/site/file?path=${encodeURIComponent(path)}`,
    ),
  writeSiteFile: (projectId: number, path: string, content: string) =>
    request<{ path: string; size: number }>(`/projects/${projectId}/site/file`, {
      method: "PUT",
      body: jsonBody({ path, content }),
    }),
  requestSitePublish: (projectId: number) =>
    request<{ run: Run; approval: Approval }>(`/projects/${projectId}/site/publish-request`, {
      method: "POST",
      body: jsonBody({}),
    }),
  sitePreviewUrl: (projectId: number, path = "index.html", revision = 0) =>
    `/api/projects/${projectId}/site/preview/${encodeURIComponent(path)}${revision ? `?v=${revision}` : ""}`,
};

export function notifyRefresh() {
  if (typeof window !== "undefined") {
    window.dispatchEvent(new Event("cairn:refresh"));
  }
}
