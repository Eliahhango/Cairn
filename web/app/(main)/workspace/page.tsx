"use client";

import Link from "next/link";

import { CheckCircle2, FileCode2, FolderOpen, PlayCircle, ShieldAlert } from "lucide-react";

import { PageHeader } from "@/components/shared/page-header";
import { EmptyState, ErrorAlert, TableSkeleton } from "@/components/shared/states";
import { StatusBadge } from "@/components/shared/status-badge";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@/components/ui/card";
import { Tabs, TabsContent, TabsList, TabsTrigger } from "@/components/ui/tabs";
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "@/components/ui/table";
import { useAsyncData } from "@/hooks/use-async-data";
import { api, type Artifact, type Run } from "@/lib/api";
import { fmtBytes, fmtTime } from "@/lib/utils";

interface WorkspaceData {
  artifacts: (Artifact & { projectName: string })[];
  runs: (Run & { projectName: string })[];
  files: { projectId: number; projectName: string; paths: string[] }[];
}

export default function WorkspacePage() {
  const { data, loading, error, reload } = useAsyncData<WorkspaceData>(async () => {
    const { projects } = await api.listProjects();
    const details = await Promise.all(
      projects.map(async (p) => {
        const [artifactsRes, runsRes, filesRes] = await Promise.all([
          api.listArtifacts(p.id),
          api.listRuns(p.id),
          api.listFiles(p.id),
        ]);
        return { project: p, artifactsRes, runsRes, filesRes };
      }),
    );
    return {
      artifacts: details.flatMap((d) => d.artifactsRes.artifacts.map((a) => ({ ...a, projectName: d.project.name }))),
      runs: details.flatMap((d) => d.runsRes.runs.map((r) => ({ ...r, projectName: d.project.name }))),
      files: details.map((d) => ({
        projectId: d.project.id,
        projectName: d.project.name,
        paths: d.filesRes.files,
      })),
    };
  }, []);

  const artifacts = data?.artifacts ?? [];
  const runs = data?.runs ?? [];
  const files = data?.files ?? [];
  const totalFiles = files.reduce((sum, f) => sum + f.paths.length, 0);

  return (
    <div className="space-y-6">
      <PageHeader
        title="Workspace"
        description="Generated files, pipeline runs, and verified local deployment artifacts across all projects."
        actions={
          <Button variant="outline" size="sm" onClick={() => reload()} disabled={loading}>
            Refresh
          </Button>
        }
      />

      {error ? <ErrorAlert message={error} onRetry={() => reload()} /> : null}

      {loading && !data ? (
        <TableSkeleton rows={6} />
      ) : (
        <Tabs defaultValue="artifacts" className="gap-4">
          <TabsList>
            <TabsTrigger value="artifacts">Artifacts ({artifacts.length})</TabsTrigger>
            <TabsTrigger value="runs">Runs ({runs.length})</TabsTrigger>
            <TabsTrigger value="files">Files ({totalFiles})</TabsTrigger>
          </TabsList>

          <TabsContent value="artifacts" className="space-y-3">
            {artifacts.length === 0 ? (
              <EmptyState
                icon={<ShieldAlert className="size-5" />}
                title="No artifacts published"
                description="Artifacts appear only after a publish approval is approved and destination verification succeeds."
              />
            ) : (
              <div className="grid gap-4 lg:grid-cols-2">
                {artifacts.map((a) => (
                  <Card key={a.id} size="sm">
                    <CardHeader>
                      <div className="flex flex-wrap items-center gap-2">
                        <CardTitle className="text-sm">
                          {a.projectName} · v{a.version}
                        </CardTitle>
                        <Badge variant={a.verified ? "default" : "outline"} className="gap-1">
                          {a.verified ? <CheckCircle2 className="size-3" /> : null}
                          {a.verified ? "verified" : "unverified"}
                        </Badge>
                      </div>
                      <CardDescription className="break-all font-mono text-xs">{a.path}</CardDescription>
                    </CardHeader>
                    <CardContent className="grid gap-2 text-xs sm:grid-cols-2">
                      <div>
                        <span className="text-muted-foreground">Project</span>
                        <p>
                          <Link href={`/projects/detail/?id=${a.project_id}`} className="hover:underline">
                            #{a.project_id}
                          </Link>
                        </p>
                      </div>
                      <div>
                        <span className="text-muted-foreground">Published</span>
                        <p>{fmtTime(a.created_at)}</p>
                      </div>
                      <div>
                        <span className="text-muted-foreground">Files / size</span>
                        <p>
                          {a.file_count} · {fmtBytes(a.size_bytes)}
                        </p>
                      </div>
                      <div>
                        <span className="text-muted-foreground">SHA-256</span>
                        <p className="break-all font-mono">{a.sha256}</p>
                      </div>
                    </CardContent>
                  </Card>
                ))}
              </div>
            )}
          </TabsContent>

          <TabsContent value="runs">
            {runs.length === 0 ? (
              <EmptyState
                icon={<PlayCircle className="size-5" />}
                title="No pipeline runs"
                description="Run the pipeline from a project page to create persisted runs bounded by a step budget."
              />
            ) : (
              <div className="rounded-xl border">
                <Table>
                  <TableHeader>
                    <TableRow>
                      <TableHead>Run</TableHead>
                      <TableHead>Project</TableHead>
                      <TableHead>Status</TableHead>
                      <TableHead>Steps</TableHead>
                      <TableHead>Created</TableHead>
                      <TableHead>Error</TableHead>
                    </TableRow>
                  </TableHeader>
                  <TableBody>
                    {runs.map((r) => (
                      <TableRow key={r.id}>
                        <TableCell className="font-mono text-xs">#{r.id}</TableCell>
                        <TableCell>
                          <Link href={`/projects/detail/?id=${r.project_id}`} className="hover:underline">
                            {r.projectName}
                          </Link>
                        </TableCell>
                        <TableCell>
                          <StatusBadge value={r.status} />
                        </TableCell>
                        <TableCell className="tabular-nums">
                          {r.steps_used}/{r.max_steps}
                        </TableCell>
                        <TableCell className="text-muted-foreground text-xs">{fmtTime(r.created_at)}</TableCell>
                        <TableCell className="max-w-xs truncate text-destructive text-xs">{r.error || "—"}</TableCell>
                      </TableRow>
                    ))}
                  </TableBody>
                </Table>
              </div>
            )}
          </TabsContent>

          <TabsContent value="files" className="space-y-4">
            {files.length === 0 ? (
              <EmptyState
                icon={<FolderOpen className="size-5" />}
                title="No project workspaces"
                description="Create a project to start generating files."
              />
            ) : (
              files.map((group) => (
                <Card key={group.projectId} size="sm">
                  <CardHeader>
                    <CardTitle className="flex items-center gap-2 text-sm">
                      <FileCode2 className="size-4" /> {group.projectName}
                    </CardTitle>
                    <CardDescription>
                      {group.paths.length} files ·{" "}
                      <Link href={`/projects/detail/?id=${group.projectId}`} className="hover:underline">
                        open project
                      </Link>
                    </CardDescription>
                  </CardHeader>
                  <CardContent>
                    {group.paths.length === 0 ? (
                      <p className="text-muted-foreground text-sm">Workspace is empty. Generate template files first.</p>
                    ) : (
                      <div className="flex flex-wrap gap-1.5">
                        {group.paths.map((p) => (
                          <Badge key={p} variant="outline" className="font-mono text-xs font-normal">
                            {p}
                          </Badge>
                        ))}
                      </div>
                    )}
                  </CardContent>
                </Card>
              ))
            )}
          </TabsContent>
        </Tabs>
      )}
    </div>
  );
}
