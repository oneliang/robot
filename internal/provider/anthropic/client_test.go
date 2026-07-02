package anthropic

import (
	"encoding/json"
	"testing"

	"github.com/oneliang/AgentProjects/robot/internal/provider"
)

func TestConvertContentBlocks_Text(t *testing.T) {
	blocks := []provider.ContentBlock{
		provider.TextBlock{Content: "hello"},
	}
	result := convertContentBlocks(blocks)
	if len(result) != 1 {
		t.Fatalf("expected 1 block, got %d", len(result))
	}
	if result[0].Type != "text" {
		t.Errorf("expected type 'text', got %q", result[0].Type)
	}
	if result[0].Text != "hello" {
		t.Errorf("expected text 'hello', got %q", result[0].Text)
	}
}

func TestConvertContentBlocks_Thinking(t *testing.T) {
	blocks := []provider.ContentBlock{
		provider.ThinkingBlock{Content: "let me think..."},
	}
	result := convertContentBlocks(blocks)
	if len(result) != 1 {
		t.Fatalf("expected 1 block, got %d", len(result))
	}
	if result[0].Type != "thinking" {
		t.Errorf("expected type 'thinking', got %q", result[0].Type)
	}
	if result[0].Thinking != "let me think..." {
		t.Errorf("expected thinking content, got %q", result[0].Thinking)
	}
}

func TestConvertContentBlocks_ToolUse(t *testing.T) {
	input := json.RawMessage(`{"query":"test"}`)
	blocks := []provider.ContentBlock{
		provider.ToolUseBlock{ID: "toolu_1", Name: "search", Input: input},
	}
	result := convertContentBlocks(blocks)
	if len(result) != 1 {
		t.Fatalf("expected 1 block, got %d", len(result))
	}
	if result[0].Type != "tool_use" {
		t.Errorf("expected type 'tool_use', got %q", result[0].Type)
	}
	if result[0].ID != "toolu_1" {
		t.Errorf("expected ID 'toolu_1', got %q", result[0].ID)
	}
	if result[0].Name != "search" {
		t.Errorf("expected name 'search', got %q", result[0].Name)
	}
	if result[0].Input["query"] != "test" {
		t.Errorf("expected input query='test', got %v", result[0].Input["query"])
	}
}

func TestConvertContentBlocks_ToolResult(t *testing.T) {
	blocks := []provider.ContentBlock{
		provider.ToolResultBlock{ID: "toolu_1", Content: "search result", IsError: false},
	}
	result := convertContentBlocks(blocks)
	if len(result) != 1 {
		t.Fatalf("expected 1 block, got %d", len(result))
	}
	if result[0].Type != "tool_result" {
		t.Errorf("expected type 'tool_result', got %q", result[0].Type)
	}
	if result[0].ToolUseID != "toolu_1" {
		t.Errorf("expected tool_use_id 'toolu_1', got %q", result[0].ToolUseID)
	}
	if result[0].IsError {
		t.Error("expected IsError=false")
	}
	// Content is nested as a text block
	if len(result[0].Content) != 1 || result[0].Content[0].Text != "search result" {
		t.Errorf("unexpected content structure: %+v", result[0].Content)
	}
}

func TestConvertContentBlocks_ToolResult_Error(t *testing.T) {
	blocks := []provider.ContentBlock{
		provider.ToolResultBlock{ID: "toolu_1", Content: "error msg", IsError: true},
	}
	result := convertContentBlocks(blocks)
	if !result[0].IsError {
		t.Error("expected IsError=true")
	}
}

func TestConvertContentBlocks_Empty(t *testing.T) {
	result := convertContentBlocks(nil)
	if len(result) != 1 {
		t.Fatalf("expected 1 fallback block for empty input, got %d", len(result))
	}
	if result[0].Type != "text" || result[0].Text != "" {
		t.Errorf("expected empty text block, got %+v", result[0])
	}
}

func TestConvertContentBlocks_AllTypes(t *testing.T) {
	input := json.RawMessage(`{}`)
	blocks := []provider.ContentBlock{
		provider.ThinkingBlock{Content: "thinking"},
		provider.TextBlock{Content: "text"},
		provider.ToolUseBlock{ID: "tu_1", Name: "tool", Input: input},
		provider.ToolResultBlock{ID: "tu_2", Content: "result"},
	}

	result := convertContentBlocks(blocks)
	if len(result) != 4 {
		t.Fatalf("expected 4 blocks, got %d", len(result))
	}

	expectedTypes := []string{"thinking", "text", "tool_use", "tool_result"}
	for i, expected := range expectedTypes {
		if result[i].Type != expected {
			t.Errorf("block %d: expected type %q, got %q", i, expected, result[i].Type)
		}
	}
}

