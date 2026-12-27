"use client";

import * as React from "react";
import Link from "next/link";

import { FlaskConical, Pencil, Plus, Trash2, Wrench } from "lucide-react";

import { PageHeader } from "@/components/shared/page-header";
import { EmptyState, ErrorAlert, TableSkeleton } from "@/components/shared/states";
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
import { Textarea } from "@/components/ui/textarea";
import { useAsyncData } from "@/hooks/use-async-data";
import { api, notifyRefresh, type CustomTool, type ToolTestResult } from "@/lib/api";

type ToolForm = {
  key: string;
  name: string;
  description: string;
  method: string;
  url: string;
  headers: string;
  body_template: string;
  enabled: boolean;
};

const emptyForm: ToolForm = {
  key: "",
  name: "",
  description: "",
  method: "GET",
  url: "",
  headers: "",
  body_template: "",
  enabled: true,
};

function parseHeaders(text: string): Record<string, string> {
  const out: Record<string, string> = {};
  for (const line of text.split("\n")) {
    const trimmed = line.trim();
    if (!trimmed) continue;
    const idx = trimmed.indexOf(":");
    if (idx > 0) out[trimmed.slice(0, idx).trim()] = trimmed.slice(idx + 1).trim();
  }
  return out;
}

function headersToText(h: Record<string, string> | undefined): string {
  return Object.entries(h ?? {})
    .map(([k, v]) => `${k}: ${v}`)
    .join("\n");
}

