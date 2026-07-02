package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestDefaultConfig(t *testing.T) {
	cfg := DefaultConfig()
	if cfg.Provider != "openai" {
		t.Errorf("expected provider 'openai', got %q", cfg.Provider)
	}
	if cfg.Model != "gpt-4o" {
		t.Errorf("expected model 'gpt-4o', got %q", cfg.Model)
	}
	if cfg.BaseURL != "" {
		t.Errorf("expected empty base_url, got %q", cfg.BaseURL)
	}
	if cfg.APIKey != "" {
		t.Errorf("expected empty api_key, got %q", cfg.APIKey)
	}
}

func TestLoadConfig_EnvOverride(t *testing.T) {
	// Clear any existing config files by using a temp HOME
	tmpHome := t.TempDir()
	t.Setenv("HOME", tmpHome)

	t.Setenv("ROBOT_PROVIDER", "ollama")
	t.Setenv("ROBOT_BASE_URL", "http://localhost:11434")
	t.Setenv("ROBOT_MODEL", "qwen3:8b")
	t.Setenv("ROBOT_API_KEY", "test-key")

	cfg, err := LoadConfig()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if cfg.Provider != "ollama" {
		t.Errorf("expected provider 'ollama', got %q", cfg.Provider)
	}
	if cfg.BaseURL != "http://localhost:11434" {
		t.Errorf("expected base_url 'http://localhost:11434', got %q", cfg.BaseURL)
	}
	if cfg.Model != "qwen3:8b" {
		t.Errorf("expected model 'qwen3:8b', got %q", cfg.Model)
	}
	if cfg.APIKey != "test-key" {
		t.Errorf("expected api_key 'test-key', got %q", cfg.APIKey)
	}
}

func TestLoadConfig_GlobalFile(t *testing.T) {
	tmpHome := t.TempDir()
	t.Setenv("HOME", tmpHome)

	// Clear env vars
	t.Setenv("ROBOT_PROVIDER", "")
	t.Setenv("ROBOT_BASE_URL", "")
	t.Setenv("ROBOT_MODEL", "")
	t.Setenv("ROBOT_API_KEY", "")

	// Create global config
	globalDir := filepath.Join(tmpHome, ".robot")
	os.MkdirAll(globalDir, 0o755)
	globalCfg := `provider: anthropic
base_url: https://api.anthropic.com
model: claude-sonnet-4-20250514
api_key: sk-ant-test
`
	os.WriteFile(filepath.Join(globalDir, "config.yaml"), []byte(globalCfg), 0o644)

	cfg, err := LoadConfig()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if cfg.Provider != "anthropic" {
		t.Errorf("expected provider 'anthropic', got %q", cfg.Provider)
	}
	if cfg.Model != "claude-sonnet-4-20250514" {
		t.Errorf("expected model 'claude-sonnet-4-20250514', got %q", cfg.Model)
	}
	if cfg.APIKey != "sk-ant-test" {
		t.Errorf("expected api_key 'sk-ant-test', got %q", cfg.APIKey)
	}
}

func TestLoadConfig_WorkspaceOverridesGlobal(t *testing.T) {
	tmpHome := t.TempDir()
	tmpWork := t.TempDir()
	t.Setenv("HOME", tmpHome)

	// Clear env vars
	t.Setenv("ROBOT_PROVIDER", "")
	t.Setenv("ROBOT_BASE_URL", "")
	t.Setenv("ROBOT_MODEL", "")
	t.Setenv("ROBOT_API_KEY", "")

	// Create global config
	globalDir := filepath.Join(tmpHome, ".robot")
	os.MkdirAll(globalDir, 0o755)
	os.WriteFile(filepath.Join(globalDir, "config.yaml"), []byte("provider: ollama\nmodel: llama3\n"), 0o644)

	// Create workspace config (in cwd)
	origDir, _ := os.Getwd()
	os.Chdir(tmpWork)
	defer os.Chdir(origDir)

	wsDir := filepath.Join(tmpWork, ".robot")
	os.MkdirAll(wsDir, 0o755)
	os.WriteFile(filepath.Join(wsDir, "config.yaml"), []byte("provider: openai\nmodel: gpt-4o-mini\n"), 0o644)

	cfg, err := LoadConfig()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	// Workspace should override global
	if cfg.Provider != "openai" {
		t.Errorf("expected provider 'openai' (workspace override), got %q", cfg.Provider)
	}
	if cfg.Model != "gpt-4o-mini" {
		t.Errorf("expected model 'gpt-4o-mini' (workspace override), got %q", cfg.Model)
	}
}

func TestLoadConfig_EnvOverridesFile(t *testing.T) {
	tmpHome := t.TempDir()
	t.Setenv("HOME", tmpHome)

	// Create global config
	globalDir := filepath.Join(tmpHome, ".robot")
	os.MkdirAll(globalDir, 0o755)
	os.WriteFile(filepath.Join(globalDir, "config.yaml"), []byte("provider: ollama\nmodel: llama3\n"), 0o644)

	// Env should override file
	t.Setenv("ROBOT_PROVIDER", "anthropic")
	t.Setenv("ROBOT_MODEL", "claude-opus-4-20250514")

	cfg, err := LoadConfig()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if cfg.Provider != "anthropic" {
		t.Errorf("expected provider 'anthropic' (env override), got %q", cfg.Provider)
	}
	if cfg.Model != "claude-opus-4-20250514" {
		t.Errorf("expected model 'claude-opus-4-20250514' (env override), got %q", cfg.Model)
	}
}

func TestLoadConfig_MalformedYAML(t *testing.T) {
	tmpHome := t.TempDir()
	t.Setenv("HOME", tmpHome)

	// Clear env vars
	t.Setenv("ROBOT_PROVIDER", "")
	t.Setenv("ROBOT_BASE_URL", "")
	t.Setenv("ROBOT_MODEL", "")
	t.Setenv("ROBOT_API_KEY", "")

	// Create malformed global config — should be silently ignored
	globalDir := filepath.Join(tmpHome, ".robot")
	os.MkdirAll(globalDir, 0o755)
	os.WriteFile(filepath.Join(globalDir, "config.yaml"), []byte("{{invalid yaml"), 0o644)

	cfg, err := LoadConfig()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	// Should fall back to defaults
	if cfg.Provider != "openai" {
		t.Errorf("expected default provider 'openai', got %q", cfg.Provider)
	}
}

func TestConfig_String(t *testing.T) {
	cfg := Config{
		Provider: "openai",
		Model:    "gpt-4o",
		BaseURL:  "https://api.openai.com/v1",
	}
	s := cfg.String()
	if s == "" {
		t.Error("expected non-empty string")
	}
	// Should contain key fields
	for _, want := range []string{"openai", "gpt-4o", "https://api.openai.com/v1"} {
		if !contains(s, want) {
			t.Errorf("expected String() to contain %q, got %q", want, s)
		}
	}
}

func contains(s, substr string) bool {
	return len(s) >= len(substr) && (s == substr || len(s) > len(substr) && containsSubstring(s, substr))
}

func containsSubstring(s, substr string) bool {
	for i := 0; i <= len(s)-len(substr); i++ {
		if s[i:i+len(substr)] == substr {
			return true
		}
	}
	return false
}
