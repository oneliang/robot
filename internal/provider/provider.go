// Package provider provides a factory for creating LLM clients.
package provider

import (
	"fmt"
)

// Config configures the LLM provider.
type Config struct {
	Provider string // "ollama" | "openai" | "anthropic"
	BaseURL  string
	Model    string
	APIKey   string
}

// ProviderFunc creates a Client from a Config.
// Implemented by each provider package via registration.
type ProviderFunc func(cfg Config) (Client, error)

var providers = map[string]ProviderFunc{}

// Register registers a provider factory.
func Register(name string, fn ProviderFunc) {
	providers[name] = fn
}

// NewClient creates a new LLM client with retry and logging wrappers.
func NewClient(cfg Config) (Client, error) {
	factory, ok := providers[cfg.Provider]
	if !ok {
		return nil, fmt.Errorf("unknown provider: %s", cfg.Provider)
	}

	bare, err := factory(cfg)
	if err != nil {
		return nil, err
	}

	wrapped := NewRetryClient(bare, DefaultRetryConfig())
	return NewLoggingClient(wrapped, cfg.Provider, cfg.Model), nil
}
