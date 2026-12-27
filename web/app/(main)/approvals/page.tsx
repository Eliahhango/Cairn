"use client";

import * as React from "react";
import Link from "next/link";

import { CheckCircle2, ClipboardList, ShieldAlert, XCircle } from "lucide-react";

import { PageHeader } from "@/components/shared/page-header";
import { EmptyState, ErrorAlert, TableSkeleton } from "@/components/shared/states";
import { StatusBadge } from "@/components/shared/status-badge";
import { Alert, AlertDescription, AlertTitle } from "@/components/ui/alert";
import { Button } from "@/components/ui/button";
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from "@/components/ui/dialog";
import { Label } from "@/components/ui/label";
import { Tabs, TabsList, TabsTrigger } from "@/components/ui/tabs";
import { Textarea } from "@/components/ui/textarea";
import { useAsyncData } from "@/hooks/use-async-data";
import { api, notifyRefresh, type Approval } from "@/lib/api";
import { fmtTime } from "@/lib/utils";

const TABS = [
  { value: "pending", label: "Pending" },
  { value: "approved", label: "Approved" },
  { value: "rejected", label: "Rejected" },
  { value: "all", label: "All" },
];

function actionLabel(action: string) {
  if (action === "publish_project") return "Publish project";
  if (action === "delete_project") return "Delete project";
  return action.replaceAll("_", " ");
}

export default function ApprovalsPage() {
  const [status, setStatus] = React.useState("pending");
  const [target, setTarget] = React.useState<Approval | null>(null);
  const [note, setNote] = React.useState("");
  const [busy, setBusy] = React.useState(false);
  const [actionError, setActionError] = React.useState("");
  const [notice, setNotice] = React.useState("");

  const { data, loading, error, reload } = useAsyncData(
    () => api.listApprovals(status === "all" ? undefined : status),
    [status],
  );

  const approvals = data?.approvals ?? [];

  async function decide(approve: boolean) {
    if (!target) return;
    setBusy(true);
    setActionError("");
    setNotice("");
    try {
      const { approval } = await api.decideApproval(target.id, approve, note);
      const message = approve
        ? `${actionLabel(approval.action)} #${approval.id} approved.`
        : `${actionLabel(approval.action)} #${approval.id} rejected.`;
      setTarget(null);
      setNote("");
      setNotice(message);
      notifyRefresh();
      await reload(true);
    } catch (err) {
      setActionError(err instanceof Error ? err.message : "Decision failed.");
    } finally {
      setBusy(false);
    }
  }

  return (
    <div className="space-y-6">
      <PageHeader
        title="Approvals"
        description="Every publish and delete action is gated here. Approving executes the real action and records the decision in the audit log."
        actions={
          <Button variant="outline" size="sm" onClick={() => reload()} disabled={loading}>
            Refresh
          </Button>
        }
      />

      {error ? <ErrorAlert message={error} onRetry={() => reload()} /> : null}
      {notice ? (
        <Alert>
          <CheckCircle2 />
          <AlertTitle>Decision recorded</AlertTitle>
          <AlertDescription>{notice}</AlertDescription>
        </Alert>
      ) : null}

      <Tabs value={status} onValueChange={setStatus}>
        <TabsList>
          {TABS.map((t) => (
            <TabsTrigger key={t.value} value={t.value}>
              {t.label}
            </TabsTrigger>
          ))}
        </TabsList>
      </Tabs>

      {loading && !data ? (
        <TableSkeleton rows={5} />
      ) : approvals.length === 0 ? (
        <EmptyState
          icon={<ClipboardList className="size-5" />}
          title={status === "pending" ? "No pending approvals" : "No approvals in this view"}
          description="Run a project pipeline to request publish approval, or request deletion from a project page."
        />
      ) : (
        <div className="space-y-3">
          {approvals.map((a) => (
            <div key={a.id} className="rounded-xl border p-4">
              <div className="flex flex-col gap-3 sm:flex-row sm:items-start sm:justify-between">
                <div className="space-y-1">
                  <div className="flex flex-wrap items-center gap-2">
                    <span className="font-medium">{actionLabel(a.action)}</span>
                    <StatusBadge value={a.status} />
                    <span className="text-muted-foreground text-xs">approval #{a.id}</span>
                  </div>
                  <p className="text-muted-foreground text-sm">
                    Project{" "}
                    <Link href={`/projects/detail/?id=${a.project_id}`} className="font-medium text-foreground hover:underline">
                      #{a.project_id}
                    </Link>{" "}
                    · run #{a.run_id} · requested {fmtTime(a.requested_at)}
                  </p>
                  <p className="max-w-2xl break-all font-mono text-muted-foreground text-xs">{a.payload}</p>
                  {a.note ? <p className="text-sm">Reviewer note: {a.note}</p> : null}
                  {a.decided_at ? (
                    <p className="text-muted-foreground text-xs">Decided {fmtTime(a.decided_at)}</p>
                  ) : null}
                </div>
                {a.status === "pending" ? (
                  <div className="flex shrink-0 gap-2">
                    <Button
                      size="sm"
                      variant="outline"
                      onClick={() => {
                        setTarget(a);
                        setNote("");
                        setActionError("");
                      }}
                    >
                      Review
                    </Button>
                  </div>
                ) : null}
              </div>
            </div>
          ))}
        </div>
      )}

      <Dialog
        open={target !== null}
        onOpenChange={(open) => {
          if (!open && !busy) {
            setTarget(null);
            setActionError("");
          }
        }}
      >
        <DialogContent className="sm:max-w-lg">
          <DialogHeader>
            <DialogTitle className="flex items-center gap-2">
              <ShieldAlert className="size-5" /> Review approval
            </DialogTitle>
            <DialogDescription>
              {target ? `${actionLabel(target.action)} for project #${target.project_id} (run #${target.run_id}).` : ""}
            </DialogDescription>
          </DialogHeader>
          <div className="space-y-3">
            <div className="rounded-lg border bg-muted/40 p-3 text-sm">
              <p className="font-medium">What happens on approve</p>
              <p className="mt-1 text-muted-foreground">
                {target?.action === "publish_project"
                  ? "Cairn copies the project files into a deployments directory, verifies destination SHA-256 hashes and non-empty index.html, stores an artifact, and marks the project published only after verification passes."
                  : "Cairn removes the project workspace directory and deletes the project row. This is irreversible."}
              </p>
            </div>
            <div className="space-y-1.5">
              <Label htmlFor="decision-note">Reviewer note (optional)</Label>
              <Textarea
                id="decision-note"
                value={note}
                onChange={(e) => setNote(e.target.value)}
                placeholder="Reason for approving or rejecting"
                rows={3}
              />
            </div>
            {actionError ? <p className="text-destructive text-sm">{actionError}</p> : null}
          </div>
          <DialogFooter className="sm:justify-between">
            <Button type="button" variant="ghost" onClick={() => setTarget(null)} disabled={busy}>
              Cancel
            </Button>
            <div className="flex gap-2">
              <Button type="button" variant="destructive" onClick={() => decide(false)} disabled={busy}>
                <XCircle /> {busy ? "Working…" : "Reject"}
              </Button>
              <Button type="button" onClick={() => decide(true)} disabled={busy}>
                <CheckCircle2 /> {busy ? "Working…" : "Approve"}
              </Button>
            </div>
          </DialogFooter>
        </DialogContent>
      </Dialog>
    </div>
  );
}
