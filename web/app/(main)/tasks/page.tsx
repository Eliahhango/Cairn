"use client";

import * as React from "react";
import Link from "next/link";

import {
  Archive,
  ArchiveRestore,
  ListTodo,
  Pin,
  PinOff,
  Play,
  Plus,
  RotateCcw,
  Square,
  Trash2,
} from "lucide-react";

import { PageHeader } from "@/components/shared/page-header";
import { EmptyState, ErrorAlert, TableSkeleton } from "@/components/shared/states";
import { StatusBadge } from "@/components/shared/status-badge";
import { Button } from "@/components/ui/button";
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
  DialogTrigger,
} from "@/components/ui/dialog";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@/components/ui/select";
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "@/components/ui/table";
import { Textarea } from "@/components/ui/textarea";
import { useAsyncData } from "@/hooks/use-async-data";
import { api, notifyRefresh, type Project, type Task } from "@/lib/api";
import { fmtTime } from "@/lib/utils";

const ACTIONS = [
  { value: "pipeline", label: "Pipeline (generate + audit + approval gate)" },
  { value: "generate", label: "Generate project files" },
  { value: "audit", label: "Static audit scan" },
  { value: "delete_request", label: "Request project deletion (approval gated)" },
];

function CreateTaskDialog({ projects, onCreated }: { projects: Project[]; onCreated: () => void }) {
  const [open, setOpen] = React.useState(false);
  const [title, setTitle] = React.useState("");
  const [description, setDescription] = React.useState("");
  const [projectId, setProjectId] = React.useState(projects[0] ? String(projects[0].id) : "");
  const [action, setAction] = React.useState("pipeline");
  const [priority, setPriority] = React.useState("3");
  const [busy, setBusy] = React.useState(false);
  const [error, setError] = React.useState("");

  React.useEffect(() => {
    if (!projectId && projects[0]) setProjectId(String(projects[0].id));
  }, [projects, projectId]);

  async function handleSubmit(e: React.FormEvent) {
    e.preventDefault();
    setBusy(true);
    setError("");
    try {
      await api.createTask({
        title,
        description,
        project_id: Number(projectId),
        action,
        priority: Number(priority),
      });
      notifyRefresh();
      onCreated();
      setOpen(false);
      setTitle("");
      setDescription("");
      setAction("pipeline");
      setPriority("3");
    } catch (err) {
      setError(err instanceof Error ? err.message : "Create failed.");
    } finally {
      setBusy(false);
    }
  }

  return (
    <Dialog open={open} onOpenChange={(v) => { setOpen(v); if (!v) setError(""); }}>
      <DialogTrigger asChild>
        <Button size="sm" disabled={projects.length === 0}>
          <Plus /> New task
        </Button>
      </DialogTrigger>
      <DialogContent className="sm:max-w-lg">
        <DialogHeader>
          <DialogTitle>New task</DialogTitle>
          <DialogDescription>
            A persisted work order that executes a real Cairn orchestrator action against a project workspace.
          </DialogDescription>
        </DialogHeader>
        <form onSubmit={handleSubmit} className="space-y-4">
          <div className="grid gap-4 sm:grid-cols-2">
            <div className="space-y-1.5">
              <Label htmlFor="task-title">Title</Label>
              <Input id="task-title" value={title} onChange={(e) => setTitle(e.target.value)} required maxLength={160} />
            </div>
            <div className="space-y-1.5">
              <Label htmlFor="task-project">Project</Label>
              <Select value={projectId} onValueChange={setProjectId}>
                <SelectTrigger id="task-project" className="w-full">
                  <SelectValue placeholder="Select project" />
                </SelectTrigger>
                <SelectContent>
                  {projects.map((p) => (
                    <SelectItem key={p.id} value={String(p.id)}>
                      {p.name} (/{p.slug})
                    </SelectItem>
                  ))}
                </SelectContent>
              </Select>
            </div>
          </div>
          <div className="grid gap-4 sm:grid-cols-2">
            <div className="space-y-1.5">
              <Label htmlFor="task-action">Action</Label>
              <Select value={action} onValueChange={setAction}>
                <SelectTrigger id="task-action" className="w-full">
                  <SelectValue />
                </SelectTrigger>
                <SelectContent>
                  {ACTIONS.map((a) => (
                    <SelectItem key={a.value} value={a.value}>
                      {a.label}
                    </SelectItem>
                  ))}
                </SelectContent>
              </Select>
            </div>
            <div className="space-y-1.5">
              <Label htmlFor="task-priority">Priority (1 high – 5 low)</Label>
              <Select value={priority} onValueChange={setPriority}>
                <SelectTrigger id="task-priority" className="w-full">
                  <SelectValue />
                </SelectTrigger>
                <SelectContent>
                  {["1", "2", "3", "4", "5"].map((p) => (
                    <SelectItem key={p} value={p}>
                      {p}
                    </SelectItem>
                  ))}
                </SelectContent>
              </Select>
            </div>
          </div>
          <div className="space-y-1.5">
            <Label htmlFor="task-description">Description</Label>
            <Textarea
              id="task-description"
              value={description}
              onChange={(e) => setDescription(e.target.value)}
              rows={3}
              maxLength={1000}
            />
          </div>
          {error ? <p className="text-destructive text-sm">{error}</p> : null}
          <DialogFooter>
            <Button type="button" variant="outline" onClick={() => setOpen(false)}>
              Cancel
            </Button>
            <Button type="submit" disabled={busy || !title.trim() || !projectId}>
              {busy ? "Creating…" : "Create task"}
            </Button>
          </DialogFooter>
        </form>
      </DialogContent>
    </Dialog>
  );
}

