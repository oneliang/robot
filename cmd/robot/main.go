package main

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"strings"
	"syscall"

	"github.com/peterh/liner"
	"github.com/oneliang/AgentProjects/robot/internal/engine"
	"github.com/oneliang/AgentProjects/robot/internal/logger"
	"github.com/oneliang/AgentProjects/robot/internal/provider"
	_ "github.com/oneliang/AgentProjects/robot/internal/provider/anthropic"
	_ "github.com/oneliang/AgentProjects/robot/internal/provider/ollama"
	_ "github.com/oneliang/AgentProjects/robot/internal/provider/openai"
	"github.com/oneliang/AgentProjects/robot/internal/tool"
	"github.com/oneliang/AgentProjects/robot/internal/version"
)

func main() {
	// Initialize logging (write to ~/.robot/logs/robot.log)
	if err := logger.Setup(); err != nil {
		fmt.Fprintf(os.Stderr, "warning: could not setup logger: %v\n", err)
	}

	// Load config (file + env vars)
	cfg, err := LoadConfig()
	if err != nil {
		fatal("load config: %v", err)
	}

	// Create default config file on first run
	if err := SaveDefaultConfig(); err != nil {
		slog.Warn("could not create default config", "error", err)
	}

	// Create LLM client
	client, err := provider.NewClient(provider.Config{
		Provider: cfg.Provider,
		BaseURL:  cfg.BaseURL,
		Model:    cfg.Model,
		APIKey:   cfg.APIKey,
	})
	if err != nil {
		fatal("create provider: %v", err)
	}

	// Create workspace
	workDir, _ := os.Getwd()
	ws, err := tool.NewWorkspace(workDir)
	if err != nil {
		fatal("create workspace: %v", err)
	}

	// Create tool registry
	registry := tool.NewRegistry(ws)

	// Create shell tool (the seed)
	shell := tool.NewShellTool(workDir)

	// Load initial tools
	if err := registry.Load(shell); err != nil {
		fatal("load tools: %v", err)
	}

	// Create engine
	eng := engine.New(client, registry, shell, engine.Config{
		WorkDir: workDir,
		Model:   cfg.Model,
	})

	// Setup context with signal handling (reference Aura's setupSignalHandler)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, syscall.SIGINT, syscall.SIGTERM)
	go func() {
		select {
		case <-ctx.Done():
			signal.Stop(sigCh)
		case <-sigCh:
			signal.Stop(sigCh)
			fmt.Println("\n\nGoodbye!")
			cancel()
			os.Exit(0)
		}
	}()

	fmt.Println("🤖 Robot is ready. Type your message (Ctrl+C to quit).")
	fmt.Printf("   Version:   %s (built %s)\n", version.Version, version.BuildTime)
	fmt.Printf("   Workspace: %s\n", workDir)
	fmt.Printf("   Provider:  %s (%s)\n\n", cfg.Provider, cfg.Model)

	// Main loop with liner (handles wide chars, history, line editing)
	line := liner.NewLiner()
	defer line.Close()

	line.SetMultiLineMode(false)

	// Load history
	historyFile := workDir + "/.robot/.history"
	if f, err := os.Open(historyFile); err == nil {
		line.ReadHistory(f)
		f.Close()
	}

	for {
		input, err := line.Prompt("You: ")
		if err != nil {
			if err == liner.ErrPromptAborted {
				continue // Ctrl+C: clear line and continue
			}
			break // io.EOF or other error
		}
		input = strings.TrimSpace(input)
		if input == "" {
			continue
		}
		if input == "exit" || input == "quit" {
			break
		}

		line.AppendHistory(input)

		events := eng.Run(ctx, input)
		renderEvents(events)
		fmt.Println()
	}

	// Save history
	robotDir := workDir + "/.robot"
	os.MkdirAll(robotDir, 0o755)
	if f, err := os.Create(historyFile); err == nil {
		line.WriteHistory(f)
		f.Close()
	}
}

