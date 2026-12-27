package coding

import (
	"encoding/json"
	"errors"
	"strings"
)

const (
	MaxActionsPerStep = 20
	MaxFileBytes      = 256 * 1024
	MaxEditFileBytes  = 1024 * 1024
	MaxTotalStepBytes = 1024 * 1024
	MaxDiffBytes      = 64 * 1024
	MaxReplyBytes     = 8000
)

// Plan is the structured action plan a coding step asks the operator to apply.
type Plan struct {
	Summary string          `json:"summary"`
	Done    bool            `json:"done"`
	Actions []ActionRequest `json:"actions"`
}

// ActionRequest is one file operation requested by the model. Only write and
// delete are supported; everything is validated before touching the workspace.
type ActionRequest struct {
	Op      string `json:"op"`
	Path    string `json:"path"`
	Content string `json:"content,omitempty"`
}

// ParsePlan extracts and decodes a single JSON plan object from a model reply.
// It tolerates surrounding prose or markdown fences but never invents fields.
func ParsePlan(reply string) (Plan, error) {
	raw, err := extractJSONObject(reply)
	if err != nil {
		return Plan{}, err
	}
	var p Plan
	if err := json.Unmarshal([]byte(raw), &p); err != nil {
		return Plan{}, errors.New("model action plan is not valid JSON: " + err.Error())
	}
	if len(p.Actions) > MaxActionsPerStep {
		return Plan{}, errors.New("model plan exceeds the maximum actions per step")
	}
	for i := range p.Actions {
		p.Actions[i].Op = normalizeOp(p.Actions[i].Op)
		p.Actions[i].Path = strings.TrimSpace(p.Actions[i].Path)
	}
	p.Summary = strings.TrimSpace(p.Summary)
	return p, nil
}

func normalizeOp(op string) string {
	switch strings.ToLower(strings.TrimSpace(op)) {
	case "write", "create", "update", "replace":
		return "write"
	case "delete", "remove":
		return "delete"
	default:
		return strings.ToLower(strings.TrimSpace(op))
	}
}

func extractJSONObject(reply string) (string, error) {
	s := strings.TrimSpace(reply)
	if s == "" {
		return "", errors.New("model returned an empty action plan")
	}
	if strings.HasPrefix(s, "{") && json.Valid([]byte(s)) {
		return s, nil
	}
	for i := 0; i < len(s); i++ {
		if s[i] != '{' {
			continue
		}
		depth := 0
		inString := false
		escaped := false
		for j := i; j < len(s); j++ {
			ch := s[j]
			if inString {
				if escaped {
					escaped = false
				} else if ch == '\\' {
					escaped = true
				} else if ch == '"' {
					inString = false
				}
				continue
			}
			switch ch {
			case '"':
				inString = true
			case '{':
				depth++
			case '}':
				depth--
				if depth == 0 {
					candidate := s[i : j+1]
					if json.Valid([]byte(candidate)) {
						return candidate, nil
					}
					i = j
					j = len(s)
				}
			}
		}
	}
	return "", errors.New("model reply did not contain a JSON action plan object")
}
