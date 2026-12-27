"use client";

import * as React from "react";
import Link from "next/link";
import { useSearchParams } from "next/navigation";

import {
  CheckCircle2,
  Code2,
  ExternalLink,
  FileCode2,
  Globe,
  Monitor,
  Plus,
  RefreshCw,
  Save,
  ShieldCheck,
  Smartphone,
  Sparkles,
  Tablet,
  Trash2,
} from "lucide-react";

import { PageHeader } from "@/components/shared/page-header";
import { EmptyState, ErrorAlert, TableSkeleton } from "@/components/shared/states";
import { Alert, AlertDescription, AlertTitle } from "@/components/ui/alert";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@/components/ui/card";
import { Checkbox } from "@/components/ui/checkbox";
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
import { Tabs, TabsContent, TabsList, TabsTrigger } from "@/components/ui/tabs";
import { Textarea } from "@/components/ui/textarea";
import { useAsyncData } from "@/hooks/use-async-data";
import {
  api,
  notifyRefresh,
  type Project,
  type SiteBrief,
  type SiteFile,
  type SiteState,
} from "@/lib/api";
import { fmtBytes, fmtTime } from "@/lib/utils";

const STYLES = [
  { value: "clean", label: "Clean", hint: "Quiet spacing and crisp cards" },
  { value: "bold", label: "Bold", hint: "Large type and a high-contrast hero" },
  { value: "warm", label: "Warm", hint: "Soft surfaces and rounded cards" },
  { value: "editorial", label: "Editorial", hint: "Serif display type and rules" },
];

const ACCENTS = ["#2563eb", "#0f766e", "#b45309", "#be123c", "#6d28d9", "#111827"];

const OPTIONAL_PAGES = [
  { id: "about", label: "About", hint: "Story and approach" },
  { id: "services", label: "Services", hint: "Offering cards" },
  { id: "contact", label: "Contact", hint: "Email and location" },
];

function slugify(value: string): string {
  return value
    .toLowerCase()
    .trim()
    .replace(/[^a-z0-9]+/g, "-")
    .replace(/^-+|-+$/g, "")
    .slice(0, 48);
}

function NewSiteDialog({ onCreated }: { onCreated: (project: Project) => void }) {
  const [open, setOpen] = React.useState(false);
  const [name, setName] = React.useState("");
  const [slug, setSlug] = React.useState("");
  const [slugEdited, setSlugEdited] = React.useState(false);
  const [description, setDescription] = React.useState("");
  const [busy, setBusy] = React.useState(false);
  const [error, setError] = React.useState("");

  async function handleSubmit(e: React.FormEvent) {
    e.preventDefault();
    setBusy(true);
    setError("");
    try {
      const { project } = await api.createProject({
        slug: slug || slugify(name),
        name,
        description,
        template: "landing",
      });
      notifyRefresh();
      onCreated(project);
      setOpen(false);
      setName("");
      setSlug("");
      setSlugEdited(false);
      setDescription("");
    } catch (err) {
      setError(err instanceof Error ? err.message : "Create failed.");
    } finally {
      setBusy(false);
    }
  }

  return (
    <Dialog open={open} onOpenChange={(v) => { setOpen(v); if (!v) setError(""); }}>
      <DialogTrigger asChild>
        <Button size="sm">
          <Plus /> New website
        </Button>
      </DialogTrigger>
      <DialogContent className="sm:max-w-lg">
        <DialogHeader>
          <DialogTitle>Create a website project</DialogTitle>
          <DialogDescription>
            Creates a confined workspace and a persisted project. You can describe, generate, preview, edit, and publish
            the site from here.
          </DialogDescription>
        </DialogHeader>
        <form onSubmit={handleSubmit} className="space-y-4">
          <div className="grid gap-4 sm:grid-cols-2">
            <div className="space-y-1.5">
              <Label htmlFor="site-name">Site name</Label>
              <Input
                id="site-name"
                value={name}
                onChange={(e) => {
                  setName(e.target.value);
                  if (!slugEdited) setSlug(slugify(e.target.value));
                }}
                placeholder="Harbor Coffee"
                required
              />
            </div>
            <div className="space-y-1.5">
              <Label htmlFor="site-slug">Workspace slug</Label>
              <Input
                id="site-slug"
                value={slug}
                onChange={(e) => {
                  setSlug(e.target.value);
                  setSlugEdited(true);
                }}
                placeholder="harbor-coffee"
                pattern="[a-z0-9][a-z0-9-]*"
                minLength={2}
                required
              />
              <p className="text-muted-foreground text-xs">Lowercase letters, digits, and hyphens.</p>
            </div>
          </div>
          <div className="space-y-1.5">
            <Label htmlFor="site-description">Internal note (optional)</Label>
            <Textarea
              id="site-description"
              value={description}
              onChange={(e) => setDescription(e.target.value)}
              placeholder="What is this website for?"
              rows={2}
            />
          </div>
          {error ? <p className="text-destructive text-sm">{error}</p> : null}
          <DialogFooter>
            <Button type="button" variant="outline" onClick={() => setOpen(false)}>
              Cancel
            </Button>
            <Button type="submit" disabled={busy || !name || !(slug || slugify(name))}>
              {busy ? "Creating…" : "Create website"}
            </Button>
          </DialogFooter>
        </form>
      </DialogContent>
    </Dialog>
  );
}