func TestConvertMessages_System(t *testing.T) {
	msgs := []provider.Message{
		{Role: "system", Blocks: []provider.ContentBlock{provider.TextBlock{Content: "You are helpful"}}},
		{Role: "user", Blocks: []provider.ContentBlock{provider.TextBlock{Content: "hello"}}},
	}

	systems, chatMsgs := convertMessages(msgs)
	if len(systems) != 1 {
		t.Fatalf("expected 1 system prompt, got %d", len(systems))
	}
	if systems[0] != "You are helpful" {
		t.Errorf("expected system 'You are helpful', got %q", systems[0])
	}
	if len(chatMsgs) != 1 {
		t.Fatalf("expected 1 chat message, got %d", len(chatMsgs))
	}
	if chatMsgs[0].Role != "user" {
		t.Errorf("expected role 'user', got %q", chatMsgs[0].Role)
	}
}

func TestConvertMessages_MultipleSystems(t *testing.T) {
	msgs := []provider.Message{
		{Role: "system", Blocks: []provider.ContentBlock{provider.TextBlock{Content: "part1"}}},
		{Role: "system", Blocks: []provider.ContentBlock{provider.TextBlock{Content: "part2"}}},
	}

	systems, chatMsgs := convertMessages(msgs)
	if len(systems) != 2 {
		t.Fatalf("expected 2 system prompts, got %d", len(systems))
	}
	if len(chatMsgs) != 0 {
		t.Errorf("expected 0 chat messages for system-only input, got %d", len(chatMsgs))
	}
}

func TestConvertMessages_AssistantWithToolUse(t *testing.T) {
	input := json.RawMessage(`{"q":"test"}`)
	msgs := []provider.Message{
		{Role: "assistant", Blocks: []provider.ContentBlock{
			provider.ToolUseBlock{ID: "tu_1", Name: "search", Input: input},
		}},
	}

	_, chatMsgs := convertMessages(msgs)
	if len(chatMsgs) != 1 {
		t.Fatalf("expected 1 chat message, got %d", len(chatMsgs))
	}
	if chatMsgs[0].Role != "assistant" {
		t.Errorf("expected role 'assistant', got %q", chatMsgs[0].Role)
	}
	if len(chatMsgs[0].Content) != 1 {
		t.Fatalf("expected 1 content block, got %d", len(chatMsgs[0].Content))
	}
	if chatMsgs[0].Content[0].Type != "tool_use" {
		t.Errorf("expected type 'tool_use', got %q", chatMsgs[0].Content[0].Type)
	}
}

func TestBuildThinking_Nil(t *testing.T) {
	result := buildThinking(nil)
	if result != nil {
		t.Errorf("expected nil for nil config, got %+v", result)
	}
}

func TestBuildThinking_Disabled(t *testing.T) {
	result := buildThinking(&provider.ThinkingConfig{Enabled: false})
	if result != nil {
		t.Errorf("expected nil when disabled, got %+v", result)
	}
}

func TestBuildThinking_Enabled(t *testing.T) {
	result := buildThinking(&provider.ThinkingConfig{Enabled: true, BudgetTokens: 4096})
	if result == nil {
		t.Fatal("expected non-nil thinking block")
	}
	if result.Type != "enabled" {
		t.Errorf("expected type 'enabled', got %q", result.Type)
	}
	if result.BudgetTokens != 4096 {
		t.Errorf("expected budget 4096, got %d", result.BudgetTokens)
	}
}

func TestBuildThinking_DefaultBudget(t *testing.T) {
	result := buildThinking(&provider.ThinkingConfig{Enabled: true})
	if result.BudgetTokens != 2048 {
		t.Errorf("expected default budget 2048, got %d", result.BudgetTokens)
	}
}

func TestExtractText(t *testing.T) {
	blocks := []contentBlk{
		{Type: "text", Text: "hello"},
		{Type: "thinking", Thinking: "thinking..."},
		{Type: "text", Text: " world"},
	}
	result := extractText(blocks)
	if result != "hello world" {
		t.Errorf("expected 'hello world', got %q", result)
	}
}

func TestExtractText_Empty(t *testing.T) {
	result := extractText(nil)
	if result != "" {
		t.Errorf("expected empty string, got %q", result)
	}
}
