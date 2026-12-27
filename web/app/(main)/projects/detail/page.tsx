"use client";

import * as React from "react";
import Link from "next/link";
import { useSearchParams } from "next/navigation";

import {
  ArrowLeft,
  Bug,
  CheckCircle2,
  Code2,
  FileCode2,
  Globe,
  Hammer,
  ListChecks,
  PlayCircle,
  RefreshCw,
  ShieldAlert,
  Trash2,
} from "lucide-react";

import { PageHeader } from "@/components/shared/page-header";
import { EmptyState, ErrorAlert, TableSkeleton } from "@/components/shared/states";
import { StatusBadge } from "@/components/shared/status-badge";
import { Alert, AlertDescription, AlertTitle } from "@/components/ui/alert";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@/components/ui/card";
import { Tabs, TabsContent, TabsList, TabsTrigger } from "@/components/ui/tabs";
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "@/components/ui/table";
import { useAsyncData } from "@/hooks/use-async-data";
import { api, notifyRefresh } from "@/lib/api";
import { fmtBytes, fmtTime } from "@/lib/utils";

function ProjectDetailInner() {
  const searchParams = useSearchParams();
  const rawId = searchParams.get("id");
  const id = rawId ? Number(rawId) : NaN;

  const { data, loading, error, reload } = useAsyncData(
    async () => {
      if (!Number.isFinite(id) || id <= 0) throw new Error("Invalid project id.");
      return api.getProject(id);
    },
    [id],
  );

  const [actionBusy, setActionBusy] = React.useState<string | null>(null);
  const [actionError, setActionError] = React.useState("");
  const [notice, setNotice] = React.useState("");

  async function runAction(name: string, fn: () => Promise<string>) {
    setActionBusy(name);
    setActionError("");
    setNotice("");
    try {
      const message = await fn();
      setNotice(message);
      notifyRefresh();
      await reload(true);
    } catch (err) {
      setActionError(err instanceof Error ? err.message : "Action failed.");
    } finally {
      setActionBusy(null);
    }
  }

  if (!Number.isFinite(id) || id <= 0) {
    return (
      <div className="space-y-4">
        <ErrorAlert message="Missing or invalid project id." />
        <Button asChild variant="outline" size="sm">
          <Link href="/projects">
            <ArrowLeft /> Back to projects
          </Link>
        </Button>
      </div>
    );
  }

  return (
    <div className="space-y-6">
      <div>
        <Button asChild variant="ghost" size="sm" className="-ml-2 text-muted-foreground">
          <Link href="/projects">
            <ArrowLeft /> Projects
          </Link>
        </Button>
      </div>

      {loading && !data ? (
        <TableSkeleton rows={8} />
      ) : error && !data ? (
        <ErrorAlert message={error} onRetry={() => reload()} />
      ) : data ? (
        <>
          <PageHeader
            title={data.project.name}
            description={data.project.description || `Workspace /${data.project.slug} · template ${data.project.template}`}
            actions={
              <>
                <Button asChild size="sm">
                  <Link href={`/website/?project=${data.project.id}`}>
                    <Globe /> Website maker
                  </Link>
                </Button>
                <Button asChild size="sm" variant="outline">
                  <Link href={`/coding?project=${data.project.id}&new=1`}>
                    <Code2 /> New coding run
                  </Link>
                </Button>
                <StatusBadge value={data.project.status} className="h-7 px-2.5" />
                <Button variant="outline" size="sm" onClick={() => reload()} disabled={loading}>
                  <RefreshCw className={loading ? "animate-spin" : ""} /> Refresh
                </Button>
              </>
            }
          />

          <div className="grid gap-4 sm:grid-cols-2 xl:grid-cols-4">
            <Button
              variant="outline"
              className="h-auto justify-start py-3"
              disabled={actionBusy !== null}
              onClick={() =>
                runAction("generate", async () => {
                  const res = await api.generate(id);
                  return `Generated ${res.files.length} template files.`;
                })
              }
            >
              <Hammer /> {actionBusy === "generate" ? "Generating…" : "Generate template files"}
            </Button>
            <Button
              variant="outline"
              className="h-auto justify-start py-3"
              disabled={actionBusy !== null}
              onClick={() =>
                runAction("audit", async () => {
                  const res = await api.audit(id);
                  return `Scanned ${res.files_scanned} files and stored ${res.findings.length} findings.`;
                })
              }
            >
              <ListChecks /> {actionBusy === "audit" ? "Scanning…" : "Run static audit"}
            </Button>
            <Button
              variant="outline"
              className="h-auto justify-start py-3"
              disabled={actionBusy !== null}
              onClick={() =>
                runAction("run", async () => {
                  const res = await api.runPipeline(id);
                  return res.approval
                    ? `Run #${res.run.id} finished at the approval gate (approval #${res.approval.id}).`
                    : `Run #${res.run.id} finished with status ${res.run.status}.`;
                })
              }
            >
              <PlayCircle /> {actionBusy === "run" ? "Running…" : "Run pipeline (stops at approval)"}
            </Button>
            <Button
              variant="destructive"
              className="h-auto justify-start py-3"
              disabled={actionBusy !== null}
              onClick={() =>
                runAction("delete", async () => {
                  const res = await api.requestDelete(id);
                  return `Delete approval #${res.approval.id} requested. Nothing is deleted until it is approved.`;
                })
              }
            >
              <Trash2 /> {actionBusy === "delete" ? "Requesting…" : "Request deletion"}
            </Button>
          </div>

          {actionError ? <ErrorAlert message={actionError} /> : null}
          {notice ? (
            <Alert>
              <CheckCircle2 />
              <AlertTitle>Action completed</AlertTitle>
              <AlertDescription>{notice}</AlertDescription>
            </Alert>
          ) : null}
          {error ? <ErrorAlert message={error} onRetry={() => reload()} /> : null}

          <Tabs defaultValue="overview" className="gap-4">
            <TabsList>
              <TabsTrigger value="overview">Overview</TabsTrigger>
              <TabsTrigger value="findings">Findings ({data.findings.length})</TabsTrigger>
              <TabsTrigger value="runs">Runs ({data.runs.length})</TabsTrigger>
              <TabsTrigger value="artifacts">Artifacts ({data.artifacts.length})</TabsTrigger>
              <TabsTrigger value="files">Files ({data.files.length})</TabsTrigger>
            </TabsList>

            <TabsContent value="overview" className="space-y-4">
              <div className="grid gap-4 md:grid-cols-3">
                <Card size="sm">
                  <CardHeader>
                    <CardDescription>Slug</CardDescription>
                    <CardTitle className="font-mono text-sm">{data.project.slug}</CardTitle>
                  </CardHeader>
                </Card>
                <Card size="sm">
                  <CardHeader>
                    <CardDescription>Template</CardDescription>
                    <CardTitle className="text-sm capitalize">{data.project.template}</CardTitle>
                  </CardHeader>
                </Card>
                <Card size="sm">
                  <CardHeader>
                    <CardDescription>Updated</CardDescription>
                    <CardTitle className="text-sm">{fmtTime(data.project.updated_at)}</CardTitle>
                  </CardHeader>
                </Card>
              </div>
              <Card>
                <CardHeader>
                  <CardTitle>Workflow</CardTitle>
                  <CardDescription>
                    Generate writes real template files. Audit scans them and replaces prior findings. The pipeline
                    generates, audits, then stops at a human publish approval. Coding runs let a connected model edit
                    real workspace files through validated actions, then run the same audit and publish gate.
                  </CardDescription>
                </CardHeader>
                <CardContent className="space-y-3 text-muted-foreground text-sm">
                  <p>
                    Project id #{data.project.id}. Deletion and publishing both require explicit approval from the
                    Approvals page. Coding runs never publish on their own.
                  </p>
                  <div className="flex flex-wrap gap-2">
                    <Button asChild size="sm" variant="outline">
                      <Link href={`/website/?project=${data.project.id}`}>
                        <Globe /> Open website maker
                      </Link>
                    </Button>
                    <Button asChild size="sm" variant="outline">
                      <Link href={`/coding?project=${data.project.id}&new=1`}>
                        <Code2 /> Start an autonomous coding run
                      </Link>
                    </Button>
                  </div>
                </CardContent>
              </Card>
            </TabsContent>

            <TabsContent value="findings">
              {data.findings.length === 0 ? (
                <EmptyState
                  icon={<CheckCircle2 className="size-5" />}
                  title="No findings"
                  description="Generate files and run the static audit. A clean rescan leaves zero findings."
                />
              ) : (
                <div className="space-y-2">
                  {data.findings.map((f) => (
                    <Card key={f.id} size="sm">
                      <CardHeader>
                        <div className="flex flex-wrap items-center gap-2">
                          <StatusBadge value={f.severity} />
                          <CardTitle className="text-sm">{f.title}</CardTitle>
                        </div>
                        <CardDescription className="font-mono text-xs">
                          {f.path}
                          {f.line ? `:${f.line}` : ""} · rule {f.rule_id}
                        </CardDescription>
                      </CardHeader>
                      <CardContent className="space-y-2 text-sm">
                        {f.excerpt ? (
                          <pre className="overflow-x-auto rounded-lg bg-muted p-2.5 font-mono text-xs">{f.excerpt}</pre>
                        ) : null}
                        <p className="text-muted-foreground">{f.recommendation}</p>
                      </CardContent>
                    </Card>
                  ))}
                </div>
              )}
            </TabsContent>

            <TabsContent value="runs">
              {data.runs.length === 0 ? (
                <EmptyState
                  icon={<PlayCircle className="size-5" />}
                  title="No runs yet"
                  description="Run the pipeline to create a persisted run and a publish approval gate."
                />
              ) : (
                <div className="rounded-xl border">
                  <Table>
                    <TableHeader>
                      <TableRow>
                        <TableHead>Run</TableHead>
                        <TableHead>Status</TableHead>
                        <TableHead>Steps</TableHead>
                        <TableHead>Approval</TableHead>
                        <TableHead>Created</TableHead>
                        <TableHead>Error</TableHead>
                      </TableRow>
                    </TableHeader>
                    <TableBody>
                      {data.runs.map((r) => (
                        <TableRow key={r.id}>
                          <TableCell className="font-mono text-xs">#{r.id}</TableCell>
                          <TableCell>
                            <StatusBadge value={r.status} />
                          </TableCell>
                          <TableCell className="tabular-nums">
                            {r.steps_used}/{r.max_steps}
                          </TableCell>
                          <TableCell>{r.approval_id ? `#${r.approval_id}` : "—"}</TableCell>
                          <TableCell className="text-muted-foreground text-xs">{fmtTime(r.created_at)}</TableCell>
                          <TableCell className="max-w-xs truncate text-destructive text-xs">{r.error || "—"}</TableCell>
                        </TableRow>
                      ))}
                    </TableBody>
                  </Table>
                </div>
              )}
            </TabsContent>

            <TabsContent value="artifacts">
              {data.artifacts.length === 0 ? (
                <EmptyState
                  icon={<ShieldAlert className="size-5" />}
                  title="No published artifacts"
                  description="Approve a publish request to copy and SHA-256 verify files into a deployments directory."
                />
              ) : (
                <div className="space-y-2">
                  {data.artifacts.map((a) => (
                    <Card key={a.id} size="sm">
                      <CardHeader>
                        <div className="flex flex-wrap items-center gap-2">
                          <CardTitle className="text-sm">Version {a.version}</CardTitle>
                          <Badge variant={a.verified ? "default" : "outline"}>{a.verified ? "verified" : "unverified"}</Badge>
                        </div>
                        <CardDescription className="font-mono text-xs">{a.path}</CardDescription>
                      </CardHeader>
                      <CardContent className="grid gap-2 text-xs sm:grid-cols-2 lg:grid-cols-4">
                        <div>
                          <span className="text-muted-foreground">SHA-256</span>
                          <p className="break-all font-mono">{a.sha256}</p>
                        </div>
                        <div>
                          <span className="text-muted-foreground">Size</span>
                          <p>{fmtBytes(a.size_bytes)}</p>
                        </div>
                        <div>
                          <span className="text-muted-foreground">Files</span>
                          <p>{a.file_count}</p>
                        </div>
                        <div>
                          <span className="text-muted-foreground">Published</span>
                          <p>{fmtTime(a.created_at)}</p>
                        </div>
                      </CardContent>
                    </Card>
                  ))}
                </div>
              )}
            </TabsContent>

            <TabsContent value="files">
              {data.files.length === 0 ? (
                <EmptyState
                  icon={<FileCode2 className="size-5" />}
                  title="Workspace is empty"
                  description="Use Generate template files to write the real project scaffold."
                />
              ) : (
                <div className="rounded-xl border">
                  <Table>
                    <TableHeader>
                      <TableRow>
                        <TableHead>File</TableHead>
                      </TableRow>
                    </TableHeader>
                    <TableBody>
                      {data.files.map((f) => (
                        <TableRow key={f}>
                          <TableCell className="font-mono text-xs">{f}</TableCell>
                        </TableRow>
                      ))}
                    </TableBody>
                  </Table>
                </div>
              )}
            </TabsContent>
          </Tabs>
        </>
      ) : null}
    </div>
  );
}

export default function ProjectDetailPage() {
  return (
    <React.Suspense fallback={<TableSkeleton rows={8} />}>
      <ProjectDetailInner />
    </React.Suspense>
  );
}
