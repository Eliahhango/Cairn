"use client";

import * as React from "react";

import { Brain, CheckCircle2, PlayCircle, ShieldAlert } from "lucide-react";

import { PageHeader } from "@/components/shared/page-header";
import { ErrorAlert, TableSkeleton } from "@/components/shared/states";
import { StatusBadge } from "@/components/shared/status-badge";
import { Alert, AlertDescription, AlertTitle } from "@/components/ui/alert";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@/components/ui/card";
import { Label } from "@/components/ui/label";
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "@/components/ui/table";
import { Textarea } from "@/components/ui/textarea";
import { useAsyncData } from "@/hooks/use-async-data";
import { api, type ProviderResult } from "@/lib/api";
import { fmtTime } from "@/lib/utils";

export default function LLMPage() {
  const { data, loading, error, reload } = useAsyncData(async () => {
    const [status, usage] = await Promise.all([api.providerStatus(), api.providerUsage(100)]);
    return { status, usage: usage.usage };
  });
  const [prompt, setPrompt] = React.useState("Reply with the single word OK.");
  const [busy, setBusy] = React.useState(false);
  const [testError, setTestError] = React.useState("");
  const [result, setResult] = React.useState<ProviderResult | null>(null);

  async function handleTest(e: React.FormEvent) {
    e.preventDefault();
    setBusy(true);
    setTestError("");
    setResult(null);
    try {
      const res = await api.testProvider(prompt);
      setResult(res.result);
      await reload(true);
    } catch (err) {
      setTestError(err instanceof Error ? err.message : "Provider test failed.");
      await reload(true);
    } finally {
      setBusy(false);
    }
  }

  const provider = data?.status.provider;
  const summary = data?.status.usage;
  const records = data?.usage ?? [];

  // Real per-day token/call totals from persisted provider_usage records.
  const daily = React.useMemo(() => {
    const days: { label: string; calls: number; tokens: number; failed: number }[] = [];
    for (let i = 6; i >= 0; i--) {
      const d = new Date();
      d.setHours(0, 0, 0, 0);
      d.setDate(d.getDate() - i);
      days.push({ label: d.toLocaleDateString(undefined, { weekday: "short" }), calls: 0, tokens: 0, failed: 0 });
    }
    const start = new Date();
    start.setHours(0, 0, 0, 0);
    start.setDate(start.getDate() - 6);
    for (const r of records) {
      const ts = new Date(r.ts);
      if (Number.isNaN(ts.getTime()) || ts < start) continue;
      const idx = Math.floor((ts.getTime() - start.getTime()) / 86400000);
      if (idx >= 0 && idx < 7) {
        days[idx].calls += 1;
        days[idx].tokens += r.total_tokens;
        if (!r.ok) days[idx].failed += 1;
      }
    }
    return days;
  }, [records]);
  const maxTokens = Math.max(1, ...daily.map((d) => d.tokens));

  return (
    <div className="space-y-6">
      <PageHeader
        title="LLM"
        description="Optional OpenAI-compatible chat-completions boundary with process call/token budgets and persisted usage accounting."
        actions={
          <Button variant="outline" size="sm" onClick={() => reload()} disabled={loading}>
            Refresh
          </Button>
        }
      />

      {error ? <ErrorAlert message={error} onRetry={() => reload()} /> : null}

      {loading && !data ? (
        <TableSkeleton rows={4} />
      ) : provider ? (
        <>
          <div className="grid gap-4 sm:grid-cols-2 xl:grid-cols-4">
            <Card size="sm">
              <CardHeader>
                <CardDescription>Status</CardDescription>
                <CardTitle className="flex items-center gap-2 text-base">
                  <Brain className="size-4" />
                  <Badge variant={provider.configured ? "default" : "outline"}>
                    {provider.configured ? "configured" : "not configured"}
                  </Badge>
                </CardTitle>
              </CardHeader>
            </Card>
            <Card size="sm">
              <CardHeader>
                <CardDescription>Model</CardDescription>
                <CardTitle className="break-all font-mono text-sm">{provider.model || "—"}</CardTitle>
              </CardHeader>
            </Card>
            <Card size="sm">
              <CardHeader>
                <CardDescription>Process budget used</CardDescription>
                <CardTitle className="text-base tabular-nums">
                  {provider.calls_used}/{provider.max_calls} calls · {provider.tokens_used}/{provider.max_tokens} tokens
                </CardTitle>
              </CardHeader>
            </Card>
            <Card size="sm">
              <CardHeader>
                <CardDescription>Persisted usage</CardDescription>
                <CardTitle className="text-base tabular-nums">
                  {summary?.calls ?? 0} calls · {summary?.total_tokens ?? 0} tokens
                </CardTitle>
                <CardDescription className="text-xs">{summary?.failed_calls ?? 0} failed calls</CardDescription>
              </CardHeader>
            </Card>
          </div>

          <div className="grid gap-4 lg:grid-cols-3">
            <Card className="lg:col-span-2">
              <CardHeader>
                <CardTitle>Token usage — last 7 days</CardTitle>
                <CardDescription>Bars show real persisted provider tokens per day.</CardDescription>
              </CardHeader>
              <CardContent>
                <div className="flex h-44 items-end gap-3">
                  {daily.map((d) => (
                    <div key={d.label} className="flex min-w-0 flex-1 flex-col items-center gap-1.5">
                      <span className="text-muted-foreground text-[10px] tabular-nums">{d.tokens}</span>
                      <div className="flex h-28 w-full items-end rounded-md bg-muted/40">
                        <div
                          className={`w-full rounded-md ${d.failed > 0 ? "bg-amber-500/70" : "bg-primary/70"}`}
                          style={{ height: `${Math.max(3, (d.tokens / maxTokens) * 100)}%` }}
                          title={`${d.label}: ${d.calls} calls, ${d.tokens} tokens, ${d.failed} failed`}
                        />
                      </div>
                      <span className="text-muted-foreground text-xs">{d.label}</span>
                    </div>
                  ))}
                </div>
              </CardContent>
            </Card>

            <Card>
              <CardHeader>
                <CardTitle>Configuration</CardTitle>
                <CardDescription>Environment-driven; the API key is never stored or returned.</CardDescription>
              </CardHeader>
              <CardContent className="space-y-2 text-sm">
                <div className="flex flex-wrap items-center justify-between gap-2">
                  <span className="text-muted-foreground">Provider</span>
                  <span className="font-mono">{provider.provider}</span>
                </div>
                <div className="flex flex-wrap items-center justify-between gap-2">
                  <span className="text-muted-foreground">Base URL</span>
                  <span className="break-all font-mono text-xs">{provider.base_url || "—"}</span>
                </div>
                {!provider.configured ? (
                  <Alert className="mt-3">
                    <ShieldAlert />
                    <AlertTitle>Provider not configured</AlertTitle>
                    <AlertDescription>
                      Set CAIRN_LLM_BASE_URL, CAIRN_LLM_MODEL, and CAIRN_LLM_API_KEY. Project generation, auditing, and
                      approvals remain available without an LLM; provider and agent calls return HTTP 503.
                    </AlertDescription>
                  </Alert>
                ) : null}
              </CardContent>
            </Card>
          </div>

          <div className="grid gap-4 lg:grid-cols-2">
            <Card>
              <CardHeader>
                <CardTitle>Test completion</CardTitle>
                <CardDescription>One bounded real request; every attempt is recorded in usage.</CardDescription>
              </CardHeader>
              <CardContent>
                <form onSubmit={handleTest} className="space-y-4">
                  <div className="space-y-1.5">
                    <Label htmlFor="provider-prompt">Prompt</Label>
                    <Textarea
                      id="provider-prompt"
                      value={prompt}
                      onChange={(e) => setPrompt(e.target.value)}
                      rows={3}
                      maxLength={500}
                    />
                  </div>
                  {testError ? <ErrorAlert message={testError} /> : null}
                  {result ? (
                    <Alert>
                      <CheckCircle2 />
                      <AlertTitle>Completion received</AlertTitle>
                      <AlertDescription className="space-y-1">
                        <pre className="whitespace-pre-wrap rounded-lg bg-muted p-2.5 font-mono text-xs text-foreground">
                          {result.content}
                        </pre>
                        <p className="text-xs">
                          model {result.model} · {result.total_tokens} tokens · {result.calls_used} calls used
                        </p>
                      </AlertDescription>
                    </Alert>
                  ) : null}
                  <Button type="submit" size="sm" disabled={busy || !prompt.trim()}>
                    <PlayCircle /> {busy ? "Calling provider…" : "Run test completion"}
                  </Button>
                </form>
              </CardContent>
            </Card>

            <Card>
              <CardHeader>
                <CardTitle>Recent usage records</CardTitle>
                <CardDescription>Persisted in PostgreSQL provider_usage.</CardDescription>
              </CardHeader>
              <CardContent>
                {records.length === 0 ? (
                  <p className="text-muted-foreground text-sm">No provider calls recorded yet.</p>
                ) : (
                  <Table>
                    <TableHeader>
                      <TableRow>
                        <TableHead>Time</TableHead>
                        <TableHead>Model</TableHead>
                        <TableHead>Tokens</TableHead>
                        <TableHead>Result</TableHead>
                      </TableRow>
                    </TableHeader>
                    <TableBody>
                      {records.slice(0, 8).map((r) => (
                        <TableRow key={r.id}>
                          <TableCell className="text-muted-foreground text-xs">{fmtTime(r.ts)}</TableCell>
                          <TableCell className="font-mono text-xs">{r.model || "—"}</TableCell>
                          <TableCell className="tabular-nums">{r.total_tokens}</TableCell>
                          <TableCell>
                            <StatusBadge value={r.ok ? "completed" : "failed"} />
                          </TableCell>
                        </TableRow>
                      ))}
                    </TableBody>
                  </Table>
                )}
              </CardContent>
            </Card>
          </div>
        </>
      ) : null}
    </div>
  );
}
