package scaffold

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestGenerateTemplates(t *testing.T) {
	for _, tmpl := range Templates {
		root := t.TempDir()
		files, err := Generate(root, "Test <Site>", tmpl)
		if err != nil {
			t.Fatalf("%s: %v", tmpl, err)
		}
		if len(files) == 0 {
			t.Fatalf("%s: no files", tmpl)
		}
		index, err := os.ReadFile(filepath.Join(root, "index.html"))
		if err != nil {
			t.Fatalf("%s: missing index: %v", tmpl, err)
		}
		if !strings.Contains(string(index), "Test &lt;Site&gt;") {
			t.Fatalf("%s: project name not HTML-escaped", tmpl)
		}
		if !strings.Contains(string(index), "Content-Security-Policy") {
			t.Fatalf("%s: generated index missing CSP meta", tmpl)
		}
		if strings.Contains(string(index), "Test <Site>") {
			t.Fatalf("%s: raw name injected into HTML", tmpl)
		}
		if tmpl == "fullstack" {
			if _, err := os.Stat(filepath.Join(root, "server", "main.go")); err != nil {
				t.Fatalf("fullstack missing server: %v", err)
			}
			if _, err := os.Stat(filepath.Join(root, "go.mod")); err != nil {
				t.Fatalf("fullstack missing go.mod: %v", err)
			}
		}
	}
}

func TestGenerateRejectsUnknownTemplateAndEmptyName(t *testing.T) {
	if _, err := Generate(t.TempDir(), "x", "nope"); err == nil {
		t.Fatal("expected unknown template error")
	}
	if _, err := Generate(t.TempDir(), "  ", "landing"); err == nil {
		t.Fatal("expected empty name error")
	}
}
