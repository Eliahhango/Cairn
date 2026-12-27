"use client";

import * as React from "react";

import { Pencil, Plus, Sparkles, Trash2 } from "lucide-react";

import { PageHeader } from "@/components/shared/page-header";
import { EmptyState, ErrorAlert, TableSkeleton } from "@/components/shared/states";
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
import { Switch } from "@/components/ui/switch";
import { Textarea } from "@/components/ui/textarea";
import { useAsyncData } from "@/hooks/use-async-data";
import { api, notifyRefresh, type Skill } from "@/lib/api";

type SkillForm = { key: string; name: string; description: string; content: string; enabled: boolean };

function SkillEditorDialog({
  open,
  onOpenChange,
  skill,
  onSaved,
}: {
  open: boolean;
  onOpenChange: (v: boolean) => void;
  skill: Skill | null;
  onSaved: () => void;
}) {
  const [form, setForm] = React.useState<SkillForm>({
    key: "",
    name: "",
    description: "",
    content: "",
    enabled: true,
  });
  const [busy, setBusy] = React.useState(false);
  const [error, setError] = React.useState("");

  React.useEffect(() => {
    if (open) {
      setError("");
      if (skill) {
        setForm({
          key: skill.key,
          name: skill.name,
          description: skill.description,
          content: skill.content,
          enabled: skill.enabled,
        });
      } else {
        setForm({ key: "", name: "", description: "", content: "", enabled: true });
      }
    }
  }, [open, skill]);

  const keyOk = skill ? true : /^[a-z][a-z0-9_-]{1,47}$/.test(form.key.trim());

  async function save(e: React.FormEvent) {
    e.preventDefault();
    setBusy(true);
    setError("");
    try {
      if (skill) {
        await api.updateSkill(skill.key, {
          name: form.name,
          description: form.description,
          content: form.content,
          enabled: form.enabled,
        });
      } else {
        await api.createSkill({
          key: form.key.trim(),
          name: form.name,
          description: form.description,
          content: form.content,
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
          <DialogTitle>{skill ? `Edit ${skill.name}` : "New skill"}</DialogTitle>
          <DialogDescription>
            Skill content is appended to an agent's system prompt when selected for a run. Disabled skills cannot be
            selected.
          </DialogDescription>
        </DialogHeader>
        <form onSubmit={save} className="space-y-4">
          <div className="grid gap-4 sm:grid-cols-2">
            <div className="space-y-1.5">
              <Label htmlFor="skill-key">Key</Label>
              <Input
                id="skill-key"
                value={form.key}
                disabled={!!skill}
                onChange={(e) => setForm((f) => ({ ...f, key: e.target.value }))}
                placeholder="threat-model-checklist"
                className="font-mono"
                required
              />
              {!keyOk ? (
                <p className="text-destructive text-xs">Lowercase letters, digits, _ or -; start with a letter.</p>
              ) : null}
            </div>
            <div className="space-y-1.5">
              <Label htmlFor="skill-name">Name</Label>
              <Input
                id="skill-name"
                value={form.name}
                onChange={(e) => setForm((f) => ({ ...f, name: e.target.value }))}
                required
              />
            </div>
          </div>
          <div className="space-y-1.5">
            <Label htmlFor="skill-desc">Description</Label>
            <Input
              id="skill-desc"
              value={form.description}
              onChange={(e) => setForm((f) => ({ ...f, description: e.target.value }))}
            />
          </div>
          <div className="space-y-1.5">
            <Label htmlFor="skill-content">Instructions</Label>
            <Textarea
              id="skill-content"
              value={form.content}
              onChange={(e) => setForm((f) => ({ ...f, content: e.target.value }))}
              rows={8}
              required
            />
          </div>
          <div className="flex items-center gap-2">
            <Switch
              id="skill-enabled"
              checked={form.enabled}
              onCheckedChange={(v) => setForm((f) => ({ ...f, enabled: v }))}
            />
            <Label htmlFor="skill-enabled">Enabled</Label>
          </div>
          {error ? <ErrorAlert message={error} /> : null}
          <DialogFooter>
            <Button type="button" variant="outline" onClick={() => onOpenChange(false)}>
              Cancel
            </Button>
            <Button type="submit" disabled={busy || !form.name.trim() || !form.content.trim() || !keyOk}>
              {busy ? "Saving…" : skill ? "Save skill" : "Create skill"}
            </Button>
          </DialogFooter>
        </form>
      </DialogContent>
    </Dialog>
  );
}

export default function SkillsPage() {
  const { data, loading, error, reload } = useAsyncData(() => api.listSkills());
  const [editorOpen, setEditorOpen] = React.useState(false);
  const [editing, setEditing] = React.useState<Skill | null>(null);
  const [actionError, setActionError] = React.useState("");

  async function toggle(s: Skill) {
    setActionError("");
    try {
      await api.updateSkill(s.key, {
        name: s.name,
        description: s.description,
        content: s.content,
        enabled: !s.enabled,
      });
      await reload(true);
    } catch (err) {
      setActionError(err instanceof Error ? err.message : "Toggle failed.");
    }
  }

  async function remove(s: Skill) {
    if (!window.confirm(`Delete skill "${s.name}"?`)) return;
    setActionError("");
    try {
      await api.deleteSkill(s.key);
      notifyRefresh();
      await reload(true);
    } catch (err) {
      setActionError(err instanceof Error ? err.message : "Delete failed.");
    }
  }

  const skills = data?.skills ?? [];

  return (
    <div className="space-y-6">
      <PageHeader
        title="Skills"
        description="Persisted instruction packages that shape real agent prompts. Built-in skills can be edited or disabled but not deleted."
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
              <Plus /> New skill
            </Button>
          </>
        }
      />

      {error ? <ErrorAlert message={error} onRetry={() => reload()} /> : null}
      {actionError ? <ErrorAlert message={actionError} /> : null}

      {loading && !data ? (
        <TableSkeleton rows={3} />
      ) : skills.length === 0 ? (
        <EmptyState icon={<Sparkles className="size-5" />} title="No skills yet" description="Create an instruction package." />
      ) : (
        <div className="grid gap-4 lg:grid-cols-2">
          {skills.map((s) => (
            <Card key={s.key} size="sm">
              <CardHeader>
                <CardTitle className="flex flex-wrap items-center gap-2 text-base">
                  <Sparkles className="size-4" />
                  {s.name}
                  <span className="text-muted-foreground font-mono text-xs">{s.key}</span>
                </CardTitle>
                <CardDescription>{s.description || "No description."}</CardDescription>
                <div className="flex flex-wrap gap-1.5">
                  <Badge variant="secondary">{s.builtin ? "built-in" : "custom"}</Badge>
                  <Badge variant={s.enabled ? "default" : "outline"}>{s.enabled ? "enabled" : "disabled"}</Badge>
                </div>
              </CardHeader>
              <CardContent className="space-y-3">
                <pre className="max-h-40 overflow-y-auto whitespace-pre-wrap rounded-lg bg-muted p-2.5 font-mono text-xs">
                  {s.content}
                </pre>
                <div className="flex flex-wrap items-center gap-2">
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
                  {!s.builtin ? (
                    <Button size="icon-sm" variant="ghost" className="text-destructive ml-auto" onClick={() => remove(s)}>
                      <Trash2 />
                    </Button>
                  ) : null}
                </div>
              </CardContent>
            </Card>
          ))}
        </div>
      )}

      <SkillEditorDialog open={editorOpen} onOpenChange={setEditorOpen} skill={editing} onSaved={() => reload(true)} />
    </div>
  );
}
