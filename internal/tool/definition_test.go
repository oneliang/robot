package tool

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestLoadDefinition_Valid(t *testing.T) {
	dir := t.TempDir()
	content := `name: search_code
description: "Search for code patterns"
execute:
  type: shell
  command: "grep -rn '{{pattern}}' {{directory}}"
  timeout: 30s
parameters:
  - name: pattern
    type: string
    required: true
    description: "Search pattern"
  - name: directory
    type: string
    default: "."
    description: "Search directory"
`
	path := filepath.Join(dir, "search.yaml")
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}

	def, err := LoadDefinition(path)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if def.Name != "search_code" {
		t.Errorf("expected name 'search_code', got %q", def.Name)
	}
	if def.Description != "Search for code patterns" {
		t.Errorf("expected description 'Search for code patterns', got %q", def.Description)
	}
	if def.Execute.Type != "shell" {
		t.Errorf("expected type 'shell', got %q", def.Execute.Type)
	}
	if def.Execute.Command != "grep -rn '{{pattern}}' {{directory}}" {
		t.Errorf("unexpected command: %q", def.Execute.Command)
	}
	if def.Execute.Timeout != "30s" {
		t.Errorf("expected timeout '30s', got %q", def.Execute.Timeout)
	}
	if len(def.Parameters) != 2 {
		t.Fatalf("expected 2 parameters, got %d", len(def.Parameters))
	}
	if !def.Parameters[0].Required {
		t.Error("expected pattern to be required")
	}
	if def.Parameters[1].Default != "." {
		t.Errorf("expected directory default '.', got %q", def.Parameters[1].Default)
	}
}

func TestLoadDefinition_MissingName(t *testing.T) {
	dir := t.TempDir()
	content := `description: "No name"
execute:
  command: "echo hello"
`
	path := filepath.Join(dir, "noname.yaml")
	os.WriteFile(path, []byte(content), 0o644)

	_, err := LoadDefinition(path)
	if err == nil {
		t.Fatal("expected error for missing name")
	}
}

func TestLoadDefinition_MissingCommand(t *testing.T) {
	dir := t.TempDir()
	content := `name: bad_tool
description: "No command"
execute:
  type: shell
`
	path := filepath.Join(dir, "nocmd.yaml")
	os.WriteFile(path, []byte(content), 0o644)

	_, err := LoadDefinition(path)
	if err == nil {
		t.Fatal("expected error for missing command")
	}
}

func TestLoadDefinition_DefaultType(t *testing.T) {
	dir := t.TempDir()
	content := `name: default_type
description: "No type specified"
execute:
  command: "echo hello"
`
	path := filepath.Join(dir, "notype.yaml")
	os.WriteFile(path, []byte(content), 0o644)

	def, err := LoadDefinition(path)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if def.Execute.Type != "shell" {
		t.Errorf("expected default type 'shell', got %q", def.Execute.Type)
	}
}

func TestLoadDefinition_FileNotFound(t *testing.T) {
	_, err := LoadDefinition("/nonexistent/path/tool.yaml")
	if err == nil {
		t.Fatal("expected error for nonexistent file")
	}
}

func TestBuildCommand_Substitution(t *testing.T) {
	def := &ToolDefinition{
		Execute: ExecuteSpec{Command: "grep -rn '{{pattern}}' {{directory}}"},
		Parameters: []ParamDef{
			{Name: "pattern"},
			{Name: "directory"},
		},
	}

	cmd := def.BuildCommand(map[string]any{
		"pattern":   "TODO",
		"directory": "/src",
	})
	expected := "grep -rn 'TODO' /src"
	if cmd != expected {
		t.Errorf("expected %q, got %q", expected, cmd)
	}
}

func TestBuildCommand_Default(t *testing.T) {
	def := &ToolDefinition{
		Execute: ExecuteSpec{Command: "grep -rn '{{pattern}}' {{directory}}"},
		Parameters: []ParamDef{
			{Name: "pattern"},
			{Name: "directory", Default: "."},
		},
	}

	cmd := def.BuildCommand(map[string]any{
		"pattern": "TODO",
	})
	expected := "grep -rn 'TODO' ."
	if cmd != expected {
		t.Errorf("expected %q, got %q", expected, cmd)
	}
}

func TestBuildCommand_Empty(t *testing.T) {
	def := &ToolDefinition{
		Execute: ExecuteSpec{Command: "echo '{{msg}}'"},
		Parameters: []ParamDef{
			{Name: "msg"},
		},
	}

	cmd := def.BuildCommand(map[string]any{})
	expected := "echo ''"
	if cmd != expected {
		t.Errorf("expected %q, got %q", expected, cmd)
	}
}

