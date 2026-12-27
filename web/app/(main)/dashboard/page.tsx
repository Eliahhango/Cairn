"use client";

import Link from "next/link";

import {
  Activity,
  ArrowRight,
  Bug,
  CheckCircle2,
  ClipboardList,
  FolderKanban,
  ScrollText,
  ShieldAlert,
} from "lucide-react";

import { PageHeader } from "@/components/shared/page-header";
import { EmptyState, ErrorAlert, StatSkeleton } from "@/components/shared/states";
import { StatusBadge } from "@/components/shared/status-badge";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Card, CardAction, CardContent, CardDescription, CardHeader, CardTitle } from "@/components/ui/card";
import { useAsyncData } from "@/hooks/use-async-data";
import { api } from "@/lib/api";
import { fmtTime } from "@/lib/utils";

export default function DashboardPage() {
  const { data, loading, error, reload } = useAsyncData(async () => {
    const [projectsRes, approvalsRes, auditRes, providerRes] = await Promise.all([
      api.listProjects(),
      api.listApprovals("pending"),
      api.listAudit(12),
      api.providerStatus(),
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
      details,
    };
  }, []);

  const findings = data?.details.flatMap((d) => d.findings) ?? [];
  const artifacts = data?.details.flatMap((d) => d.artifacts) ?? [];
  const runs = data?.details.flatMap((d) => d.runs) ?? [];
  const criticalCount = findings.filter((f) => f.severity === "critical" || f.severity === "high").length;
  const verifiedArtifacts = artifacts.filter((a) => a.verified).length;
  const activeRuns = runs.filter((r) => r.status === "running" || r.status === "awaiting_approval").length;

  const stats = [
    {
      label: "Projects",
      value: data?.projects.length ?? 0,
      hint: "Workspaces on this instance",
      icon: FolderKanban,
      href: "/projects",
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
    {
      label: "Verified artifacts",
      value: verifiedArtifacts,
      hint: `${artifacts.length} published total`,
      icon: CheckCircle2,
      href: "/workspace",
    },
  ];

  return (
    <div className="space-y-6">
      <PageHeader
        title="Dashboard"
        description="Real workspace state from the Cairn backend: projects, findings, approval gates, and published artifacts."
        actions={
          <>
            <Button variant="outline" size="sm" onClick={() => reload()}>
              <Activity /> Refresh
            </Button>
            <Button asChild size="sm">
              <Link href="/projects">
                Open projects <ArrowRight />
              </Link>
            </Button>
          </>
        }
      />

      {error ? <ErrorAlert message={error} onRetry={() => reload()} /> : null}

      {loading && !data ? (
        <StatSkeleton />
      ) : (
        <div className="grid gap-4 sm:grid-cols-2 xl:grid-cols-4">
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

      <div className="grid gap-4 lg:grid-cols-3">
        <Card className="lg:col-span-2">
          <CardHeader>
            <CardTitle>Recent projects</CardTitle>
            <CardDescription>Latest workspaces and their current pipeline state.</CardDescription>
            <CardAction>
              <Button asChild variant="outline" size="xs">
                <Link href="/projects">View all</Link>
              </Button>
            </CardAction>
          </CardHeader>
          <CardContent>
            {loading && !data ? (
              <StatSkeleton />
            ) : !data || data.projects.length === 0 ? (
              <EmptyState
                title="No projects yet"
                description="Create a project from a real template, generate its files, and run a static audit."
                action={
                  <Button asChild size="sm">
                    <Link href="/projects">Create a project</Link>
                  </Button>
                }
              />
            ) : (
              <div className="space-y-2">
                {data.projects.slice(0, 6).map((p) => (
                  <Link
                    key={p.id}
                    href={`/projects/detail/?id=${p.id}`}
                    className="flex items-center justify-between gap-3 rounded-lg border px-3 py-2.5 transition-colors hover:bg-muted/50"
                  >
                    <div className="min-w-0">
                      <div className="flex items-center gap-2">
                        <span className="truncate font-medium text-sm">{p.name}</span>
                        <span className="text-muted-foreground text-xs">/{p.slug}</span>
                      </div>
                      <p className="truncate text-muted-foreground text-xs">
                        {p.template} · updated {fmtTime(p.updated_at)}
                      </p>
                    </div>
                    <StatusBadge value={p.status} />
                  </Link>
                ))}
              </div>
            )}
          </CardContent>
        </Card>

        <div className="space-y-4">
          <Card>
            <CardHeader>
              <CardTitle>Pending approvals</CardTitle>
              <CardDescription>Actions waiting for a human decision.</CardDescription>
              <CardAction>
                <Button asChild variant="ghost" size="xs">
                  <Link href="/approvals">Open</Link>
                </Button>
              </CardAction>
            </CardHeader>
            <CardContent>
              {!data || data.pendingApprovals.length === 0 ? (
                <div className="flex items-center gap-2 rounded-lg border border-dashed px-3 py-4 text-muted-foreground text-sm">
                  <ShieldAlert className="size-4" /> Nothing waiting for approval.
                </div>
              ) : (
                <div className="space-y-2">
                  {data.pendingApprovals.slice(0, 5).map((a) => (
                    <div key={a.id} className="flex items-center justify-between gap-2 rounded-lg border px-3 py-2">
                      <div className="min-w-0">
                        <p className="truncate font-medium text-sm capitalize">{a.action.replaceAll("_", " ")}</p>
                        <p className="text-muted-foreground text-xs">
                          #{a.id} · project {a.project_id}
                        </p>
                      </div>
                      <Badge variant="outline">pending</Badge>
                    </div>
                  ))}
                </div>
              )}
            </CardContent>
          </Card>

          <Card>
            <CardHeader>
              <CardTitle>LLM provider</CardTitle>
              <CardDescription>Optional OpenAI-compatible boundary.</CardDescription>
              <CardAction>
                <Button asChild variant="ghost" size="xs">
                  <Link href="/provider">Open</Link>
                </Button>
              </CardAction>
            </CardHeader>
            <CardContent className="space-y-2 text-sm">
              <div className="flex items-center justify-between">
                <span className="text-muted-foreground">Status</span>
                <Badge variant={data?.provider.configured ? "default" : "outline"}>
                  {data?.provider.configured ? "configured" : "not configured"}
                </Badge>
              </div>
              <div className="flex items-center justify-between">
                <span className="text-muted-foreground">Active runs</span>
                <span className="tabular-nums">{activeRuns}</span>
              </div>
              <p className="text-muted-foreground text-xs">
                Core generate, audit, and approval workflows never pretend an LLM ran when provider variables are
                unset.
              </p>
            </CardContent>
          </Card>
        </div>
      </div>

      <Card>
        <CardHeader>
          <CardTitle className="flex items-center gap-2">
            <ScrollText className="size-4" /> Recent audit activity
          </CardTitle>
          <CardDescription>Hash-chained backend events. Newest first.</CardDescription>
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
                <div key={entry.id} className="flex flex-wrap items-center justify-between gap-2 py-2.5 text-sm">
                  <div className="flex min-w-0 items-center gap-2">
                    <Badge variant="outline" className="font-mono text-xs">
                      {entry.action}
                    </Badge>
                    <span className="truncate text-muted-foreground">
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
