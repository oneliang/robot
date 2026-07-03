package tool

import (
	"context"
	"fmt"
	"log/slog"
	"os/exec"
	"sync"
	"time"

	"github.com/oneliang/robot/internal/mcp"
)

// Registry manages available tools — both built-in, permanent, temporary, and MCP.
type Registry struct {
	mu         sync.RWMutex
	tools      map[string]Tool
	defs       map[string]*ToolDefinition // YAML definitions for dynamic tools
	workspace  *Workspace
	mcpManager *mcp.Manager
}

// NewRegistry creates a tool registry.
// If mcpManager is nil, MCP tools will not be loaded.
func NewRegistry(ws *Workspace, mcpManager *mcp.Manager) *Registry {
	return &Registry{
		tools:      make(map[string]Tool),
		defs:       make(map[string]*ToolDefinition),
		workspace:  ws,
		mcpManager: mcpManager,
	}
}

// Load scans both permanent and temporary directories and loads all tools.
// Temporary tools override permanent tools of the same name.
// Also loads MCP tools if MCP manager is configured.
func (r *Registry) Load(shellTool Tool) error {
	r.mu.Lock()
	defer r.mu.Unlock()

	r.tools = make(map[string]Tool)
	r.defs = make(map[string]*ToolDefinition)

	// Always register the shell tool as the seed
	r.tools[shellTool.Name()] = shellTool

	// Register the verify tool (uses workspace to find tool definitions)
	r.tools["verify_tool"] = NewVerifyTool(r.workspace)

	// Load permanent tools
	permDefs, err := ScanDir(r.workspace.PermanentDir())
	if err != nil {
		slog.Warn("scan permanent tools", "error", err)
	}
	for _, def := range permDefs {
		r.registerDef(def)
	}

	// Load temporary tools (override permanent)
	tempDefs, err := ScanDir(r.workspace.TemporaryDir())
	if err != nil {
		slog.Warn("scan temporary tools", "error", err)
	}
	for _, def := range tempDefs {
		r.registerDef(def)
	}

	// Load MCP tools
	if r.mcpManager != nil {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		mcpTools, err := r.mcpManager.StartAll(ctx)
		if err != nil {
			slog.Warn("MCP servers startup errors", "error", err)
		}
		for _, t := range mcpTools {
			r.tools[t.Name()] = t
		}
		slog.Info("MCP tools loaded", "count", len(mcpTools))
	}

	slog.Info("tools loaded", "count", len(r.tools), "permanent", r.workspace.PermanentDir(), "temporary", r.workspace.TemporaryDir())
	return nil
}

// registerDef registers a tool definition as a dynamic tool.
// Must be called with r.mu held.
func (r *Registry) registerDef(def *ToolDefinition) {
	r.tools[def.Name] = &dynamicTool{def: def}
	r.defs[def.Name] = def
}

// Reload re-scans directories and reloads all tools.
func (r *Registry) Reload(shellTool Tool) error {
	return r.Load(shellTool)
}

// Promote moves a temporary tool to permanent.
func (r *Registry) Promote(name string) error {
	return r.workspace.Promote(name)
}

// Get returns a tool by name.
func (r *Registry) Get(name string) (Tool, bool) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	t, ok := r.tools[name]
	return t, ok
}

// AllTools returns all registered tools.
func (r *Registry) AllTools() []Tool {
	r.mu.RLock()
	defer r.mu.RUnlock()
	result := make([]Tool, 0, len(r.tools))
	for _, t := range r.tools {
		result = append(result, t)
	}
	return result
}

// HasToolChanged checks if new tool files appeared since last load.
func (r *Registry) HasToolChanged() bool {
	r.mu.RLock()
	defer r.mu.RUnlock()

	// Check if any new YAML files exist that aren't registered
	checkDir := func(dir string) bool {
		defs, _ := ScanDir(dir)
		for _, def := range defs {
			if _, exists := r.tools[def.Name]; !exists {
				return true
			}
		}
		return false
	}

	return checkDir(r.workspace.PermanentDir()) || checkDir(r.workspace.TemporaryDir())
}

// dynamicTool wraps a ToolDefinition as a Tool.
type dynamicTool struct {
	def *ToolDefinition
}

func (d *dynamicTool) Name() string        { return d.def.Name }
func (d *dynamicTool) Description() string  { return d.def.Description }
func (d *dynamicTool) Schema() ParameterSchema { return d.def.ToSchema() }

func (d *dynamicTool) Execute(ctx context.Context, params map[string]any) (*Result, error) {
	cmdStr := d.def.BuildCommand(params)
	timeout := d.def.ParseTimeout()

	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	// Execute via shell
	cmd := exec.CommandContext(ctx, "sh", "-c", cmdStr)
	output, err := cmd.CombinedOutput()
	if err != nil {
		if ctx.Err() != nil {
			return &Result{Content: fmt.Sprintf("timeout: command exceeded %v limit", timeout), IsError: true}, nil
		}
		return &Result{Content: string(output)}, nil
	}
	return &Result{Content: string(output)}, nil
}
