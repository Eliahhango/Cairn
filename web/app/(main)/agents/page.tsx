"use client";

import * as React from "react";

import { Bot, History, Pencil, Play, Plus, Trash2 } from "lucide-react";

import { PageHeader } from "@/components/shared/page-header";
import { EmptyState, ErrorAlert, TableSkeleton } from "@/components/shared/states";
import { StatusBadge } from "@/components/shared/status-badge";
import { Alert, AlertDescription, AlertTitle } from "@/components/ui/alert";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@/components/ui/card";
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from "@/components/ui/dialog";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@/components/ui/select";
import { Switch } from "@/components/ui/switch";
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "@/components/ui/table";
import { Textarea } from "@/components/ui/textarea";
import { useAsyncData } from "@/hooks/use-async-data";
import { api, notifyRefresh, type Agent, type AgentRun, type Project, type Skill } from "@/lib/api";
import { fmtTime } from "@/lib/utils";

type AgentForm = {
  key: string;
  name: string;
  description: string;
  system_prompt: string;
  max_tokens: number;
  enabled: boolean;
};

function AgentEditorDialog({
  open,
  onOpenChange,
  agent,
  onSaved,
}: {
  open: boolean;
  onOpenChange: (v: boolean) => void;
  agent: Agent | null;
  onSaved: () => void;
}) {
  const [form, setForm] = React.useState<AgentForm>({
    key: "",
    name: "",
    description: "",
    system_prompt: "",
    max_tokens: 512,
    enabled: true,
  });
  const [busy, setBusy] = React.useState(false);
  const [error, setError] = React.useState("");

  React.useEffect(() => {
    if (open) {
      setError("");
      if (agent) {
        setForm({
          key: agent.key,
          name: agent.name,
          description: agent.description,
          system_prompt: agent.system_prompt,
          max_tokens: agent.max_tokens,
          enabled: agent.enabled,
        });
      } else {
        setForm({ key: "", name: "", description: "", system_prompt: "", max_tokens: 512, enabled: true });
      }
    }
  }, [open, agent]);

  const keyOk = agent ? true : /^[a-z][a-z0-9_-]{1,47}$/.test(form.key.trim());

  async function save(e: React.FormEvent) {
    e.preventDefault();
    setBusy(true);
    setError("");
    try {
      if (agent) {
        await api.updateAgent(agent.key, {
          name: form.name,
          description: form.description,
          system_prompt: form.system_prompt,
          max_tokens: form.max_tokens,
          enabled: form.enabled,
        });
      } else {
        await api.createAgent({
          key: form.key.trim(),
          name: form.name,
          description: form.description,
          system_prompt: form.system_prompt,
          max_tokens: form.max_tokens,
          enabled: form.enabled,
        });
      }
      notifyRefresh();
      onSaved();
      onOpenChange(false);
    } catch (err) {
      setError(err instanceof Error ? err.message : "Save failed.");
    } finally {
      setBusy(false);
    }
  }

  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent className="max-h-[90vh] overflow-y-auto sm:max-w-2xl">
        <DialogHeader>
          <DialogTitle>{agent ? `Edit ${agent.name}` : "New agent"}</DialogTitle>
          <DialogDescription>
            Prompt and config are persisted in PostgreSQL. Runs call the configured LLM provider with the real
            project snapshot when a project is selected.
          </DialogDescription>
        </DialogHeader>
        <form onSubmit={save} className="space-y-4">
          <div className="grid gap-4 sm:grid-cols-2">
            <div className="space-y-1.5">
              <Label htmlFor="agent-key">Key</Label>
              <Input
                id="agent-key"
                value={form.key}
                disabled={!!agent}
                onChange={(e) => setForm((f) => ({ ...f, key: e.target.value }))}
                placeholder="security-reviewer"
                className="font-mono"
                required
              />
              {!keyOk ? (
                <p className="text-destructive text-xs">Lowercase letters, digits, _ or -; start with a letter.</p>
              ) : null}
            </div>
            <div className="space-y-1.5">
              <Label htmlFor="agent-name">Name</Label>
              <Input
                id="agent-name"
                value={form.name}
                onChange={(e) => setForm((f) => ({ ...f, name: e.target.value }))}
                required
              />
            </div>
          </div>
          <div className="space-y-1.5">
            <Label htmlFor="agent-desc">Description</Label>
            <Input
              id="agent-desc"
              value={form.description}
              onChange={(e) => setForm((f) => ({ ...f, description: e.target.value }))}
            />
          </div>
          <div className="space-y-1.5">
            <Label htmlFor="agent-prompt">System prompt</Label>
            <Textarea
              id="agent-prompt"
              value={form.system_prompt}
              onChange={(e) => setForm((f) => ({ ...f, system_prompt: e.target.value }))}
              rows={8}
              required
            />
          </div>
          <div className="grid items-end gap-4 sm:grid-cols-2">
            <div className="space-y-1.5">
              <Label htmlFor="agent-tokens">Max tokens (32–4096)</Label>
              <Input
                id="agent-tokens"
                type="number"
                min={32}
                max={4096}
                value={form.max_tokens}
                onChange={(e) => setForm((f) => ({ ...f, max_tokens: Number(e.target.value) }))}
              />
            </div>
            <div className="flex items-center gap-2 pb-2">
              <Switch
                id="agent-enabled"
                checked={form.enabled}
                onCheckedChange={(v) => setForm((f) => ({ ...f, enabled: v }))}
              />
              <Label htmlFor="agent-enabled">Enabled</Label>
            </div>
          </div>
          {error ? <ErrorAlert message={error} /> : null}
          <DialogFooter>
            <Button type="button" variant="outline" onClick={() => onOpenChange(false)}>
              Cancel
            </Button>
            <Button type="submit" disabled={busy || !form.name.trim() || !form.system_prompt.trim() || !keyOk}>
              {busy ? "Saving…" : agent ? "Save agent" : "Create agent"}
            </Button>
          </DialogFooter>
        </form>
      </DialogContent>
    </Dialog>
  );
}

