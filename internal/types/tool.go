// Package types provides shared type definitions for Robot.
package types

import (
	"context"
	"encoding/json"
)

// Tool is the interface all tools must implement.
type Tool interface {
	Name() string
	Description() string
	Schema() ParameterSchema
	Execute(ctx context.Context, params map[string]any) (*Result, error)
}

// Result represents a tool execution result.
type Result struct {
	Content string
	IsError bool
}

// ParameterSchema describes tool parameters as a JSON Schema.
type ParameterSchema struct {
	Type       string                `json:"type"` // "object"
	Properties map[string]PropSchema `json:"properties,omitempty"`
	Required   []string              `json:"required,omitempty"`
}

// PropSchema describes a single parameter.
type PropSchema struct {
	Type        string `json:"type"`
	Description string `json:"description,omitempty"`
	Default     any    `json:"default,omitempty"`
}

// ToMap converts the schema to a generic map for the LLM provider.
func (s ParameterSchema) ToMap() map[string]any {
	b, _ := json.Marshal(s)
	var m map[string]any
	_ = json.Unmarshal(b, &m)
	return m
}