"use client";

import * as React from "react";
import Link from "next/link";
import { useSearchParams } from "next/navigation";

import {
  CheckCircle2,
  Code2,
  ExternalLink,
  FileCode2,
  Plus,
  PlayCircle,
  RefreshCw,
  ShieldAlert,
  ShieldCheck,
  XCircle,
} from "lucide-react";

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
import { Textarea } from "@/components/ui/textarea";
import { useAsyncData } from "@/hooks/use-async-data";
import { api, notifyRefresh, type CodingRun, type CodingStep, type Project } from "@/lib/api";
import { cn, fmtBytes, fmtTime } from "@/lib/utils";

function isActiveStatus(status: string): boolean {
  return status === "queued" || status === "running";
}

function DiffBlock({ diff }: { diff: string }) {
  const lines = diff.replace(/\n$/, "").split("\n");
  return (
    <div className="max-h-96 overflow-auto rounded-lg border bg-muted/30 p-3 font-mono text-[11px] leading-relaxed">
      {lines.map((line, i) => {
        let cls = "";
        if (line.startsWith("+++") || line.startsWith("---")) {
          cls = "text-muted-foreground";
        } else if (line.startsWith("@@")) {
          cls = "text-sky-700 dark:text-sky-300";
        } else if (line.startsWith("+")) {
          cls = "bg-emerald-500/10 text-emerald-700 dark:text-emerald-300";
        } else if (line.startsWith("-")) {
          cls = "bg-red-500/10 text-red-700 dark:text-red-300";
        }
        return (
          <div key={i} className={cls}>
            {line || " "}
          </div>
        );
      })}
    </div>
  );
}

function StepCard({ step }: { step: CodingStep }) {
  return (
    <Card size="sm">
      <CardHeader>
        <div className="flex flex-wrap items-center justify-between gap-2">
          <div className="flex flex-wrap items-center gap-2">
            <Badge variant="outline">Step {step.step_no}</Badge>
            <StatusBadge value={step.status} />
            <span className="text-muted-foreground font-mono text-xs">{step.model || "unknown model"}</span>
          </div>
          <span className="text-muted-foreground text-xs">
            {step.tokens} tokens · {fmtTime(step.created_at)}
          </span>
        </div>
        <CardDescription>
          {step.reply || (step.status === "failed" ? "Step failed before producing a summary." : "No summary returned.")}
        </CardDescription>
      </CardHeader>
      <CardContent className="space-y-3">
        {step.error ? <ErrorAlert message={step.error} /> : null}
        {step.files_changed.length > 0 ? (
          <div className="space-y-1.5">
            <p className="text-muted-foreground text-[11px] font-medium uppercase tracking-wide">Applied changes</p>
            {step.files_changed.map((change) => (
              <div
                key={`${change.op}-${change.path}`}
                className="flex flex-wrap items-center justify-between gap-2 rounded-lg border bg-muted/20 px-2.5 py-1.5 text-xs"
              >
                <span className="flex min-w-0 items-center gap-2">
                  <Badge variant={change.op === "delete" ? "destructive" : "outline"}>{change.op}</Badge>
                  <span className="truncate font-mono">{change.path}</span>
                </span>
                <span className="text-muted-foreground font-mono">
                  {fmtBytes(change.bytes_before)} → {fmtBytes(change.bytes_after)}
                </span>
              </div>
            ))}
          </div>
        ) : (
          <p className="text-muted-foreground text-xs">No workspace files changed in this step.</p>
        )}
        {step.diff ? (
          <div className="space-y-1.5">
            <p className="text-muted-foreground text-[11px] font-medium uppercase tracking-wide">Diff</p>
            <DiffBlock diff={step.diff} />
          </div>
        ) : null}
      </CardContent>
    </Card>
  );
}