function RunAgentDialog({
  agent,
  projects,
  skills,
  onOpenChange,
  onRan,
}: {
  agent: Agent | null;
  projects: Project[];
  skills: Skill[];
  onOpenChange: (v: boolean) => void;
  onRan: () => void;
}) {
  const [projectId, setProjectId] = React.useState("none");
  const [skillKey, setSkillKey] = React.useState("none");
  const [input, setInput] = React.useState("");
  const [busy, setBusy] = React.useState(false);
  const [error, setError] = React.useState("");
  const [run, setRun] = React.useState<AgentRun | null>(null);

  React.useEffect(() => {
    if (agent) {
      setProjectId("none");
      setSkillKey("none");
      setInput("");
      setError("");
      setRun(null);
    }
  }, [agent]);

  async function execute(e: React.FormEvent) {
    e.preventDefault();
    if (!agent) return;
    setBusy(true);
    setError("");
    setRun(null);
    try {
      const res = await api.runAgent(agent.key, {
        project_id: projectId === "none" ? undefined : Number(projectId),
        skill_key: skillKey === "none" ? undefined : skillKey,
        input: input.trim() || undefined,
      });
      setRun(res.run);
      notifyRefresh();
      onRan();
    } catch (err) {
      setError(err instanceof Error ? err.message : "Agent run failed.");
      onRan();
    } finally {
      setBusy(false);
    }
  }

  return (
    <Dialog open={!!agent} onOpenChange={onOpenChange}>
      <DialogContent className="max-h-[90vh] overflow-y-auto sm:max-w-2xl">
        <DialogHeader>
          <DialogTitle>Run {agent?.name}</DialogTitle>
          <DialogDescription>
            Requires a configured OpenAI-compatible provider. Calls are bounded and recorded as agent runs with usage
            accounting.
          </DialogDescription>
        </DialogHeader>
        <form onSubmit={execute} className="space-y-4">
          <div className="grid gap-4 sm:grid-cols-2">
            <div className="space-y-1.5">
              <Label>Project context (optional)</Label>
              <Select value={projectId} onValueChange={setProjectId}>
                <SelectTrigger className="w-full">
                  <SelectValue />
                </SelectTrigger>
                <SelectContent>
                  <SelectItem value="none">No project snapshot</SelectItem>
                  {projects.map((p) => (
                    <SelectItem key={p.id} value={String(p.id)}>
                      {p.name} (/{p.slug})
                    </SelectItem>
                  ))}
                </SelectContent>
              </Select>
            </div>
            <div className="space-y-1.5">
              <Label>Skill (optional)</Label>
              <Select value={skillKey} onValueChange={setSkillKey}>
                <SelectTrigger className="w-full">
                  <SelectValue />
                </SelectTrigger>
                <SelectContent>
                  <SelectItem value="none">No skill</SelectItem>
                  {skills
                    .filter((s) => s.enabled)
                    .map((s) => (
                      <SelectItem key={s.key} value={s.key}>
                        {s.name}
                      </SelectItem>
                    ))}
                </SelectContent>
              </Select>
            </div>
          </div>
          <div className="space-y-1.5">
            <Label htmlFor="agent-run-input">Operator input</Label>
            <Textarea
              id="agent-run-input"
              value={input}
              onChange={(e) => setInput(e.target.value)}
              rows={3}
              placeholder="Optional instructions or question"
              maxLength={2000}
            />
          </div>
          {error ? <ErrorAlert message={error} /> : null}
          {run ? (
            <Alert>
              <AlertTitle>
                Run #{run.id} completed · {run.total_tokens} tokens
              </AlertTitle>
              <AlertDescription>
                <pre className="mt-2 max-h-72 whitespace-pre-wrap overflow-y-auto rounded-lg bg-muted p-2.5 font-mono text-xs text-foreground">
                  {run.output}
                </pre>
              </AlertDescription>
            </Alert>
          ) : null}
          <DialogFooter>
            <Button type="button" variant="outline" onClick={() => onOpenChange(false)}>
              Close
            </Button>
            <Button type="submit" disabled={busy}>
              <Play /> {busy ? "Running…" : "Run agent"}
            </Button>
          </DialogFooter>
        </form>
      </DialogContent>
    </Dialog>
  );
}

