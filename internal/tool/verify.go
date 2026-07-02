package tool

import (
	"context"
	"fmt"
	"os/exec"
	"strings"
)

// VerifyResult holds the result of tool verification.
type VerifyResult struct {
	Valid      bool
	Errors     []string
	TestOutput string // output from test execution (if run)
}

// Verify validates a tool definition and optionally runs a test execution.
func Verify(def *ToolDefinition, testParams map[string]any) *VerifyResult {
	result := &VerifyResult{Valid: true}

	// Structural validation
	if def.Name == "" {
		result.Errors = append(result.Errors, "missing name")
		result.Valid = false
	}
	if def.Execute.Command == "" {
		result.Errors = append(result.Errors, "missing execute.command")
		result.Valid = false
	}
	if def.Execute.Type == "" {
		def.Execute.Type = "shell" // default
	}
	if def.Execute.Type != "shell" {
		result.Errors = append(result.Errors, fmt.Sprintf("unsupported execute type: %q (only 'shell' supported)", def.Execute.Type))
		result.Valid = false
	}

	// Validate parameters
	for i, p := range def.Parameters {
		if p.Name == "" {
			result.Errors = append(result.Errors, fmt.Sprintf("parameter %d: missing name", i))
			result.Valid = false
		}
		if p.Type == "" {
			result.Errors = append(result.Errors, fmt.Sprintf("parameter %q: missing type", p.Name))
			result.Valid = false
		}
	}

	// Check required parameters have values or defaults
	if testParams != nil {
		for _, p := range def.Parameters {
			if p.Required && p.Default == "" {
				if testParams[p.Name] == nil {
					result.Errors = append(result.Errors,
						fmt.Sprintf("required parameter %q has no default and no test value provided", p.Name))
					result.Valid = false
				}
			}
		}
	}

	// Test execution (if testParams provided and structure is valid)
	if testParams != nil && result.Valid {
		cmd := def.BuildCommand(testParams)
		timeout := def.ParseTimeout()

		ctx, cancel := context.WithTimeout(context.Background(), timeout)
		defer cancel()

		out, err := exec.CommandContext(ctx, "sh", "-c", cmd).CombinedOutput()
		result.TestOutput = string(out)
		if err != nil {
			result.Valid = false
			if ctx.Err() != nil {
				result.Errors = append(result.Errors, fmt.Sprintf("test execution timed out after %v", timeout))
			} else {
				result.Errors = append(result.Errors, fmt.Sprintf("test execution failed: %v", err))
			}
		}
	}

	return result
}

// FormatVerifyResult formats a VerifyResult for display.
func FormatVerifyResult(name string, result *VerifyResult) string {
	var sb strings.Builder

	if result.Valid {
		sb.WriteString(fmt.Sprintf("✅ Tool %q is valid", name))
	} else {
		sb.WriteString(fmt.Sprintf("❌ Tool %q has errors:\n", name))
		for _, e := range result.Errors {
			sb.WriteString(fmt.Sprintf("  - %s\n", e))
		}
	}

	if result.TestOutput != "" {
		sb.WriteString("\nTest output:\n")
		sb.WriteString(result.TestOutput)
	}

	return sb.String()
}
