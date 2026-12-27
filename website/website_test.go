package website

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func sampleBrief() Brief {
	return Brief{
		Name:     "Northwind Studio",
		Tagline:  "Calm design for growing teams",
		Summary:  "We help small teams ship clear, useful websites.",
		About:    "Northwind Studio is a small independent practice.\n\nWe care about clarity and maintainability.",
		CTA:      "Start a project",
		Email:    "hello@northwind.example",
		Location: "Lagos, Nigeria",
		Accent:   "#0f766e",
		Style:    "clean",
		Mode:     "light",
		Font:     "sans",
		Footer:   "Independent studio",
		Pages:    []string{"about", "services", "contact"},
		Services: []ServiceItem{
			{Title: "Web design", Description: "Accessible, responsive sites."},
			{Title: "Content strategy", Description: "Clear structure and copy."},
		},
	}
}

func TestNormalizeAndValidate(t *testing.T) {
	b, err := NormalizeAndValidate(sampleBrief())
	if err != nil {
		t.Fatalf("valid brief rejected: %v", err)
	}
	if b.Style != "clean" || len(b.Pages) != 3 || len(b.Services) != 2 {
		t.Fatalf("unexpected normalization: %+v", b)
	}
	cases := []struct {
		name string
		edit func(*Brief)
		want string
	}{
		{"missing name", func(b *Brief) { b.Name = " " }, "site name is required"},
		{"bad accent", func(b *Brief) { b.Accent = "blue" }, "accent must be a hex color"},
		{"bad style", func(b *Brief) { b.Style = "neon" }, "style must be"},
		{"bad mode", func(b *Brief) { b.Mode = "sepia" }, "mode must be"},
		{"bad font", func(b *Brief) { b.Font = "comic" }, "font must be"},
		{"bad email", func(b *Brief) { b.Email = "not-an-email" }, "valid address"},
		{"bad page", func(b *Brief) { b.Pages = []string{"pricing"} }, "unsupported page"},
		{"services page empty", func(b *Brief) { b.Services = nil }, "add at least one service"},
		{"contact without details", func(b *Brief) { b.Email = ""; b.Location = "" }, "contact email or location"},
		{"service without title", func(b *Brief) { b.Services = []ServiceItem{{Description: "x"}} }, "needs a title"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			b := sampleBrief()
			tc.edit(&b)
			_, err := NormalizeAndValidate(b)
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("expected error containing %q, got %v", tc.want, err)
			}
		})
	}
}

func TestGenerateWritesCompleteEscapedSite(t *testing.T) {
	root := t.TempDir()
	b := sampleBrief()
	b.Name = `Northwind <script>alert(1)</script>`
	b.Summary = "We build & ship \"safe\" sites"
	files, err := Generate(root, b, nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"index.html", "about.html", "services.html", "contact.html", "styles.css", "site.js", "favicon.svg"} {
		if _, err := os.Stat(filepath.Join(root, want)); err != nil {
			t.Fatalf("missing generated file %s: %v", want, err)
		}
	}
	if len(files) != 7 {
		t.Fatalf("expected 7 files, got %v", files)
	}
	index, err := os.ReadFile(filepath.Join(root, "index.html"))
	if err != nil {
		t.Fatal(err)
	}
	html := string(index)
	if strings.Contains(html, "<script>alert(1)</script>") {
		t.Fatal("unescaped user content injected into HTML")
	}
	if !strings.Contains(html, "&lt;script&gt;alert(1)&lt;/script&gt;") {
		t.Fatal("expected escaped site name")
	}
	if !strings.Contains(html, "Content-Security-Policy") || !strings.Contains(html, `href="styles.css"`) {
		t.Fatal("generated page missing CSP or stylesheet")
	}
	if strings.Contains(html, "http://") || strings.Contains(html, "https://") {
		t.Fatal("generated site references external URLs")
	}
	for _, page := range []string{"about.html", "services.html", "contact.html"} {
		data, err := os.ReadFile(filepath.Join(root, page))
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(string(data), "<!doctype html>") || !strings.Contains(string(data), "Northwind") {
			t.Fatalf("%s is not a complete page", page)
		}
	}
	contact, _ := os.ReadFile(filepath.Join(root, "contact.html"))
	if !strings.Contains(string(contact), "mailto:hello@northwind.example") {
		t.Fatal("contact page missing real mailto link")
	}
	css, _ := os.ReadFile(filepath.Join(root, "styles.css"))
	if !strings.Contains(string(css), "--accent: #0f766e;") {
		t.Fatal("accent color not applied to CSS")
	}
}

func TestRegenerateRemovesDisabledPage(t *testing.T) {
	root := t.TempDir()
	b := sampleBrief()
	first, err := Generate(root, b, nil)
	if err != nil {
		t.Fatal(err)
	}
	b.Pages = []string{"about"}
	second, err := Generate(root, b, first)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(root, "services.html")); !os.IsNotExist(err) {
		t.Fatal("stale services page was not removed")
	}
	if _, err := os.Stat(filepath.Join(root, "contact.html")); !os.IsNotExist(err) {
		t.Fatal("stale contact page was not removed")
	}
	if _, err := os.Stat(filepath.Join(root, "about.html")); err != nil {
		t.Fatal("kept page missing after regeneration")
	}
	if len(second) != 5 {
		t.Fatalf("expected 5 files after disabling two pages, got %v", second)
	}
	// A hostile previous entry must not escape the workspace.
	outside := filepath.Join(t.TempDir(), "secret.html")
	if err := os.WriteFile(outside, []byte("keep"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := Generate(root, b, []string{"../secret.html", "/etc/passwd", "server.go"}); err != nil {
		t.Fatal(err)
	}
	if data, err := os.ReadFile(outside); err != nil || string(data) != "keep" {
		t.Fatalf("outside file was touched: %v %q", err, data)
	}
}

func TestFileEditingStaysConfined(t *testing.T) {
	root := t.TempDir()
	if _, err := Generate(root, sampleBrief(), nil); err != nil {
		t.Fatal(err)
	}
	if err := WriteFile(root, "index.html", []byte("<h1>edited</h1>")); err != nil {
		t.Fatal(err)
	}
	data, err := ReadFile(root, "index.html")
	if err != nil || string(data) != "<h1>edited</h1>" {
		t.Fatalf("read back failed: %v %q", err, data)
	}
	for _, bad := range []string{"../index.html", "server/main.go", "README.md", "/etc/passwd", "index.html/../../x.html"} {
		if IsEditableFile(bad) {
			t.Fatalf("%q should not be editable", bad)
		}
		if _, err := ReadFile(root, bad); err == nil {
			t.Fatalf("read of %q should fail", bad)
		}
		if err := WriteFile(root, bad, []byte("x")); err == nil {
			t.Fatalf("write of %q should fail", bad)
		}
	}
	if err := WriteFile(root, "index.html", []byte("bad\x00bytes")); err == nil {
		t.Fatal("NUL byte file should be rejected")
	}
	if err := WriteFile(root, "index.html", make([]byte, MaxSiteFileBytes+1)); err == nil {
		t.Fatal("oversized file should be rejected")
	}
}
