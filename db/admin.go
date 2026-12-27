package db

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

// ── Tasks ────────────────────────────────────────────────────────────────────

type Task struct {
	ID             int64      `json:"id"`
	ProjectID      int64      `json:"project_id"`
	Title          string     `json:"title"`
	Description    string     `json:"description"`
	Action         string     `json:"action"`
	Status         string     `json:"status"`
	Priority       int        `json:"priority"`
	Pinned         bool       `json:"pinned"`
	Result         string     `json:"result"`
	Error          string     `json:"error"`
	RunID          *int64     `json:"run_id,omitempty"`
	ApprovalID     *int64     `json:"approval_id,omitempty"`
	PreviousStatus string     `json:"previous_status"`
	CreatedAt      time.Time  `json:"created_at"`
	UpdatedAt      time.Time  `json:"updated_at"`
	StartedAt      *time.Time `json:"started_at,omitempty"`
	FinishedAt     *time.Time `json:"finished_at,omitempty"`
}

const taskColumns = `id,project_id,title,description,action,status,priority,pinned,result,error,run_id,approval_id,previous_status,created_at,updated_at,started_at,finished_at`

func scanTask(row pgx.Row) (Task, error) {
	var t Task
	err := row.Scan(&t.ID, &t.ProjectID, &t.Title, &t.Description, &t.Action, &t.Status, &t.Priority, &t.Pinned, &t.Result, &t.Error, &t.RunID, &t.ApprovalID, &t.PreviousStatus, &t.CreatedAt, &t.UpdatedAt, &t.StartedAt, &t.FinishedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return Task{}, ErrNotFound
	}
	return t, err
}

func (d *DB) CreateTask(ctx context.Context, projectID int64, title, description, action string, priority int) (Task, error) {
	return scanTask(d.Pool.QueryRow(ctx, `INSERT INTO tasks(project_id,title,description,action,priority)
		VALUES($1,$2,$3,$4,$5) RETURNING `+taskColumns,
		projectID, title, description, action, priority))
}

func (d *DB) GetTask(ctx context.Context, id int64) (Task, error) {
	return scanTask(d.Pool.QueryRow(ctx, `SELECT `+taskColumns+` FROM tasks WHERE id=$1`, id))
}

