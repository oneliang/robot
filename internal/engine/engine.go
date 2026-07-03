package engine

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"strings"

	"github.com/oneliang/robot/internal/provider"
	"github.com/oneliang/robot/internal/tool"
)

// Config configures the engine.
type Config struct {
	MaxSteps    int    // max ReAct loop iterations (default 50)
	WorkDir     string // current workspace directory
	Model       string // LLM model override
	Temperature float64
}

// Engine drives the ReAct loop.
type Engine struct {
	client   provider.Client
	registry *tool.Registry
	shell    *tool.ShellTool
	config   Config
	messages []Message // accumulated conversation history (for persistence)
}

// New creates a new engine.
func New(client provider.Client, registry *tool.Registry, shell *tool.ShellTool, config Config) *Engine {
	if config.MaxSteps <= 0 {
		config.MaxSteps = 50
	}
	return &Engine{
		client:   client,
		registry: registry,
		shell:    shell,
		config:   config,
		messages: nil,
	}
}

// GetMessages returns the accumulated conversation history after a run completes.
// Returns nil if no conversation has been run yet.
func (e *Engine) GetMessages() []Message {
	return e.messages
}

// Run starts a ReAct loop for the given user input and returns an event channel.
// The channel is closed when the loop finishes (final answer or error).
func (e *Engine) Run(ctx context.Context, input string) <-chan Event {
	return e.RunWithHistory(ctx, nil, input)
}

// RunWithHistory starts a ReAct loop with existing conversation history.
// The channel is closed when the loop finishes (final answer or error).
func (e *Engine) RunWithHistory(ctx context.Context, history []Message, input string) <-chan Event {
	ch := make(chan Event, 64)
	go func() {
		defer close(ch)
		e.runReActLoopWithHistory(ctx, ch, history, input)
	}()
	return ch
}

// emit sends an event, non-blocking (drops if channel full).
func emit(ch chan<- Event, evt Event) {
	select {
	case ch <- evt:
	default:
	}
}

// runReActLoopWithHistory is the core ReAct loop.
func (e *Engine) runReActLoopWithHistory(ctx context.Context, ch chan<- Event, history []Message, input string) {
	// Start with existing history (if resuming), or empty
	messages := history
	if messages == nil {
		messages = []Message{}
	}

	// Add the new user input
	messages = append(messages, Message{Role: "user", Blocks: []ContentBlock{TextBlock{Content: input}}})

	reviewed := false // L3: track if we've done the review step

	for step := 1; step <= e.config.MaxSteps; step++ {
		emit(ch, Event{Type: EventStepStart, Step: step, Data: step})

		// Reload tools (picks up any newly created tools)
		if err := e.registry.Reload(e.shell); err != nil {
			slog.Warn("reload tools", "error", err)
		}

		tools := e.registry.AllTools()

		// Build FIXED system prompt (cacheable)
		systemPrompt := buildSystemPrompt(e.config.WorkDir)

		// Build DYNAMIC tool list message
		toolListMessage := buildToolListMessage(tools)

		// Construct request messages:
		// 1. System prompt (fixed, cacheable)
		// 2. Tool list (dynamic, added as "user" message for context)
		// 3. Conversation history
		reqMessages := make([]Message, 0, len(messages)+2)
		reqMessages = append(reqMessages, Message{Role: "system", Blocks: []ContentBlock{TextBlock{Content: systemPrompt}}})
		reqMessages = append(reqMessages, Message{Role: "user", Blocks: []ContentBlock{TextBlock{Content: toolListMessage}}})
		reqMessages = append(reqMessages, messages...)

		req := &provider.Request{
			Messages:    reqMessages,
			Tools:       buildToolSchemas(tools),
			Model:       e.config.Model,
			Temperature: e.config.Temperature,
		}

		// Call LLM with streaming
		blocks, err := e.streamAndCollect(ctx, ch, step, req)
		if err != nil {
			emit(ch, Event{Type: EventError, Step: step, Data: fmt.Sprintf("LLM error: %v", err)})
			e.messages = messages // store for persistence
			return
		}

		// Add assistant response to history
		messages = append(messages, Message{Role: "assistant", Blocks: blocks})

		// Extract tool calls
		toolUses := extractToolUsesFromBlocks(blocks)
		if len(toolUses) == 0 {
			// No tool calls — LLM gave a final answer
			finalAnswer := extractTextFromBlocks(blocks)

			// L3: Review step (only if not already reviewed)
			if !reviewed {
				reviewed = true
				emit(ch, Event{Type: EventReview, Step: step, Data: "Evaluating work quality..."})
				reviewPrompt := buildReviewPrompt(input, finalAnswer)
				messages = append(messages, Message{Role: "user", Blocks: []ContentBlock{TextBlock{Content: reviewPrompt}}})
				step++ // continue the loop for review
				continue
			}

			emit(ch, Event{Type: EventResponse, Step: step, Data: finalAnswer})
			e.messages = messages // store for persistence
			return
		}

		// Execute tools
		var resultBlocks []ContentBlock
		for _, tu := range toolUses {
			emit(ch, Event{Type: EventToolStart, Step: step, Data: map[string]any{
				"name":  tu.Name,
				"input": tu.Input,
			}})

			result := e.executeTool(ctx, tu)

			emit(ch, Event{Type: EventToolEnd, Step: step, Data: map[string]any{
				"tool":   tu.Name,
				"result": result.Content,
				"error":  result.IsError,
			}})

			resultBlocks = append(resultBlocks, result)
		}

		// Add tool results to history as blocks (provider converts to API format)
		messages = append(messages, Message{Role: "assistant", Blocks: resultBlocks})
	}

	emit(ch, Event{Type: EventError, Data: "max steps reached"})
	e.messages = messages // store for persistence
}

