package coding

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestParsePlanExtractsFenceAndNormalizes(t *testing.T) {
	reply := "Here is the plan:\n```json\n{\"summary\":\" add page \",\"done\":true,\"actions\":[{\"op\":\"create\",\"path\":\" src/app.tsx \",\"content\":\"x\"},{\"op\":\"remove\",\"path\":\"old.txt\"}]}\n```"
	p, err := ParsePlan(reply)
	if err != nil {
		t.Fatal(err)
	}
	if p.Summary != "add page" || !p.Done || len(p.Actions) != 2 {
		t.Fatalf("unexpected plan %+v", p)
	}
	if p.Actions[0].Op != "write" || p.Actions[0].Path != "src/app.tsx" || p.Actions[1].Op != "delete" {
		t.Fatalf("actions not normalized: %+v", p.Actions)
	}
}

func TestParsePlanRejectsMissingOrInvalidJSON(t *testing.T) {
	if _, err := ParsePlan("no json here"); err == nil {
		t.Fatal("expected error")
	}
	if _, err := ParsePlan("{\"summary\":\"x\",\"actions\":[]} trailing"); err != nil {
		t.Fatalf("expected contained JSON object to parse, got %v", err)
	}
	if _, err := ParsePlan("{\"summary\":"); err == nil {
		t.Fatal("expected invalid JSON error")
	}
}

func TestParsePlanRejectsTooManyActions(t *testing.T) {
	var b strings.Builder
	b.WriteString(`{"summary":"x","done":false,"actions":[`)
	for i := 0; i < MaxActionsPerStep+1; i++ {
		if i > 0 {
			b.WriteByte(',')
		}
		b.WriteString(`{"op":"delete","path":"f.txt"}`)
	}
	b.WriteString(`]}`)
	if _, err := ParsePlan(b.String()); err == nil || !strings.Contains(err.Error(), "maximum actions") {
		t.Fatalf("expected max actions error, got %v", err)
	}
}

func TestValidateRelPath(t *testing.T) {
	good := map[string]string{
		"a.txt":             "a.txt",
		"src//app/page.tsx": "src/app/page.tsx",
		"./index.html":      "index.html",
	}
	for in, want := range good {
		got, err := ValidateRelPath(in)
		if err != nil || got != want {
			t.Fatalf("ValidateRelPath(%q)=%q,%v want %q", in, got, err, want)
		}
	}
	bad := []string{"", "../x", "a/../../x", "/etc/passwd", "a\\b", ".git/config", "node_modules/x", ".next/x", "dist/x", "a\x00b"}
	for _, in := range bad {
		if _, err := ValidateRelPath(in); err == nil {
			t.Fatalf("expected %q to be rejected", in)
		}
	}
}

func TestApplyPlanWritesDiffsAndDeletes(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "old.txt"), []byte("hello\n"), 0o640); err != nil {
		t.Fatal(err)
	}
	actions := []ActionRequest{
		{Op: "write", Path: "src/app.tsx", Content: "export default function App() {\n  return <div>hi</div>;\n}\n"},
		{Op: "write", Path: "old.txt", Content: "hello\nworld\n"},
		{Op: "delete", Path: "remove.txt"},
	}
	if err := os.WriteFile(filepath.Join(root, "remove.txt"), []byte("gone"), 0o640); err != nil {
		t.Fatal(err)
	}
	applied, changes, diff, err := ApplyPlan(root, actions)
	if err != nil {
		t.Fatal(err)
	}
	if len(applied) != 3 || len(changes) != 3 {
		t.Fatalf("unexpected applied/changes: %+v / %+v", applied, changes)
	}
	for _, ch := range changes {
		if ch.Op == "write" && ch.Path == "src/app.tsx" {
			if ch.SHA256Before != "" || ch.SHA256After == "" || ch.BytesAfter == 0 {
				t.Fatalf("unexpected change record %+v", ch)
			}
			if ch.BytesBefore != 0 {
				t.Fatalf("expected 0 bytes before for new file: %+v", ch)
			}
		}
	}
	data, err := os.ReadFile(filepath.Join(root, "src", "app.tsx"))
	if err != nil || !strings.Contains(string(data), "<div>hi</div>") {
		t.Fatalf("new file not on disk: %q %v", data, err)
	}
	updated, _ := os.ReadFile(filepath.Join(root, "old.txt"))
	if string(updated) != "hello\nworld\n" {
		t.Fatalf("update failed: %q", updated)
	}
	if _, err := os.Stat(filepath.Join(root, "remove.txt")); !os.IsNotExist(err) {
		t.Fatalf("expected remove.txt to be deleted, err=%v", err)
	}
	if !strings.Contains(diff, "--- /dev/null") || !strings.Contains(diff, "+++ b/src/app.tsx") {
		t.Fatalf("missing new file diff markers:\n%s", diff)
	}
	if !strings.Contains(diff, "+++ /dev/null") {
		t.Fatalf("missing delete diff marker:\n%s", diff)
	}
}

