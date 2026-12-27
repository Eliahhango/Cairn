package audit

import (
	"bufio"
	"bytes"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

// Finding is one concrete issue discovered by scanning actual file content.
type Finding struct {
	RuleID         string `json:"rule_id"`
	Severity       string `json:"severity"`
	Title          string `json:"title"`
	Path           string `json:"path"`
	Line           int    `json:"line"`
	Excerpt        string `json:"excerpt"`
	Recommendation string `json:"recommendation"`
}

type rule struct {
	id         string
	severity   string
	title      string
	recommend  string
	lineRegexp *regexp.Regexp
	optional   func(line string) bool
}

var rules = []rule{
	{
		id:         "secret-literal",
		severity:   "high",
		title:      "Possible hardcoded secret or credential",
		recommend:  "Move secrets to environment variables or a secret manager and rotate exposed values.",
		lineRegexp: regexp.MustCompile(`(?i)(api[_-]?key|secret|password|passwd|token)\s*[:=]\s*["'][A-Za-z0-9_\-./+=]{12,}["']`),
	},
	{
		id:         "eval-usage",
		severity:   "high",
		title:      "Dynamic code execution via eval",
		recommend:  "Replace eval with explicit parsing or dispatch logic.",
		lineRegexp: regexp.MustCompile(`\beval\s*\(`),
	},
	{
		id:         "innerhtml-sink",
		severity:   "medium",
		title:      "Untrusted HTML sink (innerHTML)",
		recommend:  "Use textContent or a vetted sanitizer before assigning HTML.",
		lineRegexp: regexp.MustCompile(`\.innerHTML\s*=`),
	},
	{
		id:         "document-write",
		severity:   "medium",
		title:      "document.write sink",
		recommend:  "Build DOM nodes or use framework rendering instead of document.write.",
		lineRegexp: regexp.MustCompile(`\bdocument\.write\s*\(`),
	},
	{
		id:         "python-shell-true",
		severity:   "high",
		title:      "Subprocess call with shell=True",
		recommend:  "Pass an argument list and keep shell=False.",
		lineRegexp: regexp.MustCompile(`\bshell\s*=\s*True\b`),
	},
	{
		id:         "insecure-http-url",
		severity:   "medium",
		title:      "Plain HTTP URL",
		recommend:  "Use HTTPS for external resources.",
		lineRegexp: regexp.MustCompile(`(?:(?:href|src)\s*=\s*["']?http://|fetch\s*\(\s*["']http://)`),
		optional: func(line string) bool {
			lower := strings.ToLower(line)
			return strings.Contains(lower, "http://localhost") || strings.Contains(lower, "http://127.0.0.1")
		},
	},
	{
		id:         "blank-target-noopener",
		severity:   "low",
		title:      "target=_blank without rel=noopener",
		recommend:  "Add rel=\"noopener noreferrer\" to links that open a new tab.",
		lineRegexp: regexp.MustCompile(`(?i)<a\b[^>]*target\s*=\s*["']_blank["'][^>]*>`),
		optional: func(line string) bool {
			lower := strings.ToLower(line)
			return strings.Contains(lower, "rel=") && strings.Contains(lower, "noopener")
		},
	},
}

const (
	maxFileBytes = 512 * 1024
	maxFiles     = 2000
)

// ScanDir walks root (without following symlinks) and returns findings backed
// by real file paths, 1-based line numbers, and excerpts.
func ScanDir(root string) ([]Finding, int, error) {
	rootAbs, err := filepath.Abs(root)
	if err != nil {
		return nil, 0, err
	}
	if _, err := os.Stat(rootAbs); err != nil {
		return nil, 0, err
	}
	var out []Finding
	filesScanned := 0
	seen := map[string]bool{}
	err = filepath.WalkDir(rootAbs, func(path string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if d.Type()&os.ModeSymlink != 0 {
			if d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		if d.IsDir() {
			switch d.Name() {
			case ".git", "node_modules", "vendor", "dist", ".next":
				return filepath.SkipDir
			}
			return nil
		}
		if filesScanned >= maxFiles {
			return fs.SkipAll
		}
		info, err := d.Info()
		if err != nil || !info.Mode().IsRegular() || info.Size() > maxFileBytes || info.Size() == 0 {
			return nil
		}
		data, err := os.ReadFile(path)
		if err != nil || bytes.IndexByte(data, 0) >= 0 {
			return nil
		}
		filesScanned++
		rel, err := filepath.Rel(rootAbs, path)
		if err != nil {
			return nil
		}
		rel = filepath.ToSlash(rel)
		scanner := bufio.NewScanner(bytes.NewReader(data))
		scanner.Buffer(make([]byte, 0, 64*1024), 256*1024)
		lineNo := 0
		for scanner.Scan() {
			lineNo++
			line := scanner.Text()
			for _, r := range rules {
				if !r.lineRegexp.MatchString(line) {
					continue
				}
				if r.optional != nil && r.optional(line) {
					continue
				}
				excerpt := strings.TrimSpace(line)
				if len(excerpt) > 200 {
					excerpt = excerpt[:200]
				}
				key := r.id + "\x00" + rel + "\x00" + lineNoKey(lineNo) + "\x00" + excerpt
				if seen[key] {
					continue
				}
				seen[key] = true
				out = append(out, Finding{
					RuleID:         r.id,
					Severity:       r.severity,
					Title:          r.title,
					Path:           rel,
					Line:           lineNo,
					Excerpt:        excerpt,
					Recommendation: r.recommend,
				})
			}
		}
		return scanner.Err()
	})
	if err != nil {
		return nil, filesScanned, err
	}
	rank := map[string]int{"high": 0, "medium": 1, "low": 2, "info": 3}
	sort.SliceStable(out, func(i, j int) bool {
		if rank[out[i].Severity] != rank[out[j].Severity] {
			return rank[out[i].Severity] < rank[out[j].Severity]
		}
		if out[i].Path != out[j].Path {
			return out[i].Path < out[j].Path
		}
		if out[i].Line != out[j].Line {
			return out[i].Line < out[j].Line
		}
		return out[i].RuleID < out[j].RuleID
	})
	return out, filesScanned, nil
}

func lineNoKey(n int) string {
	if n == 0 {
		return "0"
	}
	var b [20]byte
	i := len(b)
	for n > 0 {
		i--
		b[i] = byte('0' + n%10)
		n /= 10
	}
	return string(b[i:])
}