function Builder({ project }: { project: Project }) {
  const { data, loading, error, reload } = useAsyncData(() => api.getSite(project.id), [project.id]);

  const [brief, setBrief] = React.useState<SiteBrief | null>(null);
  const [files, setFiles] = React.useState<SiteFile[]>([]);
  const [saved, setSaved] = React.useState(false);
  const [hasIndex, setHasIndex] = React.useState(false);
  const [generatedAt, setGeneratedAt] = React.useState("");
  const [busy, setBusy] = React.useState<string | null>(null);
  const [actionError, setActionError] = React.useState("");
  const [notice, setNotice] = React.useState("");
  const [approvalId, setApprovalId] = React.useState<number | null>(null);

  const [previewPage, setPreviewPage] = React.useState("index.html");
  const [previewDevice, setPreviewDevice] = React.useState<"desktop" | "tablet" | "mobile">("desktop");
  const [previewVersion, setPreviewVersion] = React.useState(0);

  const [editPath, setEditPath] = React.useState("");
  const [editorContent, setEditorContent] = React.useState("");
  const [editorLoading, setEditorLoading] = React.useState(false);
  const [editorDirty, setEditorDirty] = React.useState(false);

  React.useEffect(() => {
    setBrief(null);
    setFiles([]);
    setSaved(false);
    setHasIndex(false);
    setGeneratedAt("");
    setActionError("");
    setNotice("");
    setApprovalId(null);
    setEditPath("");
    setEditorContent("");
    setEditorDirty(false);
    setPreviewPage("index.html");
  }, [project.id]);

  React.useEffect(() => {
    if (!data) return;
    setBrief(data.brief);
    setFiles(data.files);
    setSaved(data.saved);
    setHasIndex(data.has_index);
    setGeneratedAt(data.generated_at ?? "");
    setPreviewVersion((v) => v + 1);
  }, [data]);

  function updateBrief(patch: Partial<SiteBrief>) {
    setBrief((current) => (current ? { ...current, ...patch } : current));
  }

  function updateService(index: number, patch: Partial<SiteBrief["services"][number]>) {
    setBrief((current) => {
      if (!current) return current;
      const services = current.services.map((item, i) => (i === index ? { ...item, ...patch } : item));
      return { ...current, services };
    });
  }

  function addService() {
    setBrief((current) => {
      if (!current || current.services.length >= 8) return current;
      return { ...current, services: [...current.services, { title: "", description: "" }] };
    });
  }

  function removeService(index: number) {
    setBrief((current) => {
      if (!current) return current;
      return { ...current, services: current.services.filter((_, i) => i !== index) };
    });
  }

  function togglePage(page: string) {
    setBrief((current) => {
      if (!current) return current;
      const has = current.pages.includes(page);
      const pages = has ? current.pages.filter((p) => p !== page) : [...current.pages, page];
      pages.sort((a, b) => OPTIONAL_PAGES.findIndex((p) => p.id === a) - OPTIONAL_PAGES.findIndex((p) => p.id === b));
      return { ...current, pages };
    });
  }

  async function handleSave() {
    if (!brief) return;
    setBusy("save");
    setActionError("");
    setNotice("");
    try {
      const res = await api.saveSite(project.id, brief);
      setBrief(res.brief);
      setSaved(true);
      setNotice("Draft saved. Generate the website to write the files and refresh the preview.");
      notifyRefresh();
    } catch (err) {
      setActionError(err instanceof Error ? err.message : "Save failed.");
    } finally {
      setBusy(null);
    }
  }

  async function handleGenerate() {
    if (!brief) return;
    setBusy("generate");
    setActionError("");
    setNotice("");
    try {
      const state: SiteState = await api.generateSite(project.id, brief);
      setBrief(state.brief);
      setFiles(state.files);
      setSaved(true);
      setHasIndex(state.has_index);
      setGeneratedAt(state.generated_at ?? "");
      setPreviewVersion((v) => v + 1);
      setNotice(`Generated ${state.files.length} real files in the project workspace. The preview is live.`);
      notifyRefresh();
    } catch (err) {
      setActionError(err instanceof Error ? err.message : "Generation failed.");
    } finally {
      setBusy(null);
    }
  }

  async function handlePublishRequest() {
    setBusy("publish");
    setActionError("");
    setNotice("");
    try {
      const res = await api.requestSitePublish(project.id);
      setApprovalId(res.approval.id);
      setNotice(
        `Publish approval #${res.approval.id} requested. Nothing is deployed until you approve it on the Approvals page.`,
      );
      notifyRefresh();
    } catch (err) {
      setActionError(err instanceof Error ? err.message : "Publish request failed.");
    } finally {
      setBusy(null);
    }
  }

  async function openFile(path: string) {
    setEditPath(path);
    setEditorLoading(true);
    setActionError("");
    try {
      const res = await api.readSiteFile(project.id, path);
      setEditorContent(res.content);
      setEditorDirty(false);
    } catch (err) {
      setActionError(err instanceof Error ? err.message : "Could not read file.");
      setEditorContent("");
    } finally {
      setEditorLoading(false);
    }
  }

  async function handleSaveFile() {
    if (!editPath) return;
    setBusy("file");
    setActionError("");
    setNotice("");
    try {
      await api.writeSiteFile(project.id, editPath, editorContent);
      const state = await api.getSite(project.id);
      setFiles(state.files);
      setHasIndex(state.has_index);
      setGeneratedAt(state.generated_at ?? "");
      setEditorDirty(false);
      setPreviewVersion((v) => v + 1);
      setNotice(`Saved ${editPath}. Preview refreshed from the real workspace file.`);
      notifyRefresh();
    } catch (err) {
      setActionError(err instanceof Error ? err.message : "Save failed.");
    } finally {
      setBusy(null);
    }
  }

  const availablePages = React.useMemo(() => {
    const opts = [{ value: "index.html", label: "Home" }];
    for (const page of brief?.pages ?? []) {
      const found = OPTIONAL_PAGES.find((p) => p.id === page);
      opts.push({ value: `${page}.html`, label: found?.label ?? page });
    }
    return opts;
  }, [brief?.pages]);
  const activePreviewPage = availablePages.some((p) => p.value === previewPage) ? previewPage : "index.html";

  if (loading && !data && !brief) return <TableSkeleton rows={8} />;
  if (error && !data && !brief) return <ErrorAlert message={error} onRetry={() => reload()} />;
  if (!brief) return <TableSkeleton rows={8} />;

  const previewSrc = api.sitePreviewUrl(project.id, activePreviewPage, previewVersion);
  const deviceClass =
    previewDevice === "mobile" ? "max-w-[390px]" : previewDevice === "tablet" ? "max-w-[768px]" : "max-w-none";

  return (
    <div className="space-y-4">
      {notice ? (
        <Alert>
          <CheckCircle2 />
          <AlertTitle>Website builder</AlertTitle>
          <AlertDescription className="flex flex-wrap items-center gap-2">
            <span>{notice}</span>
            {approvalId ? (
              <Button asChild size="xs" variant="outline">
                <Link href="/approvals">Open approvals</Link>
              </Button>
            ) : null}
          </AlertDescription>
        </Alert>
      ) : null}
      {actionError ? <ErrorAlert message={actionError} /> : null}

      <div className="flex flex-wrap items-center justify-between gap-3">
        <div className="flex flex-wrap items-center gap-2 text-muted-foreground text-xs">
          <Badge variant="outline">{saved ? "Saved draft" : "Not saved yet"}</Badge>
          <Badge variant="outline">{files.length} files</Badge>
          {generatedAt ? <span>Generated {fmtTime(generatedAt)}</span> : <span>Not generated yet</span>}
        </div>
        <div className="flex flex-wrap items-center gap-2">
          <Button asChild size="sm" variant="ghost">
            <Link href={`/coding?project=${project.id}&new=1`}>
              <Sparkles /> Refine with an AI coding run
            </Link>
          </Button>
          <Button size="sm" variant="outline" disabled={busy !== null} onClick={() => void handleSave()}>
            <Save /> {busy === "save" ? "Saving…" : "Save draft"}
          </Button>
          <Button size="sm" disabled={busy !== null} onClick={() => void handleGenerate()}>
            <Globe /> {busy === "generate" ? "Generating…" : "Generate website"}
          </Button>
          <Button
            size="sm"
            variant="outline"
            disabled={busy !== null || !hasIndex}
            title={hasIndex ? "Request human approval before publishing" : "Generate the website first"}
            onClick={() => void handlePublishRequest()}
          >
            <ShieldCheck /> {busy === "publish" ? "Requesting…" : "Request publish approval"}
          </Button>
        </div>
      </div>

      <Tabs defaultValue="build" className="gap-4">
        <TabsList>
          <TabsTrigger value="build">Build & preview</TabsTrigger>
          <TabsTrigger value="files">Source files ({files.length})</TabsTrigger>
        </TabsList>

        <TabsContent value="build">
          <div className="grid gap-4 xl:grid-cols-[minmax(0,430px)_minmax(0,1fr)]">
            <div className="space-y-4">
              <Card>
                <CardHeader>
                  <CardTitle className="text-base">Brand & content</CardTitle>
                  <CardDescription>Tell the builder what the site is about. The same copy feeds every page.</CardDescription>
                </CardHeader>
                <CardContent className="space-y-4">
                  <div className="space-y-1.5">
                    <Label htmlFor="brief-name">Site name</Label>
                    <Input
                      id="brief-name"
                      value={brief.name}
                      maxLength={80}
                      onChange={(e) => updateBrief({ name: e.target.value })}
                    />
                  </div>
                  <div className="space-y-1.5">
                    <Label htmlFor="brief-tagline">Tagline</Label>
                    <Input
                      id="brief-tagline"
                      value={brief.tagline}
                      maxLength={160}
                      placeholder="Small-batch coffee roasted weekly"
                      onChange={(e) => updateBrief({ tagline: e.target.value })}
                    />
                  </div>
                  <div className="space-y-1.5">
                    <Label htmlFor="brief-summary">Short summary</Label>
                    <Textarea
                      id="brief-summary"
                      value={brief.summary}
                      maxLength={1200}
                      rows={3}
                      placeholder="One or two sentences used in the hero and meta description."
                      onChange={(e) => updateBrief({ summary: e.target.value })}
                    />
                  </div>
                  <div className="space-y-1.5">
                    <Label htmlFor="brief-about">About text</Label>
                    <Textarea
                      id="brief-about"
                      value={brief.about}
                      maxLength={4000}
                      rows={5}
                      placeholder="Longer story for the home preview and About page. Separate paragraphs with a blank line."
                      onChange={(e) => updateBrief({ about: e.target.value })}
                    />
                  </div>
                  <div className="grid gap-4 sm:grid-cols-2">
                    <div className="space-y-1.5">
                      <Label htmlFor="brief-cta">Button label</Label>
                      <Input
                        id="brief-cta"
                        value={brief.cta}
                        maxLength={40}
                        onChange={(e) => updateBrief({ cta: e.target.value })}
                      />
                    </div>
                    <div className="space-y-1.5">
                      <Label htmlFor="brief-footer">Footer note</Label>
                      <Input
                        id="brief-footer"
                        value={brief.footer}
                        maxLength={240}
                        placeholder="Optional line in the footer"
                        onChange={(e) => updateBrief({ footer: e.target.value })}
                      />
                    </div>
                  </div>
                </CardContent>
              </Card>

              <Card>
                <CardHeader>
                  <CardTitle className="text-base">Contact</CardTitle>
                  <CardDescription>
                    Used for real mailto links and the Contact page. No form submissions are faked.
                  </CardDescription>
                </CardHeader>
                <CardContent className="grid gap-4 sm:grid-cols-2">
                  <div className="space-y-1.5">
                    <Label htmlFor="brief-email">Email</Label>
                    <Input
                      id="brief-email"
                      type="email"
                      value={brief.email}
                      maxLength={160}
                      placeholder="hello@example.com"
                      onChange={(e) => updateBrief({ email: e.target.value })}
                    />
                  </div>
                  <div className="space-y-1.5">
                    <Label htmlFor="brief-location">Location</Label>
                    <Input
                      id="brief-location"
                      value={brief.location}
                      maxLength={160}
                      placeholder="City, country"
                      onChange={(e) => updateBrief({ location: e.target.value })}
                    />
                  </div>
                </CardContent>
              </Card>

              <Card>
                <CardHeader>
                  <CardTitle className="text-base">Look & feel</CardTitle>
                  <CardDescription>Pick a style, color mode, font stack, and accent color.</CardDescription>
                </CardHeader>
                <CardContent className="space-y-4">
                  <div className="grid gap-2 sm:grid-cols-2">
                    {STYLES.map((style) => (
                      <button
                        key={style.value}
                        type="button"
                        onClick={() => updateBrief({ style: style.value })}
                        className={`rounded-lg border p-3 text-left transition-colors ${
                          brief.style === style.value
                            ? "border-primary bg-primary/5 ring-1 ring-primary"
                            : "hover:border-foreground/30"
                        }`}
                      >
                        <span className="block font-medium text-sm">{style.label}</span>
                        <span className="block text-muted-foreground text-xs">{style.hint}</span>
                      </button>
                    ))}
                  </div>
                  <div className="grid gap-4 sm:grid-cols-2">
                    <div className="space-y-1.5">
                      <Label htmlFor="brief-mode">Color mode</Label>
                      <Select value={brief.mode} onValueChange={(v) => updateBrief({ mode: v })}>
                        <SelectTrigger id="brief-mode" className="w-full">
                          <SelectValue />
                        </SelectTrigger>
                        <SelectContent>
                          <SelectItem value="light">Light</SelectItem>
                          <SelectItem value="dark">Dark</SelectItem>
                          <SelectItem value="auto">Follow device</SelectItem>
                        </SelectContent>
                      </Select>
                    </div>
                    <div className="space-y-1.5">
                      <Label htmlFor="brief-font">Font stack</Label>
                      <Select value={brief.font} onValueChange={(v) => updateBrief({ font: v })}>
                        <SelectTrigger id="brief-font" className="w-full">
                          <SelectValue />
                        </SelectTrigger>
                        <SelectContent>
                          <SelectItem value="sans">Sans serif</SelectItem>
                          <SelectItem value="serif">Serif</SelectItem>
                          <SelectItem value="mono">Monospace</SelectItem>
                        </SelectContent>
                      </Select>
                    </div>
                  </div>
                  <div className="space-y-2">
                    <Label htmlFor="brief-accent">Accent color</Label>
                    <div className="flex flex-wrap items-center gap-2">
                      <input
                        id="brief-accent"
                        type="color"
                        value={/^#[0-9a-fA-F]{6}$/.test(brief.accent) ? brief.accent : "#2563eb"}
                        onChange={(e) => updateBrief({ accent: e.target.value })}
                        className="h-9 w-12 cursor-pointer rounded-md border bg-transparent p-1"
                      />
                      <Input
                        value={brief.accent}
                        maxLength={7}
                        onChange={(e) => updateBrief({ accent: e.target.value })}
                        className="w-28 font-mono text-xs"
                        aria-label="Accent hex value"
                      />
                      <div className="flex flex-wrap gap-1.5">
                        {ACCENTS.map((color) => (
                          <button
                            key={color}
                            type="button"
                            aria-label={`Use ${color}`}
                            title={color}
                            onClick={() => updateBrief({ accent: color })}
                            className={`size-7 rounded-full border-2 ${
                              brief.accent.toLowerCase() === color ? "border-foreground" : "border-transparent"
                            }`}
                            style={{ backgroundColor: color }}
                          />
                        ))}
                      </div>
                    </div>
                  </div>
                </CardContent>
              </Card>

              <Card>
                <CardHeader>
                  <CardTitle className="text-base">Pages</CardTitle>
                  <CardDescription>Home is always generated. Add optional pages when you need them.</CardDescription>
                </CardHeader>
                <CardContent className="space-y-3">
                  <div className="flex items-center gap-2 rounded-lg border bg-muted/30 px-3 py-2 text-sm">
                    <Checkbox checked disabled id="page-home" />
                    <Label htmlFor="page-home" className="font-medium">
                      Home <span className="font-normal text-muted-foreground">(index.html)</span>
                    </Label>
                  </div>
                  {OPTIONAL_PAGES.map((page) => (
                    <label
                      key={page.id}
                      htmlFor={`page-${page.id}`}
                      className="flex cursor-pointer items-start gap-3 rounded-lg border px-3 py-2.5 hover:bg-muted/30"
                    >
                      <Checkbox
                        id={`page-${page.id}`}
                        checked={brief.pages.includes(page.id)}
                        onCheckedChange={() => togglePage(page.id)}
                        className="mt-0.5"
                      />
                      <span>
                        <span className="block font-medium text-sm">{page.label}</span>
                        <span className="block text-muted-foreground text-xs">{page.hint}</span>
                      </span>
                    </label>
                  ))}
                </CardContent>
              </Card>

              <Card>
                <CardHeader>
                  <CardTitle className="text-base">Services / highlights</CardTitle>
                  <CardDescription>
                    Up to 8 cards shown on the home page and the Services page. Add at least one if Services is enabled.
                  </CardDescription>
                </CardHeader>
                <CardContent className="space-y-3">
                  {brief.services.length === 0 ? (
                    <p className="text-muted-foreground text-sm">No services yet. Add one to populate the services grid.</p>
                  ) : null}
                  {brief.services.map((service, index) => (
                    <div key={index} className="space-y-2 rounded-lg border p-3">
                      <div className="flex items-center justify-between gap-2">
                        <span className="text-muted-foreground text-xs font-medium">Service {index + 1}</span>
                        <Button
                          type="button"
                          variant="ghost"
                          size="icon-xs"
                          aria-label={`Remove service ${index + 1}`}
                          onClick={() => removeService(index)}
                        >
                          <Trash2 />
                        </Button>
                      </div>
                      <Input
                        value={service.title}
                        maxLength={80}
                        placeholder="Service title"
                        aria-label={`Service ${index + 1} title`}
                        onChange={(e) => updateService(index, { title: e.target.value })}
                      />
                      <Textarea
                        value={service.description}
                        maxLength={400}
                        rows={2}
                        placeholder="Short description"
                        aria-label={`Service ${index + 1} description`}
                        onChange={(e) => updateService(index, { description: e.target.value })}
                      />
                    </div>
                  ))}
                  <Button
                    type="button"
                    variant="outline"
                    size="sm"
                    disabled={brief.services.length >= 8}
                    onClick={addService}
                  >
                    <Plus /> Add service
                  </Button>
                </CardContent>
              </Card>
            </div>

            <div className="xl:sticky xl:top-4 xl:self-start">
              <Card className="overflow-hidden">
                <CardHeader>
                  <div className="flex flex-wrap items-center justify-between gap-2">
                    <div>
                      <CardTitle className="text-base">Live preview</CardTitle>
                      <CardDescription>
                        Served directly from real workspace files at /api/projects/{project.id}/site/preview/.
                      </CardDescription>
                    </div>
                    <div className="flex flex-wrap items-center gap-2">
                      <Select value={activePreviewPage} onValueChange={setPreviewPage}>
                        <SelectTrigger size="sm" className="w-32">
                          <SelectValue />
                        </SelectTrigger>
                        <SelectContent>
                          {availablePages.map((page) => (
                            <SelectItem key={page.value} value={page.value}>
                              {page.label}
                            </SelectItem>
                          ))}
                        </SelectContent>
                      </Select>
                      <div className="flex items-center rounded-lg border p-0.5">
                        <Button
                          type="button"
                          variant={previewDevice === "desktop" ? "secondary" : "ghost"}
                          size="icon-xs"
                          aria-label="Desktop preview"
                          title="Desktop preview"
                          onClick={() => setPreviewDevice("desktop")}
                        >
                          <Monitor />
                        </Button>
                        <Button
                          type="button"
                          variant={previewDevice === "tablet" ? "secondary" : "ghost"}
                          size="icon-xs"
                          aria-label="Tablet preview"
                          title="Tablet preview"
                          onClick={() => setPreviewDevice("tablet")}
                        >
                          <Tablet />
                        </Button>
                        <Button
                          type="button"
                          variant={previewDevice === "mobile" ? "secondary" : "ghost"}
                          size="icon-xs"
                          aria-label="Mobile preview"
                          title="Mobile preview"
                          onClick={() => setPreviewDevice("mobile")}
                        >
                          <Smartphone />
                        </Button>
                      </div>
                      <Button
                        type="button"
                        variant="outline"
                        size="icon-sm"
                        aria-label="Reload preview"
                        title="Reload preview"
                        onClick={() => setPreviewVersion((v) => v + 1)}
                      >
                        <RefreshCw />
                      </Button>
                      {hasIndex ? (
                        <Button asChild variant="outline" size="icon-sm" aria-label="Open preview in new tab" title="Open preview in new tab">
                          <a href={previewSrc} target="_blank" rel="noreferrer">
                            <ExternalLink />
                          </a>
                        </Button>
                      ) : null}
                    </div>
                  </div>
                </CardHeader>
                <CardContent>
                  {hasIndex ? (
                    <div className={`mx-auto w-full overflow-hidden rounded-xl border bg-white shadow-sm transition-all ${deviceClass}`}>
                      <iframe
                        key={`${project.id}-${activePreviewPage}-${previewVersion}`}
                        title="Generated website preview"
                        src={previewSrc}
                        className="h-[640px] w-full bg-white"
                      />
                    </div>
                  ) : (
                    <EmptyState
                      icon={<Globe className="size-5" />}
                      title="No website files yet"
                      description="Fill in the brand, look, and pages, then press Generate website. Real static files will be written to the workspace and shown here immediately."
                      action={
                        <Button size="sm" disabled={busy !== null} onClick={() => void handleGenerate()}>
                          <Globe /> Generate website
                        </Button>
                      }
                    />
                  )}
                </CardContent>
              </Card>
            </div>
          </div>
        </TabsContent>

        <TabsContent value="files">
          <div className="grid gap-4 lg:grid-cols-[280px_minmax(0,1fr)]">
            <Card>
              <CardHeader>
                <CardTitle className="text-base">Workspace files</CardTitle>
                <CardDescription>Root-level site assets in this project. Click an editable file to inspect or edit it.</CardDescription>
              </CardHeader>
              <CardContent className="space-y-1.5">
                {files.length === 0 ? (
                  <p className="text-muted-foreground text-sm">No website files yet. Generate the site first.</p>
                ) : (
                  files.map((file) => (
                    <button
                      key={file.path}
                      type="button"
                      disabled={!file.editable || editorLoading}
                      onClick={() => void openFile(file.path)}
                      className={`flex w-full items-center justify-between gap-2 rounded-lg border px-2.5 py-2 text-left font-mono text-xs transition-colors ${
                        editPath === file.path ? "border-primary bg-primary/5" : "hover:bg-muted/40"
                      } ${!file.editable ? "cursor-default opacity-60" : ""}`}
                    >
                      <span className="flex min-w-0 items-center gap-2">
                        <FileCode2 className="size-3.5 shrink-0" />
                        <span className="truncate">{file.path}</span>
                      </span>
                      <span className="shrink-0 text-muted-foreground">{fmtBytes(file.size)}</span>
                    </button>
                  ))
                )}
                <p className="pt-2 text-muted-foreground text-xs">
                  Regenerating from the brief overwrites generated files. Use the coding page for model-assisted edits to
                  other project files.
                </p>
              </CardContent>
            </Card>
            <Card>
              <CardHeader>
                <div className="flex flex-wrap items-center justify-between gap-2">
                  <div>
                    <CardTitle className="font-mono text-base">{editPath || "Select a file"}</CardTitle>
                    <CardDescription>
                      Edits are saved to the real workspace file and immediately visible in the preview after approval is
                      requested again.
                    </CardDescription>
                  </div>
                  {editPath ? (
                    <Button
                      size="sm"
                      disabled={busy !== null || editorLoading || !editorDirty}
                      onClick={() => void handleSaveFile()}
                    >
                      <Save /> {busy === "file" ? "Saving…" : "Save file"}
                    </Button>
                  ) : null}
                </div>
              </CardHeader>
              <CardContent>
                {!editPath ? (
                  <EmptyState
                    icon={<Code2 className="size-5" />}
                    title="Choose a file to edit"
                    description="Editable root-level .html, .css, and .js files open in a plain text editor with a 512 KB size cap."
                  />
                ) : editorLoading ? (
                  <TableSkeleton rows={6} />
                ) : (
                  <Textarea
                    value={editorContent}
                    onChange={(e) => {
                      setEditorContent(e.target.value);
                      setEditorDirty(true);
                    }}
                    spellCheck={false}
                    className="min-h-[560px] font-mono text-xs leading-relaxed"
                    aria-label={`Edit ${editPath}`}
                  />
                )}
              </CardContent>
            </Card>
          </div>
        </TabsContent>
      </Tabs>
    </div>
  );
}

function WebsitePageInner() {
  const searchParams = useSearchParams();
  const { data, loading, error, reload } = useAsyncData(() => api.listProjects());
  const [selectedId, setSelectedId] = React.useState<number | null>(() => {
    const raw = Number(searchParams.get("project"));
    return Number.isFinite(raw) && raw > 0 ? raw : null;
  });

  const projects = data?.projects ?? [];

  React.useEffect(() => {
    if (!data) return;
    if (selectedId && data.projects.some((p) => p.id === selectedId)) return;
    const raw = Number(searchParams.get("project"));
    const match = data.projects.find((p) => p.id === raw) ?? data.projects[0];
    setSelectedId(match ? match.id : null);
  }, [data, selectedId, searchParams]);

  function selectProject(id: number) {
    setSelectedId(id);
    window.history.replaceState(null, "", `/website/?project=${id}`);
  }

  const selected = projects.find((p) => p.id === selectedId) ?? null;

  return (
    <div className="space-y-6">
      <PageHeader
        title="Website maker"
        description="Describe a complete website, generate real multi-page static files, preview them live, edit the source, and publish through the same human approval gate."
        actions={
          <div className="flex flex-wrap items-center gap-2">
            {projects.length > 0 ? (
              <Select value={selected ? String(selected.id) : undefined} onValueChange={(v) => selectProject(Number(v))}>
                <SelectTrigger className="w-56">
                  <SelectValue placeholder="Choose a project" />
                </SelectTrigger>
                <SelectContent>
                  {projects.map((project) => (
                    <SelectItem key={project.id} value={String(project.id)}>
                      {project.name} · {project.slug}
                    </SelectItem>
                  ))}
                </SelectContent>
              </Select>
            ) : null}
            <NewSiteDialog
              onCreated={(project) => {
                reload(true);
                selectProject(project.id);
                notifyRefresh();
              }}
            />
          </div>
        }
      />

      {error ? <ErrorAlert message={error} onRetry={() => reload()} /> : null}
      {loading && !data ? (
        <TableSkeleton rows={8} />
      ) : projects.length === 0 ? (
        <EmptyState
          icon={<Globe className="size-5" />}
          title="Build your first website"
          description="Create a website project, describe your brand and pages, then generate a real static site with live preview and approval-gated publishing."
          action={
            <NewSiteDialog
              onCreated={(project) => {
                reload(true);
                selectProject(project.id);
                notifyRefresh();
              }}
            />
          }
        />
      ) : selected ? (
        <Builder project={selected} />
      ) : (
        <TableSkeleton rows={4} />
      )}
    </div>
  );
}

export default function WebsitePage() {
  return (
    <React.Suspense fallback={<TableSkeleton rows={8} />}>
      <WebsitePageInner />
    </React.Suspense>
  );
}
