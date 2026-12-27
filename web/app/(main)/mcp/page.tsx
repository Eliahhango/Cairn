"use client";

import * as React from "react";

import { Pencil, Plug, Plus, RefreshCw, Trash2, Wrench } from "lucide-react";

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
import { api, notifyRefresh, type MCPServer, type MCPTool } from "@/lib/api";
import { fmtTime } from "@/lib/utils";

type MCPForm = {
  name: string;
  transport: string;
  command: string;
  args: string;
  env: string;
  url: string;
  enabled: boolean;
};

const emptyForm: MCPForm = {
  name: "",
  transport: "http",
  command: "",
  args: "",
  env: "",
  url: "",
  enabled: true,
};

function parseEnv(text: string): Record<string, string> {
  const out: Record<string, string> = {};
  for (const line of text.split("\n")) {
    const trimmed = line.trim();
    if (!trimmed) continue;
    const idx = trimmed.indexOf("=");
    if (idx > 0) out[trimmed.slice(0, idx).trim()] = trimmed.slice(idx + 1).trim();
  }
  return out;
}

function envToText(env: Record<string, string> | undefined): string {
  return Object.entries(env ?? {})
    .map(([k, v]) => `${k}=${v}`)
    .join("\n");
}

function MCPServerDialog({
  open,
  onOpenChange,
  server,
  onSaved,
}: {
  open: boolean;
  onOpenChange: (v: boolean) => void;
  server: MCPServer | null;
  onSaved: () => void;
}) {
  const [form, setForm] = React.useState<MCPForm>(emptyForm);
  const [busy, setBusy] = React.useState(false);
  const [error, setError] = React.useState("");

  React.useEffect(() => {
    if (!open) return;
    setError("");
    if (server) {
      setForm({
        name: server.name,
        transport: server.transport,
        command: server.command || "",
        args: (server.args ?? []).join(" "),
        env: envToText(server.env),
        url: server.url || "",
        enabled: server.enabled,
      });
    } else {
      setForm(emptyForm);
    }
  }, [open, server]);

  const nameOk = /^[a-z][a-z0-9_-]{1,47}$/.test(form.name.trim());

  async function save(e: React.FormEvent) {
    e.preventDefault();
    setBusy(true);
    setError("");
    try {
      const payload = {
        name: form.name.trim(),
        transport: form.transport,
        command: form.transport === "stdio" ? form.command.trim() : "",
        args: form.transport === "stdio" ? form.args.split(/\s+/).filter(Boolean) : [],
        env: form.transport === "stdio" ? parseEnv(form.env) : {},
        url: form.transport === "http" ? form.url.trim() : "",
        enabled: form.enabled,
      };
      if (server) {
        await api.updateMCP(server.id, payload);
      } else {
        await api.createMCP(payload);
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
      <DialogContent className="max-h-[90vh] overflow-y-auto sm:max-w-xl">
        <DialogHeader>
          <DialogTitle>{server ? `Edit ${server.name}` : "Add MCP server"}</DialogTitle>
          <DialogDescription>
            Admin-configured MCP servers are contacted only when you click Refresh tools. Stdio commands run directly
            without a shell with a 15s timeout.
          </DialogDescription>
        </DialogHeader>
        <form onSubmit={save} className="space-y-4">
          <div className="grid gap-4 sm:grid-cols-2">
            <div className="space-y-1.5">
              <Label htmlFor="mcp-name">Name</Label>
              <Input
                id="mcp-name"
                value={form.name}
                onChange={(e) => setForm((f) => ({ ...f, name: e.target.value }))}
                placeholder="filesystem"
                className="font-mono"
                required
              />
              {!nameOk ? (
                <p className="text-destructive text-xs">Lowercase letters, digits, _ or -; start with a letter.</p>
              ) : null}
            </div>
            <div className="space-y-1.5">
              <Label htmlFor="mcp-transport">Transport</Label>
              <Select value={form.transport} onValueChange={(v) => setForm((f) => ({ ...f, transport: v }))}>
                <SelectTrigger id="mcp-transport" className="w-full">
                  <SelectValue />
                </SelectTrigger>
                <SelectContent>
                  <SelectItem value="http">HTTP</SelectItem>
                  <SelectItem value="stdio">Stdio</SelectItem>
                </SelectContent>
              </Select>
            </div>
          </div>
          {form.transport === "http" ? (
            <div className="space-y-1.5">
              <Label htmlFor="mcp-url">Server URL</Label>
              <Input
                id="mcp-url"
                value={form.url}
                onChange={(e) => setForm((f) => ({ ...f, url: e.target.value }))}
                placeholder="http://127.0.0.1:3001/mcp"
                required
              />
            </div>
          ) : (
            <>
              <div className="space-y-1.5">
                <Label htmlFor="mcp-command">Command</Label>
                <Input
                  id="mcp-command"
                  value={form.command}
                  onChange={(e) => setForm((f) => ({ ...f, command: e.target.value }))}
                  placeholder="npx or /usr/local/bin/mcp-server"
                  className="font-mono"
                  required
                />
              </div>
              <div className="space-y-1.5">
                <Label htmlFor="mcp-args">Arguments (space-separated)</Label>
                <Input
                  id="mcp-args"
                  value={form.args}
                  onChange={(e) => setForm((f) => ({ ...f, args: e.target.value }))}
                  placeholder="-y @modelcontextprotocol/server-filesystem /tmp"
                  className="font-mono"
                />
              </div>
              <div className="space-y-1.5">
                <Label htmlFor="mcp-env">Environment (KEY=value per line)</Label>
                <Textarea
                  id="mcp-env"
                  value={form.env}
                  onChange={(e) => setForm((f) => ({ ...f, env: e.target.value }))}
                  rows={3}
                  className="font-mono text-xs"
                />
              </div>
            </>
          )}
          <div className="flex items-center gap-2">
            <Switch
              id="mcp-enabled"
              checked={form.enabled}
              onCheckedChange={(v) => setForm((f) => ({ ...f, enabled: v }))}
            />
            <Label htmlFor="mcp-enabled">Enabled</Label>
          </div>
          {error ? <ErrorAlert message={error} /> : null}
          <DialogFooter>
            <Button type="button" variant="outline" onClick={() => onOpenChange(false)}>
              Cancel
            </Button>
            <Button
              type="submit"
              disabled={
                busy ||
                !nameOk ||
                (form.transport === "stdio" ? !form.command.trim() : !form.url.trim())
              }
            >
              {busy ? "Saving…" : server ? "Save server" : "Add server"}
            </Button>
          </DialogFooter>
        </form>
      </DialogContent>
    </Dialog>
  );
}

function ToolsDialog({
  server,
  onOpenChange,
}: {
  server: MCPServer | null;
  onOpenChange: (v: boolean) => void;
}) {
  const tools: MCPTool[] = (server?.tools as MCPTool[] | undefined) ?? [];
  return (
    <Dialog open={!!server} onOpenChange={onOpenChange}>
      <DialogContent className="max-h-[90vh] overflow-y-auto sm:max-w-2xl">
        <DialogHeader>
          <DialogTitle>Tools — {server?.name}</DialogTitle>
          <DialogDescription>
            Cached from the last Refresh tools call
            {server?.last_refreshed_at ? ` at ${fmtTime(server.last_refreshed_at)}` : ""}.
          </DialogDescription>
        </DialogHeader>
        {tools.length === 0 ? (
          <p className="text-muted-foreground text-sm">
            No tools cached yet. Click Refresh tools on the server card to query the real MCP endpoint.
          </p>
        ) : (
          <div className="space-y-2">
            {tools.map((t) => (
              <div key={t.name} className="rounded-lg border p-3">
                <p className="font-mono text-sm font-medium">{t.name}</p>
                {t.description ? <p className="text-muted-foreground mt-1 text-sm">{t.description}</p> : null}
                {t.inputSchema ? (
                  <pre className="mt-2 max-h-40 overflow-y-auto rounded bg-muted p-2 font-mono text-xs">
                    {JSON.stringify(t.inputSchema, null, 2)}
                  </pre>
                ) : null}
              </div>
            ))}
          </div>
        )}
      </DialogContent>
    </Dialog>
  );
}

export default function MCPPage() {
  const { data, loading, error, reload } = useAsyncData(() => api.listMCP());
  const [editorOpen, setEditorOpen] = React.useState(false);
  const [editing, setEditing] = React.useState<MCPServer | null>(null);
  const [viewing, setViewing] = React.useState<MCPServer | null>(null);
  const [refreshingId, setRefreshingId] = React.useState<number | null>(null);
  const [actionError, setActionError] = React.useState("");
  const [actionNote, setActionNote] = React.useState("");

  async function refreshServer(s: MCPServer) {
    setRefreshingId(s.id);
    setActionError("");
    setActionNote("");
    try {
      const res = await api.refreshMCP(s.id);
      setActionNote(`Refreshed ${s.name}: ${res.tools.length} real tool(s) discovered.`);
      await reload(true);
    } catch (err) {
      setActionError(err instanceof Error ? err.message : "Refresh failed.");
      await reload(true);
    } finally {
      setRefreshingId(null);
    }
  }

  async function remove(s: MCPServer) {
    if (!window.confirm(`Delete MCP server "${s.name}"?`)) return;
    setActionError("");
    try {
      await api.deleteMCP(s.id);
      notifyRefresh();
      await reload(true);
    } catch (err) {
      setActionError(err instanceof Error ? err.message : "Delete failed.");
    }
  }

  async function toggle(s: MCPServer) {
    setActionError("");
    try {
      await api.updateMCP(s.id, {
        name: s.name,
        transport: s.transport,
        command: s.command,
        args: s.args ?? [],
        env: s.env ?? {},
        url: s.url,
        enabled: !s.enabled,
      });
      await reload(true);
    } catch (err) {
      setActionError(err instanceof Error ? err.message : "Toggle failed.");
    }
  }

  const servers = data?.servers ?? [];

  return (
    <div className="space-y-6">
      <PageHeader
        title="MCP"
        description="Persisted MCP server configurations with a bounded real JSON-RPC client (initialize + tools/list) over HTTP or stdio."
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
              <Plus /> Add server
            </Button>
          </>
        }
      />

      {error ? <ErrorAlert message={error} onRetry={() => reload()} /> : null}
      {actionError ? <ErrorAlert message={actionError} /> : null}
      {actionNote ? (
        <Alert>
          <AlertTitle>Tool cache updated</AlertTitle>
          <AlertDescription>{actionNote}</AlertDescription>
        </Alert>
      ) : null}

      {loading && !data ? (
        <TableSkeleton rows={3} />
      ) : servers.length === 0 ? (
        <EmptyState
          icon={<Plug className="size-5" />}
          title="No MCP servers configured"
          description="Add an HTTP or stdio MCP server, then refresh to discover the tools it really advertises."
        />
      ) : (
        <div className="grid gap-4 lg:grid-cols-2">
          {servers.map((s) => {
            const tools = (s.tools as MCPTool[] | undefined) ?? [];
            return (
              <Card key={s.id} size="sm">
                <CardHeader>
                  <CardTitle className="flex flex-wrap items-center gap-2 text-base">
                    <Plug className="size-4" />
                    {s.name}
                    <Badge variant="outline" className="uppercase">
                      {s.transport}
                    </Badge>
                    <Badge variant={s.enabled ? "default" : "outline"}>{s.enabled ? "enabled" : "disabled"}</Badge>
                  </CardTitle>
                  <CardDescription className="break-all font-mono text-xs">
                    {s.transport === "http" ? s.url : `${s.command} ${s.args.join(" ")}`}
                  </CardDescription>
                </CardHeader>
                <CardContent className="space-y-3">
                  <div className="text-muted-foreground flex flex-wrap gap-x-4 gap-y-1 text-xs">
                    <span>{tools.length} cached tool(s)</span>
                    <span>
                      {s.last_refreshed_at ? `Refreshed ${fmtTime(s.last_refreshed_at)}` : "Never refreshed"}
                    </span>
                  </div>
                  {s.last_error ? (
                    <p className="rounded-md border border-red-500/30 bg-red-500/10 p-2 text-destructive text-xs">
                      Last error: {s.last_error}
                    </p>
                  ) : null}
                  {tools.length > 0 ? (
                    <div className="flex flex-wrap gap-1.5">
                      {tools.slice(0, 6).map((t) => (
                        <Badge key={t.name} variant="secondary" className="font-mono text-xs">
                          {t.name}
                        </Badge>
                      ))}
                      {tools.length > 6 ? <Badge variant="outline">+{tools.length - 6}</Badge> : null}
                    </div>
                  ) : null}
                  <div className="flex flex-wrap items-center gap-2">
                    <Button size="xs" onClick={() => refreshServer(s)} disabled={refreshingId === s.id || !s.enabled}>
                      <RefreshCw className={refreshingId === s.id ? "animate-spin" : ""} />
                      {refreshingId === s.id ? "Refreshing…" : "Refresh tools"}
                    </Button>
                    <Button size="xs" variant="outline" onClick={() => setViewing(s)}>
                      <Wrench /> Tools
                    </Button>
                    <Button
                      size="xs"
                      variant="outline"
                      onClick={() => {
                        setEditing(s);
                        setEditorOpen(true);
                      }}
                    >
                      <Pencil /> Edit
                    </Button>
                    <Button size="xs" variant="ghost" onClick={() => toggle(s)}>
                      {s.enabled ? "Disable" : "Enable"}
                    </Button>
                    <Button size="icon-sm" variant="ghost" className="text-destructive ml-auto" onClick={() => remove(s)}>
                      <Trash2 />
                    </Button>
                  </div>
                </CardContent>
              </Card>
            );
          })}
        </div>
      )}

      <MCPServerDialog open={editorOpen} onOpenChange={setEditorOpen} server={editing} onSaved={() => reload(true)} />
      <ToolsDialog server={viewing} onOpenChange={(v) => { if (!v) setViewing(null); }} />
    </div>
  );
}