function RunsDialog({
  agentKey,
  onOpenChange,
}: {
  agentKey: string | null;
  onOpenChange: (v: boolean) => void;
}) {
  const [runs, setRuns] = React.useState<AgentRun[]>([]);
  const [loading, setLoading] = React.useState(false);
  const [error, setError] = React.useState("");

  React.useEffect(() => {
    if (!agentKey) return;
    setLoading(true);
    setError("");
    api
      .listAgentRuns(agentKey)
      .then((r) => setRuns(r.runs))
      .catch((e) => setError(e instanceof Error ? e.message : "Failed to load runs."))
      .finally(() => setLoading(false));
  }, [agentKey]);

  return (
    <Dialog open={!!agentKey} onOpenChange={onOpenChange}>
      <DialogContent className="max-h-[90vh] overflow-y-auto sm:max-w-3xl">
        <DialogHeader>
          <DialogTitle>Run history — {agentKey}</DialogTitle>
          <DialogDescription>Persisted invocations of this agent.</DialogDescription>
        </DialogHeader>
        {error ? <ErrorAlert message={error} /> : null}
        {loading ? (
          <TableSkeleton rows={3} />
        ) : runs.length === 0 ? (
          <p className="text-muted-foreground text-sm">No runs recorded for this agent yet.</p>
        ) : (
          <div className="space-y-2">
            {runs.map((r) => (
              <div key={r.id} className="rounded-lg border p-3 text-sm">
                <div className="flex flex-wrap items-center justify-between gap-2">
                  <span className="font-medium">
                    Run #{r.id} · {r.model || "no model"} · {r.total_tokens} tokens
                  </span>
                  <StatusBadge value={r.status} />
                </div>
                <p className="text-muted-foreground mt-1 text-xs">
                  {fmtTime(r.created_at)} {r.skill_key ? `· skill ${r.skill_key}` : ""}{" "}
                  {r.project_id ? `· project #${r.project_id}` : ""}
                </p>
                {r.input ? <p className="mt-2 text-xs">Input: {r.input}</p> : null}
                {r.output ? (
                  <pre className="mt-2 max-h-48 overflow-y-auto whitespace-pre-wrap rounded bg-muted p-2 font-mono text-xs">
                    {r.output}
                  </pre>
                ) : null}
                {r.error ? <p className="text-destructive mt-2 text-xs">Error: {r.error}</p> : null}
              </div>
            ))}
          </div>
        )}
      </DialogContent>
    </Dialog>
  );
}

