package tool

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestIsDangerous_Blocked(t *testing.T) {
	blocked := []string{
		"rm -rf /",
		"rm -rf ~",
		"rm -rf /*",
		"rm -rf $HOME",
		"dd if=/dev/zero",
		"mkfs.ext4 /dev/sda",
		"mkfs /dev/sda",
		":(){ :|:& };:",
		":(){:|:&};:",
		"chmod -R 777 /",
		"chmod -R 777 ~",
		"> /dev/sda",
		"> /dev/nvme0n1",
		"mount -o rw /dev/sda /mnt",
		"umount /",
	}
	for _, cmd := range blocked {
		reason := isDangerous(cmd)
		if reason == "" {
			t.Errorf("expected %q to be blocked, but it was allowed", cmd)
		}
	}
}

func TestIsDangerous_CaseInsensitive(t *testing.T) {
	cases := []string{
		"RM -RF /",
		"Rm -Rf ~",
		"DD if=/dev/zero",
		"MKFS.ext4 /dev/sda",
		"CHMOD -R 777 /",
		"MOUNT -o rw /dev/sda /mnt",
	}
	for _, cmd := range cases {
		reason := isDangerous(cmd)
		if reason == "" {
			t.Errorf("expected %q to be blocked (case insensitive), but it was allowed", cmd)
		}
	}
}

func TestIsDangerous_SafeCommands(t *testing.T) {
	safe := []string{
		"ls",
		"ls -la",
		"cat file.txt",
		"echo hello",
		"grep -rn pattern .",
		"find . -name '*.go'",
		"mkdir -p mydir",
		"touch newfile.txt",
		"cp a.txt b.txt",
		"mv a.txt b.txt",
		"head -n 10 file.txt",
		"sort file.txt",
		"wc -l file.txt",
	}
	for _, cmd := range safe {
		reason := isDangerous(cmd)
		if reason != "" {
			t.Errorf("expected %q to be safe, but it was blocked: %s", cmd, reason)
		}
	}
}

func TestShellTool_EmptyCommand(t *testing.T) {
	dir := t.TempDir()
	s := NewShellTool(dir)
	result, err := s.Execute(context.Background(), map[string]any{"command": ""})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !result.IsError {
		t.Error("expected IsError=true for empty command")
	}
	if !strings.Contains(result.Content, "empty command") {
		t.Errorf("expected 'empty command' in content, got %q", result.Content)
	}
}

func TestShellTool_Execution(t *testing.T) {
	dir := t.TempDir()
	s := NewShellTool(dir)
	result, err := s.Execute(context.Background(), map[string]any{"command": "echo hello"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if result.IsError {
		t.Errorf("unexpected error result: %s", result.Content)
	}
	if strings.TrimSpace(result.Content) != "hello" {
		t.Errorf("expected 'hello', got %q", result.Content)
	}
}

func TestShellTool_WorkingDirectory(t *testing.T) {
	dir := t.TempDir()
	s := NewShellTool(dir)
	result, err := s.Execute(context.Background(), map[string]any{"command": "pwd"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	got := strings.TrimSpace(result.Content)
	want, _ := filepath.Abs(dir)
	if got != want {
		t.Errorf("expected pwd=%s, got %s", want, got)
	}
}

func TestShellTool_DangerousBlocked(t *testing.T) {
	dir := t.TempDir()
	s := NewShellTool(dir)
	result, err := s.Execute(context.Background(), map[string]any{"command": "rm -rf /"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !result.IsError {
		t.Error("expected dangerous command to be blocked")
	}
	if !strings.Contains(result.Content, "blocked") {
		t.Errorf("expected 'blocked' in content, got %q", result.Content)
	}
}

func TestShellTool_Timeout(t *testing.T) {
	dir := t.TempDir()
	s := NewShellTool(dir)

	// Use a short-lived context to test timeout behavior
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()

	result, err := s.Execute(ctx, map[string]any{"command": "sleep 60"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !result.IsError {
		t.Error("expected timeout error")
	}
	if !strings.Contains(result.Content, "timeout") {
		t.Errorf("expected 'timeout' in content, got %q", result.Content)
	}
}

func TestShellTool_FileCreation(t *testing.T) {
	dir := t.TempDir()
	s := NewShellTool(dir)

	// Create a file via shell
	_, err := s.Execute(context.Background(), map[string]any{"command": "echo test > output.txt"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	// Verify file exists
	data, err := os.ReadFile(filepath.Join(dir, "output.txt"))
	if err != nil {
		t.Fatalf("expected file to be created: %v", err)
	}
	if strings.TrimSpace(string(data)) != "test" {
		t.Errorf("expected 'test', got %q", string(data))
	}
}
