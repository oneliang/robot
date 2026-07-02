package tool

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"gopkg.in/yaml.v3"
)

// DefaultToolTimeout is the default timeout for tool execution when not specified.
// Can be configured via SetDefaultToolTimeout().
var defaultToolTimeout = 30 * time.Second

// SetDefaultToolTimeout configures the default timeout for tool execution.
func SetDefaultToolTimeout(d time.Duration) {
	defaultToolTimeout = d
}

// ToolDefinition represents a YAML tool definition file.
type ToolDefinition struct {
	Name        string      `yaml:"name"`
	Description string      `yaml:"description"`
	Execute     ExecuteSpec `yaml:"execute"`
	Parameters  []ParamDef  `yaml:"parameters,omitempty"`
}

// ExecuteSpec defines how to execute the tool.
type ExecuteSpec struct {
	Type    string `yaml:"type"` // "shell" (extensible to "binary" etc.)
	Command string `yaml:"command"`
	Timeout string `yaml:"timeout,omitempty"` // e.g. "30s"
}

// ParamDef defines a tool parameter.
type ParamDef struct {
	Name        string `yaml:"name"`
	Type        string `yaml:"type"`
	Required    bool   `yaml:"required,omitempty"`
	Default     string `yaml:"default,omitempty"`
	Description string `yaml:"description,omitempty"`
}

// ParseTimeout returns the parsed timeout duration, defaulting to defaultToolTimeout.
func (d *ToolDefinition) ParseTimeout() time.Duration {
	if d.Execute.Timeout == "" {
		return defaultToolTimeout
	}
	dur, err := time.ParseDuration(d.Execute.Timeout)
	if err != nil {
		return defaultToolTimeout
	}
	return dur
}

// ToSchema converts the definition to a ParameterSchema.
func (d *ToolDefinition) ToSchema() ParameterSchema {
	schema := ParameterSchema{Type: "object"}
	if len(d.Parameters) > 0 {
		schema.Properties = make(map[string]PropSchema)
		for _, p := range d.Parameters {
			schema.Properties[p.Name] = PropSchema{
				Type:        p.Type,
				Description: p.Description,
				Default:     p.Default,
			}
			if p.Required {
				schema.Required = append(schema.Required, p.Name)
			}
		}
	}
	return schema
}

// LoadDefinition reads and parses a YAML tool definition file.
func LoadDefinition(path string) (*ToolDefinition, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read tool definition %s: %w", path, err)
	}

	var def ToolDefinition
	if err := yaml.Unmarshal(data, &def); err != nil {
		return nil, fmt.Errorf("parse tool definition %s: %w", path, err)
	}

	if def.Name == "" {
		return nil, fmt.Errorf("tool definition %s: missing name", path)
	}
	if def.Execute.Command == "" {
		return nil, fmt.Errorf("tool definition %s: missing execute.command", path)
	}
	if def.Execute.Type == "" {
		def.Execute.Type = "shell"
	}

	return &def, nil
}

// BuildCommand replaces {{param}} placeholders with actual values.
func (d *ToolDefinition) BuildCommand(params map[string]any) string {
	cmd := d.Execute.Command
	for _, p := range d.Parameters {
		val := ""
		if v, ok := params[p.Name]; ok && v != nil {
			val = fmt.Sprint(v)
		} else if p.Default != "" {
			val = p.Default
		}
		cmd = strings.ReplaceAll(cmd, "{{"+p.Name+"}}", val)
	}
	return cmd
}

// ScanDir reads all YAML files in a directory and returns their definitions.
func ScanDir(dir string) ([]*ToolDefinition, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}

	var defs []*ToolDefinition
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		name := entry.Name()
		if !strings.HasSuffix(name, ".yaml") && !strings.HasSuffix(name, ".yml") {
			continue
		}
		def, err := LoadDefinition(filepath.Join(dir, name))
		if err != nil {
			continue // skip invalid definitions
		}
		defs = append(defs, def)
	}
	return defs, nil
}
