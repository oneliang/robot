package openai

import (
	"encoding/json"
	"testing"

	"github.com/oneliang/AgentProjects/robot/internal/provider"
)

func TestConvertMessages_TextOnly(t *testing.T) {
	msgs := []provider.Message{
		{Role: "user", Blocks: []provider.ContentBlock{provider.TextBlock{Content: "hello"}}},
		{Role: "assistant", Blocks: []provider.ContentBlock{provider.TextBlock{Content: "hi there"}}},
	}

	result := convertMessages(msgs)
	if len(result) != 2 {
		t.Fatalf("expected 2 messages, got %d", len(result))
	}
	if result[0].Role != "user" {
		t.Errorf("expected role 'user', got %q", result[0].Role)
	}
	if result[0].Content != "hello" {
		t.Errorf("expected content 'hello', got %v", result[0].Content)
	}
	if result[1].Role != "assistant" {
		t.Errorf("expected role 'assistant', got %q", result[1].Role)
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
		t.Errorf("expected concatenated text 'part1 part2', got %v", result[0].Content)
	}
}

func TestConvertMessages_ToolUse(t *testing.T) {
	input := json.RawMessage(`{"query":"test"}`)
	msgs := []provider.Message{
		{Role: "assistant", Blocks: []provider.ContentBlock{
			provider.ToolUseBlock{ID: "call_1", Name: "search", Input: input},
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
	if tc.ID != "call_1" {
		t.Errorf("expected ID 'call_1', got %q", tc.ID)
	}
	if tc.Type != "function" {
		t.Errorf("expected type 'function', got %q", tc.Type)
	}
	if tc.Function.Name != "search" {
		t.Errorf("expected function name 'search', got %q", tc.Function.Name)
	}
	if tc.Function.Arguments != `{"query":"test"}` {
		t.Errorf("unexpected arguments: %q", tc.Function.Arguments)
	}
}

func TestConvertMessages_ToolResult(t *testing.T) {
	msgs := []provider.Message{
		{Role: "assistant", Blocks: []provider.ContentBlock{
			provider.ToolResultBlock{ID: "call_1", Content: "result data"},
		}},
	}

	result := convertMessages(msgs)
	if len(result) != 1 {
		t.Fatalf("expected 1 message, got %d", len(result))
	}
	// ToolResultBlock should become a separate "tool" role message
	if result[0].Role != "tool" {
		t.Errorf("expected role 'tool', got %q", result[0].Role)
	}
	if result[0].ToolCallID != "call_1" {
		t.Errorf("expected tool_call_id 'call_1', got %q", result[0].ToolCallID)
	}
	if result[0].Content != "result data" {
		t.Errorf("expected content 'result data', got %v", result[0].Content)
	}
}

func TestConvertMessages_MixedBlocks(t *testing.T) {
	input := json.RawMessage(`{"x":1}`)
	msgs := []provider.Message{
		{Role: "assistant", Blocks: []provider.ContentBlock{
			provider.TextBlock{Content: "Let me search"},
			provider.ToolUseBlock{ID: "call_1", Name: "search", Input: input},
			provider.ToolResultBlock{ID: "call_2", Content: "old result"},
		}},
	}

	result := convertMessages(msgs)
	// Should produce 2 messages: one "tool" (from ToolResultBlock) and one "assistant" (from text + tool use)
	if len(result) != 2 {
		t.Fatalf("expected 2 messages, got %d", len(result))
	}

	// First should be the tool result
	if result[0].Role != "tool" {
		t.Errorf("expected first message role 'tool', got %q", result[0].Role)
	}
	if result[0].ToolCallID != "call_2" {
		t.Errorf("expected tool_call_id 'call_2', got %q", result[0].ToolCallID)
	}

	// Second should be the assistant message with text and tool call
	if result[1].Role != "assistant" {
		t.Errorf("expected second message role 'assistant', got %q", result[1].Role)
	}
	if result[1].Content != "Let me search" {
		t.Errorf("expected content 'Let me search', got %v", result[1].Content)
	}
	if len(result[1].ToolCalls) != 1 {
		t.Fatalf("expected 1 tool call, got %d", len(result[1].ToolCalls))
	}
}

func TestConvertMessages_OnlyToolResults(t *testing.T) {
	msgs := []provider.Message{
		{Role: "assistant", Blocks: []provider.ContentBlock{
			provider.ToolResultBlock{ID: "call_1", Content: "result 1"},
			provider.ToolResultBlock{ID: "call_2", Content: "result 2"},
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
		{Name: "calculate", Description: "Do math", Parameters: map[string]any{"type": "object"}},
	}

	result := convertTools(tools)
	if len(result) != 2 {
		t.Fatalf("expected 2 tools, got %d", len(result))
	}
	if result[0].Type != "function" {
		t.Errorf("expected type 'function', got %q", result[0].Type)
	}
	if result[0].Function.Name != "search" {
		t.Errorf("expected name 'search', got %q", result[0].Function.Name)
	}
	if result[0].Function.Description != "Search the web" {
		t.Errorf("expected description 'Search the web', got %q", result[0].Function.Description)
	}
}

func TestExtractToolCallDeltas(t *testing.T) {
	data := []byte(`{"choices":[{"delta":{"tool_calls":[{"index":0,"id":"call_abc","type":"function","function":{"name":"search","arguments":"{\"qu"}}]}}]}`)

	result := extractToolCallDeltas(data)
	if len(result) != 1 {
		t.Fatalf("expected 1 tool call delta, got %d", len(result))
	}
	if result[0].ID != "call_abc" {
		t.Errorf("expected ID 'call_abc', got %q", result[0].ID)
	}
	if result[0].Function.Name != "search" {
		t.Errorf("expected name 'search', got %q", result[0].Function.Name)
	}
	if result[0].Function.Arguments != "{\"qu" {
		t.Errorf("expected arguments '{\"qu', got %q", result[0].Function.Arguments)
	}
}

func TestExtractToolCallDeltas_Empty(t *testing.T) {
	data := []byte(`{"choices":[{"delta":{"content":"hello"}}]}`)
	result := extractToolCallDeltas(data)
	if len(result) != 0 {
		t.Errorf("expected 0 tool call deltas, got %d", len(result))
	}
}

func TestExtractToolCallDeltas_InvalidJSON(t *testing.T) {
	data := []byte(`{invalid}`)
	result := extractToolCallDeltas(data)
	if result != nil {
		t.Errorf("expected nil for invalid JSON, got %v", result)
	}
}

func TestExtractToolCallDeltas_MultipleCalls(t *testing.T) {
	data := []byte(`{"choices":[{"delta":{"tool_calls":[{"index":0,"id":"call_1","function":{"name":"a","arguments":"{}"}},{"index":1,"id":"call_2","function":{"name":"b","arguments":"{}"}}]}}]}`)

	result := extractToolCallDeltas(data)
	if len(result) != 2 {
		t.Fatalf("expected 2 tool call deltas, got %d", len(result))
	}
	if result[0].ID != "call_1" || result[1].ID != "call_2" {
		t.Errorf("unexpected IDs: %q, %q", result[0].ID, result[1].ID)
	}
}

func TestExtractToolCallDeltas_PreservesIndex(t *testing.T) {
	// API sends index=0 and index=1; must preserve both
	data := []byte(`{"choices":[{"delta":{"tool_calls":[{"index":0,"id":"call_1","function":{"name":"a","arguments":"{}"}},{"index":1,"id":"call_2","function":{"name":"b","arguments":"{}"}}]}}]}`)

	result := extractToolCallDeltas(data)
	if len(result) != 2 {
		t.Fatalf("expected 2 deltas, got %d", len(result))
	}
	if result[0].Index != 0 {
		t.Errorf("expected index 0, got %d", result[0].Index)
	}
	if result[1].Index != 1 {
		t.Errorf("expected index 1, got %d", result[1].Index)
	}
}

func TestExtractToolCallDeltas_NonZeroIndex(t *testing.T) {
	// API sends a single delta with index=2 (e.g., third tool call)
	data := []byte(`{"choices":[{"delta":{"tool_calls":[{"index":2,"id":"call_3","function":{"name":"c","arguments":"{}"}}]}}]}`)

	result := extractToolCallDeltas(data)
	if len(result) != 1 {
		t.Fatalf("expected 1 delta, got %d", len(result))
	}
	if result[0].Index != 2 {
		t.Errorf("expected index 2, got %d", result[0].Index)
	}
	if result[0].ID != "call_3" {
		t.Errorf("expected ID 'call_3', got %q", result[0].ID)
	}
}

func TestBuildHeaders_WithKey(t *testing.T) {
	h := buildHeaders("sk-test")
	if h["Authorization"] != "Bearer sk-test" {
		t.Errorf("expected 'Bearer sk-test', got %q", h["Authorization"])
	}
}

func TestBuildHeaders_EmptyKey(t *testing.T) {
	h := buildHeaders("")
	if h != nil {
		t.Errorf("expected nil headers for empty key, got %v", h)
	}
}
