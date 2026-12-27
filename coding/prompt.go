package coding

import (
	"fmt"
	"strings"
)

type PromptInput struct {
	ProjectName  string
	ProjectSlug  string
	Goal         string
	Instructions string
	Step         int
	MaxSteps     int
	Snapshot     string
	History      string
}

// BuildPrompt renders the bounded operator prompt for one coding step. It only
// includes real workspace contents and real prior step summaries.
func BuildPrompt(in PromptInput) string {
	history := strings.TrimSpace(in.History)
	if history == "" {
		history = "(no prior steps yet)"
	}
	instructions := strings.TrimSpace(in.Instructions)
	if instructions == "" {
		instructions = "(none)"
	}
	return fmt.Sprintf(`You are Cairn's autonomous coding operator working directly inside a real project workspace.
Project: %s (slug: %s)
Goal: %s
Operator instructions: %s

This is step %d of at most %d. Make concrete progress toward the goal in this workspace.

Reply with ONLY one JSON object (no markdown fences, no prose outside JSON) in exactly this shape:
{"summary":"short factual summary of this step","done":false,"actions":[{"op":"write","path":"relative/file","content":"complete file content"},{"op":"delete","path":"relative/file"}]}

Rules:
- Use only "write" and "delete" actions. For "write", content must be the complete final file text, not a patch.
- Paths must be relative, use forward slashes, remain inside the project, and never target absolute paths, "..", symlinks, .git, node_modules, .next, or dist.
- Use at most %d actions per step and at most %d bytes per file.
- Preserve working functionality unless the goal explicitly asks to replace it. Avoid TODO placeholders and fake claims.
- Set "done": true when the goal is satisfied or no further edits are needed. Include "actions": [] when done.

## Real current workspace files
%s

## Prior step history
%s
`, in.ProjectName, in.ProjectSlug, in.Goal, instructions, in.Step, in.MaxSteps, MaxActionsPerStep, MaxFileBytes, in.Snapshot, history)
}
