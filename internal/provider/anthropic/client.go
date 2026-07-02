// Package anthropic provides an Anthropic API client.
package anthropic

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/oneliang/AgentProjects/robot/internal/provider"
	"github.com/oneliang/AgentProjects/robot/internal/provider/internal"
)

const (
	defaultBaseURL   = "https://api.anthropic.com"
	defaultModel     = "claude-sonnet-4-20250514"
	defaultAPIVersion = "2023-06-01"
	idleTimeout       = 5 * time.Minute
)

func init() {
	provider.Register("anthropic", func(cfg provider.Config) (provider.Client, error) {
		opts := []Option{WithModel(cfg.Model)}
		if cfg.BaseURL != "" {
			opts = append(opts, WithBaseURL(cfg.BaseURL))
		}
		if cfg.APIKey != "" {
			opts = append(opts, WithAPIKey(cfg.APIKey))
		}
		return New(opts...), nil
	})
}

// Client implements provider.Client for Anthropic APIs.
type Client struct {
	baseURL    string
	model      string
	apiKey     string
	apiVersion string
	httpClient *http.Client
}

type Option func(*Client)

func WithBaseURL(url string) Option        { return func(c *Client) { c.baseURL = url } }
func WithModel(model string) Option        { return func(c *Client) { c.model = model } }
func WithAPIKey(key string) Option         { return func(c *Client) { c.apiKey = key } }
func WithHTTPClient(h *http.Client) Option { return func(c *Client) { c.httpClient = h } }

func WithTimeout(timeout time.Duration) Option {
	return func(c *Client) {
		if t, ok := c.httpClient.Transport.(*http.Transport); ok {
			t.ResponseHeaderTimeout = timeout
		}
	}
}

func New(opts ...Option) *Client {
	c := &Client{
		baseURL:    defaultBaseURL,
		model:      defaultModel,
		apiVersion: defaultAPIVersion,
		httpClient: internal.DefaultHTTPClient(),
	}
	for _, opt := range opts {
		opt(c)
	}
	return c
}

// Anthropic API types

type chatRequest struct {
	Model       string     `json:"model"`
	MaxTokens   int        `json:"max_tokens"`
	Messages    []chatMsg  `json:"messages"`
	System      string     `json:"system,omitempty"`
	Stream      bool       `json:"stream"`
	Thinking    *thinkBlk  `json:"thinking,omitempty"`
	Temperature float64    `json:"temperature,omitempty"`
	Tools       []toolDef  `json:"tools,omitempty"`
	ToolChoice  any        `json:"tool_choice,omitempty"`
}

type thinkBlk struct {
	Type         string `json:"type"`
	BudgetTokens int    `json:"budget_tokens"`
}

type chatMsg struct {
	Role    string       `json:"role"`
	Content []contentBlk `json:"content"`
}

type contentBlk struct {
	Type      string         `json:"type"`
	Text      string         `json:"text,omitempty"`
	Thinking  string         `json:"thinking,omitempty"`
	ID        string         `json:"id,omitempty"`
	Name      string         `json:"name,omitempty"`
	Input     map[string]any `json:"input,omitempty"`
	ToolUseID string         `json:"tool_use_id,omitempty"`
	Content   []contentBlk   `json:"content,omitempty"`
	IsError   bool           `json:"is_error,omitempty"`
}

type toolDef struct {
	Name        string         `json:"name"`
	Description string         `json:"description"`
	InputSchema map[string]any `json:"input_schema"`
}

type chatResponse struct {
	ID         string       `json:"id"`
	Type       string       `json:"type"`
	Role       string       `json:"role"`
	Content    []contentBlk `json:"content"`
	Model      string       `json:"model"`
	StopReason string       `json:"stop_reason"`
	Usage      *usageBlk    `json:"usage"`
}

type usageBlk struct {
	InputTokens  int `json:"input_tokens"`
	OutputTokens int `json:"output_tokens"`
}

type streamEvent struct {
	Type         string       `json:"type"`
	Index        int          `json:"index,omitempty"`
	Delta        *contentDelta `json:"delta,omitempty"`
	ContentBlock *contentBlk  `json:"content_block,omitempty"`
	Usage        *usageBlk    `json:"usage,omitempty"`
}

type contentDelta struct {
	Type        string `json:"type"`
	Text        string `json:"text,omitempty"`
	PartialJSON string `json:"partial_json,omitempty"`
	Thinking    string `json:"thinking,omitempty"`
}

func (c *Client) buildHeaders() map[string]string {
	return map[string]string{
		"x-api-key":         c.apiKey,
		"anthropic-version": c.apiVersion,
		"content-type":      "application/json",
	}
}