export default function TasksPage() {
  const [status, setStatus] = React.useState("all");
  const { data, loading, error, reload } = useAsyncData(
    async () => {
      const [tasksRes, projectsRes] = await Promise.all([
        api.listTasks(status === "all" ? {} : { status }),
        api.listProjects(),
      ]);
      return { tasks: tasksRes.tasks, projects: projectsRes.projects };
    },
    [status],
  );
  const [busyId, setBusyId] = React.useState<number | null>(null);
  const [actionError, setActionError] = React.useState("");
  const [expanded, setExpanded] = React.useState<number | null>(null);

  const projectById = React.useMemo(() => {
    const m = new Map<number, Project>();
    for (const p of data?.projects ?? []) m.set(p.id, p);
    return m;
  }, [data]);

  async function act(id: number, fn: () => Promise<unknown>) {
    setBusyId(id);
    setActionError("");
    try {
      await fn();
      notifyRefresh();
      await reload(true);
    } catch (err) {
      setActionError(err instanceof Error ? err.message : "Action failed.");
    } finally {
      setBusyId(null);
    }
  }

  const statuses = ["all", "pending", "completed", "failed", "cancelled", "archived"];
  const tasks: Task[] = data?.tasks ?? [];

  return (
    <div className="space-y-6">
      <PageHeader
        title="Tasks"
        description="Real work orders tied to projects. Running a task executes the selected orchestrator action and records audit events."
        actions={
          <>
            <Button variant="outline" size="sm" onClick={() => reload()} disabled={loading}>
              Refresh
            </Button>
            <CreateTaskDialog projects={data?.projects ?? []} onCreated={() => reload(true)} />
          </>
        }
      />

      {error ? <ErrorAlert message={error} onRetry={() => reload()} /> : null}
      {actionError ? <ErrorAlert message={actionError} /> : null}

      <div className="flex flex-wrap gap-1.5">
        {statuses.map((s) => (
          <Button
            key={s}
            variant={status === s ? "default" : "outline"}
            size="xs"
            className="capitalize"
            onClick={() => setStatus(s)}
          >
            {s}
          </Button>
        ))}
      </div>

      {loading && !data ? (
        <TableSkeleton />
      ) : tasks.length === 0 ? (
        <EmptyState
          icon={<ListTodo className="size-5" />}
          title="No tasks yet"
          description={
            data?.projects.length === 0
              ? "Create a project first; tasks execute real actions against a project workspace."
              : "Create a task to run project generation, static auditing, the full pipeline, or a delete request."
          }
        />
      ) : (
        <div className="rounded-xl border">
          <Table>
            <TableHeader>
              <TableRow>
                <TableHead>Task</TableHead>
                <TableHead>Project</TableHead>
                <TableHead>Action</TableHead>
                <TableHead>Status</TableHead>
                <TableHead className="hidden lg:table-cell">Updated</TableHead>
                <TableHead className="text-right">Controls</TableHead>
              </TableRow>
            </TableHeader>
            <TableBody>
              {tasks.map((t) => {
                const project = projectById.get(t.project_id);
                const busy = busyId === t.id;
                const open = expanded === t.id;
                return (
                  <React.Fragment key={t.id}>
                    <TableRow>
                      <TableCell>
                        <button
                          type="button"
                          className="flex items-start gap-1.5 text-left"
                          onClick={() => setExpanded(open ? null : t.id)}
                        >
                          {t.pinned ? <Pin className="mt-0.5 size-3.5 text-amber-500" /> : null}
                          <span>
                            <span className="block font-medium">{t.title}</span>
                            <span className="text-muted-foreground text-xs">
                              #{t.id} · priority {t.priority}
                              {t.description ? ` · ${t.description}` : ""}
                            </span>
                          </span>
                        </button>
                      </TableCell>
                      <TableCell>
                        {project ? (
                          <Link href={`/projects/detail/?id=${project.id}`} className="text-sm hover:underline">
                            {project.name}
                          </Link>
                        ) : (
                          <span className="text-muted-foreground text-sm">#{t.project_id}</span>
                        )}
                      </TableCell>
                      <TableCell className="font-mono text-xs">{t.action}</TableCell>
                      <TableCell>
                        <StatusBadge value={t.status} />
                      </TableCell>
                      <TableCell className="hidden text-muted-foreground text-xs lg:table-cell">
                        {fmtTime(t.updated_at)}
                      </TableCell>
                      <TableCell>
                        <div className="flex justify-end gap-1">
                          {["pending", "failed", "cancelled"].includes(t.status) ? (
                            <Button
                              size="icon-sm"
                              variant="ghost"
                              title="Run task"
                              disabled={busy}
                              onClick={() => act(t.id, () => api.runTask(t.id))}
                            >
                              {t.status === "failed" || t.status === "cancelled" ? <RotateCcw /> : <Play />}
                            </Button>
                          ) : null}
                          {t.status === "pending" ? (
                            <Button
                              size="icon-sm"
                              variant="ghost"
                              title="Cancel task"
                              disabled={busy}
                              onClick={() => act(t.id, () => api.cancelTask(t.id))}
                            >
                              <Square />
                            </Button>
                          ) : null}
                          {t.status !== "archived" && t.status !== "running" ? (
                            <Button
                              size="icon-sm"
                              variant="ghost"
                              title="Pin or unpin"
                              disabled={busy}
                              onClick={() => act(t.id, () => api.updateTask(t.id, { pinned: !t.pinned }))}
                            >
                              {t.pinned ? <PinOff /> : <Pin />}
                            </Button>
                          ) : null}
                          {t.status === "archived" ? (
                            <Button
                              size="icon-sm"
                              variant="ghost"
                              title="Restore task"
                              disabled={busy}
                              onClick={() => act(t.id, () => api.restoreTask(t.id))}
                            >
                              <ArchiveRestore />
                            </Button>
                          ) : (
                            <Button
                              size="icon-sm"
                              variant="ghost"
                              title="Archive task"
                              disabled={busy || t.status === "running"}
                              onClick={() => act(t.id, () => api.archiveTask(t.id))}
                            >
                              <Archive />
                            </Button>
                          )}
                          <Button
                            size="icon-sm"
                            variant="ghost"
                            className="text-destructive"
                            title="Delete task"
                            disabled={busy || t.status === "running"}
                            onClick={() => {
                              if (window.confirm(`Delete task "${t.title}"?`)) {
                                void act(t.id, () => api.deleteTask(t.id));
                              }
                            }}
                          >
                            <Trash2 />
                          </Button>
                        </div>
                      </TableCell>
                    </TableRow>
                    {open ? (
                      <TableRow>
                        <TableCell colSpan={6} className="bg-muted/30">
                          <div className="grid gap-2 text-sm md:grid-cols-2">
                            <div>
                              <p className="text-muted-foreground text-xs font-medium">Result</p>
                              <p className="whitespace-pre-wrap">{t.result || "—"}</p>
                            </div>
                            <div>
                              <p className="text-muted-foreground text-xs font-medium">Details</p>
                              <p>Created {fmtTime(t.created_at)}</p>
                              {t.started_at ? <p>Started {fmtTime(t.started_at)}</p> : null}
                              {t.finished_at ? <p>Finished {fmtTime(t.finished_at)}</p> : null}
                              {t.run_id ? <p>Run #{t.run_id}</p> : null}
                              {t.approval_id ? (
                                <p>
                                  Approval #{t.approval_id} ·{" "}
                                  <Link href="/approvals" className="underline">
                                    review approvals
                                  </Link>
                                </p>
                              ) : null}
                              {t.error ? <p className="text-destructive">Error: {t.error}</p> : null}
                            </div>
                          </div>
                        </TableCell>
                      </TableRow>
                    ) : null}
                  </React.Fragment>
                );
              })}
            </TableBody>
          </Table>
        </div>
      )}
    </div>
  );
}