func (d *DB) ListTasks(ctx context.Context, status string, projectID int64, limit int) ([]Task, error) {
	if limit <= 0 || limit > 500 {
		limit = 200
	}
	where := []string{"1=1"}
	args := []any{}
	if status != "" {
		args = append(args, status)
		where = append(where, fmt.Sprintf("status=$%d", len(args)))
	}
	if projectID > 0 {
		args = append(args, projectID)
		where = append(where, fmt.Sprintf("project_id=$%d", len(args)))
	}
	args = append(args, limit)
	q := `SELECT ` + taskColumns + ` FROM tasks WHERE ` + strings.Join(where, " AND ") +
		fmt.Sprintf(" ORDER BY pinned DESC, CASE WHEN status='archived' THEN 1 ELSE 0 END, id DESC LIMIT $%d", len(args))
	rows, err := d.Pool.Query(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Task{}
	for rows.Next() {
		t, err := scanTask(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

func (d *DB) UpdateTask(ctx context.Context, t Task) (Task, error) {
	return scanTask(d.Pool.QueryRow(ctx, `UPDATE tasks SET title=$2,description=$3,priority=$4,pinned=$5,
		status=$6,result=$7,error=$8,run_id=$9,approval_id=$10,previous_status=$11,
		started_at=$12,finished_at=$13,updated_at=now() WHERE id=$1 RETURNING `+taskColumns,
		t.ID, t.Title, t.Description, t.Priority, t.Pinned, t.Status, t.Result, t.Error, t.RunID, t.ApprovalID,
		t.PreviousStatus, t.StartedAt, t.FinishedAt))
}

func (d *DB) DeleteTask(ctx context.Context, id int64) error {
	ct, err := d.Pool.Exec(ctx, `DELETE FROM tasks WHERE id=$1`, id)
	if err != nil {
		return err
	}
	if ct.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

// ── Agents ───────────────────────────────────────────────────────────────────

type Agent struct {
	ID           int64     `json:"id"`
	Key          string    `json:"key"`
	Name         string    `json:"name"`
	Description  string    `json:"description"`
	SystemPrompt string    `json:"system_prompt"`
	Enabled      bool      `json:"enabled"`
	Builtin      bool      `json:"builtin"`
	MaxTokens    int       `json:"max_tokens"`
	CreatedAt    time.Time `json:"created_at"`
	UpdatedAt    time.Time `json:"updated_at"`
}

type AgentRun struct {
	ID          int64     `json:"id"`
	AgentKey    string    `json:"agent_key"`
	ProjectID   *int64    `json:"project_id,omitempty"`
	SkillKey    string    `json:"skill_key"`
	Input       string    `json:"input"`
	Output      string    `json:"output"`
	Model       string    `json:"model"`
	TotalTokens int       `json:"total_tokens"`
	Status      string    `json:"status"`
	Error       string    `json:"error"`
	CreatedAt   time.Time `json:"created_at"`
}

const agentColumns = `id,key,name,description,system_prompt,enabled,builtin,max_tokens,created_at,updated_at`

func scanAgent(row pgx.Row) (Agent, error) {
	var a Agent
	err := row.Scan(&a.ID, &a.Key, &a.Name, &a.Description, &a.SystemPrompt, &a.Enabled, &a.Builtin, &a.MaxTokens, &a.CreatedAt, &a.UpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return Agent{}, ErrNotFound
	}
	return a, err
}

func (d *DB) ListAgents(ctx context.Context) ([]Agent, error) {
	rows, err := d.Pool.Query(ctx, `SELECT `+agentColumns+` FROM agents ORDER BY builtin DESC, id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Agent{}
	for rows.Next() {
		a, err := scanAgent(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

func (d *DB) GetAgent(ctx context.Context, key string) (Agent, error) {
	return scanAgent(d.Pool.QueryRow(ctx, `SELECT `+agentColumns+` FROM agents WHERE key=$1`, key))
}

func (d *DB) CreateAgent(ctx context.Context, a Agent) (Agent, error) {
	return scanAgent(d.Pool.QueryRow(ctx, `INSERT INTO agents(key,name,description,system_prompt,enabled,max_tokens)
		VALUES($1,$2,$3,$4,$5,$6) RETURNING `+agentColumns,
		a.Key, a.Name, a.Description, a.SystemPrompt, a.Enabled, a.MaxTokens))
}

func (d *DB) UpdateAgent(ctx context.Context, a Agent) (Agent, error) {
	return scanAgent(d.Pool.QueryRow(ctx, `UPDATE agents SET name=$2,description=$3,system_prompt=$4,enabled=$5,max_tokens=$6,updated_at=now()
		WHERE key=$1 RETURNING `+agentColumns,
		a.Key, a.Name, a.Description, a.SystemPrompt, a.Enabled, a.MaxTokens))
}

func (d *DB) DeleteAgent(ctx context.Context, key string) error {
	ct, err := d.Pool.Exec(ctx, `DELETE FROM agents WHERE key=$1 AND builtin=false`, key)
	if err != nil {
		return err
	}
	if ct.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

func (d *DB) CreateAgentRun(ctx context.Context, r AgentRun) (AgentRun, error) {
	err := d.Pool.QueryRow(ctx, `INSERT INTO agent_runs(agent_key,project_id,skill_key,input,output,model,total_tokens,status,error)
		VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9)
		RETURNING id,created_at`,
		r.AgentKey, r.ProjectID, r.SkillKey, r.Input, r.Output, r.Model, r.TotalTokens, r.Status, r.Error).Scan(&r.ID, &r.CreatedAt)
	return r, err
}

func (d *DB) ListAgentRuns(ctx context.Context, agentKey string, limit int) ([]AgentRun, error) {
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	var rows pgx.Rows
	var err error
	if agentKey != "" {
		rows, err = d.Pool.Query(ctx, `SELECT id,agent_key,project_id,skill_key,input,output,model,total_tokens,status,error,created_at
			FROM agent_runs WHERE agent_key=$1 ORDER BY id DESC LIMIT $2`, agentKey, limit)
	} else {
		rows, err = d.Pool.Query(ctx, `SELECT id,agent_key,project_id,skill_key,input,output,model,total_tokens,status,error,created_at
			FROM agent_runs ORDER BY id DESC LIMIT $1`, limit)
	}
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []AgentRun{}
	for rows.Next() {
		var r AgentRun
		if err := rows.Scan(&r.ID, &r.AgentKey, &r.ProjectID, &r.SkillKey, &r.Input, &r.Output, &r.Model, &r.TotalTokens, &r.Status, &r.Error, &r.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// ── Skills ───────────────────────────────────────────────────────────────────

type Skill struct {
	ID          int64     `json:"id"`
	Key         string    `json:"key"`
	Name        string    `json:"name"`
	Description string    `json:"description"`
	Content     string    `json:"content"`
	Enabled     bool      `json:"enabled"`
	Builtin     bool      `json:"builtin"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
}

const skillColumns = `id,key,name,description,content,enabled,builtin,created_at,updated_at`

func scanSkill(row pgx.Row) (Skill, error) {
	var s Skill
	err := row.Scan(&s.ID, &s.Key, &s.Name, &s.Description, &s.Content, &s.Enabled, &s.Builtin, &s.CreatedAt, &s.UpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return Skill{}, ErrNotFound
	}
	return s, err
}

func (d *DB) ListSkills(ctx context.Context) ([]Skill, error) {
	rows, err := d.Pool.Query(ctx, `SELECT `+skillColumns+` FROM skills ORDER BY builtin DESC, id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Skill{}
	for rows.Next() {
		s, err := scanSkill(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, s)
	}
	return out, rows.Err()
}

func (d *DB) GetSkill(ctx context.Context, key string) (Skill, error) {
	return scanSkill(d.Pool.QueryRow(ctx, `SELECT `+skillColumns+` FROM skills WHERE key=$1`, key))
}

func (d *DB) CreateSkill(ctx context.Context, s Skill) (Skill, error) {
	return scanSkill(d.Pool.QueryRow(ctx, `INSERT INTO skills(key,name,description,content,enabled)
		VALUES($1,$2,$3,$4,$5) RETURNING `+skillColumns,
		s.Key, s.Name, s.Description, s.Content, s.Enabled))
}

func (d *DB) UpdateSkill(ctx context.Context, s Skill) (Skill, error) {
	return scanSkill(d.Pool.QueryRow(ctx, `UPDATE skills SET name=$2,description=$3,content=$4,enabled=$5,updated_at=now()
		WHERE key=$1 RETURNING `+skillColumns,
		s.Key, s.Name, s.Description, s.Content, s.Enabled))
}

func (d *DB) DeleteSkill(ctx context.Context, key string) error {
	ct, err := d.Pool.Exec(ctx, `DELETE FROM skills WHERE key=$1 AND builtin=false`, key)
	if err != nil {
		return err
	}
	if ct.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

// ── MCP servers ──────────────────────────────────────────────────────────────

type MCPServer struct {
	ID              int64             `json:"id"`
	Name            string            `json:"name"`
	Transport       string            `json:"transport"`
	Command         string            `json:"command"`
	Args            []string          `json:"args"`
	Env             map[string]string `json:"env"`
	URL             string            `json:"url"`
	Enabled         bool              `json:"enabled"`
	Tools           json.RawMessage   `json:"tools"`
	LastError       string            `json:"last_error"`
	LastRefreshedAt *time.Time        `json:"last_refreshed_at,omitempty"`
	CreatedAt       time.Time         `json:"created_at"`
	UpdatedAt       time.Time         `json:"updated_at"`
}

const mcpColumns = `id,name,transport,command,args,env,url,enabled,tools,last_error,last_refreshed_at,created_at,updated_at`

func scanMCPServer(row pgx.Row) (MCPServer, error) {
	var s MCPServer
	var argsRaw, envRaw, toolsRaw []byte
	err := row.Scan(&s.ID, &s.Name, &s.Transport, &s.Command, &argsRaw, &envRaw, &s.URL, &s.Enabled, &toolsRaw, &s.LastError, &s.LastRefreshedAt, &s.CreatedAt, &s.UpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return MCPServer{}, ErrNotFound
	}
	if err != nil {
		return MCPServer{}, err
	}
	s.Args = []string{}
	s.Env = map[string]string{}
	s.Tools = json.RawMessage(`[]`)
	_ = json.Unmarshal(argsRaw, &s.Args)
	_ = json.Unmarshal(envRaw, &s.Env)
	if len(toolsRaw) > 0 && json.Valid(toolsRaw) {
		s.Tools = json.RawMessage(toolsRaw)
	}
	return s, nil
}

func (d *DB) ListMCPServers(ctx context.Context) ([]MCPServer, error) {
	rows, err := d.Pool.Query(ctx, `SELECT `+mcpColumns+` FROM mcp_servers ORDER BY id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []MCPServer{}
	for rows.Next() {
		s, err := scanMCPServer(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, s)
	}
	return out, rows.Err()
}

func (d *DB) GetMCPServer(ctx context.Context, id int64) (MCPServer, error) {
	return scanMCPServer(d.Pool.QueryRow(ctx, `SELECT `+mcpColumns+` FROM mcp_servers WHERE id=$1`, id))
}

func marshalJSONOr(v any, fallback string) string {
	b, err := json.Marshal(v)
	if err != nil {
		return fallback
	}
	return string(b)
}

func (d *DB) CreateMCPServer(ctx context.Context, s MCPServer) (MCPServer, error) {
	args := marshalJSONOr(s.Args, "[]")
	env := marshalJSONOr(s.Env, "{}")
	if len(s.Tools) == 0 {
		s.Tools = json.RawMessage(`[]`)
	}
	if s.Transport == "stdio" {
		s.URL = ""
	} else {
		s.Command = ""
		s.Args = []string{}
		s.Env = map[string]string{}
	}
	return scanMCPServer(d.Pool.QueryRow(ctx, `INSERT INTO mcp_servers(name,transport,command,args,env,url,enabled,tools)
		VALUES($1,$2,$3,$4::jsonb,$5::jsonb,$6,$7,$8::jsonb) RETURNING `+mcpColumns,
		s.Name, s.Transport, s.Command, args, env, s.URL, s.Enabled, string(s.Tools)))
}

func (d *DB) UpdateMCPServer(ctx context.Context, s MCPServer) (MCPServer, error) {
	args := marshalJSONOr(s.Args, "[]")
	env := marshalJSONOr(s.Env, "{}")
	if len(s.Tools) == 0 {
		s.Tools = json.RawMessage(`[]`)
	}
	if s.Transport == "stdio" {
		s.URL = ""
	} else {
		s.Command = ""
		s.Args = []string{}
		s.Env = map[string]string{}
	}
	return scanMCPServer(d.Pool.QueryRow(ctx, `UPDATE mcp_servers SET name=$2,transport=$3,command=$4,args=$5::jsonb,env=$6::jsonb,url=$7,enabled=$8,tools=$9::jsonb,updated_at=now()
		WHERE id=$1 RETURNING `+mcpColumns,
		s.ID, s.Name, s.Transport, s.Command, args, env, s.URL, s.Enabled, string(s.Tools)))
}

func (d *DB) SetMCPServerRefresh(ctx context.Context, id int64, tools []byte, lastErr string) (MCPServer, error) {
	if len(tools) == 0 || !json.Valid(tools) {
		tools = []byte(`[]`)
	}
	return scanMCPServer(d.Pool.QueryRow(ctx, `UPDATE mcp_servers SET tools=$2::jsonb,last_error=$3,last_refreshed_at=now(),updated_at=now()
		WHERE id=$1 RETURNING `+mcpColumns, id, string(tools), lastErr))
}

func (d *DB) DeleteMCPServer(ctx context.Context, id int64) error {
	ct, err := d.Pool.Exec(ctx, `DELETE FROM mcp_servers WHERE id=$1`, id)
	if err != nil {
		return err
	}
	if ct.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

// ── Custom HTTP tools ────────────────────────────────────────────────────────

type CustomTool struct {
	ID           int64             `json:"id"`
	Key          string            `json:"key"`
	Name         string            `json:"name"`
	Description  string            `json:"description"`
	Method       string            `json:"method"`
	URL          string            `json:"url"`
	Headers      map[string]string `json:"headers"`
	BodyTemplate string            `json:"body_template"`
	Enabled      bool              `json:"enabled"`
	CreatedAt    time.Time         `json:"created_at"`
	UpdatedAt    time.Time         `json:"updated_at"`
}

const toolColumns = `id,key,name,description,method,url,headers,body_template,enabled,created_at,updated_at`

func scanCustomTool(row pgx.Row) (CustomTool, error) {
	var t CustomTool
	var headersRaw []byte
	err := row.Scan(&t.ID, &t.Key, &t.Name, &t.Description, &t.Method, &t.URL, &headersRaw, &t.BodyTemplate, &t.Enabled, &t.CreatedAt, &t.UpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return CustomTool{}, ErrNotFound
	}
	if err != nil {
		return CustomTool{}, err
	}
	t.Headers = map[string]string{}
	_ = json.Unmarshal(headersRaw, &t.Headers)
	return t, nil
}

func (d *DB) ListCustomTools(ctx context.Context) ([]CustomTool, error) {
	rows, err := d.Pool.Query(ctx, `SELECT `+toolColumns+` FROM custom_tools ORDER BY id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []CustomTool{}
	for rows.Next() {
		t, err := scanCustomTool(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

func (d *DB) GetCustomTool(ctx context.Context, key string) (CustomTool, error) {
	return scanCustomTool(d.Pool.QueryRow(ctx, `SELECT `+toolColumns+` FROM custom_tools WHERE key=$1`, key))
}

func (d *DB) CreateCustomTool(ctx context.Context, t CustomTool) (CustomTool, error) {
	headers := marshalJSONOr(t.Headers, "{}")
	return scanCustomTool(d.Pool.QueryRow(ctx, `INSERT INTO custom_tools(key,name,description,method,url,headers,body_template,enabled)
		VALUES($1,$2,$3,$4,$5,$6::jsonb,$7,$8) RETURNING `+toolColumns,
		t.Key, t.Name, t.Description, t.Method, t.URL, headers, t.BodyTemplate, t.Enabled))
}

func (d *DB) UpdateCustomTool(ctx context.Context, t CustomTool) (CustomTool, error) {
	headers := marshalJSONOr(t.Headers, "{}")
	return scanCustomTool(d.Pool.QueryRow(ctx, `UPDATE custom_tools SET name=$2,description=$3,method=$4,url=$5,headers=$6::jsonb,body_template=$7,enabled=$8,updated_at=now()
		WHERE key=$1 RETURNING `+toolColumns,
		t.Key, t.Name, t.Description, t.Method, t.URL, headers, t.BodyTemplate, t.Enabled))
}

func (d *DB) DeleteCustomTool(ctx context.Context, key string) error {
	ct, err := d.Pool.Exec(ctx, `DELETE FROM custom_tools WHERE key=$1`, key)
	if err != nil {
		return err
	}
	if ct.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

// ── Provider usage records ───────────────────────────────────────────────────

func (d *DB) ListProviderUsage(ctx context.Context, limit int) ([]ProviderUsage, error) {
	if limit <= 0 || limit > 500 {
		limit = 100
	}
	rows, err := d.Pool.Query(ctx, `SELECT id,ts,provider,model,total_tokens,ok,error FROM provider_usage ORDER BY id DESC LIMIT $1`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []ProviderUsage{}
	for rows.Next() {
		var u ProviderUsage
		if err := rows.Scan(&u.ID, &u.TS, &u.Provider, &u.Model, &u.TotalTokens, &u.OK, &u.Error); err != nil {
			return nil, err
		}
		out = append(out, u)
	}
	return out, rows.Err()
}

// ── Built-in seeds ───────────────────────────────────────────────────────────

type builtinSeed struct {
	key, name, description, prompt string
}

var builtinAgents = []builtinSeed{
	{
		key: "code_reviewer", name: "Code Reviewer",
		description: "Reviews real project files and reports concrete security or maintainability issues with file paths.",
		prompt: "You are Cairn's code review agent. Review only the real project files supplied in the prompt. " +
			"Report concrete security, correctness, or maintainability issues. Cite exact file paths and quoted evidence. " +
			"Never invent files, findings, or execution results. If nothing is wrong, say so explicitly. Return concise Markdown.",
	},
	{
		key: "release_reviewer", name: "Release Reviewer",
		description: "Assesses release readiness from real project metadata, artifacts, approvals, and file contents.",
		prompt: "You are Cairn's release review agent. Use only the supplied real project metadata and file contents. " +
			"Check for missing entrypoints, exposed secrets, unfinished placeholders, and approval gaps. " +
			"Do not claim a deployment happened unless the supplied metadata confirms a verified artifact. Return a concise checklist.",
	},
	{
		key: "docs_writer", name: "Docs Writer",
		description: "Drafts documentation from the actual supplied project files without inventing features.",
		prompt: "You are Cairn's documentation agent. Draft concise documentation based strictly on the supplied project files. " +
			"Only describe features that are visible in those files. Do not invent endpoints, commands, or deployment claims.",
	},
}

var builtinSkills = []struct{ key, name, description, content string }{
	{
		key: "static-audit-triage", name: "Static audit triage",
		description: "Prioritize real static findings by severity and cite evidence.",
		content: "When triaging findings: group by severity (high, medium, low), cite path:line for each item, " +
			"explain the concrete risk, and recommend the smallest safe fix. Never add findings that are not present in the supplied evidence.",
	},
	{
		key: "approval-gate-review", name: "Approval gate review",
		description: "Check pending publish or delete approvals before a human decision.",
		content: "Before a publish approval, verify that a real run exists, an audit was performed, and the artifact verification rules will be satisfied. " +
			"Before a delete approval, confirm the project slug and the workspace path. Do not approve on behalf of the operator.",
	},
}

// SeedBuiltins inserts the built-in agent and skill definitions idempotently.
func (d *DB) SeedBuiltins(ctx context.Context) error {
	for _, a := range builtinAgents {
		if _, err := d.Pool.Exec(ctx, `INSERT INTO agents(key,name,description,system_prompt,enabled,builtin,max_tokens)
			VALUES($1,$2,$3,$4,true,true,512) ON CONFLICT (key) DO NOTHING`,
			a.key, a.name, a.description, a.prompt); err != nil {
			return fmt.Errorf("seed builtin agent %s: %w", a.key, err)
		}
	}
	for _, s := range builtinSkills {
		if _, err := d.Pool.Exec(ctx, `INSERT INTO skills(key,name,description,content,enabled,builtin)
			VALUES($1,$2,$3,$4,true,true) ON CONFLICT (key) DO NOTHING`,
			s.key, s.name, s.description, s.content); err != nil {
			return fmt.Errorf("seed builtin skill %s: %w", s.key, err)
		}
	}
	return nil
}
