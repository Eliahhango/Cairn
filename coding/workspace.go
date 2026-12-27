package coding

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"strings"

	"github.com/Eliahhango/Cairn/db"
	"github.com/Eliahhango/Cairn/security"
)

type preparedAction struct {
	op     string
	clean  string
	abs    string
	before []byte
	after  []byte
	exists bool
	change db.CodingChange
}

// ValidateRelPath checks a model-supplied project-relative path and returns a
// normalized forward-slash path. Reserved directories and traversal are denied.
func ValidateRelPath(raw string) (string, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "", errors.New("path is required")
	}
	if strings.ContainsRune(raw, 0) {
		return "", errors.New("path contains a NUL byte")
	}
	if strings.Contains(raw, "\\") {
		return "", errors.New("path must use forward slashes")
	}
	if strings.HasPrefix(raw, "/") || filepath.IsAbs(raw) {
		return "", errors.New("absolute paths are not allowed")
	}
	clean := path.Clean(raw)
	if clean == "." || clean == ".." || strings.HasPrefix(clean, "../") {
		return "", errors.New("path escapes the project workspace")
	}
	if len(clean) > 240 {
		return "", errors.New("path exceeds 240 characters")
	}
	for _, part := range strings.Split(clean, "/") {
		switch part {
		case "", ".", "..":
			return "", errors.New("path contains an invalid segment")
		case ".git", "node_modules", ".next", "dist":
			return "", errors.New("path targets a reserved directory (" + part + ")")
		}
	}
	return clean, nil
}

