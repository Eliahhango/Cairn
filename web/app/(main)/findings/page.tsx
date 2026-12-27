"use client";

import * as React from "react";
import Link from "next/link";

import { ArrowRight, Bug, Filter } from "lucide-react";

import { PageHeader } from "@/components/shared/page-header";
import { EmptyState, ErrorAlert, TableSkeleton } from "@/components/shared/states";
import { StatusBadge } from "@/components/shared/status-badge";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@/components/ui/select";
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "@/components/ui/table";
import { useAsyncData } from "@/hooks/use-async-data";
import { api, type Finding, type Project } from "@/lib/api";
import { fmtTime } from "@/lib/utils";

interface FindingWithProject extends Finding {
  projectName: string;
  projectSlug: string;
}

export default function FindingsPage() {
  const [severity, setSeverity] = React.useState("all");
  const [projectFilter, setProjectFilter] = React.useState("all");

  const { data, loading, error, reload } = useAsyncData(async () => {
    const { projects } = await api.listProjects();
    const groups = await Promise.all(
      projects.map(async (project: Project) => {
        const { findings } = await api.listFindings(project.id);
        return findings.map((f) => ({
          ...f,
          projectName: project.name,
          projectSlug: project.slug,
        }));
      }),
    );
    return { projects, findings: groups.flat() as FindingWithProject[] };
  }, []);

  const findings = data?.findings ?? [];
  const projects = data?.projects ?? [];
  const filtered = findings.filter((f) => {
    if (severity !== "all" && f.severity !== severity) return false;
    if (projectFilter !== "all" && String(f.project_id) !== projectFilter) return false;
    return true;
  });

  const severities = Array.from(new Set(findings.map((f) => f.severity))).sort();

  return (
    <div className="space-y-6">
      <PageHeader
        title="Findings"
        description="Static audit findings stored from real file scans, each with path, line, excerpt, and remediation advice."
        actions={
          <Button variant="outline" size="sm" onClick={() => reload()} disabled={loading}>
            Refresh
          </Button>
        }
      />

      {error ? <ErrorAlert message={error} onRetry={() => reload()} /> : null}

      <div className="flex flex-wrap items-center gap-2">
        <Filter className="size-4 text-muted-foreground" />
        <Select value={projectFilter} onValueChange={setProjectFilter}>
          <SelectTrigger size="sm" className="w-48">
            <SelectValue placeholder="Project" />
          </SelectTrigger>
          <SelectContent>
            <SelectItem value="all">All projects</SelectItem>
            {projects.map((p) => (
              <SelectItem key={p.id} value={String(p.id)}>
                {p.name}
              </SelectItem>
            ))}
          </SelectContent>
        </Select>
        <Select value={severity} onValueChange={setSeverity}>
          <SelectTrigger size="sm" className="w-40">
            <SelectValue placeholder="Severity" />
          </SelectTrigger>
          <SelectContent>
            <SelectItem value="all">All severities</SelectItem>
            {severities.map((s) => (
              <SelectItem key={s} value={s} className="capitalize">
                {s}
              </SelectItem>
            ))}
          </SelectContent>
        </Select>
        <Badge variant="outline" className="ml-auto">
          {filtered.length} of {findings.length}
        </Badge>
      </div>

      {loading && !data ? (
        <TableSkeleton rows={6} />
      ) : findings.length === 0 ? (
        <EmptyState
          icon={<Bug className="size-5" />}
          title="No findings recorded"
          description="Create and generate a project, then run its static audit. Findings only come from actual scanned files."
        />
      ) : filtered.length === 0 ? (
        <EmptyState title="No matching findings" description="Try clearing the project or severity filter." />
      ) : (
        <div className="rounded-xl border">
          <Table>
            <TableHeader>
              <TableRow>
                <TableHead>Severity</TableHead>
                <TableHead>Finding</TableHead>
                <TableHead>Location</TableHead>
                <TableHead className="hidden md:table-cell">Project</TableHead>
                <TableHead className="hidden lg:table-cell">Detected</TableHead>
                <TableHead className="w-10" />
              </TableRow>
            </TableHeader>
            <TableBody>
              {filtered.map((f) => (
                <TableRow key={f.id}>
                  <TableCell>
                    <StatusBadge value={f.severity} />
                  </TableCell>
                  <TableCell className="max-w-md">
                    <div className="font-medium">{f.title}</div>
                    <div className="truncate text-muted-foreground text-xs">{f.recommendation}</div>
                  </TableCell>
                  <TableCell className="font-mono text-xs">
                    {f.path}
                    {f.line ? `:${f.line}` : ""}
                  </TableCell>
                  <TableCell className="hidden md:table-cell">
                    <Link href={`/projects/detail/?id=${f.project_id}`} className="hover:underline">
                      {f.projectName}
                    </Link>
                    <div className="text-muted-foreground text-xs">/{f.projectSlug}</div>
                  </TableCell>
                  <TableCell className="hidden text-muted-foreground text-xs lg:table-cell">
                    {fmtTime(f.created_at)}
                  </TableCell>
                  <TableCell>
                    <Button asChild variant="ghost" size="icon-sm">
                      <Link href={`/projects/detail/?id=${f.project_id}`} aria-label="Open project">
                        <ArrowRight />
                      </Link>
                    </Button>
                  </TableCell>
                </TableRow>
              ))}
            </TableBody>
          </Table>
        </div>
      )}
    </div>
  );
}
