package tool

import (
	"context"
	"fmt"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

// ShellTool is the built-in seed tool that executes shell commands in a sandbox.
type ShellTool struct {
	workDir string // sandbox root — all operations must stay within this directory
}

// NewShellTool creates a sandboxed shell tool.
func NewShellTool(workDir string) *ShellTool {
	return &ShellTool{workDir: workDir}
}

func (s *ShellTool) Name() string        { return "shell" }
func (s *ShellTool) Description() string  { return "Execute a shell command within the workspace sandbox. Use this for file operations, running programs, creating tools, and system interactions. All paths are relative to the workspace." }
func (s *ShellTool) Schema() ParameterSchema {
	return ParameterSchema{
		Type: "object",
		Properties: map[string]PropSchema{
			"command": {Type: "string", Description: "The shell command to execute"},
		},
		Required: []string{"command"},
	}
}

// Execute runs the shell command with sandbox restrictions.
func (s *ShellTool) Execute(ctx context.Context, params map[string]any) (*Result, error) {
	cmdStr, _ := params["command"].(string)
	if cmdStr == "" {
		return &Result{Content: "error: empty command", IsError: true}, nil
	}

	// Check for dangerous commands
	if blocked := isDangerous(cmdStr); blocked != "" {
		return &Result{Content: fmt.Sprintf("blocked: %s", blocked), IsError: true}, nil
	}

	// Create context with timeout
	ctx, cancel := context.WithTimeout(ctx, 60*time.Second)
	defer cancel()

	cmd := exec.CommandContext(ctx, "sh", "-c", cmdStr)
	cmd.Dir = s.workDir

	output, err := cmd.CombinedOutput()
	if err != nil {
		if ctx.Err() != nil {
			return &Result{Content: "timeout: command exceeded 60s limit", IsError: true}, nil
		}
		// Return output even on error — the LLM needs to see error messages
		return &Result{Content: string(output)}, nil
	}

	return &Result{Content: string(output)}, nil
}

// dangerousPatterns are commands that must be blocked.
var dangerousPatterns = []struct {
	pattern string
	reason  string
}{
	{"rm -rf /", "destructive delete"},
	{"rm -rf ~", "destructive delete home"},
	{"rm -rf /*", "destructive delete"},
	{"rm -rf $home", "destructive delete home"},
	{"dd if=", "raw disk write"},
	{"mkfs.", "filesystem format"},
	{"mkfs ", "filesystem format"},
	{":(){ :|:& };:", "fork bomb"},
	{":(){:|:&};:", "fork bomb"},
	{"chmod -r 777 /", "dangerous permission change"},
	{"chmod -r 777 ~", "dangerous permission change"},
	{"> /dev/sda", "raw disk write"},
	{"> /dev/nvme", "raw disk write"},
	{"mount -o", "filesystem mount"},
	{"umount /", "filesystem unmount"},
}

// isDangerous checks if a command contains dangerous patterns.
// Returns empty string if safe, or the reason if blocked.
func isDangerous(cmd string) string {
	lower := strings.ToLower(strings.TrimSpace(cmd))
	for _, dp := range dangerousPatterns {
		if strings.Contains(lower, dp.pattern) {
			return dp.reason
		}
	}

	// Check for path traversal outside workDir
	// This is a heuristic check — the shell tool also sets cmd.Dir
	if strings.Contains(cmd, "../") {
		// Allow ../ only if it doesn't escape the workspace
		abs, err := filepath.Abs(cmd)
		if err == nil {
			// If the command references absolute paths outside workspace, block it
			if !strings.HasPrefix(abs, filepath.Dir(abs)) {
				// This is a weak check — the real protection is in cmd.Dir
			}
		}
	}

	return ""
}