export default function AgentsPage() {
  const { data, loading, error, reload } = useAsyncData(async () => {
    const [agentsRes, projectsRes, skillsRes] = await Promise.all([
      api.listAgents(),
      api.listProjects(),
      api.listSkills(),
    ]);
    return { agents: agentsRes.agents, projects: projectsRes.projects, skills: skillsRes.skills };
  });
  const [editing, setEditing] = React.useState<Agent | null>(null);
  const [editorOpen, setEditorOpen] = React.useState(false);
  const [runAgent, setRunAgent] = React.useState<Agent | null>(null);
  const [runsKey, setRunsKey] = React.useState<string | null>(null);
  const [actionError, setActionError] = React.useState("");

  async function toggle(agent: Agent) {
    setActionError("");
    try {
      await api.updateAgent(agent.key, {
        name: agent.name,
        description: agent.description,
        system_prompt: agent.system_prompt,
        max_tokens: agent.max_tokens,
        enabled: !agent.enabled,
      });
      await reload(true);
    } catch (err) {
      setActionError(err instanceof Error ? err.message : "Toggle failed.");
    }
  }

  async function remove(agent: Agent) {
    if (!window.confirm(`Delete agent "${agent.name}"?`)) return;
    setActionError("");
    try {
      await api.deleteAgent(agent.key);
      notifyRefresh();
      await reload(true);
    } catch (err) {
      setActionError(err instanceof Error ? err.message : "Delete failed.");
    }
  }

  return (
    <div className="space-y-6">
      <PageHeader
        title="Agents"
        description="Real prompt-defined agent roles stored in PostgreSQL. Built-in agents can be edited but not deleted; custom agents can be created and removed."
        actions={
          <>
            <Button variant="outline" size="sm" onClick={() => reload()} disabled={loading}>
              Refresh
            </Button>
            <Button
              size="sm"
              onClick={() => {
                setEditing(null);
                setEditorOpen(true);
              }}
            >
              <Plus /> New agent
            </Button>
          </>
        }
      />

      {error ? <ErrorAlert message={error} onRetry={() => reload()} /> : null}
      {actionError ? <ErrorAlert message={actionError} /> : null}

      {loading && !data ? (
        <TableSkeleton rows={3} />
      ) : !data || data.agents.length === 0 ? (
        <EmptyState icon={<Bot className="size-5" />} title="No agents defined" description="Create an agent role." />
      ) : (
        <div className="grid gap-4 md:grid-cols-2 xl:grid-cols-3">
          {data.agents.map((a) => (
            <Card key={a.key} size="sm" className="flex flex-col">
              <CardHeader>
                <CardTitle className="flex flex-wrap items-center gap-2 text-base">
                  <Bot className="size-4" />
                  {a.name}
                  <span className="text-muted-foreground font-mono text-xs">{a.key}</span>
                </CardTitle>
                <CardDescription className="line-clamp-2 min-h-8">{a.description || "No description."}</CardDescription>
                <div className="flex flex-wrap gap-1.5 pt-1">
                  <Badge variant="secondary">{a.builtin ? "built-in" : "custom"}</Badge>
                  <Badge variant={a.enabled ? "default" : "outline"}>{a.enabled ? "enabled" : "disabled"}</Badge>
                  <Badge variant="outline">max {a.max_tokens} tokens</Badge>
                </div>
              </CardHeader>
              <CardContent className="mt-auto flex flex-wrap items-center gap-2">
                <Button size="xs" onClick={() => setRunAgent(a)} disabled={!a.enabled}>
                  <Play /> Run
                </Button>
                <Button size="xs" variant="outline" onClick={() => setRunsKey(a.key)}>
                  <History /> Runs
                </Button>
                <Button
                  size="xs"
                  variant="outline"
                  onClick={() => {
                    setEditing(a);
                    setEditorOpen(true);
                  }}
                >
                  <Pencil /> Edit
                </Button>
                <Button size="xs" variant="ghost" onClick={() => toggle(a)}>
                  {a.enabled ? "Disable" : "Enable"}
                </Button>
                {!a.builtin ? (
                  <Button size="icon-sm" variant="ghost" className="text-destructive ml-auto" onClick={() => remove(a)}>
                    <Trash2 />
                  </Button>
                ) : null}
              </CardContent>
            </Card>
          ))}
        </div>
      )}

      {data ? (
        <>
          <AgentEditorDialog
            open={editorOpen}
            onOpenChange={setEditorOpen}
            agent={editing}
            onSaved={() => reload(true)}
          />
          <RunAgentDialog
            agent={runAgent}
            projects={data.projects}
            skills={data.skills}
            onOpenChange={(v) => {
              if (!v) setRunAgent(null);
            }}
            onRan={() => reload(true)}
          />
          <RunsDialog agentKey={runsKey} onOpenChange={(v) => { if (!v) setRunsKey(null); }} />
        </>
      ) : null}

      {data && data.agents.length === 0 ? (
        <Card>
          <CardHeader>
            <CardTitle>Getting started</CardTitle>
          </CardHeader>
          <CardContent className="text-muted-foreground text-sm">
            Built-in agents are seeded on database migration.
          </CardContent>
        </Card>
      ) : null}
    </div>
  );
}
