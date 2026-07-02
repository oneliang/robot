// Package openai provides an OpenAI API compatible client.
package openai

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
	defaultBaseURL = "https://api.openai.com/v1"
	defaultModel   = "gpt-4o"
	idleTimeout    = 5 * time.Minute
)

func init() {
	provider.Register("openai", func(cfg provider.Config) (provider.Client, error) {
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

// Client implements provider.Client for OpenAI compatible APIs.
type Client struct {
	baseURL    string
	model      string
	apiKey     string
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
		httpClient: internal.DefaultHTTPClient(),
	}
	for _, opt := range opts {
		opt(c)
	}
	return c
}

// OpenAI API types

type openaiRequest struct {
	Model               string          `json:"model"`
	Messages            []openaiMsg     `json:"messages"`
	Stream              bool            `json:"stream"`
	Tools               []openaiTool    `json:"tools,omitempty"`
	ToolChoice          any             `json:"tool_choice,omitempty"`
	ReasoningEffort     string          `json:"reasoning_effort,omitempty"`
	MaxCompletionTokens int             `json:"max_completion_tokens,omitempty"`
}

type openaiTool struct {
	Type     string         `json:"type"`
	Function openaiFunction `json:"function"`
}

type openaiFunction struct {
	Name        string         `json:"name"`
	Description string         `json:"description"`
	Parameters  map[string]any `json:"parameters"`
}

type openaiMsg struct {
	Role       string         `json:"role"`
	Content    any            `json:"content"` // string or null
	ToolCalls  []openaiTC     `json:"tool_calls,omitempty"`
	ToolCallID string         `json:"tool_call_id,omitempty"`
}

type openaiTC struct {
	Index    int    `json:"index,omitempty"`
	ID       string `json:"id,omitempty"`
	Type     string `json:"type,omitempty"`
	Function struct {
		Name      string `json:"name,omitempty"`
		Arguments string `json:"arguments,omitempty"`
	} `json:"function"`
}

type openaiResponse struct {
	ID      string `json:"id"`
	Model   string `json:"model"`
	Choices []struct {
		Index        int        `json:"index"`
		Message      openaiMsg  `json:"message"`
		Delta        openaiDelta `json:"delta"`
		FinishReason string     `json:"finish_reason"`
	} `json:"choices"`
	Usage *struct {
		PromptTokens     int `json:"prompt_tokens"`
		CompletionTokens int `json:"completion_tokens"`
		TotalTokens      int `json:"total_tokens"`
	} `json:"usage,omitempty"`
}

type openaiDelta struct {
	Role             string     `json:"role,omitempty"`
	Content          any        `json:"content,omitempty"`
	ReasoningContent string     `json:"reasoning_content,omitempty"`
	ToolCalls        []openaiTC `json:"tool_calls,omitempty"`
}

type openaiError struct {
	Error struct {
		Message string `json:"message"`
		Type    string `json:"type"`
		Code    string `json:"code"`
	} `json:"error"`
}

// toolCallAccumulator accumulates streaming tool call deltas.
type toolCallAccumulator struct {
	ID    string
	Name  string
	Args  strings.Builder
}

// convertMessages converts provider messages to OpenAI format.
// ToolResultBlocks in any message are split into separate "tool" role messages.
// This matches OpenAI's API convention where tool results are independent messages.
func convertMessages(msgs []provider.Message) []openaiMsg {
	var result []openaiMsg
	for _, msg := range msgs {
		// First pass: extract ToolResultBlocks → separate "tool" messages
		var nonResultBlocks []provider.ContentBlock
		for _, b := range msg.Blocks {
			if trb, ok := b.(provider.ToolResultBlock); ok {
				result = append(result, openaiMsg{
					Role:       "tool",
					Content:    trb.Content,
					ToolCallID: trb.ID,
				})
			} else {
				nonResultBlocks = append(nonResultBlocks, b)
			}
		}

		// If only tool results, we're done with this message
		if len(nonResultBlocks) == 0 {
			continue
		}

		// Second pass: build normal message from remaining blocks
		om := openaiMsg{Role: msg.Role}
		var textParts []string
		for _, b := range nonResultBlocks {
			switch block := b.(type) {
			case provider.TextBlock:
				textParts = append(textParts, block.Content)
			case provider.ToolUseBlock:
				om.ToolCalls = append(om.ToolCalls, openaiTC{
					ID:   block.ID,
					Type: "function",
				})
				om.ToolCalls[len(om.ToolCalls)-1].Function.Name = block.Name
				om.ToolCalls[len(om.ToolCalls)-1].Function.Arguments = string(block.Input)
			}
		}
		om.Content = strings.Join(textParts, "")
		result = append(result, om)
	}
	return result
}

func convertTools(tools []provider.ToolSchema) []openaiTool {
	result := make([]openaiTool, len(tools))
	for i, t := range tools {
		result[i] = openaiTool{
			Type:     "function",
			Function: openaiFunction{Name: t.Name, Description: t.Description, Parameters: t.Parameters},
		}
	}
	return result
}

func buildHeaders(apiKey string) map[string]string {
	if apiKey == "" {
		return nil
	}
	return map[string]string{"Authorization": "Bearer " + apiKey}
}

func buildThinkingParams(req *openaiRequest, thinking *provider.ThinkingConfig) {
	if thinking == nil || !thinking.Enabled {
		return
	}
	if thinking.ReasoningEffort != "" {
		req.ReasoningEffort = thinking.ReasoningEffort
	}
	if thinking.BudgetTokens > 0 {
		req.MaxCompletionTokens = thinking.BudgetTokens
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
	var apiErr openaiError
	if err := internal.UnmarshalJSON(body, &apiErr); err == nil && apiErr.Error.Message != "" {
		return &internal.HTTPError{
			StatusCode: resp.StatusCode, Header: resp.Header,
			Message: fmt.Sprintf("API error: %s (url=%s, status=%d)", apiErr.Error.Message, url, resp.StatusCode),
		}
	}
	return &internal.HTTPError{
		StatusCode: resp.StatusCode, Header: resp.Header,
		Message: fmt.Sprintf("unexpected status %d: %s (url=%s)", resp.StatusCode, string(body), url),
	}
}

// Complete implements provider.Client.
func (c *Client) Complete(ctx context.Context, req *provider.Request) (*provider.Response, error) {
	messages := convertMessages(req.Messages)

	openaiReq := openaiRequest{
		Model:    c.model,
		Stream:   false,
		Messages: messages,
	}
	if len(req.Tools) > 0 {
		openaiReq.Tools = convertTools(req.Tools)
		if req.Thinking == nil || !req.Thinking.Enabled {
			// Don't set tool_choice when thinking is enabled
		}
	}
	buildThinkingParams(&openaiReq, req.Thinking)

	body, err := internal.MarshalJSON(openaiReq)
	if err != nil {
		return nil, err
	}

	httpReq, err := internal.BuildHTTPRequest(ctx, "POST", c.baseURL+"/chat/completions", "application/json", body, buildHeaders(c.apiKey))
	if err != nil {
		return nil, err
	}

	resp, err := internal.SendRequest(c.httpClient, httpReq)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if err := c.checkStatus(resp, c.baseURL+"/chat/completions"); err != nil {
		return nil, err
	}

	var openaiResp openaiResponse
	if err := internal.DecodeJSON(resp, &openaiResp); err != nil {
		return nil, err
	}

	if len(openaiResp.Choices) == 0 {
		return nil, fmt.Errorf("openai returned no choices")
	}

	choice := openaiResp.Choices[0]
	var blocks []provider.ContentBlock

	if content, ok := choice.Message.Content.(string); ok && content != "" {
		blocks = append(blocks, provider.TextBlock{Content: content})
	}
	for _, tc := range choice.Message.ToolCalls {
		blocks = append(blocks, provider.ToolUseBlock{
			ID:    tc.ID,
			Name:  tc.Function.Name,
			Input: json.RawMessage(tc.Function.Arguments),
		})
	}

	result := &provider.Response{
		Blocks: blocks,
		Model:  openaiResp.Model,
	}
	if openaiResp.Usage != nil {
		result.Usage = provider.Usage{
			PromptTokens:     openaiResp.Usage.PromptTokens,
			CompletionTokens: openaiResp.Usage.CompletionTokens,
			TotalTokens:      openaiResp.Usage.TotalTokens,
		}
	}
	return result, nil
}

// Stream implements provider.Client.
func (c *Client) Stream(ctx context.Context, req *provider.Request) (<-chan provider.Chunk, error) {
	messages := convertMessages(req.Messages)

	openaiReq := openaiRequest{
		Model:    c.model,
		Stream:   true,
		Messages: messages,
	}
	if len(req.Tools) > 0 {
		openaiReq.Tools = convertTools(req.Tools)
	}
	buildThinkingParams(&openaiReq, req.Thinking)

	body, err := internal.MarshalJSON(openaiReq)
	if err != nil {
		return nil, err
	}

	httpReq, err := internal.BuildHTTPRequest(ctx, "POST", c.baseURL+"/chat/completions", "application/json", body, buildHeaders(c.apiKey))
	if err != nil {
		return nil, err
	}

	resp, err := internal.SendRequest(c.httpClient, httpReq)
	if err != nil {
		return nil, err
	}
	if err := c.checkStatus(resp, c.baseURL+"/chat/completions"); err != nil {
		resp.Body.Close()
		return nil, err
	}

	ch := make(chan provider.Chunk, 100)
	go func() {
		defer close(ch)

		acc := make(map[int]*toolCallAccumulator)

		err := internal.StreamSSE(ctx, resp, idleTimeout, func(data []byte) error {
			var openaiResp openaiResponse
			if err := internal.UnmarshalJSON(data, &openaiResp); err != nil {
				return nil // skip malformed
			}
			if len(openaiResp.Choices) == 0 {
				return nil
			}

			delta := openaiResp.Choices[0].Delta
			chunk := provider.Chunk{
				ReasoningContent: delta.ReasoningContent,
				FinishReason:     openaiResp.Choices[0].FinishReason,
			}
			if s, ok := delta.Content.(string); ok {
				chunk.Content = s
			}

			// Accumulate tool call deltas internally (emit after stream ends)
			toolCallDeltas := extractToolCallDeltas(data)
			for _, td := range toolCallDeltas {
				a, ok := acc[td.Index]
				if !ok {
					a = &toolCallAccumulator{}
					acc[td.Index] = a
				}
				if td.ID != "" {
					a.ID = td.ID
				}
				if td.Function.Name != "" {
					a.Name = td.Function.Name
				}
				a.Args.WriteString(td.Function.Arguments)
			}

			// Only emit text/reasoning during streaming; tool calls come after stream ends
			if chunk.Content == "" && chunk.ReasoningContent == "" && chunk.FinishReason == "" {
				return nil
			}

			select {
			case ch <- chunk:
			case <-ctx.Done():
				return ctx.Err()
			}
			return nil
		})

		// Send accumulated tool calls as complete deltas
		for _, a := range acc {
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
			// error during streaming
		}
	}()

	return ch, nil
}

// extractToolCallDeltas parses tool call deltas from raw SSE data.
// This handles the OpenAI streaming format where tool calls arrive incrementally.
func extractToolCallDeltas(data []byte) []openaiTC {
	// Parse the raw response to get tool call deltas with indices
	var raw struct {
		Choices []struct {
			Delta struct {
				ToolCalls []struct {
					Index    int    `json:"index"`
					ID       string `json:"id,omitempty"`
					Type     string `json:"type,omitempty"`
					Function struct {
						Name      string `json:"name,omitempty"`
						Arguments string `json:"arguments,omitempty"`
					} `json:"function"`
				} `json:"tool_calls"`
			} `json:"delta"`
		} `json:"choices"`
	}
	if err := json.Unmarshal(data, &raw); err != nil {
		return nil
	}
	if len(raw.Choices) == 0 {
		return nil
	}

	result := make([]openaiTC, len(raw.Choices[0].Delta.ToolCalls))
	for i, tc := range raw.Choices[0].Delta.ToolCalls {
		result[i] = openaiTC{Index: tc.Index, ID: tc.ID, Type: tc.Type}
		result[i].Function.Name = tc.Function.Name
		result[i].Function.Arguments = tc.Function.Arguments
	}
	return result
}
