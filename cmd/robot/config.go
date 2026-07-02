package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"

	"gopkg.in/yaml.v3"
)

// Config represents the robot configuration.
type Config struct {
	Provider           string `yaml:"provider"`
	BaseURL            string `yaml:"base_url"`
	Model              string `yaml:"model"`
	APIKey             string `yaml:"api_key"`
	OutputTruncate     int    `yaml:"output_truncate"`     // max characters for tool output display (default 1000)
	DefaultToolTimeout string `yaml:"default_tool_timeout"` // default timeout for tools (default "30s")
}

// DefaultConfig returns the default configuration.
func DefaultConfig() Config {
	return Config{
		Provider:           "openai",
		Model:              "gpt-4o",
		OutputTruncate:     1000,
		DefaultToolTimeout: "30s",
	}
}

// LoadConfig loads configuration with the following priority (highest to lowest):
// 1. Environment variables (ROBOT_PROVIDER, ROBOT_BASE_URL, ROBOT_MODEL, ROBOT_API_KEY)
// 2. Workspace config: <cwd>/.robot/config.yaml
// 3. Global config: ~/.robot/config.yaml
// 4. Defaults
//
// Workspace is always the current working directory (where robot is run).
func LoadConfig() (Config, error) {
	cfg := DefaultConfig()

	// Load global config
	home, err := os.UserHomeDir()
	if err == nil {
		loadYAML(filepath.Join(home, ".robot", "config.yaml"), &cfg)
	}

	// Load workspace config (overrides global)
	cwd, _ := os.Getwd()
	loadYAML(filepath.Join(cwd, ".robot", "config.yaml"), &cfg)

	// Environment variables override everything
	if v := os.Getenv("ROBOT_PROVIDER"); v != "" {
		cfg.Provider = v
	}
	if v := os.Getenv("ROBOT_BASE_URL"); v != "" {
		cfg.BaseURL = v
	}
	if v := os.Getenv("ROBOT_MODEL"); v != "" {
		cfg.Model = v
	}
	if v := os.Getenv("ROBOT_API_KEY"); v != "" {
		cfg.APIKey = v
	}
	if v := os.Getenv("ROBOT_OUTPUT_TRUNCATE"); v != "" {
		if n, err := parseInt(v); err == nil && n > 0 {
			cfg.OutputTruncate = n
		}
	}
	if v := os.Getenv("ROBOT_DEFAULT_TOOL_TIMEOUT"); v != "" {
		cfg.DefaultToolTimeout = v
	}

	return cfg, nil
}

// SaveDefaultConfig creates a default config file if none exists.
func SaveDefaultConfig() error {
	home, err := os.UserHomeDir()
	if err != nil {
		return err
	}
	path := filepath.Join(home, ".robot", "config.yaml")
	if _, err := os.Stat(path); err == nil {
		return nil // already exists
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}

	cfg := DefaultConfig()
	cfg.APIKey = "your-api-key-here"

	data, err := yaml.Marshal(cfg)
	if err != nil {
		return err
	}

	header := "# Robot configuration\n# See docs for details\n\n"
	return os.WriteFile(path, []byte(header+string(data)), 0o644)
}

func loadYAML(path string, cfg *Config) {
	data, err := os.ReadFile(path)
	if err != nil {
		return // file doesn't exist or can't be read, skip
	}
	_ = yaml.Unmarshal(data, cfg)
}

func parseInt(s string) (int, error) {
	return strconv.Atoi(s)
}

func (c Config) String() string {
	return fmt.Sprintf("provider=%s model=%s base_url=%s", c.Provider, c.Model, c.BaseURL)
}
