package audit

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func write(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestScanDirFindsRealEvidence(t *testing.T) {
	root := t.TempDir()
	write(t, filepath.Join(root, "index.html"), `<!doctype html>
<html><body>
<script src="http://example.com/a.js"></script>
<a href="https://example.org" target="_blank">ok</a>
<a href="https://example.org" target="_blank" rel="noopener">ok</a>
</body></html>`)
	write(t, filepath.Join(root, "app.js"), `const api_key = "supersecret_value_12345";
const x = eval("1+1");
el.innerHTML = "<b>x</b>";
document.write("x");
`)
	write(t, filepath.Join(root, "server.py"), `import subprocess
subprocess.run(cmd, shell=True)
`)

	findings, files, err := ScanDir(root)
	if err != nil {
		t.Fatal(err)
	}
	if files != 3 {
		t.Fatalf("expected 3 files scanned, got %d", files)
	}
	want := map[string]string{
		"secret-literal":        "app.js:1",
		"eval-usage":            "app.js:2",
		"innerhtml-sink":        "app.js:3",
		"document-write":        "app.js:4",
		"python-shell-true":     "server.py:2",
		"insecure-http-url":     "index.html:3",
		"blank-target-noopener": "index.html:4",
	}
	for rule, where := range want {
		found := false
		for _, f := range findings {
			if f.RuleID == rule && f.Path+":"+itoa(f.Line) == where {
				found = true
				if f.Excerpt == "" {
					t.Fatalf("finding %s missing excerpt", rule)
				}
			}
		}
		if !found {
			t.Fatalf("missing finding %s at %s; got %+v", rule, where, findings)
		}
	}
	// The rel=noopener link at index.html:5 must not be flagged.
	for _, f := range findings {
		if f.RuleID == "blank-target-noopener" && f.Line == 5 {
			t.Fatalf("safe link flagged: %+v", f)
		}
	}
}

func TestScanDirCleanScaffoldHasNoFindings(t *testing.T) {
	root := t.TempDir()
	write(t, filepath.Join(root, "index.html"), `<!doctype html>
<meta http-equiv="Content-Security-Policy" content="default-src 'self'">
<a href="https://example.org" target="_blank" rel="noopener">ok</a>`)
	write(t, filepath.Join(root, "app.js"), `document.documentElement.dataset.ready = "true";`)
	findings, _, err := ScanDir(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(findings) != 0 {
		t.Fatalf("expected clean files, got %+v", findings)
	}
}

func TestScanDirSkipsSymlinksAndBinary(t *testing.T) {
	root := t.TempDir()
	outside := t.TempDir()
	write(t, filepath.Join(outside, "secret.js"), `eval("x")`)
	if err := os.Symlink(outside, filepath.Join(root, "linked")); err != nil {
		t.Skipf("symlink unavailable: %v", err)
	}
	write(t, filepath.Join(root, "binary.dat"), "eval(\x00)")
	findings, files, err := ScanDir(root)
	if err != nil {
		t.Fatal(err)
	}
	if files != 0 || len(findings) != 0 {
		t.Fatalf("expected symlink and binary files to be skipped, files=%d findings=%+v", files, findings)
	}
	for _, f := range findings {
		if strings.Contains(f.Path, "linked") {
			t.Fatal("scanner followed symlink")
		}
	}
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	neg := n < 0
	if neg {
		n = -n
	}
	var b [20]byte
	i := len(b)
	for n > 0 {
		i--
		b[i] = byte('0' + n%10)
		n /= 10
	}
	if neg {
		i--
		b[i] = '-'
	}
	return string(b[i:])
}
