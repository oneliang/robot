// Package ollama provides an Ollama API client.
package ollama

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/oneliang/AgentProjects/robot/internal/provider"
	"github.com/oneliang/AgentProjects/robot/internal/provider/internal"
)

const (
	defaultBaseURL = "http://localhost:11434"
	defaultModel   = "qwen3:8b"
	idleTimeout    = 5 * time.Minute
)

func init() {
	provider.Register("ollama", func(cfg provider.Config) (provider.Client, error) {
		opts := []Option{WithModel(cfg.Model)}
		if cfg.BaseURL != "" {
			opts = append(opts, WithBaseURL(cfg.BaseURL))
		}
		return New(opts...), nil
	})
}

// Client implements provider.Client for Ollama.
type Client struct {
	baseURL    string
	model      string
	httpClient *http.Client
}

// Option configures the client.
type Option func(*Client)

func WithBaseURL(url string) Option    { return func(c *Client) { c.baseURL = url } }
func WithModel(model string) Option    { return func(c *Client) { c.model = model } }
func WithHTTPClient(h *http.Client) Option { return func(c *Client) { c.httpClient = h } }

func WithTimeout(timeout time.Duration) Option {
	return func(c *Client) {
		if t, ok := c.httpClient.Transport.(*http.Transport); ok {
			t.ResponseHeaderTimeout = timeout
		}
	}
}

// New creates a new Ollama client.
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

// Ollama API types

type ollamaRequest struct {
	Model    string         `json:"model"`
	Messages []ollamaMsg    `json:"messages"`
	Stream   bool           `json:"stream"`
	Options  map[string]any `json:"options,omitempty"`
	Tools    []ollamaTool   `json:"tools,omitempty"`
}

type ollamaTool struct {
	Type     string         `json:"type"`
	Function ollamaFunction `json:"function"`
}

type ollamaFunction struct {
	Name        string         `json:"name"`
	Description string         `json:"description"`
	Parameters  map[string]any `json:"parameters"`
}

type ollamaMsg struct {
	Role      string         `json:"role"`
	Content   string         `json:"content"`
	ToolCalls []ollamaTC     `json:"tool_calls,omitempty"`
}

type ollamaTC struct {
	ID        int            `json:"id,omitempty"`
	Function  string         `json:"function"`
	Arguments map[string]any `json:"arguments"`
}

type ollamaResponse struct {
	Model   string          `json:"model"`
	Message ollamaRespMsg   `json:"message"`
	Done    bool            `json:"done"`
}

type ollamaRespMsg struct {
	Role      string     `json:"role"`
	Content   string     `json:"content"`
	ToolCalls []ollamaTC `json:"tool_calls,omitempty"`
}

func buildThinkOpts(opts map[string]any, thinking *provider.ThinkingConfig) {
	if thinking == nil || !thinking.Enabled {
		return
	}
	if thinking.BudgetTokens > 0 {
		opts["num_think"] = thinking.BudgetTokens
	}
}

// convertMessages converts provider messages to Ollama format.
// Ollama uses an OpenAI-compatible tool calling format.
// ToolResultBlocks are converted to "tool" role messages.
func convertMessages(msgs []provider.Message) []ollamaMsg {
	result := make([]ollamaMsg, 0, len(msgs))
	for _, msg := range msgs {
		// Extract tool results → separate "tool" role messages
		var nonResultBlocks []provider.ContentBlock
		for _, b := range msg.Blocks {
			if trb, ok := b.(provider.ToolResultBlock); ok {
				result = append(result, ollamaMsg{
					Role:    "tool",
					Content: trb.Content,
				})
			} else {
				nonResultBlocks = append(nonResultBlocks, b)
			}
		}

		if len(nonResultBlocks) == 0 {
			continue
		}

		// Build normal message from remaining blocks
		var textParts []string
		var toolCalls []ollamaTC
		for _, b := range nonResultBlocks {
			switch block := b.(type) {
			case provider.TextBlock:
				textParts = append(textParts, block.Content)
			case provider.ToolUseBlock:
				var args map[string]any
				_ = json.Unmarshal(block.Input, &args)
				toolCalls = append(toolCalls, ollamaTC{
					Function:  block.Name,
					Arguments: args,
				})
			}
		}

		om := ollamaMsg{
			Role:    msg.Role,
			Content: strings.Join(textParts, ""),
		}
		if len(toolCalls) > 0 {
			om.ToolCalls = toolCalls
		}
		result = append(result, om)
	}
	return result
}

func convertTools(tools []provider.ToolSchema) []ollamaTool {
	result := make([]ollamaTool, len(tools))
	for i, t := range tools {
		result[i] = ollamaTool{
			Type:     "function",
			Function: ollamaFunction{Name: t.Name, Description: t.Description, Parameters: t.Parameters},
		}
	}
	return result
}

