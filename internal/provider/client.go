// Package provider defines the LLM client interface and types.
package provider

import (
	"context"
	"encoding/json"
)

// ContentBlock is the interface for structured message content.
type ContentBlock interface {
	BlockType() string
}

// ThinkingBlock represents LLM thinking/reasoning content.
type ThinkingBlock struct {
	Content string
}

func (b ThinkingBlock) BlockType() string { return "thinking" }

// TextBlock represents text content.
type TextBlock struct {
	Content string
}

func (b TextBlock) BlockType() string { return "text" }

// ToolUseBlock represents a tool invocation request from the LLM.
type ToolUseBlock struct {
	ID    string
	Name  string
	Input json.RawMessage
}

func (b ToolUseBlock) BlockType() string { return "tool_use" }

// ToolResultBlock represents the result of a tool execution.
type ToolResultBlock struct {
	ID      string
	Content string
	IsError bool
}

func (b ToolResultBlock) BlockType() string { return "tool_result" }

// Message represents a chat message with structured content blocks.
type Message struct {
	Role   string
	Blocks []ContentBlock
}

// Request represents an LLM request.
type Request struct {
	Messages    []Message
	Model       string
	MaxTokens   int
	Temperature float64
	Tools       []ToolSchema
	Thinking    *ThinkingConfig
}

// ThinkingConfig configures native LLM thinking/reasoning mode.
type ThinkingConfig struct {
	Enabled         bool
	ReasoningEffort string // low/medium/high (OpenAI)
	BudgetTokens    int   // max thinking tokens (Anthropic)
}

// ToolSchema describes a tool available to the LLM.
type ToolSchema struct {
	Name        string
	Description string
	Parameters  map[string]any // JSON Schema
}

// Response represents an LLM response.
type Response struct {
	Blocks       []ContentBlock
	Model        string
	Usage        Usage
	FinishReason string
}

// Usage represents token usage.
type Usage struct {
	PromptTokens     int
	CompletionTokens int
	TotalTokens      int
}

// Chunk represents a streaming response chunk.
type Chunk struct {
	Content          string
	ReasoningContent string
	FinishReason     string
	Done             bool
	ToolCallDelta    *ToolCallDelta
}

// ToolCallDelta represents a partial tool call in a streaming response.
type ToolCallDelta struct {
	ID       string
	Name     string
	ArgsJSON string
}

// Client defines the LLM client interface.
type Client interface {
	Complete(ctx context.Context, req *Request) (*Response, error)
	Stream(ctx context.Context, req *Request) (<-chan Chunk, error)
}