func sha256Hex(data []byte) string {
	if len(data) == 0 {
		return ""
	}
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

func checkNoSymlink(root, clean string) error {
	cur := root
	for _, part := range strings.Split(clean, "/") {
		cur = filepath.Join(cur, part)
		info, err := os.Lstat(cur)
		if os.IsNotExist(err) {
			return nil
		}
		if err != nil {
			return err
		}
		if info.Mode()&os.ModeSymlink != 0 {
			return fmt.Errorf("symlink path %q is not allowed", clean)
		}
	}
	return nil
}

// ApplyPlan validates every action against the real workspace, then applies
// them with confinement checks. It returns sanitized actions, real before/after
// hashes, and a unified diff of all applied changes.
func ApplyPlan(root string, actions []ActionRequest) ([]db.CodingAction, []db.CodingChange, string, error) {
	if root == "" || !filepath.IsAbs(root) {
		return []db.CodingAction{}, []db.CodingChange{}, "", errors.New("workspace root must be absolute")
	}
	if len(actions) > MaxActionsPerStep {
		return []db.CodingAction{}, []db.CodingChange{}, "", fmt.Errorf("plan exceeds %d actions per step", MaxActionsPerStep)
	}
	prepared := make([]preparedAction, 0, len(actions))
	seen := map[string]bool{}
	totalBytes := 0
	for _, a := range actions {
		op := normalizeOp(a.Op)
		if op != "write" && op != "delete" {
			return []db.CodingAction{}, []db.CodingChange{}, "", fmt.Errorf("unsupported action %q", a.Op)
		}
		clean, err := ValidateRelPath(a.Path)
		if err != nil {
			return []db.CodingAction{}, []db.CodingChange{}, "", err
		}
		if seen[clean] {
			return []db.CodingAction{}, []db.CodingChange{}, "", fmt.Errorf("duplicate path %q in one plan", clean)
		}
		seen[clean] = true
		if err := checkNoSymlink(root, clean); err != nil {
			return []db.CodingAction{}, []db.CodingChange{}, "", err
		}
		abs, err := security.SafeJoin(root, clean)
		if err != nil {
			return []db.CodingAction{}, []db.CodingChange{}, "", err
		}
		pa := preparedAction{op: op, clean: clean, abs: abs}
		info, statErr := os.Lstat(abs)
		if statErr == nil {
			if info.Mode()&os.ModeSymlink != 0 {
				return []db.CodingAction{}, []db.CodingChange{}, "", fmt.Errorf("symlink path %q is not allowed", clean)
			}
			if info.IsDir() {
				return []db.CodingAction{}, []db.CodingChange{}, "", fmt.Errorf("path %q is a directory", clean)
			}
			if !info.Mode().IsRegular() {
				return []db.CodingAction{}, []db.CodingChange{}, "", fmt.Errorf("path %q is not a regular file", clean)
			}
			if info.Size() > MaxEditFileBytes {
				return []db.CodingAction{}, []db.CodingChange{}, "", fmt.Errorf("existing file %q exceeds %d bytes", clean, MaxEditFileBytes)
			}
			data, readErr := os.ReadFile(abs)
			if readErr != nil {
				return []db.CodingAction{}, []db.CodingChange{}, "", fmt.Errorf("read %s: %w", clean, readErr)
			}
			if bytes.IndexByte(data, 0) >= 0 {
				return []db.CodingAction{}, []db.CodingChange{}, "", fmt.Errorf("file %q is binary and cannot be edited by the coding loop", clean)
			}
			pa.before = data
			pa.exists = true
		} else if !os.IsNotExist(statErr) {
			return []db.CodingAction{}, []db.CodingChange{}, "", fmt.Errorf("stat %s: %w", clean, statErr)
		}
		switch op {
		case "write":
			content := []byte(a.Content)
			if len(content) > MaxFileBytes {
				return []db.CodingAction{}, []db.CodingChange{}, "", fmt.Errorf("content for %q exceeds %d bytes", clean, MaxFileBytes)
			}
			if bytes.IndexByte(content, 0) >= 0 {
				return []db.CodingAction{}, []db.CodingChange{}, "", fmt.Errorf("binary content for %q is not allowed", clean)
			}
			totalBytes += len(content)
			if totalBytes > MaxTotalStepBytes {
				return []db.CodingAction{}, []db.CodingChange{}, "", fmt.Errorf("plan content exceeds %d bytes per step", MaxTotalStepBytes)
			}
			pa.after = content
		case "delete":
			if !pa.exists {
				return []db.CodingAction{}, []db.CodingChange{}, "", fmt.Errorf("cannot delete missing file %q", clean)
			}
			pa.after = nil
		}
		pa.change = db.CodingChange{
			Path:         clean,
			Op:           op,
			BytesBefore:  len(pa.before),
			BytesAfter:   len(pa.after),
			SHA256Before: sha256Hex(pa.before),
			SHA256After:  sha256Hex(pa.after),
		}
		prepared = append(prepared, pa)
	}

	applied := make([]db.CodingAction, 0, len(prepared))
	changes := make([]db.CodingChange, 0, len(prepared))
	var diff strings.Builder
	var applyErr error
	for _, pa := range prepared {
		switch pa.op {
		case "write":
			if _, err := security.WriteFileWithin(root, pa.clean, pa.after, 0o640); err != nil {
				applyErr = fmt.Errorf("write %s: %w", pa.clean, err)
			}
		case "delete":
			if err := os.Remove(pa.abs); err != nil {
				applyErr = fmt.Errorf("delete %s: %w", pa.clean, err)
			}
		}
		if applyErr != nil {
			break
		}
		applied = append(applied, db.CodingAction{Op: pa.op, Path: pa.clean})
		changes = append(changes, pa.change)
		if pa.op == "write" && pa.exists && bytes.Equal(pa.before, pa.after) {
			continue
		}
		d := UnifiedDiff(pa.clean, pa.before, pa.after)
		if d != "" {
			if diff.Len() > 0 {
				diff.WriteString("\n")
			}
			diff.WriteString(d)
		}
	}
	diffOut := clampDiff(diff.String(), MaxDiffBytes)
	return applied, changes, diffOut, applyErr
}

func clampDiff(diff string, max int) string {
	if len(diff) <= max {
		return diff
	}
	cut := diff[:max]
	if idx := strings.LastIndexByte(cut, '\n'); idx > 0 {
		cut = cut[:idx+1]
	}
	return cut + "... diff truncated ...\n"
}

type editOp struct {
	kind byte
	line string
}

func splitDiffLines(s string) []string {
	if s == "" {
		return nil
	}
	lines := strings.Split(s, "\n")
	if len(lines) > 0 && lines[len(lines)-1] == "" {
		lines = lines[:len(lines)-1]
	}
	return lines
}

// UnifiedDiff renders a bounded line diff between two text versions. It uses
// an LCS table for normal files and a prefix/suffix summary for very large ones.
func UnifiedDiff(relPath string, before, after []byte) string {
	if bytes.Equal(before, after) {
		return ""
	}
	if bytes.IndexByte(before, 0) >= 0 || bytes.IndexByte(after, 0) >= 0 {
		return fmt.Sprintf("Binary file %s changed\n", relPath)
	}
	a := splitDiffLines(string(before))
	b := splitDiffLines(string(after))
	ops := diffOps(a, b)
	var changed []int
	for i, op := range ops {
		if op.kind != ' ' {
			changed = append(changed, i)
		}
	}
	if len(changed) == 0 {
		return ""
	}
	var out strings.Builder
	if len(before) == 0 {
		out.WriteString("--- /dev/null\n")
	} else {
		out.WriteString("--- a/" + relPath + "\n")
	}
	if len(after) == 0 {
		out.WriteString("+++ /dev/null\n")
	} else {
		out.WriteString("+++ b/" + relPath + "\n")
	}
	const context = 3
	type span struct{ start, end int }
	spans := []span{}
	start := changed[0]
	prev := changed[0]
	for _, idx := range changed[1:] {
		if idx-prev > context*2 {
			s, e := start-context, prev+context+1
			if s < 0 {
				s = 0
			}
			if e > len(ops) {
				e = len(ops)
			}
			spans = append(spans, span{s, e})
			start = idx
		}
		prev = idx
	}
	s, e := start-context, prev+context+1
	if s < 0 {
		s = 0
	}
	if e > len(ops) {
		e = len(ops)
	}
	spans = append(spans, span{s, e})
	for _, sp := range spans {
		oldBefore, newBefore := 0, 0
		for _, op := range ops[:sp.start] {
			if op.kind == ' ' || op.kind == '-' {
				oldBefore++
			}
			if op.kind == ' ' || op.kind == '+' {
				newBefore++
			}
		}
		oldCount, newCount := 0, 0
		for _, op := range ops[sp.start:sp.end] {
			if op.kind == ' ' || op.kind == '-' {
				oldCount++
			}
			if op.kind == ' ' || op.kind == '+' {
				newCount++
			}
		}
		oldStart, newStart := oldBefore+1, newBefore+1
		if oldCount == 0 {
			oldStart = oldBefore
		}
		if newCount == 0 {
			newStart = newBefore
		}
		fmt.Fprintf(&out, "@@ -%d,%d +%d,%d @@\n", oldStart, oldCount, newStart, newCount)
		for _, op := range ops[sp.start:sp.end] {
			out.WriteByte(op.kind)
			out.WriteString(op.line)
			out.WriteByte('\n')
		}
	}
	return out.String()
}

func diffOps(a, b []string) []editOp {
	n, m := len(a), len(b)
	if n == 0 {
		out := make([]editOp, 0, m)
		for _, line := range b {
			out = append(out, editOp{'+', line})
		}
		return out
	}
	if m == 0 {
		out := make([]editOp, 0, n)
		for _, line := range a {
			out = append(out, editOp{'-', line})
		}
		return out
	}
	if n*m > 160000 {
		prefix := 0
		for prefix < n && prefix < m && a[prefix] == b[prefix] {
			prefix++
		}
		suffix := 0
		for suffix < n-prefix && suffix < m-prefix && a[n-1-suffix] == b[m-1-suffix] {
			suffix++
		}
		out := make([]editOp, 0, n+m)
		for i := 0; i < prefix; i++ {
			out = append(out, editOp{' ', a[i]})
		}
		for i := prefix; i < n-suffix; i++ {
			out = append(out, editOp{'-', a[i]})
		}
		for i := prefix; i < m-suffix; i++ {
			out = append(out, editOp{'+', b[i]})
		}
		for i := n - suffix; i < n; i++ {
			out = append(out, editOp{' ', a[i]})
		}
		return out
	}
	dp := make([][]int, n+1)
	for i := range dp {
		dp[i] = make([]int, m+1)
	}
	for i := n - 1; i >= 0; i-- {
		for j := m - 1; j >= 0; j-- {
			if a[i] == b[j] {
				dp[i][j] = dp[i+1][j+1] + 1
			} else if dp[i+1][j] >= dp[i][j+1] {
				dp[i][j] = dp[i+1][j]
			} else {
				dp[i][j] = dp[i][j+1]
			}
		}
	}
	out := make([]editOp, 0, n+m)
	i, j := 0, 0
	for i < n && j < m {
		if a[i] == b[j] {
			out = append(out, editOp{' ', a[i]})
			i++
			j++
		} else if dp[i+1][j] >= dp[i][j+1] {
			out = append(out, editOp{'-', a[i]})
			i++
		} else {
			out = append(out, editOp{'+', b[j]})
			j++
		}
	}
	for i < n {
		out = append(out, editOp{'-', a[i]})
		i++
	}
	for j < m {
		out = append(out, editOp{'+', b[j]})
		j++
	}
	return out
}