// Complete implements provider.Client.
func (c *Client) Complete(ctx context.Context, req *provider.Request) (*provider.Response, error) {
	ollamaReq := ollamaRequest{
		Model:    c.model,
		Stream:   false,
		Options:  make(map[string]any),
		Messages: convertMessages(req.Messages),
	}
	if len(req.Tools) > 0 {
		ollamaReq.Tools = convertTools(req.Tools)
	}
	buildThinkOpts(ollamaReq.Options, req.Thinking)

	body, err := internal.MarshalJSON(ollamaReq)
	if err != nil {
		return nil, err
	}

	httpReq, err := internal.BuildHTTPRequest(ctx, "POST", c.baseURL+"/api/chat", "application/json", body, nil)
	if err != nil {
		return nil, err
	}

	resp, err := internal.SendRequest(c.httpClient, httpReq)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if err := internal.CheckStatusCode(resp, http.StatusOK); err != nil {
		return nil, err
	}

	var or ollamaResponse
	if err := internal.DecodeJSON(resp, &or); err != nil {
		return nil, err
	}

	blocks := []provider.ContentBlock{provider.TextBlock{Content: or.Message.Content}}

	if len(or.Message.ToolCalls) > 0 {
		for _, tc := range or.Message.ToolCalls {
			inputJSON, _ := json.Marshal(tc.Arguments)
			blocks = append(blocks, provider.ToolUseBlock{
				ID:    tc.Function + "_" + string(rune(tc.ID)),
				Name:  tc.Function,
				Input: inputJSON,
			})
		}
	}

	return &provider.Response{
		Blocks: blocks,
		Model:  or.Model,
	}, nil
}

// Stream implements provider.Client.
func (c *Client) Stream(ctx context.Context, req *provider.Request) (<-chan provider.Chunk, error) {
	ollamaReq := ollamaRequest{
		Model:    c.model,
		Stream:   true,
		Options:  make(map[string]any),
		Messages: convertMessages(req.Messages),
	}
	if len(req.Tools) > 0 {
		ollamaReq.Tools = convertTools(req.Tools)
	}
	buildThinkOpts(ollamaReq.Options, req.Thinking)

	body, err := internal.MarshalJSON(ollamaReq)
	if err != nil {
		return nil, err
	}

	httpReq, err := internal.BuildHTTPRequest(ctx, "POST", c.baseURL+"/api/chat", "application/json", body, nil)
	if err != nil {
		return nil, err
	}

	resp, err := internal.SendRequest(c.httpClient, httpReq)
	if err != nil {
		return nil, err
	}
	if err := internal.CheckStatusCode(resp, http.StatusOK); err != nil {
		resp.Body.Close()
		return nil, err
	}

	ch := make(chan provider.Chunk, 100)
	go func() {
		defer close(ch)
		defer resp.Body.Close()

		// Decode in separate goroutine since Decode blocks on Read
		type decodeResult struct {
			resp *ollamaResponse
			err  error
		}
		decodeCh := make(chan decodeResult, 1)
		go func() {
			decoder := json.NewDecoder(resp.Body)
			for {
				var or ollamaResponse
				err := decoder.Decode(&or)
				decodeCh <- decodeResult{resp: &or, err: err}
				if err != nil || or.Done {
					return
				}
			}
		}()

		idleTimer := time.NewTimer(idleTimeout)
		defer idleTimer.Stop()

		for {
			select {
			case <-ctx.Done():
				return
			case <-idleTimer.C:
				ch <- provider.Chunk{Done: true}
				return
			case result := <-decodeCh:
				if !idleTimer.Stop() {
					select {
					case <-idleTimer.C:
					default:
					}
				}
				idleTimer.Reset(idleTimeout)

				if result.err != nil {
					if result.err != io.EOF {
						ch <- provider.Chunk{Done: true}
					}
					return
				}

				// Emit text content during streaming
				if result.resp.Message.Content != "" {
					select {
					case ch <- provider.Chunk{Content: result.resp.Message.Content}:
					case <-ctx.Done():
						return
					}
				}

				if result.resp.Done {
					// Send tool calls after stream ends (complete data)
					for _, tc := range result.resp.Message.ToolCalls {
						inputJSON, _ := json.Marshal(tc.Arguments)
						select {
						case ch <- provider.Chunk{
							ToolCallDelta: &provider.ToolCallDelta{
								ID:       tc.Function + "_" + string(rune(tc.ID)),
								Name:     tc.Function,
								ArgsJSON: string(inputJSON),
							},
						}:
						case <-ctx.Done():
							return
						}
					}
					ch <- provider.Chunk{Done: true}
					return
				}
			}
		}
	}()

	return ch, nil
}
