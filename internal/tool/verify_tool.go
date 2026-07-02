package tool

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
)

// VerifyTool is a built-in tool that validates and tests other tools.
type VerifyTool struct {
	workspace *Workspace
}

// NewVerifyTool creates a new VerifyTool.
func NewVerifyTool(ws *Workspace) *VerifyTool {
	return &VerifyTool{workspace: ws}
}

func (v *VerifyTool) Name() string        { return "verify_tool" }
func (v *VerifyTool) Description() string { return "Validate a tool definition and optionally run a test execution. Use this after creating a new tool to verify it works correctly." }
func (v *VerifyTool) Schema() ParameterSchema {
	return ParameterSchema{
		Type: "object",
		Properties: map[string]PropSchema{
			"name": {
				Type:        "string",
				Description: "Name of the tool to verify",
			},
			"test_params": {
				Type:        "object",
				Description: "Optional test parameters to run a test execution (JSON object with parameter names as keys)",
			},
		},
		Required: []string{"name"},
	}
}

func (v *VerifyTool) Execute(ctx context.Context, params map[string]any) (*Result, error) {
	name, ok := params["name"].(string)
	if !ok || name == "" {
		return &Result{Content: "error: 'name' parameter is required", IsError: true}, nil
	}

	// Find the tool definition file
	defPath := v.findToolFile(name)
	if defPath == "" {
		return &Result{Content: fmt.Sprintf("error: tool %q not found in %s or %s", name, v.workspace.TemporaryDir(), v.workspace.PermanentDir()), IsError: true}, nil
	}

	// Load the tool definition
	def, err := LoadDefinition(defPath)
	if err != nil {
		return &Result{Content: fmt.Sprintf("error: failed to load tool definition: %v", err), IsError: true}, nil
	}

	// Extract test params if provided
	var testParams map[string]any
	if tp, ok := params["test_params"].(map[string]any); ok {
		testParams = tp
	}

	// Run verification
	result := Verify(def, testParams)

	return &Result{Content: FormatVerifyResult(name, result)}, nil
}

// findToolFile searches for a tool definition file by name.
// It checks temporary dir first (takes precedence), then permanent dir.
func (v *VerifyTool) findToolFile(name string) string {
	// Check temporary dir first
	tempPath := filepath.Join(v.workspace.TemporaryDir(), name+".yaml")
	if _, err := os.Stat(tempPath); err == nil {
		return tempPath
	}
	tempPath = filepath.Join(v.workspace.TemporaryDir(), name+".yml")
	if _, err := os.Stat(tempPath); err == nil {
		return tempPath
	}

	// Check permanent dir
	permPath := filepath.Join(v.workspace.PermanentDir(), name+".yaml")
	if _, err := os.Stat(permPath); err == nil {
		return permPath
	}
	permPath = filepath.Join(v.workspace.PermanentDir(), name+".yml")
	if _, err := os.Stat(permPath); err == nil {
		return permPath
	}

	return ""
}