func TestApplyPlanRejectsUnsafeBeforeTouchingWorkspace(t *testing.T) {
	root := t.TempDir()
	// A valid action followed by an invalid action must not apply anything.
	actions := []ActionRequest{
		{Op: "write", Path: "ok.txt", Content: "ok"},
		{Op: "write", Path: "../escape.txt", Content: "nope"},
	}
	if _, _, _, err := ApplyPlan(root, actions); err == nil {
		t.Fatal("expected traversal rejection")
	}
	if _, err := os.Stat(filepath.Join(root, "ok.txt")); !os.IsNotExist(err) {
		t.Fatal("workspace was partially modified despite validation error")
	}

	outside := t.TempDir()
	if err := os.WriteFile(filepath.Join(outside, "secret.txt"), []byte("secret"), 0o640); err != nil {
		t.Fatal(err)
	}
	linkRoot := t.TempDir()
	if err := os.Symlink(filepath.Join(outside, "secret.txt"), filepath.Join(linkRoot, "link.txt")); err != nil {
		t.Fatal(err)
	}
	if _, _, _, err := ApplyPlan(linkRoot, []ActionRequest{{Op: "write", Path: "link.txt", Content: "x"}}); err == nil {
		t.Fatal("expected symlink rejection")
	}

	binRoot := t.TempDir()
	if err := os.WriteFile(filepath.Join(binRoot, "bin.dat"), []byte("a\x00b"), 0o640); err != nil {
		t.Fatal(err)
	}
	if _, _, _, err := ApplyPlan(binRoot, []ActionRequest{{Op: "write", Path: "bin.dat", Content: "text"}}); err == nil {
		t.Fatal("expected binary rejection")
	}

	if _, _, _, err := ApplyPlan(root, []ActionRequest{
		{Op: "write", Path: "dup.txt", Content: "a"},
		{Op: "write", Path: "dup.txt", Content: "b"},
	}); err == nil || !strings.Contains(err.Error(), "duplicate") {
		t.Fatalf("expected duplicate path rejection, got %v", err)
	}
	if _, _, _, err := ApplyPlan(root, []ActionRequest{{Op: "delete", Path: "missing.txt"}}); err == nil {
		t.Fatal("expected delete-missing rejection")
	}
	if _, _, _, err := ApplyPlan(root, []ActionRequest{{Op: "exec", Path: "a.sh"}}); err == nil {
		t.Fatal("expected unsupported op rejection")
	}
}

func TestApplyPlanRejectsOversizedContent(t *testing.T) {
	root := t.TempDir()
	big := strings.Repeat("a", MaxFileBytes+1)
	if _, _, _, err := ApplyPlan(root, []ActionRequest{{Op: "write", Path: "big.txt", Content: big}}); err == nil {
		t.Fatal("expected size rejection")
	}
}

func TestUnifiedDiffAndPromptHonesty(t *testing.T) {
	d := UnifiedDiff("a.txt", []byte("1\n2\n3\n"), []byte("1\n2b\n3\n"))
	if !strings.Contains(d, "-2") || !strings.Contains(d, "+2b") {
		t.Fatalf("unexpected diff:\n%s", d)
	}
	if UnifiedDiff("a.txt", []byte("same"), []byte("same")) != "" {
		t.Fatal("expected empty diff for identical content")
	}
	prompt := BuildPrompt(PromptInput{
		ProjectName: "Demo", ProjectSlug: "demo", Goal: "Add page", Step: 1, MaxSteps: 4,
		Snapshot: "index.html\nreal content", History: "",
	})
	for _, want := range []string{"Demo", "Add page", "step 1 of at most 4", "index.html\nreal content", "(no prior steps yet)", "JSON object"} {
		if !strings.Contains(prompt, want) {
			t.Fatalf("prompt missing %q:\n%s", want, prompt)
		}
	}
}
