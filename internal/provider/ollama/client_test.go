package ollama

import (
	"encoding/json"
	"testing"

	"github.com/oneliang/AgentProjects/robot/internal/provider"
)

func TestConvertMessages_TextOnly(t *testing.T) {
	msgs := []provider.Message{
		{Role: "user", Blocks: []provider.ContentBlock{provider.TextBlock{Content: "hello"}}},
		{Role: "assistant", Blocks: []provider.ContentBlock{provider.TextBlock{Content: "hi"}}},
	}

	result := convertMessages(msgs)
	if len(result) != 2 {
		t.Fatalf("expected 2 messages, got %d", len(result))
	}
	if result[0].Role != "user" {
		t.Errorf("expected role 'user', got %q", result[0].Role)
	}
	if result[0].Content != "hello" {
		t.Errorf("expected content 'hello', got %q", result[0].Content)
	}
}

func TestConvertMessages_ToolUse(t *testing.T) {
	input := json.RawMessage(`{"query":"test"}`)
	msgs := []provider.Message{
		{Role: "assistant", Blocks: []provider.ContentBlock{
			provider.ToolUseBlock{ID: "1", Name: "search", Input: input},
		}},
	}

	result := convertMessages(msgs)
	if len(result) != 1 {
		t.Fatalf("expected 1 message, got %d", len(result))
	}
	if result[0].Role != "assistant" {
		t.Errorf("expected role 'assistant', got %q", result[0].Role)
	}
	if len(result[0].ToolCalls) != 1 {
		t.Fatalf("expected 1 tool call, got %d", len(result[0].ToolCalls))
	}
	tc := result[0].ToolCalls[0]
	if tc.Function != "search" {
		t.Errorf("expected function 'search', got %q", tc.Function)
	}
	if tc.Arguments["query"] != "test" {
		t.Errorf("expected argument query='test', got %v", tc.Arguments["query"])
	}
}

func TestConvertMessages_ToolResult(t *testing.T) {
	msgs := []provider.Message{
		{Role: "assistant", Blocks: []provider.ContentBlock{
			provider.ToolResultBlock{ID: "1", Content: "result data"},
		}},
	}

	result := convertMessages(msgs)
	if len(result) != 1 {
		t.Fatalf("expected 1 message, got %d", len(result))
	}
	if result[0].Role != "tool" {
		t.Errorf("expected role 'tool', got %q", result[0].Role)
	}
	if result[0].Content != "result data" {
		t.Errorf("expected content 'result data', got %q", result[0].Content)
	}
}

func TestConvertMessages_MixedBlocks(t *testing.T) {
	input := json.RawMessage(`{"x":1}`)
	msgs := []provider.Message{
		{Role: "assistant", Blocks: []provider.ContentBlock{
			provider.TextBlock{Content: "searching..."},
			provider.ToolUseBlock{ID: "1", Name: "search", Input: input},
			provider.ToolResultBlock{ID: "2", Content: "result"},
		}},
	}

	result := convertMessages(msgs)
	// ToolResultBlock → "tool" message; text + tool use → "assistant" message
	if len(result) != 2 {
		t.Fatalf("expected 2 messages, got %d", len(result))
	}

	if result[0].Role != "tool" {
		t.Errorf("expected first message role 'tool', got %q", result[0].Role)
	}
	if result[1].Role != "assistant" {
		t.Errorf("expected second message role 'assistant', got %q", result[1].Role)
	}
	if result[1].Content != "searching..." {
		t.Errorf("expected content 'searching...', got %q", result[1].Content)
	}
	if len(result[1].ToolCalls) != 1 {
		t.Errorf("expected 1 tool call, got %d", len(result[1].ToolCalls))
	}
}

func TestConvertMessages_MultipleTextBlocks(t *testing.T) {
	msgs := []provider.Message{
		{Role: "user", Blocks: []provider.ContentBlock{
			provider.TextBlock{Content: "part1 "},
			provider.TextBlock{Content: "part2"},
		}},
	}

	result := convertMessages(msgs)
	if len(result) != 1 {
		t.Fatalf("expected 1 message, got %d", len(result))
	}
	if result[0].Content != "part1 part2" {
		t.Errorf("expected concatenated text, got %q", result[0].Content)
	}
}

func TestConvertMessages_EmptyBlocks(t *testing.T) {
	msgs := []provider.Message{
		{Role: "assistant", Blocks: []provider.ContentBlock{}},
	}

	result := convertMessages(msgs)
	if len(result) != 0 {
		t.Errorf("expected 0 messages for empty blocks, got %d", len(result))
	}
}

func TestConvertMessages_OnlyToolResults(t *testing.T) {
	msgs := []provider.Message{
		{Role: "assistant", Blocks: []provider.ContentBlock{
			provider.ToolResultBlock{ID: "1", Content: "r1"},
			provider.ToolResultBlock{ID: "2", Content: "r2"},
		}},
	}

	result := convertMessages(msgs)
	if len(result) != 2 {
		t.Fatalf("expected 2 tool messages, got %d", len(result))
	}
	for i, msg := range result {
		if msg.Role != "tool" {
			t.Errorf("message %d: expected role 'tool', got %q", i, msg.Role)
		}
	}
}

func TestConvertTools(t *testing.T) {
	tools := []provider.ToolSchema{
		{Name: "search", Description: "Search the web", Parameters: map[string]any{"type": "object"}},
	}

	result := convertTools(tools)
	if len(result) != 1 {
		t.Fatalf("expected 1 tool, got %d", len(result))
	}
	if result[0].Type != "function" {
		t.Errorf("expected type 'function', got %q", result[0].Type)
	}
	if result[0].Function.Name != "search" {
		t.Errorf("expected name 'search', got %q", result[0].Function.Name)
	}
	if result[0].Function.Description != "Search the web" {
		t.Errorf("unexpected description: %q", result[0].Function.Description)
	}
}

func TestBuildThinkOpts_Nil(t *testing.T) {
	opts := make(map[string]any)
	buildThinkOpts(opts, nil)
	if _, ok := opts["num_think"]; ok {
		t.Error("expected no num_think for nil thinking config")
	}
}

func TestBuildThinkOpts_Disabled(t *testing.T) {
	opts := make(map[string]any)
	buildThinkOpts(opts, &provider.ThinkingConfig{Enabled: false})
	if _, ok := opts["num_think"]; ok {
		t.Error("expected no num_think when disabled")
	}
}

func TestBuildThinkOpts_Enabled(t *testing.T) {
	opts := make(map[string]any)
	buildThinkOpts(opts, &provider.ThinkingConfig{Enabled: true, BudgetTokens: 4096})
	if opts["num_think"] != 4096 {
		t.Errorf("expected num_think=4096, got %v", opts["num_think"])
	}
}