func (c *Client) checkStatus(resp *http.Response, url string) error {
	if resp.StatusCode == http.StatusOK {
		return nil
	}
	body, err := internal.ReadResponseBody(resp)
	if err != nil {
		return &internal.HTTPError{StatusCode: resp.StatusCode, Header: resp.Header, Message: err.Error()}
	}
	return &internal.HTTPError{
		StatusCode: resp.StatusCode, Header: resp.Header,
		Message: fmt.Sprintf("unexpected status %d: %s (url=%s)", resp.StatusCode, string(body), url),
	}
}

func convertMessages(msgs []provider.Message) (systems []string, chatMsgs []chatMsg) {
	for _, msg := range msgs {
		switch msg.Role {
		case "system":
			for _, b := range msg.Blocks {
				if tb, ok := b.(provider.TextBlock); ok {
					systems = append(systems, tb.Content)
					break
				}
			}
		case "user", "assistant":
			blocks := convertContentBlocks(msg.Blocks)
			chatMsgs = append(chatMsgs, chatMsg{Role: msg.Role, Content: blocks})
		}
	}
	return
}

func convertContentBlocks(blocks []provider.ContentBlock) []contentBlk {
	if len(blocks) == 0 {
		return []contentBlk{{Type: "text", Text: ""}}
	}

	var result []contentBlk
	for _, b := range blocks {
		switch block := b.(type) {
		case provider.TextBlock:
			result = append(result, contentBlk{Type: "text", Text: block.Content})
		case provider.ThinkingBlock:
			result = append(result, contentBlk{Type: "thinking", Thinking: block.Content})
		case provider.ToolUseBlock:
			var input map[string]any
			if len(block.Input) > 0 {
				_ = json.Unmarshal(block.Input, &input)
			}
			result = append(result, contentBlk{
				Type:  "tool_use",
				ID:    block.ID,
				Name:  block.Name,
				Input: input,
			})
		case provider.ToolResultBlock:
			result = append(result, contentBlk{
				Type:      "tool_result",
				ToolUseID: block.ID,
				Content:   []contentBlk{{Type: "text", Text: block.Content}},
				IsError:   block.IsError,
			})
		}
	}
	return result
}

func extractText(blocks []contentBlk) string {
	var sb strings.Builder
	for _, b := range blocks {
		if b.Type == "text" {
			sb.WriteString(b.Text)
		}
	}
	return sb.String()
}

func buildThinking(thinking *provider.ThinkingConfig) *thinkBlk {
	if thinking == nil || !thinking.Enabled {
		return nil
	}
	budget := thinking.BudgetTokens
	if budget <= 0 {
		budget = 2048
	}
	return &thinkBlk{Type: "enabled", BudgetTokens: budget}
}

// Complete implements provider.Client.
func (c *Client) Complete(ctx context.Context, req *provider.Request) (*provider.Response, error) {
	systems, msgs := convertMessages(req.Messages)

	anthReq := chatRequest{
		Model:     c.model,
		MaxTokens: 4096,
		Messages:  msgs,
		System:    strings.Join(systems, "\n\n"),
		Stream:    false,
		Thinking:  buildThinking(req.Thinking),
	}

	if req.Thinking != nil && req.Thinking.Enabled {
		anthReq.Temperature = 1.0
		if req.Thinking.BudgetTokens > 0 && anthReq.MaxTokens <= req.Thinking.BudgetTokens {
			anthReq.MaxTokens = req.Thinking.BudgetTokens * 2
		}
	} else if req.Temperature > 0 {
		anthReq.Temperature = req.Temperature
	}

	if len(req.Tools) > 0 {
		anthReq.Tools = make([]toolDef, len(req.Tools))
		for i, t := range req.Tools {
			anthReq.Tools[i] = toolDef{Name: t.Name, Description: t.Description, InputSchema: t.Parameters}
		}
	}

	body, err := internal.MarshalJSON(anthReq)
	if err != nil {
		return nil, err
	}

	httpReq, err := internal.BuildHTTPRequest(ctx, "POST", c.baseURL+"/v1/messages", "application/json", body, c.buildHeaders())
	if err != nil {
		return nil, err
	}

	resp, err := internal.SendRequest(c.httpClient, httpReq)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if err := c.checkStatus(resp, c.baseURL+"/v1/messages"); err != nil {
		return nil, err
	}

	var anthResp chatResponse
	if err := internal.DecodeJSON(resp, &anthResp); err != nil {
		return nil, err
	}

	var blocks []provider.ContentBlock
	for _, cb := range anthResp.Content {
		switch cb.Type {
		case "text":
			blocks = append(blocks, provider.TextBlock{Content: cb.Text})
		case "thinking":
			blocks = append(blocks, provider.ThinkingBlock{Content: cb.Thinking})
		case "tool_use":
			inputJSON, _ := json.Marshal(cb.Input)
			blocks = append(blocks, provider.ToolUseBlock{
				ID:    cb.ID,
				Name:  cb.Name,
				Input: inputJSON,
			})
		}
	}

	result := &provider.Response{
		Blocks:       blocks,
		Model:        anthResp.Model,
		FinishReason: anthResp.StopReason,
	}
	if anthResp.Usage != nil {
		result.Usage = provider.Usage{
			PromptTokens:     anthResp.Usage.InputTokens,
			CompletionTokens: anthResp.Usage.OutputTokens,
			TotalTokens:      anthResp.Usage.InputTokens + anthResp.Usage.OutputTokens,
		}
	}
	return result, nil
}

