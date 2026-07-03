// Package mcp provides MCP client integration for Robot.
package mcp

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
)

// Loader loads MCP server configurations from mcp.json.
type Loader struct {
	configPath string
	cfg        *Config
}

// NewLoader creates a new MCP config loader.
// If configPath is empty, uses ~/.robot/mcp.json.
func NewLoader(configPath string) (*Loader, error) {
	if configPath == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return nil, fmt.Errorf("get home dir: %w", err)
		}
		configPath = filepath.Join(home, ".robot", DefaultConfigFile)
	}
	return &Loader{
		configPath: configPath,
	}, nil
}

// Load loads MCP server configurations from the config file.
// Returns an empty Config (no servers) if the file doesn't exist.
func (l *Loader) Load() (*Config, error) {
	cfg := &Config{
		MCPServers: make(map[string]ServerConfig),
	}

	data, err := os.ReadFile(l.configPath)
	if err != nil {
		if os.IsNotExist(err) {
			l.cfg = cfg
			return cfg, nil
		}
		return nil, fmt.Errorf("read MCP config: %w", err)
	}

	if err := json.Unmarshal(data, cfg); err != nil {
		return nil, fmt.Errorf("parse MCP config: %w", err)
	}

	l.cfg = cfg
	return cfg, nil
}

// GetConfig returns the loaded configuration.
func (l *Loader) GetConfig() *Config {
	return l.cfg
}

// GetServers returns enabled server configurations.
func (l *Loader) GetServers() map[string]ServerConfig {
	if l.cfg == nil {
		return nil
	}
	result := make(map[string]ServerConfig)
	for name, srv := range l.cfg.MCPServers {
		if !srv.Disabled {
			result[name] = srv
		}
	}
	return result
}

// GetServer returns a specific server by name.
func (l *Loader) GetServer(name string) (ServerConfig, bool) {
	if l.cfg == nil {
		return ServerConfig{}, false
	}
	srv, ok := l.cfg.MCPServers[name]
	if !ok || srv.Disabled {
		return ServerConfig{}, false
	}
	return srv, true
}

// Save writes the configuration back to the config file.
func (l *Loader) Save(cfg *Config) error {
	data, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return fmt.Errorf("marshal MCP config: %w", err)
	}

	// Ensure directory exists
	dir := filepath.Dir(l.configPath)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf("create config dir: %w", err)
	}

	if err := os.WriteFile(l.configPath, data, 0o600); err != nil {
		return fmt.Errorf("write MCP config: %w", err)
	}

	l.cfg = cfg
	return nil
}

// ConfigPath returns the config file path.
func (l *Loader) ConfigPath() string {
	return l.configPath
}