func TestBuildCommand_NoParams(t *testing.T) {
	def := &ToolDefinition{
		Execute: ExecuteSpec{Command: "echo hello"},
	}

	cmd := def.BuildCommand(map[string]any{})
	if cmd != "echo hello" {
		t.Errorf("expected 'echo hello', got %q", cmd)
	}
}

func TestParseTimeout_Valid(t *testing.T) {
	tests := []struct {
		input string
		want  time.Duration
	}{
		{"30s", 30 * time.Second},
		{"1m", 60 * time.Second},
		{"500ms", 500 * time.Millisecond},
		{"2m30s", 150 * time.Second},
	}
	for _, tt := range tests {
		def := &ToolDefinition{Execute: ExecuteSpec{Timeout: tt.input}}
		got := def.ParseTimeout()
		if got != tt.want {
			t.Errorf("ParseTimeout(%q) = %v, want %v", tt.input, got, tt.want)
		}
	}
}

func TestParseTimeout_Default(t *testing.T) {
	tests := []string{"", "invalid", "abc"}
	for _, input := range tests {
		def := &ToolDefinition{Execute: ExecuteSpec{Timeout: input}}
		got := def.ParseTimeout()
		if got != 30*time.Second {
			t.Errorf("ParseTimeout(%q) = %v, want 30s", input, got)
		}
	}
}

func TestToSchema(t *testing.T) {
	def := &ToolDefinition{
		Parameters: []ParamDef{
			{Name: "pattern", Type: "string", Required: true, Description: "Search pattern"},
			{Name: "directory", Type: "string", Default: ".", Description: "Target dir"},
			{Name: "verbose", Type: "bool"},
		},
	}

	schema := def.ToSchema()
	if schema.Type != "object" {
		t.Errorf("expected type 'object', got %q", schema.Type)
	}
	if len(schema.Properties) != 3 {
		t.Fatalf("expected 3 properties, got %d", len(schema.Properties))
	}

	p, ok := schema.Properties["pattern"]
	if !ok {
		t.Fatal("missing 'pattern' property")
	}
	if p.Type != "string" {
		t.Errorf("expected pattern type 'string', got %q", p.Type)
	}
	if p.Description != "Search pattern" {
		t.Errorf("unexpected description: %q", p.Description)
	}

	d, ok := schema.Properties["directory"]
	if !ok {
		t.Fatal("missing 'directory' property")
	}
	if d.Default != "." {
		t.Errorf("expected directory default '.', got %q", d.Default)
	}

	// Check required fields
	if len(schema.Required) != 1 || schema.Required[0] != "pattern" {
		t.Errorf("expected required=['pattern'], got %v", schema.Required)
	}
}

func TestToSchema_NoParams(t *testing.T) {
	def := &ToolDefinition{}
	schema := def.ToSchema()
	if schema.Type != "object" {
		t.Errorf("expected type 'object', got %q", schema.Type)
	}
	if schema.Properties != nil {
		t.Errorf("expected nil properties, got %v", schema.Properties)
	}
}

func TestScanDir(t *testing.T) {
	dir := t.TempDir()

	// Write valid YAML
	valid := `name: tool_a
description: "Tool A"
execute:
  command: "echo a"
`
	os.WriteFile(filepath.Join(dir, "a.yaml"), []byte(valid), 0o644)

	// Write another valid YAML (yml extension)
	valid2 := `name: tool_b
description: "Tool B"
execute:
  command: "echo b"
`
	os.WriteFile(filepath.Join(dir, "b.yml"), []byte(valid2), 0o644)

	// Write invalid YAML (missing name)
	invalid := `description: "No name"
execute:
  command: "echo x"
`
	os.WriteFile(filepath.Join(dir, "bad.yaml"), []byte(invalid), 0o644)

	// Write non-YAML file (should be skipped)
	os.WriteFile(filepath.Join(dir, "readme.txt"), []byte("not yaml"), 0o644)

	// Write a subdirectory (should be skipped)
	os.Mkdir(filepath.Join(dir, "subdir"), 0o755)

	defs, err := ScanDir(dir)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if len(defs) != 2 {
		t.Fatalf("expected 2 valid definitions, got %d", len(defs))
	}

	names := make(map[string]bool)
	for _, d := range defs {
		names[d.Name] = true
	}
	if !names["tool_a"] || !names["tool_b"] {
		t.Errorf("expected tool_a and tool_b, got %v", names)
	}
}

func TestScanDir_NonExistent(t *testing.T) {
	defs, err := ScanDir("/nonexistent/path")
	if err != nil {
		t.Fatalf("expected nil error for non-existent dir, got %v", err)
	}
	if defs != nil {
		t.Errorf("expected nil defs for non-existent dir, got %v", defs)
	}
}