// streamAndCollect streams LLM response, emits events in real-time, and returns collected blocks.
func (e *Engine) streamAndCollect(ctx context.Context, ch chan<- Event, step int, req *provider.Request) ([]ContentBlock, error) {
	chunkCh, err := e.client.Stream(ctx, req)
	if err != nil {
		return nil, err
	}

	// Accumulators
	var textBuf strings.Builder
	var thinkBuf strings.Builder

	type tcAcc struct {
		id   string
		name string
		args strings.Builder
	}
	tcAccs := make(map[string]*tcAcc)
	var tcOrder []string

	for chunk := range chunkCh {
		if chunk.Done {
			break
		}

		// Emit thinking in real-time
		if chunk.ReasoningContent != "" {
			thinkBuf.WriteString(chunk.ReasoningContent)
			emit(ch, Event{Type: EventThinking, Step: step, Data: chunk.ReasoningContent})
		}

		// Emit text in real-time
		if chunk.Content != "" {
			textBuf.WriteString(chunk.Content)
			emit(ch, Event{Type: EventText, Step: step, Data: chunk.Content})
		}

		// Accumulate tool calls
		if chunk.ToolCallDelta != nil {
			td := chunk.ToolCallDelta
			acc, exists := tcAccs[td.ID]
			if !exists {
				acc = &tcAcc{id: td.ID, name: td.Name}
				tcAccs[td.ID] = acc
				tcOrder = append(tcOrder, td.ID)
			}
			if td.Name != "" {
				acc.name = td.Name
			}
			acc.args.WriteString(td.ArgsJSON)
		}
	}

	// Build final blocks
	var blocks []ContentBlock

	if thinkBuf.Len() > 0 {
		blocks = append(blocks, ThinkingBlock{Content: thinkBuf.String()})
	}
	if textBuf.Len() > 0 {
		blocks = append(blocks, TextBlock{Content: textBuf.String()})
	}

	// Add accumulated tool calls as ToolUseBlocks
	for _, id := range tcOrder {
		acc := tcAccs[id]
		if acc.id != "" && acc.name != "" {
			blocks = append(blocks, ToolUseBlock{
				ID:    acc.id,
				Name:  acc.name,
				Input: json.RawMessage(acc.args.String()),
			})
		}
	}

	return blocks, nil
}

// extractToolUsesFromBlocks returns all ToolUseBlocks from a slice.
func extractToolUsesFromBlocks(blocks []ContentBlock) []ToolUseBlock {
	var result []ToolUseBlock
	for _, b := range blocks {
		if tu, ok := b.(ToolUseBlock); ok {
			result = append(result, tu)
		}
	}
	return result
}

// extractTextFromBlocks concatenates all TextBlock content.
func extractTextFromBlocks(blocks []ContentBlock) string {
	var s string
	for _, b := range blocks {
		if tb, ok := b.(TextBlock); ok {
			s += tb.Content
		}
	}
	return s
}

// executeTool runs a single tool call and returns a ToolResultBlock.
func (e *Engine) executeTool(ctx context.Context, tu ToolUseBlock) ToolResultBlock {
	t, ok := e.registry.Get(tu.Name)
	if !ok {
		return ToolResultBlock{
			ID:      tu.ID,
			Content: fmt.Sprintf("error: unknown tool %q", tu.Name),
			IsError: true,
		}
	}

	var params map[string]any
	if len(tu.Input) > 0 {
		if err := json.Unmarshal(tu.Input, &params); err != nil {
			return ToolResultBlock{
				ID:      tu.ID,
				Content: fmt.Sprintf("error: invalid tool parameters: %v", err),
				IsError: true,
			}
		}
	}

	result, err := t.Execute(ctx, params)
	if err != nil {
		slog.Warn("tool execution error", "tool", tu.Name, "error", err)
		return ToolResultBlock{
			ID:      tu.ID,
			Content: fmt.Sprintf("error: %v", err),
			IsError: true,
		}
	}

	return ToolResultBlock{
		ID:      tu.ID,
		Content: result.Content,
		IsError: result.IsError,
	}
}
