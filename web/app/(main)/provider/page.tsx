"use client";

import * as React from "react";

import { Brain, CheckCircle2, PlayCircle, ShieldAlert } from "lucide-react";

import { PageHeader } from "@/components/shared/page-header";
import { ErrorAlert, TableSkeleton } from "@/components/shared/states";
import { Alert, AlertDescription, AlertTitle } from "@/components/ui/alert";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@/components/ui/card";
import { Label } from "@/components/ui/label";
import { Textarea } from "@/components/ui/textarea";
import { useAsyncData } from "@/hooks/use-async-data";
import { api, type ProviderResult } from "@/lib/api";

export default function ProviderPage() {
  const { data, loading, error, reload } = useAsyncData(() => api.providerStatus());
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
    } finally {
      setBusy(false);
    }
  }

  const provider = data?.provider;
  const usage = data?.usage;

  return (
    <div className="space-y-6">
      <PageHeader
        title="LLM Provider"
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
                  {usage?.calls ?? 0} calls · {usage?.total_tokens ?? 0} tokens
                </CardTitle>
                <CardDescription className="text-xs">{usage?.failed_calls ?? 0} failed calls</CardDescription>
              </CardHeader>
            </Card>
          </div>

          <Card>
            <CardHeader>
              <CardTitle>Configuration</CardTitle>
              <CardDescription>
                Set CAIRN_LLM_BASE_URL, CAIRN_LLM_MODEL, and CAIRN_LLM_API_KEY in the server environment to enable the
                provider. The API key is never stored in PostgreSQL or returned by the API.
              </CardDescription>
            </CardHeader>
            <CardContent className="space-y-2 text-sm">
              <div className="flex flex-wrap items-center justify-between gap-2">
                <span className="text-muted-foreground">Provider</span>
                <span className="font-mono">{provider.provider}</span>
              </div>
              <div className="flex flex-wrap items-center justify-between gap-2">
                <span className="text-muted-foreground">Base URL</span>
                <span className="break-all font-mono">{provider.base_url || "—"}</span>
              </div>
              {!provider.configured ? (
                <Alert className="mt-3">
                  <ShieldAlert />
                  <AlertTitle>Core workflows remain available without a provider</AlertTitle>
                  <AlertDescription>
                    Project generation, static auditing, approvals, and verified local publishing never pretend an LLM
                    ran. Provider test calls return HTTP 503 until the environment variables are configured.
                  </AlertDescription>
                </Alert>
              ) : null}
            </CardContent>
          </Card>

          <Card>
            <CardHeader>
              <CardTitle>Test completion</CardTitle>
              <CardDescription>
                One bounded real request. Every attempt counts against the process budget and is recorded in usage.
              </CardDescription>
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
        </>
      ) : null}
    </div>
  );
}