function CodingPageInner() {
  const searchParams = useSearchParams();
  const queryProject = searchParams.get("project");
  const queryRun = searchParams.get("run");
  const initialNew = searchParams.get("new") === "1";

  const { data, loading, error, reload } = useAsyncData(async () => {
    const [runsRes, projectsRes, providerRes] = await Promise.all([
      api.listCodingRuns({ limit: 100 }),
      api.listProjects(),
      api.providerStatus(),
    ]);
    return { runs: runsRes.runs, projects: projectsRes.projects, provider: providerRes.provider };
  });

  const runs = data?.runs ?? [];
  const projects = data?.projects ?? [];
  const provider = data?.provider;

  const [selectedId, setSelectedId] = React.useState<number | null>(null);
  const [detail, setDetail] = React.useState<{ run: CodingRun; steps: CodingStep[] } | null>(null);
  const [detailLoading, setDetailLoading] = React.useState(false);
  const [detailError, setDetailError] = React.useState("");
  const [detailTick, setDetailTick] = React.useState(0);
  const [dialogOpen, setDialogOpen] = React.useState(initialNew);
  const [formProject, setFormProject] = React.useState(queryProject ?? "");
  const [goal, setGoal] = React.useState("");
  const [instructions, setInstructions] = React.useState("");
  const [maxSteps, setMaxSteps] = React.useState(4);
  const [starting, setStarting] = React.useState(false);
  const [startError, setStartError] = React.useState("");
  const [actionBusy, setActionBusy] = React.useState(false);
  const [actionError, setActionError] = React.useState("");
  const [notice, setNotice] = React.useState("");

  React.useEffect(() => {
    if (projects.length === 0) return;
    setFormProject((current) => {
      if (current && projects.some((p) => String(p.id) === current)) return current;
      const match = queryProject ? projects.find((p) => String(p.id) === queryProject) : null;
      return match ? String(match.id) : String(projects[0].id);
    });
  }, [projects, queryProject]);

  React.useEffect(() => {
    if (selectedId !== null) return;
    if (queryRun) {
      const n = Number(queryRun);
      if (Number.isFinite(n) && n > 0) {
        setSelectedId(n);
        return;
      }
    }
    if (runs.length > 0) {
      setSelectedId(runs[0].id);
    }
  }, [selectedId, queryRun, runs]);

  React.useEffect(() => {
    if (!selectedId) {
      setDetail(null);
      return;
    }
    let stopped = false;
    const load = async (first: boolean) => {
      if (first) setDetailLoading(true);
      try {
        const res = await api.getCodingRun(selectedId);
        if (stopped) return;
        setDetail(res);
        setDetailError("");
      } catch (err) {
        if (stopped) return;
        setDetailError(err instanceof Error ? err.message : "Failed to load coding run.");
      } finally {
        if (!stopped && first) setDetailLoading(false);
      }
    };
    void load(true);
    const status = detail?.run.id === selectedId ? detail.run.status : "queued";
    if (isActiveStatus(status) || !detail) {
      const timer = window.setInterval(() => void load(false), 2000);
      return () => {
        stopped = true;
        window.clearInterval(timer);
      };
    }
    return () => {
      stopped = true;
    };
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [selectedId, detail?.run.status, detailTick]);

  const lastRunStatus = React.useRef<{ id: number; status: string } | null>(null);
  React.useEffect(() => {
    if (!detail || detail.run.id !== selectedId) return;
    const status = detail.run.status;
    const prev = lastRunStatus.current;
    if (prev && prev.id === detail.run.id && prev.status !== status && !isActiveStatus(status)) {
      void reload(true);
    }
    if (!prev || prev.id !== detail.run.id) {
      lastRunStatus.current = { id: detail.run.id, status };
    } else {
      lastRunStatus.current.status = status;
    }
  }, [detail, selectedId, reload]);

  function openNewDialog(projectId?: number) {
    if (projectId) setFormProject(String(projectId));
    else if (!formProject && projects.length > 0) {
      const match = queryProject ? projects.find((p) => String(p.id) === queryProject) : null;
      setFormProject(match ? String(match.id) : String(projects[0].id));
    }
    setStartError("");
    setDialogOpen(true);
  }

  async function startRun(e: React.FormEvent) {
    e.preventDefault();
    if (!formProject) return;
    setStarting(true);
    setStartError("");
    try {
      const res = await api.startCodingRun(Number(formProject), {
        goal: goal.trim(),
        instructions: instructions.trim(),
        max_steps: maxSteps,
      });
      setDialogOpen(false);
      setGoal("");
      setInstructions("");
      setMaxSteps(4);
      setNotice(`Coding run #${res.run.id} started. Steps will appear as the model returns real action plans.`);
      setSelectedId(res.run.id);
      setDetail({ run: res.run, steps: [] });
      notifyRefresh();
      await reload(true);
    } catch (err) {
      setStartError(err instanceof Error ? err.message : "Could not start the coding run.");
    } finally {
      setStarting(false);
    }
  }

  async function cancelRun(run: CodingRun) {
    if (!window.confirm(`Cancel coding run #${run.id}? Completed steps stay in the workspace and history.`)) return;
    setActionBusy(true);
    setActionError("");
    setNotice("");
    try {
      await api.cancelCodingRun(run.id);
      setNotice(`Coding run #${run.id} cancelled.`);
      notifyRefresh();
      await reload(true);
      setDetailTick((n) => n + 1);
    } catch (err) {
      setActionError(err instanceof Error ? err.message : "Cancel failed.");
    } finally {
      setActionBusy(false);
    }
  }

  const selectedRun = detail?.run?.id === selectedId ? detail.run : null;
  const steps = detail?.run?.id === selectedId ? detail.steps : [];
  const hasActiveRun = runs.some((r) => isActiveStatus(r.status));

  let content: React.ReactNode;
  if (!selectedId) {
    content = (
      <EmptyState
        icon={<Code2 className="size-5" />}
        title="Select a coding run"
        description="Choose a run from the list, or start a new bounded coding run against one of your projects."
      />
    );
  } else if (detailLoading && !selectedRun) {
    content = <TableSkeleton rows={5} />;
  } else if (detailError && !selectedRun) {
    content = <ErrorAlert message={detailError} onRetry={() => setDetailTick((n) => n + 1)} />;
  } else if (selectedRun) {
    content = (
      <div className="space-y-4">
        {detailError ? <ErrorAlert message={detailError} onRetry={() => setDetailTick((n) => n + 1)} /> : null}
        <div className="flex flex-wrap items-start justify-between gap-3">
          <div className="space-y-1">
            <div className="flex flex-wrap items-center gap-2">
              <h2 className="font-heading text-xl font-semibold tracking-tight">Coding run #{selectedRun.id}</h2>
              <StatusBadge value={selectedRun.status} />
            </div>
            <p className="text-muted-foreground text-sm">
              {selectedRun.project_name ? (
                <Link href={`/projects/detail/?id=${selectedRun.project_id}`} className="underline-offset-4 hover:underline">
                  {selectedRun.project_name}
                </Link>
              ) : (
                `Project #${selectedRun.project_id}`
              )}
              {selectedRun.project_slug ? <span className="font-mono"> /{selectedRun.project_slug}</span> : null}
              {" · "}
              {selectedRun.model || "model pending"}
              {selectedRun.profile_name ? ` · ${selectedRun.profile_name}` : ""}
            </p>
          </div>
          <div className="flex flex-wrap items-center gap-2">
            {isActiveStatus(selectedRun.status) ? (
              <Button variant="outline" size="sm" onClick={() => cancelRun(selectedRun)} disabled={actionBusy}>
                <XCircle /> {actionBusy ? "Cancelling…" : "Cancel run"}
              </Button>
            ) : null}
            <Button asChild variant="outline" size="sm">
              <Link href={`/projects/detail/?id=${selectedRun.project_id}`}>
                <ExternalLink /> Open project
              </Link>
            </Button>
          </div>
        </div>

        {selectedRun.error ? <ErrorAlert message={selectedRun.error} /> : null}

        {selectedRun.status === "awaiting_approval" && selectedRun.approval_id ? (
          <Alert>
            <ShieldCheck />
            <AlertTitle>Waiting for human publish approval #{selectedRun.approval_id}</AlertTitle>
            <AlertDescription className="space-y-2">
              <p>
                Changes are applied in the project workspace and the static audit has run. Nothing is published until a
                human approves this request.
              </p>
              <Button asChild size="sm" variant="outline">
                <Link href="/approvals">Review approval</Link>
              </Button>
            </AlertDescription>
          </Alert>
        ) : null}

        {selectedRun.status === "published" ? (
          <Alert>
            <CheckCircle2 />
            <AlertTitle>Changes published as a verified artifact</AlertTitle>
            <AlertDescription>
              The approved publish copied the workspace into a deployment directory and verified file hashes.
            </AlertDescription>
          </Alert>
        ) : null}

        <Card size="sm">
          <CardHeader>
            <CardDescription>Goal</CardDescription>
            <CardTitle className="text-base font-medium">{selectedRun.goal}</CardTitle>
            {selectedRun.instructions ? (
              <CardDescription className="whitespace-pre-wrap">Instructions: {selectedRun.instructions}</CardDescription>
            ) : null}
          </CardHeader>
          <CardContent className="space-y-3">
            {selectedRun.summary ? <p className="text-sm">{selectedRun.summary}</p> : null}
            <div className="grid gap-3 text-sm sm:grid-cols-2 lg:grid-cols-4">
              <div>
                <span className="text-muted-foreground text-xs">Steps</span>
                <p className="tabular-nums">
                  {selectedRun.steps_used}/{selectedRun.max_steps}
                </p>
              </div>
              <div>
                <span className="text-muted-foreground text-xs">Files changed</span>
                <p className="tabular-nums">{selectedRun.files_changed}</p>
              </div>
              <div>
                <span className="text-muted-foreground text-xs">Tokens</span>
                <p className="tabular-nums">{selectedRun.total_tokens}</p>
              </div>
              <div>
                <span className="text-muted-foreground text-xs">Approval</span>
                <p>
                  {selectedRun.approval_id ? (
                    <Link href="/approvals" className="underline-offset-4 hover:underline">
                      #{selectedRun.approval_id}
                    </Link>
                  ) : (
                    "—"
                  )}
                </p>
              </div>
              <div>
                <span className="text-muted-foreground text-xs">Created</span>
                <p className="text-xs">{fmtTime(selectedRun.created_at)}</p>
              </div>
              <div>
                <span className="text-muted-foreground text-xs">Started</span>
                <p className="text-xs">{fmtTime(selectedRun.started_at)}</p>
              </div>
              <div>
                <span className="text-muted-foreground text-xs">Finished</span>
                <p className="text-xs">{fmtTime(selectedRun.finished_at)}</p>
              </div>
              <div>
                <span className="text-muted-foreground text-xs">Project</span>
                <p className="font-mono text-xs">#{selectedRun.project_id}</p>
              </div>
            </div>
          </CardContent>
        </Card>

        {isActiveStatus(selectedRun.status) ? (
          <p className="text-muted-foreground flex items-center gap-2 text-xs">
            <RefreshCw className="size-3.5 animate-spin" />
            Run is {selectedRun.status}; this page polls persisted steps every 2 seconds. The model call runs in the
            background until done or cancelled.
          </p>
        ) : null}

        <div className="space-y-3">
          <div className="flex items-center justify-between gap-2">
            <h3 className="font-medium text-sm">Persisted steps ({steps.length})</h3>
          </div>
          {steps.length === 0 && isActiveStatus(selectedRun.status) ? (
            <EmptyState
              icon={<PlayCircle className="size-5" />}
              title="Waiting for the first step"
              description="The connected model is reading the real workspace snapshot. No fake progress is shown; the first step appears when a real model response has been validated and applied."
            />
          ) : steps.length === 0 ? (
            <EmptyState
              icon={<FileCode2 className="size-5" />}
              title="No steps recorded"
              description={
                selectedRun.status === "failed"
                  ? selectedRun.error || "The run failed before any step was recorded."
                  : "This run finished without recording any model steps."
              }
            />
          ) : (
            steps.map((step) => <StepCard key={step.id} step={step} />)
          )}
        </div>
      </div>
    );
  }

  return (
    <div className="space-y-6">
      <PageHeader
        title="Coding"
        description="Autonomous, bounded coding runs that edit real project files, run the static audit, and stop at a human publish approval gate."
        actions={
          <>
            {projects.length > 0 ? (
              <Button size="sm" onClick={() => openNewDialog()}>
                <Plus /> New coding run
              </Button>
            ) : (
              <Button asChild size="sm">
                <Link href="/projects">
                  <Plus /> Create a project first
                </Link>
              </Button>
            )}
            <Button variant="outline" size="sm" onClick={() => reload()} disabled={loading}>
              <RefreshCw className={loading && !data ? "animate-spin" : ""} /> Refresh
            </Button>
          </>
        }
      />

      {error ? <ErrorAlert message={error} onRetry={() => reload()} /> : null}
      {actionError ? <ErrorAlert message={actionError} /> : null}
      {notice ? (
        <Alert>
          <CheckCircle2 />
          <AlertTitle>Coding run</AlertTitle>
          <AlertDescription>{notice}</AlertDescription>
        </Alert>
      ) : null}

      {provider && !provider.configured ? (
        <Alert>
          <ShieldAlert />
          <AlertTitle>No model connection is active</AlertTitle>
          <AlertDescription className="space-y-2">
            <p>
              Autonomous coding needs a real model. Run starts return HTTP 503 until a connection is active; existing
              history remains visible.
            </p>
            <Button asChild size="sm" variant="outline">
              <Link href="/llm">Open LLM settings</Link>
            </Button>
          </AlertDescription>
        </Alert>
      ) : null}

      <div className="grid gap-4 xl:grid-cols-[minmax(300px,360px)_1fr]">
        <Card className="h-fit">
          <CardHeader>
            <div className="flex items-center justify-between gap-2">
              <div className="space-y-1">
                <CardTitle className="text-base">Run history</CardTitle>
                <CardDescription>
                  {runs.length} persisted run{runs.length === 1 ? "" : "s"}
                  {hasActiveRun ? " · active run polling" : ""}
                </CardDescription>
              </div>
              <Button size="xs" variant="outline" onClick={() => reload()} disabled={loading}>
                <RefreshCw className={loading && data ? "animate-spin" : ""} />
              </Button>
            </div>
          </CardHeader>
          <CardContent>
            {loading && !data ? (
              <TableSkeleton rows={5} />
            ) : runs.length === 0 ? (
              <EmptyState
                icon={<Code2 className="size-5" />}
                title="No coding runs yet"
                description="Start a run with a clear goal. Cairn asks the connected model for structured file actions, applies them inside the project workspace, audits the result, and stops before publishing."
                action={
                  projects.length > 0 ? (
                    <Button size="sm" onClick={() => openNewDialog()}>
                      <Plus /> New coding run
                    </Button>
                  ) : undefined
                }
              />
            ) : (
              <div className="space-y-2">
                {runs.map((r) => (
                  <button
                    key={r.id}
                    type="button"
                    onClick={() => setSelectedId(r.id)}
                    className={cn(
                      "w-full rounded-xl border p-3 text-left transition-colors hover:bg-muted/50",
                      selectedId === r.id ? "border-primary bg-primary/5" : "bg-card",
                    )}
                  >
                    <div className="flex flex-wrap items-center gap-2">
                      <span className="text-muted-foreground font-mono text-xs">#{r.id}</span>
                      <StatusBadge value={r.status} />
                    </div>
                    <p className="mt-1.5 line-clamp-2 text-sm font-medium">{r.goal}</p>
                    <p className="text-muted-foreground mt-1 truncate text-xs">
                      {r.project_name || `Project #${r.project_id}`} · {r.model || "model pending"}
                    </p>
                    <div className="text-muted-foreground mt-2 flex flex-wrap gap-x-3 gap-y-1 text-[11px]">
                      <span>
                        {r.steps_used}/{r.max_steps} steps
                      </span>
                      <span>{r.files_changed} files</span>
                      <span>{r.total_tokens} tokens</span>
                      <span>{fmtTime(r.created_at)}</span>
                    </div>
                  </button>
                ))}
              </div>
            )}
          </CardContent>
        </Card>

        <Card className="min-w-0">
          <CardContent className="p-4 sm:p-5">{content}</CardContent>
        </Card>
      </div>

      <Dialog open={dialogOpen} onOpenChange={setDialogOpen}>
        <DialogContent className="max-h-[90vh] overflow-y-auto sm:max-w-2xl">
          <DialogHeader>
            <DialogTitle>New autonomous coding run</DialogTitle>
            <DialogDescription>
              A connected model receives real workspace files and returns structured write/delete actions. Cairn
              validates and applies each action inside the project workspace, runs the static audit, and stops at a
              human publish approval. Every step is persisted.
            </DialogDescription>
          </DialogHeader>
          <form onSubmit={startRun} className="space-y-4">
            <div className="space-y-1.5">
              <Label>Project</Label>
              <Select value={formProject} onValueChange={setFormProject}>
                <SelectTrigger className="w-full">
                  <SelectValue placeholder="Select a project" />
                </SelectTrigger>
                <SelectContent>
                  {projects.map((p: Project) => (
                    <SelectItem key={p.id} value={String(p.id)}>
                      {p.name} (/{p.slug})
                    </SelectItem>
                  ))}
                </SelectContent>
              </Select>
            </div>
            <div className="space-y-1.5">
              <Label htmlFor="coding-goal">Goal</Label>
              <Textarea
                id="coding-goal"
                value={goal}
                onChange={(e) => setGoal(e.target.value)}
                rows={4}
                maxLength={2000}
                required
                placeholder="e.g. Add a responsive pricing section with three plans and a working contact form."
              />
              <p className="text-muted-foreground text-xs">Describe the outcome, not just a list of files.</p>
            </div>
            <div className="space-y-1.5">
              <Label htmlFor="coding-instructions">Instructions (optional)</Label>
              <Textarea
                id="coding-instructions"
                value={instructions}
                onChange={(e) => setInstructions(e.target.value)}
                rows={3}
                maxLength={4000}
                placeholder="Optional constraints: files to touch, design direction, acceptance checks, things to avoid."
              />
            </div>
            <div className="space-y-1.5">
              <Label htmlFor="coding-steps">Max model steps (1–8)</Label>
              <Input
                id="coding-steps"
                type="number"
                min={1}
                max={8}
                value={maxSteps}
                onChange={(e) => setMaxSteps(Math.max(1, Math.min(8, Number(e.target.value) || 1)))}
              />
              <p className="text-muted-foreground text-xs">
                Each step is one bounded model call that can apply at most 20 file actions. The run stops early when
                the model reports done.
              </p>
            </div>
            {startError ? <ErrorAlert message={startError} /> : null}
            {startError && /not configured/i.test(startError) ? (
              <p className="text-muted-foreground text-xs">
                Configure a real model in{" "}
                <Link href="/llm" className="underline underline-offset-4">
                  LLM settings
                </Link>
                .
              </p>
            ) : null}
            <DialogFooter>
              <Button type="button" variant="outline" onClick={() => setDialogOpen(false)}>
                Cancel
              </Button>
              <Button type="submit" disabled={starting || !formProject || !goal.trim()}>
                <PlayCircle /> {starting ? "Starting…" : "Start coding run"}
              </Button>
            </DialogFooter>
          </form>
        </DialogContent>
      </Dialog>
    </div>
  );
}

export default function CodingPage() {
  return (
    <React.Suspense fallback={<TableSkeleton rows={8} />}>
      <CodingPageInner />
    </React.Suspense>
  );
}