function ToolEditorDialog({
  open,
  onOpenChange,
  tool,
  onSaved,
}: {
  open: boolean;
  onOpenChange: (v: boolean) => void;
  tool: CustomTool | null;
  onSaved: () => void;
}) {
  const [form, setForm] = React.useState<ToolForm>(emptyForm);
  const [busy, setBusy] = React.useState(false);
  const [error, setError] = React.useState("");

  React.useEffect(() => {
    if (!open) return;
    setError("");
    if (tool) {
      setForm({
        key: tool.key,
        name: tool.name,
        description: tool.description,
        method: tool.method,
        url: tool.url,
        headers: headersToText(tool.headers),
        body_template: tool.body_template,
        enabled: tool.enabled,
      });
    } else {
      setForm(emptyForm);
    }
  }, [open, tool]);

  const keyOk = tool ? true : /^[a-z][a-z0-9_-]{1,47}$/.test(form.key.trim());

  async function save(e: React.FormEvent) {
    e.preventDefault();
    setBusy(true);
    setError("");
    try {
      if (tool) {
        await api.updateCustomTool(tool.key, {
          name: form.name,
          description: form.description,
          method: form.method,
          url: form.url,
          headers: parseHeaders(form.headers),
          body_template: form.body_template,
          enabled: form.enabled,
        });
      } else {
        await api.createCustomTool({
          key: form.key.trim(),
          name: form.name,
          description: form.description,
          method: form.method,
          url: form.url,
          headers: parseHeaders(form.headers),
          body_template: form.body_template,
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
          <DialogTitle>{tool ? `Edit ${tool.name}` : "New custom HTTP tool"}</DialogTitle>
          <DialogDescription>
            A bounded real HTTP request definition. Use {"{{param}}"} placeholders in the URL, headers, and body; they
            are filled at test time.
          </DialogDescription>
        </DialogHeader>
        <form onSubmit={save} className="space-y-4">
          <div className="grid gap-4 sm:grid-cols-2">
            <div className="space-y-1.5">
              <Label htmlFor="tool-key">Key</Label>
              <Input
                id="tool-key"
                value={form.key}
                disabled={!!tool}
                onChange={(e) => setForm((f) => ({ ...f, key: e.target.value }))}
                placeholder="status-lookup"
                className="font-mono"
                required
              />
              {!keyOk ? (
                <p className="text-destructive text-xs">Lowercase letters, digits, _ or -; start with a letter.</p>
              ) : null}
            </div>
            <div className="space-y-1.5">
              <Label htmlFor="tool-name">Name</Label>
              <Input
                id="tool-name"
                value={form.name}
                onChange={(e) => setForm((f) => ({ ...f, name: e.target.value }))}
                required
              />
            </div>
          </div>
          <div className="space-y-1.5">
            <Label htmlFor="tool-desc">Description</Label>
            <Input
              id="tool-desc"
              value={form.description}
              onChange={(e) => setForm((f) => ({ ...f, description: e.target.value }))}
            />
          </div>
          <div className="grid gap-4 sm:grid-cols-[140px_1fr]">
            <div className="space-y-1.5">
              <Label htmlFor="tool-method">Method</Label>
              <Select value={form.method} onValueChange={(v) => setForm((f) => ({ ...f, method: v }))}>
                <SelectTrigger id="tool-method" className="w-full">
                  <SelectValue />
                </SelectTrigger>
                <SelectContent>
                  {["GET", "POST", "PUT", "PATCH", "DELETE"].map((m) => (
                    <SelectItem key={m} value={m}>
                      {m}
                    </SelectItem>
                  ))}
                </SelectContent>
              </Select>
            </div>
            <div className="space-y-1.5">
              <Label htmlFor="tool-url">URL</Label>
              <Input
                id="tool-url"
                value={form.url}
                onChange={(e) => setForm((f) => ({ ...f, url: e.target.value }))}
                placeholder="https://api.example.com/items/{{id}}"
                required
              />
            </div>
          </div>
          <div className="space-y-1.5">
            <Label htmlFor="tool-headers">Headers (Name: value per line)</Label>
            <Textarea
              id="tool-headers"
              value={form.headers}
              onChange={(e) => setForm((f) => ({ ...f, headers: e.target.value }))}
              rows={3}
              className="font-mono text-xs"
              placeholder="Accept: application/json"
            />
          </div>
          <div className="space-y-1.5">
            <Label htmlFor="tool-body">Body template</Label>
            <Textarea
              id="tool-body"
              value={form.body_template}
              onChange={(e) => setForm((f) => ({ ...f, body_template: e.target.value }))}
              rows={3}
              className="font-mono text-xs"
              placeholder={'{"query": "{{q}}"}'}
            />
          </div>
          <div className="flex items-center gap-2">
            <Switch
              id="tool-enabled"
              checked={form.enabled}
              onCheckedChange={(v) => setForm((f) => ({ ...f, enabled: v }))}
            />
            <Label htmlFor="tool-enabled">Enabled</Label>
          </div>
          {error ? <ErrorAlert message={error} /> : null}
          <DialogFooter>
            <Button type="button" variant="outline" onClick={() => onOpenChange(false)}>
              Cancel
            </Button>
            <Button type="submit" disabled={busy || !form.name.trim() || !form.url.trim() || !keyOk}>
              {busy ? "Saving…" : tool ? "Save tool" : "Create tool"}
            </Button>
          </DialogFooter>
        </form>
      </DialogContent>
    </Dialog>
  );
}

function TestToolDialog({
  tool,
  onOpenChange,
}: {
  tool: CustomTool | null;
  onOpenChange: (v: boolean) => void;
}) {
  const [paramsText, setParamsText] = React.useState("{}");
  const [busy, setBusy] = React.useState(false);
  const [error, setError] = React.useState("");
  const [result, setResult] = React.useState<ToolTestResult | null>(null);

  React.useEffect(() => {
    if (tool) {
      setParamsText("{}");
      setError("");
      setResult(null);
    }
  }, [tool]);

  async function run(e: React.FormEvent) {
    e.preventDefault();
    if (!tool) return;
    setBusy(true);
    setError("");
    setResult(null);
    let params: Record<string, unknown> = {};
    try {
      const parsed = JSON.parse(paramsText || "{}");
      if (!parsed || typeof parsed !== "object" || Array.isArray(parsed)) {
        throw new Error("Params must be a JSON object.");
      }
      params = parsed as Record<string, unknown>;
    } catch (err) {
      setError(err instanceof Error ? err.message : "Invalid JSON params.");
      setBusy(false);
      return;
    }
    try {
      const res = await api.testCustomTool(tool.key, params);
      setResult(res.result);
    } catch (err) {
      setError(err instanceof Error ? err.message : "Tool test failed.");
    } finally {
      setBusy(false);
    }
  }

  return (
    <Dialog open={!!tool} onOpenChange={onOpenChange}>
      <DialogContent className="max-h-[90vh] overflow-y-auto sm:max-w-2xl">
        <DialogHeader>
          <DialogTitle>Test {tool?.name}</DialogTitle>
          <DialogDescription>
            Performs one real {tool?.method} request with a 15 second timeout and records an audit event.
          </DialogDescription>
        </DialogHeader>
        <form onSubmit={run} className="space-y-4">
          <div className="space-y-1.5">
            <Label htmlFor="tool-params">Params (JSON object)</Label>
            <Textarea
              id="tool-params"
              value={paramsText}
              onChange={(e) => setParamsText(e.target.value)}
              rows={4}
              className="font-mono text-xs"
            />
          </div>
          {error ? <ErrorAlert message={error} /> : null}
          {result ? (
            <Alert>
              <AlertTitle>
                HTTP {result.status} · {result.duration_ms} ms{result.truncated ? " · truncated" : ""}
              </AlertTitle>
              <AlertDescription>
                <pre className="mt-2 max-h-64 overflow-y-auto whitespace-pre-wrap rounded-lg bg-muted p-2.5 font-mono text-xs text-foreground">
                  {result.body}
                </pre>
              </AlertDescription>
            </Alert>
          ) : null}
          <DialogFooter>
            <Button type="button" variant="outline" onClick={() => onOpenChange(false)}>
              Close
            </Button>
            <Button type="submit" disabled={busy}>
              <FlaskConical /> {busy ? "Running…" : "Send test request"}
            </Button>
          </DialogFooter>
        </form>
      </DialogContent>
    </Dialog>
  );
}

export default function ToolsPage() {
  const { data, loading, error, reload } = useAsyncData(() => api.listTools());
  const [editorOpen, setEditorOpen] = React.useState(false);
  const [editing, setEditing] = React.useState<CustomTool | null>(null);
  const [testing, setTesting] = React.useState<CustomTool | null>(null);
  const [actionError, setActionError] = React.useState("");

  async function remove(tool: CustomTool) {
    if (!window.confirm(`Delete custom tool "${tool.name}"?`)) return;
    setActionError("");
    try {
      await api.deleteCustomTool(tool.key);
      notifyRefresh();
      await reload(true);
    } catch (err) {
      setActionError(err instanceof Error ? err.message : "Delete failed.");
    }
  }

  async function toggle(tool: CustomTool) {
    setActionError("");
    try {
      await api.updateCustomTool(tool.key, {
        name: tool.name,
        description: tool.description,
        method: tool.method,
        url: tool.url,
        headers: tool.headers ?? {},
        body_template: tool.body_template,
        enabled: !tool.enabled,
      });
      await reload(true);
    } catch (err) {
      setActionError(err instanceof Error ? err.message : "Toggle failed.");
    }
  }

  const builtin = data?.builtin ?? [];
  const custom = data?.custom ?? [];

  return (
    <div className="space-y-6">
      <PageHeader
        title="Tools"
        description="Built-in Cairn backend capabilities plus persisted custom HTTP tools that execute real bounded requests."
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
              <Plus /> New custom tool
            </Button>
          </>
        }
      />

      {error ? <ErrorAlert message={error} onRetry={() => reload()} /> : null}
      {actionError ? <ErrorAlert message={actionError} /> : null}

      {loading && !data ? (
        <TableSkeleton rows={5} />
      ) : (
        <>
          <div>
            <h2 className="mb-3 font-heading text-base font-semibold">Built-in capabilities</h2>
            <div className="grid gap-3 md:grid-cols-2 xl:grid-cols-3">
              {builtin.map((t) => (
                <Card key={t.key} size="sm">
                  <CardHeader>
                    <CardTitle className="flex items-center gap-2 text-sm">
                      <Wrench className="size-4" />
                      {t.name}
                    </CardTitle>
                    <CardDescription>{t.description}</CardDescription>
                  </CardHeader>
                  <CardContent className="space-y-2">
                    <div className="flex flex-wrap items-center gap-1.5">
                      <Badge variant="secondary">{t.category}</Badge>
                      <Badge variant="outline" className="font-mono">
                        {t.method}
                      </Badge>
                    </div>
                    <p className="break-all font-mono text-muted-foreground text-xs">{t.endpoint}</p>
                    <Button asChild size="xs" variant="outline">
                      <Link href={t.route}>Open page</Link>
                    </Button>
                  </CardContent>
                </Card>
              ))}
            </div>
          </div>

          <div>
            <h2 className="mb-3 font-heading text-base font-semibold">Custom HTTP tools</h2>
            {custom.length === 0 ? (
              <EmptyState
                icon={<Wrench className="size-5" />}
                title="No custom tools yet"
                description="Define a real HTTP request template and test it against an endpoint you control."
              />
            ) : (
              <div className="grid gap-4 lg:grid-cols-2">
                {custom.map((t) => (
                  <Card key={t.key} size="sm">
                    <CardHeader>
                      <CardTitle className="flex flex-wrap items-center gap-2 text-base">
                        {t.name}
                        <span className="text-muted-foreground font-mono text-xs">{t.key}</span>
                        <Badge variant={t.enabled ? "default" : "outline"}>{t.enabled ? "enabled" : "disabled"}</Badge>
                      </CardTitle>
                      <CardDescription>{t.description || "No description."}</CardDescription>
                    </CardHeader>
                    <CardContent className="space-y-3">
                      <p className="break-all font-mono text-muted-foreground text-xs">
                        {t.method} {t.url}
                      </p>
                      <div className="flex flex-wrap items-center gap-2">
                        <Button size="xs" onClick={() => setTesting(t)} disabled={!t.enabled}>
                          <FlaskConical /> Test
                        </Button>
                        <Button
                          size="xs"
                          variant="outline"
                          onClick={() => {
                            setEditing(t);
                            setEditorOpen(true);
                          }}
                        >
                          <Pencil /> Edit
                        </Button>
                        <Button size="xs" variant="ghost" onClick={() => toggle(t)}>
                          {t.enabled ? "Disable" : "Enable"}
                        </Button>
                        <Button size="icon-sm" variant="ghost" className="text-destructive ml-auto" onClick={() => remove(t)}>
                          <Trash2 />
                        </Button>
                      </div>
                    </CardContent>
                  </Card>
                ))}
              </div>
            )}
          </div>
        </>
      )}

      <ToolEditorDialog open={editorOpen} onOpenChange={setEditorOpen} tool={editing} onSaved={() => reload(true)} />
      <TestToolDialog tool={testing} onOpenChange={(v) => { if (!v) setTesting(null); }} />
    </div>
  );
}