func renderEvents(events <-chan engine.Event) {
	var thinkingStarted, textStarted bool
	for evt := range events {
		switch evt.Type {
		case engine.EventStepStart:
			if step, ok := evt.Data.(int); ok {
				if textStarted || thinkingStarted {
					fmt.Println()
					thinkingStarted = false
					textStarted = false
				}
				fmt.Printf("\033[90m[step %d]\033[0m\n", step)
			}
		case engine.EventThinking:
			if s, ok := evt.Data.(string); ok {
				if !thinkingStarted {
					fmt.Print("\033[90m💭 ")
					thinkingStarted = true
				}
				fmt.Print(s)
			}
		case engine.EventText:
			if s, ok := evt.Data.(string); ok {
				if thinkingStarted {
					fmt.Print("\033[0m\n") // reset color + newline after thinking
					thinkingStarted = false
				}
				if !textStarted {
					fmt.Print("🤖 ")
					textStarted = true
				}
				fmt.Print(s)
			}
		case engine.EventToolStart:
			if m, ok := evt.Data.(map[string]any); ok {
				name, _ := m["name"].(string)
				if textStarted || thinkingStarted {
					fmt.Println()
					thinkingStarted = false
					textStarted = false
				}
				// Extract command for shell tool, or show params summary
				detail := formatToolInput(m["input"])
				if detail != "" {
					fmt.Printf("\033[36m⚙️  %s → %s\033[0m\n", name, detail)
				} else {
					fmt.Printf("\033[36m⚙️  Executing: %s\033[0m\n", name)
				}
			}
		case engine.EventToolEnd:
			if m, ok := evt.Data.(map[string]any); ok {
				result, _ := m["result"].(string)
				isErr, _ := m["error"].(bool)
				if len(result) > 1000 {
					result = result[:1000] + "..."
				}
				if isErr {
					fmt.Printf("\033[31m❌ %s\033[0m\n", result)
				} else {
					fmt.Printf("\033[32m✅ %s\033[0m\n", result)
				}
			}
		case engine.EventResponse:
			if s, ok := evt.Data.(string); ok {
				if !textStarted {
					fmt.Printf("\033[1m🤖 %s\033[0m\n", s)
				} else {
					fmt.Println()
				}
				textStarted = false
			}
		case engine.EventError:
			if s, ok := evt.Data.(string); ok {
				if textStarted || thinkingStarted {
					fmt.Println()
					thinkingStarted = false
					textStarted = false
				}
				fmt.Printf("\033[31m⚠️  %s\033[0m\n", s)
			}
		case engine.EventReview:
			if s, ok := evt.Data.(string); ok {
				if textStarted || thinkingStarted {
					fmt.Println()
					thinkingStarted = false
					textStarted = false
				}
				fmt.Printf("\033[35m🔍 %s\033[0m\n", s) // purple for review
			}
		}
	}
	// End any streaming output with a newline + reset
	if textStarted || thinkingStarted {
		fmt.Print("\033[0m\n")
	}
}

func fatal(format string, args ...any) {
	slog.Error(fmt.Sprintf(format, args...))
	os.Exit(1)
}

// formatToolInput extracts a human-readable summary from tool input JSON.
// For shell tools, returns the command. For others, returns first param value.
func formatToolInput(raw any) string {
	data, ok := raw.(json.RawMessage)
	if !ok || len(data) == 0 {
		return ""
	}
	var params map[string]any
	if err := json.Unmarshal(data, &params); err != nil {
		return ""
	}
	// Shell tool: show the command
	if cmd, ok := params["command"].(string); ok {
		if len(cmd) > 80 {
			cmd = cmd[:77] + "..."
		}
		return cmd
	}
	// Other tools: show first parameter value
	for _, v := range params {
		if s, ok := v.(string); ok {
			if len(s) > 80 {
				s = s[:77] + "..."
			}
			return s
		}
	}
	return ""
}