// Stream implements provider.Client.
func (c *Client) Stream(ctx context.Context, req *provider.Request) (<-chan provider.Chunk, error) {
	systems, msgs := convertMessages(req.Messages)

	anthReq := chatRequest{
		Model:     c.model,
		MaxTokens: 4096,
		Messages:  msgs,
		System:    strings.Join(systems, "\n\n"),
		Stream:    true,
		Thinking:  buildThinking(req.Thinking),
	}

	if req.Thinking != nil && req.Thinking.Enabled {
		anthReq.Temperature = 1.0
		if req.Thinking.BudgetTokens > 0 && anthReq.MaxTokens <= req.Thinking.BudgetTokens {
			anthReq.MaxTokens = req.Thinking.BudgetTokens * 2
		}
	} else if req.Temperature > 0 {
		anthReq.Temperature = req.Temperature
	}

	if len(req.Tools) > 0 {
		anthReq.Tools = make([]toolDef, len(req.Tools))
		for i, t := range req.Tools {
			anthReq.Tools[i] = toolDef{Name: t.Name, Description: t.Description, InputSchema: t.Parameters}
		}
	}

	body, err := internal.MarshalJSON(anthReq)
	if err != nil {
		return nil, err
	}

	httpReq, err := internal.BuildHTTPRequest(ctx, "POST", c.baseURL+"/v1/messages", "application/json", body, c.buildHeaders())
	if err != nil {
		return nil, err
	}

	resp, err := internal.SendRequest(c.httpClient, httpReq)
	if err != nil {
		return nil, err
	}
	if err := c.checkStatus(resp, c.baseURL+"/v1/messages"); err != nil {
		resp.Body.Close()
		return nil, err
	}

	ch := make(chan provider.Chunk, 100)
	go func() {
		defer close(ch)

		// Accumulate tool call inputs from streaming deltas
		type toolAcc struct {
			ID   string
			Name string
			Args strings.Builder
		}
		accs := make(map[int]*toolAcc)

		err := internal.StreamSSE(ctx, resp, idleTimeout, func(data []byte) error {
			var evt streamEvent
			if err := internal.UnmarshalJSON(data, &evt); err != nil {
				return nil
			}

			switch evt.Type {
			case "content_block_start":
				if evt.ContentBlock != nil && evt.ContentBlock.Type == "tool_use" {
					accs[evt.Index] = &toolAcc{
						ID:   evt.ContentBlock.ID,
						Name: evt.ContentBlock.Name,
					}
				}
			case "content_block_delta":
				if evt.Delta == nil {
					return nil
				}
				chunk := provider.Chunk{}
				switch evt.Delta.Type {
				case "text_delta":
					chunk.Content = evt.Delta.Text
				case "thinking_delta":
					chunk.ReasoningContent = evt.Delta.Thinking
				case "input_json_delta":
					// Accumulate internally; emit complete tool calls after stream ends
					if a, ok := accs[evt.Index]; ok {
						a.Args.WriteString(evt.Delta.PartialJSON)
					}
					return nil // skip empty chunks
				}
				select {
				case ch <- chunk:
				case <-ctx.Done():
					return ctx.Err()
				}
			case "message_delta":
				// Stop reason in message_delta
			}
			return nil
		})

		// Send final accumulated tool calls
		for _, a := range accs {
			if a.ID != "" && a.Name != "" {
				select {
				case ch <- provider.Chunk{
					ToolCallDelta: &provider.ToolCallDelta{
						ID:       a.ID,
						Name:     a.Name,
						ArgsJSON: a.Args.String(),
					},
				}:
				case <-ctx.Done():
				}
			}
		}

		select {
		case ch <- provider.Chunk{Done: true}:
		case <-ctx.Done():
		}

		if err != nil && err != ctx.Err() {
			// streaming error
		}
	}()

	return ch, nil
}
