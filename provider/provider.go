package provider

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync"
	"time"
)

var (
	ErrNotConfigured   = errors.New("LLM provider is not configured (set CAIRN_LLM_BASE_URL, CAIRN_LLM_MODEL, CAIRN_LLM_API_KEY)")
	ErrBudgetExceeded  = errors.New("provider budget exceeded for this process")
	ErrEmptyCompletion = errors.New("provider returned an empty completion")
)

// UsageRecorder is implemented by *db.DB. The key is never stored in this package.
type UsageRecorder interface {
	RecordProviderUsage(ctx context.Context, provider, model string, tokens int, ok bool, errMsg string) error
}

// Client is a real OpenAI-compatible chat-completions boundary. It is optional:
// when unconfigured, all core generation/audit/publish workflows still function
// without pretending an LLM ran.
type Client struct {
	baseURL   string
	model     string
	apiKey    string
	maxCalls  int
	maxTokens int
	recorder  UsageRecorder
	http      *http.Client

	mu     sync.Mutex
	calls  int
	tokens int
}

type Status struct {
	Configured bool   `json:"configured"`
	Provider   string `json:"provider"`
	Model      string `json:"model"`
	BaseURL    string `json:"base_url"`
	MaxCalls   int    `json:"max_calls"`
	MaxTokens  int    `json:"max_tokens"`
	CallsUsed  int    `json:"calls_used"`
	TokensUsed int    `json:"tokens_used"`
}

type Result struct {
	Content     string `json:"content"`
	TotalTokens int    `json:"total_tokens"`
	Model       string `json:"model"`
	CallsUsed   int    `json:"calls_used"`
	TokensUsed  int    `json:"tokens_used"`
}

func New(baseURL, model, apiKey string, maxCalls, maxTokens int, recorder UsageRecorder) *Client {
	if maxCalls <= 0 {
		maxCalls = 4
	}
	if maxTokens <= 0 {
		maxTokens = 8000
	}
	return &Client{
		baseURL:   strings.TrimRight(strings.TrimSpace(baseURL), "/"),
		model:     strings.TrimSpace(model),
		apiKey:    strings.TrimSpace(apiKey),
		maxCalls:  maxCalls,
		maxTokens: maxTokens,
		recorder:  recorder,
		http:      &http.Client{Timeout: 45 * time.Second},
	}
}

func (c *Client) Configured() bool {
	return c.baseURL != "" && c.model != "" && c.apiKey != ""
}

func (c *Client) Status() Status {
	c.mu.Lock()
	defer c.mu.Unlock()
	s := Status{
		Configured: c.Configured(),
		Provider:   "openai-compatible",
		Model:      c.model,
		MaxCalls:   c.maxCalls,
		MaxTokens:  c.maxTokens,
		CallsUsed:  c.calls,
		TokensUsed: c.tokens,
	}
	if c.Configured() {
		s.BaseURL = c.baseURL
	}
	return s
}

type chatRequest struct {
	Model     string        `json:"model"`
	Messages  []chatMessage `json:"messages"`
	MaxTokens int           `json:"max_tokens"`
}

type chatMessage struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

type chatResponse struct {
	Model   string `json:"model"`
	Choices []struct {
		Message struct {
			Content string `json:"content"`
		} `json:"message"`
	} `json:"choices"`
	Usage struct {
		TotalTokens int `json:"total_tokens"`
	} `json:"usage"`
	Error *struct {
		Message string `json:"message"`
	} `json:"error"`
}

// Complete performs one bounded provider call. Every attempt counts against
// the call budget and records a provider_usage row when a recorder is attached.
func (c *Client) Complete(ctx context.Context, prompt string, maxTokens int) (Result, error) {
	if !c.Configured() {
		return Result{}, ErrNotConfigured
	}
	if maxTokens <= 0 {
		maxTokens = 256
	}
	c.mu.Lock()
	if c.calls >= c.maxCalls || c.tokens >= c.maxTokens {
		c.mu.Unlock()
		return Result{}, ErrBudgetExceeded
	}
	c.calls++
	c.mu.Unlock()

	record := func(tokens int, ok bool, errMsg string) {
		if c.recorder != nil {
			_ = c.recorder.RecordProviderUsage(ctx, "openai-compatible", c.model, tokens, ok, errMsg)
		}
	}

	body, err := json.Marshal(chatRequest{
		Model:     c.model,
		MaxTokens: maxTokens,
		Messages:  []chatMessage{{Role: "user", Content: prompt}},
	})
	if err != nil {
		record(0, false, err.Error())
		return Result{}, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.baseURL+"/chat/completions", bytes.NewReader(body))
	if err != nil {
		record(0, false, err.Error())
		return Result{}, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+c.apiKey)
	resp, err := c.http.Do(req)
	if err != nil {
		record(0, false, err.Error())
		return Result{}, fmt.Errorf("provider request failed: %w", err)
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		record(0, false, err.Error())
		return Result{}, fmt.Errorf("read provider response: %w", err)
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		msg := fmt.Sprintf("provider returned HTTP %d", resp.StatusCode)
		var er chatResponse
		if json.Unmarshal(raw, &er) == nil && er.Error != nil && er.Error.Message != "" {
			msg += ": " + er.Error.Message
		}
		record(0, false, msg)
		return Result{}, errors.New(msg)
	}
	var parsed chatResponse
	if err := json.Unmarshal(raw, &parsed); err != nil {
		record(0, false, err.Error())
		return Result{}, fmt.Errorf("decode provider response: %w", err)
	}
	if parsed.Error != nil && parsed.Error.Message != "" {
		msg := "provider error: " + parsed.Error.Message
		record(parsed.Usage.TotalTokens, false, msg)
		return Result{}, errors.New(msg)
	}
	if len(parsed.Choices) == 0 || strings.TrimSpace(parsed.Choices[0].Message.Content) == "" {
		record(parsed.Usage.TotalTokens, false, ErrEmptyCompletion.Error())
		return Result{}, ErrEmptyCompletion
	}
	tokens := parsed.Usage.TotalTokens
	if tokens < 0 {
		tokens = 0
	}
	c.mu.Lock()
	c.tokens += tokens
	callsUsed, tokensUsed := c.calls, c.tokens
	c.mu.Unlock()
	record(tokens, true, "")
	model := parsed.Model
	if model == "" {
		model = c.model
	}
	return Result{
		Content:     parsed.Choices[0].Message.Content,
		TotalTokens: tokens,
		Model:       model,
		CallsUsed:   callsUsed,
		TokensUsed:  tokensUsed,
	}, nil
}
