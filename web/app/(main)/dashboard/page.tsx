"use client";

import * as React from "react";
import Link from "next/link";

import {
  Activity,
  ArrowRight,
  Bot,
  Brain,
  Bug,
  CheckCircle2,
  ClipboardList,
  Code2,
  FolderKanban,
  ListTodo,
  ShieldAlert,
  Sparkles,
} from "lucide-react";

import { StatusBadge } from "@/components/shared/status-badge";
import { ErrorAlert, StatSkeleton, TableSkeleton } from "@/components/shared/states";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Card, CardAction, CardContent, CardDescription, CardHeader, CardTitle } from "@/components/ui/card";
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "@/components/ui/table";
import { useAsyncData } from "@/hooks/use-async-data";
import { api, type Finding } from "@/lib/api";
import { fmtTime } from "@/lib/utils";

export default function DashboardPage() {
  const { data, loading, error, reload } = useAsyncData(async () => {
    const [projectsRes, approvalsRes, auditRes, providerRes, tasksRes, runsRes, usageRes, agentsRes, codingRes] =
      await Promise.all([
        api.listProjects(),
        api.listApprovals("pending"),
        api.listAudit(12),
        api.providerStatus(),
        api.listTasks({ limit: 100 }),
        api.listAllAgentRuns(20),
        api.providerUsage(200),
        api.listAgents(),
        api.listCodingRuns({ limit: 100 }),
      ]);
    const details = await Promise.all(
      projectsRes.projects.map((p) =>
        api.getProject(p.id).catch(() => ({ project: p, findings: [], artifacts: [], runs: [], files: [] })),
      ),
    );
    return {
      projects: projectsRes.projects,
      pendingApprovals: approvalsRes.approvals,
      audit: auditRes.entries,
      provider: providerRes.provider,
      usageSummary: providerRes.usage,
      tasks: tasksRes.tasks,
      agentRuns: runsRes.runs,
      usage: usageRes.usage,
      agents: agentsRes.agents,
      codingRuns: codingRes.runs,
      details,
    };
  }, []);

  const findings: (Finding & { projectName: string })[] = React.useMemo(() => {
    const projectNames = new Map<number, string>();
    for (const p of data?.projects ?? []) projectNames.set(p.id, p.name);
    return (data?.details.flatMap((d) => d.findings) ?? [])
      .map((f) => ({ ...f, projectName: projectNames.get(f.project_id) ?? `#${f.project_id}` }))
      .sort((a, b) => Date.parse(b.created_at) - Date.parse(a.created_at));
  }, [data]);

  const artifacts = data?.details.flatMap((d) => d.artifacts) ?? [];
  const runs = data?.details.flatMap((d) => d.runs) ?? [];
  const criticalCount = findings.filter((f) => f.severity === "critical" || f.severity === "high").length;
  const verifiedArtifacts = artifacts.filter((a) => a.verified).length;
  const pendingTasks = data?.tasks.filter((t) => t.status === "pending").length ?? 0;
  const activeRuns = runs.filter((r) => r.status === "running" || r.status === "awaiting_approval").length;
  const activeCodingRuns =
    data?.codingRuns.filter((r) => r.status === "queued" || r.status === "running").length ?? 0;

  const projectName = React.useMemo(() => {
    const m = new Map<number, string>();
    for (const p of data?.projects ?? []) m.set(p.id, p.name);
    return (id: number) => m.get(id) ?? `#${id}`;
  }, [data]);

  // Real 7-day token usage from persisted provider_usage rows.
  const daily = React.useMemo(() => {
    const days: { label: string; tokens: number; calls: number; failed: number }[] = [];
    const start = new Date();
    start.setHours(0, 0, 0, 0);
    start.setDate(start.getDate() - 6);
    for (let i = 0; i < 7; i++) {
      const d = new Date(start);
      d.setDate(start.getDate() + i);
      days.push({ label: d.toLocaleDateString(undefined, { weekday: "short" }), tokens: 0, calls: 0, failed: 0 });
    }
    for (const r of data?.usage ?? []) {
      const ts = new Date(r.ts);
      if (Number.isNaN(ts.getTime()) || ts < start) continue;
      const idx = Math.floor((ts.getTime() - start.getTime()) / 86400000);
      if (idx >= 0 && idx < 7) {
        days[idx].tokens += r.total_tokens;
        days[idx].calls += 1;
        if (!r.ok) days[idx].failed += 1;
      }
    }
    return days;
  }, [data]);
  const maxTokens = Math.max(1, ...daily.map((d) => d.tokens));

  const stats: {
    label: string;
    value: number;
    hint: string;
    icon: typeof FolderKanban;
    href: string;
  }[] = [
    {
      label: "Projects",
      value: data?.projects.length ?? 0,
      hint: `${verifiedArtifacts} verified artifact${verifiedArtifacts === 1 ? "" : "s"}`,
      icon: FolderKanban,
      href: "/projects",
    },
    {
      label: "Tasks",
      value: data?.tasks.length ?? 0,
      hint: `${pendingTasks} pending`,
      icon: ListTodo,
      href: "/tasks",
    },
    {
      label: "Pending approvals",
      value: data?.pendingApprovals.length ?? 0,
      hint: "Publish and delete gates",
      icon: ClipboardList,
      href: "/approvals",
    },
    {
      label: "High/critical findings",
      value: criticalCount,
      hint: `${findings.length} findings total`,
      icon: Bug,
      href: "/findings",
    },
  ];

  return (
    <div className="space-y-4">
      <div className="flex flex-col gap-2 sm:flex-row sm:items-center sm:justify-between">
        <div>
          <h1 className="font-heading text-xl font-semibold tracking-tight">Dashboard</h1>
          <p className="text-muted-foreground text-xs">
            Live state from the Cairn backend: autonomous coding, tasks, projects, findings, approvals, agents, and
            provider usage.
          </p>
        </div>
        <div className="flex flex-wrap items-center gap-2">
          <Button variant="outline" size="sm" onClick={() => reload()} disabled={loading}>
            <Activity /> Refresh
          </Button>
          <Button asChild size="sm">
            <Link href="/coding">
              <Code2 /> Open coding <ArrowRight />
            </Link>
          </Button>
        </div>
      </div>

      {error ? <ErrorAlert message={error} onRetry={() => reload()} /> : null}

      {loading && !data ? (
        <StatSkeleton />
      ) : (
        <div className="grid gap-3 sm:grid-cols-2 xl:grid-cols-4">
          {stats.map((stat) => {
            const Icon = stat.icon;
            return (
              <Card key={stat.label} size="sm">
                <CardHeader>
                  <CardDescription className="flex items-center gap-1.5 text-xs">
                    <Icon className="size-3.5" />
                    {stat.label}
                  </CardDescription>
                  <CardTitle className="font-heading text-2xl tabular-nums">{stat.value}</CardTitle>
                  <CardAction>
                    <Button asChild variant="ghost" size="icon-sm">
                      <Link href={stat.href} aria-label={stat.label}>
                        <ArrowRight />
                      </Link>
                    </Button>
                  </CardAction>
                </CardHeader>
                <CardContent>
                  <p className="text-muted-foreground text-xs">{stat.hint}</p>
                </CardContent>
              </Card>
            );
          })}
        </div>
      )}

      <div className="grid gap-4 xl:grid-cols-3">
        <Card className="xl:col-span-2">
          <CardHeader>
            <CardTitle className="flex items-center gap-1.5 text-sm">
              <ListTodo className="size-3.5 text-muted-foreground" /> Tasks
            </CardTitle>
            <CardDescription>Latest persisted work orders and their real execution status.</CardDescription>
            <CardAction>
              <Button asChild variant="outline" size="xs">
                <Link href="/tasks">View all</Link>
              </Button>
            </CardAction>
          </CardHeader>
          <CardContent>
            {loading && !data ? (
              <TableSkeleton rows={4} />
            ) : !data || data.tasks.length === 0 ? (
              <div className="rounded-lg border border-dashed px-3 py-6 text-center text-muted-foreground text-sm">
                No tasks yet. Create a task to run a real pipeline, audit, generation, or delete request.
              </div>
            ) : (
              <Table>
                <TableHeader>
                  <TableRow>
                    <TableHead>Task</TableHead>
                    <TableHead>Project</TableHead>
                    <TableHead>Action</TableHead>
                    <TableHead>Status</TableHead>
                    <TableHead className="hidden md:table-cell">Updated</TableHead>
                  </TableRow>
                </TableHeader>
                <TableBody>
                  {data.tasks.slice(0, 6).map((t) => (
                    <TableRow key={t.id}>
                      <TableCell>
                        <span className="font-medium text-sm">{t.title}</span>
                        <span className="text-muted-foreground text-xs"> #{t.id}</span>
                      </TableCell>
                      <TableCell className="text-sm">{projectName(t.project_id)}</TableCell>
                      <TableCell className="font-mono text-xs">{t.action}</TableCell>
                      <TableCell>
                        <StatusBadge value={t.status} />
                      </TableCell>
                      <TableCell className="hidden text-muted-foreground text-xs md:table-cell">
                        {fmtTime(t.updated_at)}
                      </TableCell>
                    </TableRow>
                  ))}
                </TableBody>
              </Table>
            )}
          </CardContent>
        </Card>

        <Card>
          <CardHeader>
            <CardTitle className="flex items-center gap-1.5 text-sm">
              <Brain className="size-3.5 text-muted-foreground" /> System health
            </CardTitle>
            <CardDescription>Runtime and optional capability status.</CardDescription>
          </CardHeader>
          <CardContent className="space-y-3 text-sm">
            <div className="flex items-center justify-between">
              <span className="text-muted-foreground">LLM provider</span>
              <Badge variant={data?.provider.configured ? "default" : "outline"}>
                {data?.provider.configured ? "configured" : "not configured"}
              </Badge>
            </div>
            <div className="flex items-center justify-between gap-2">
              <span className="text-muted-foreground">Model connection</span>
              <span className="truncate font-mono text-xs">
                {data?.provider.configured
                  ? data.provider.model || "configured"
                  : "none"}
              </span>
            </div>
            <div className="flex items-center justify-between">
              <span className="text-muted-foreground">Persisted usage</span>
              <span className="tabular-nums">
                {data?.usageSummary.calls ?? 0} calls · {data?.usageSummary.total_tokens ?? 0} tokens
              </span>
            </div>
            <div className="flex items-center justify-between">
              <span className="text-muted-foreground">Agents defined</span>
              <span className="tabular-nums">
                {data?.agents.length ?? 0} ({data?.agents.filter((a) => a.enabled).length ?? 0} enabled)
              </span>
            </div>
            <div className="flex items-center justify-between">
              <span className="text-muted-foreground">Agent runs recorded</span>
              <span className="tabular-nums">{data?.agentRuns.length ?? 0}</span>
            </div>
            <div className="flex items-center justify-between">
              <span className="text-muted-foreground">Active pipeline runs</span>
              <span className="tabular-nums">{activeRuns}</span>
            </div>
            <div className="flex items-center justify-between">
              <span className="text-muted-foreground">Coding runs</span>
              <span className="tabular-nums">
                {data?.codingRuns.length ?? 0} ({activeCodingRuns} active)
              </span>
            </div>
            <div className="flex flex-wrap gap-2 pt-1">
              <Button asChild size="xs" variant="outline">
                <Link href="/coding">
                  <Code2 className="size-3.5" /> Coding
                </Link>
              </Button>
              <Button asChild size="xs" variant="outline">
                <Link href="/llm">LLM</Link>
              </Button>
              <Button asChild size="xs" variant="outline">
                <Link href="/agents">
                  <Bot className="size-3.5" /> Agents
                </Link>
              </Button>
              <Button asChild size="xs" variant="outline">
                <Link href="/mcp">
                  <Sparkles className="size-3.5" /> MCP
                </Link>
              </Button>
              <Button asChild size="xs" variant="outline">
                <Link href="/settings">Settings</Link>
              </Button>
            </div>
          </CardContent>
        </Card>
      </div>

      <div className="grid gap-4 xl:grid-cols-3">
        <Card>
          <CardHeader>
            <CardTitle className="text-sm">Token usage — 7 days</CardTitle>
            <CardDescription className="text-xs">Real persisted provider tokens per day.</CardDescription>
          </CardHeader>
          <CardContent>
            <div className="flex h-36 items-end gap-2">
              {daily.map((d) => (
                <div key={d.label} className="flex min-w-0 flex-1 flex-col items-center gap-1">
                  <span className="text-muted-foreground text-[10px] tabular-nums">{d.tokens}</span>
                  <div className="flex h-24 w-full items-end rounded bg-muted/40">
                    <div
                      className={`w-full rounded ${d.failed > 0 ? "bg-amber-500/70" : "bg-primary/70"}`}
                      style={{ height: `${Math.max(3, (d.tokens / maxTokens) * 100)}%` }}
                      title={`${d.label}: ${d.calls} calls, ${d.tokens} tokens, ${d.failed} failed`}
                    />
                  </div>
                  <span className="text-muted-foreground text-[10px]">{d.label}</span>
                </div>
              ))}
            </div>
          </CardContent>
        </Card>

        <Card>
          <CardHeader>
            <CardTitle className="flex items-center gap-1.5 text-sm">
              <Bug className="size-3.5 text-muted-foreground" /> Recent findings
            </CardTitle>
            <CardDescription className="text-xs">Evidence-backed static audit findings.</CardDescription>
            <CardAction>
              <Button asChild variant="outline" size="xs">
                <Link href="/findings">All</Link>
              </Button>
            </CardAction>
          </CardHeader>
          <CardContent>
            {findings.length === 0 ? (
              <p className="text-muted-foreground text-sm">No findings recorded yet.</p>
            ) : (
              <div className="space-y-2">
                {findings.slice(0, 5).map((f) => (
                  <Link
                    key={f.id}
                    href={`/projects/detail/?id=${f.project_id}`}
                    className="block rounded-lg border px-3 py-2 transition-colors hover:bg-muted/50"
                  >
                    <div className="flex items-center justify-between gap-2">
                      <span className="truncate font-medium text-sm">{f.title}</span>
                      <StatusBadge value={f.severity} />
                    </div>
                    <p className="truncate text-muted-foreground text-xs">
                      {f.projectName} · {f.path}:{f.line}
                    </p>
                  </Link>
                ))}
              </div>
            )}
          </CardContent>
        </Card>

        <Card>
          <CardHeader>
            <CardTitle className="flex items-center gap-1.5 text-sm">
              <ShieldAlert className="size-3.5 text-muted-foreground" /> Approvals & runs
            </CardTitle>
            <CardDescription className="text-xs">Human-gated actions and recent project runs.</CardDescription>
            <CardAction>
              <Button asChild variant="outline" size="xs">
                <Link href="/approvals">Open</Link>
              </Button>
            </CardAction>
          </CardHeader>
          <CardContent className="space-y-2">
            {!data || data.pendingApprovals.length === 0 ? (
              <div className="rounded-lg border border-dashed px-3 py-3 text-muted-foreground text-xs">
                Nothing waiting for approval.
              </div>
            ) : (
              data.pendingApprovals.slice(0, 3).map((a) => (
                <div key={a.id} className="flex items-center justify-between gap-2 rounded-lg border px-3 py-2">
                  <div className="min-w-0">
                    <p className="truncate font-medium text-sm capitalize">{a.action.replaceAll("_", " ")}</p>
                    <p className="truncate text-muted-foreground text-xs">
                      #{a.id} · {projectName(a.project_id)}
                    </p>
                  </div>
                  <Badge variant="outline">pending</Badge>
                </div>
              ))
            )}
            <div className="space-y-1 pt-1">
              {runs
                .slice()
                .sort((a, b) => Date.parse(b.created_at) - Date.parse(a.created_at))
                .slice(0, 3)
                .map((r) => (
                  <div key={r.id} className="flex items-center justify-between gap-2 text-xs">
                    <span className="truncate text-muted-foreground">
                      Run #{r.id} · {projectName(r.project_id)} · steps {r.steps_used}/{r.max_steps}
                    </span>
                    <StatusBadge value={r.status} />
                  </div>
                ))}
            </div>
          </CardContent>
        </Card>
      </div>

      <Card>
        <CardHeader>
          <CardTitle className="flex items-center gap-1.5 text-sm">
            <CheckCircle2 className="size-3.5 text-muted-foreground" /> Recent audit activity
          </CardTitle>
          <CardDescription className="text-xs">Hash-chained backend events. Newest first.</CardDescription>
          <CardAction>
            <Button asChild variant="outline" size="xs">
              <Link href="/audit-log">Full log</Link>
            </Button>
          </CardAction>
        </CardHeader>
        <CardContent>
          {!data || data.audit.length === 0 ? (
            <p className="text-muted-foreground text-sm">No audit entries yet.</p>
          ) : (
            <div className="divide-y">
              {data.audit.map((entry) => (
                <div key={entry.id} className="flex flex-wrap items-center justify-between gap-2 py-2 text-sm">
                  <div className="flex min-w-0 items-center gap-2">
                    <Badge variant="outline" className="font-mono text-xs">
                      {entry.action}
                    </Badge>
                    <span className="truncate text-muted-foreground text-xs">
                      {entry.actor} → {entry.target}
                    </span>
                  </div>
                  <span className="text-muted-foreground text-xs tabular-nums">{fmtTime(entry.ts)}</span>
                </div>
              ))}
            </div>
          )}
        </CardContent>
      </Card>
    </div>
  );
}
