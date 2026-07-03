// Package mcp provides MCP client integration for Robot.
package mcp

import (
	"context"
	"fmt"
	"strings"

	"github.com/oneliang/robot/internal/types"
)

// MCPTool wraps an MCP-discovered tool as a Robot types.Tool.
type MCPTool struct {
	serverName  string
	toolName    string
	fullName    string
	description string
	schema      types.ParameterSchema
	callFn      func(ctx context.Context, args map[string]any) (string, error)
}

// NewMCPTool creates a new MCP tool wrapper.
func NewMCPTool(serverName, toolName, description string, inputSchema map[string]any,
	callFn func(ctx context.Context, args map[string]any) (string, error)) *MCPTool {
	t := &MCPTool{
		serverName:  serverName,
		toolName:    toolName,
		fullName:    fmt.Sprintf("%s%s%s%s", ToolNamePrefix, serverName, ToolNameSeparator, toolName),
		description: description,
		schema:      convertSchema(inputSchema),
		callFn:      callFn,
	}
	// Pre-compute the full description for caching
	t.description = t.buildDescription()
	return t
}

// Name returns the fully qualified tool name (mcp__{server}__{tool}).
func (t *MCPTool) Name() string {
	return t.fullName
}

// Description returns the cached tool description.
func (t *MCPTool) Description() string {
	return t.description
}

// Schema returns the JSON schema for the tool's input parameters.
func (t *MCPTool) Schema() types.ParameterSchema {
	return t.schema
}

// Execute calls the underlying MCP tool.
func (t *MCPTool) Execute(ctx context.Context, params map[string]any) (*types.Result, error) {
	if t.callFn == nil {
		return &types.Result{Content: fmt.Sprintf("MCP tool %s has no call function", t.fullName), IsError: true}, nil
	}
	output, err := t.callFn(ctx, params)
	if err != nil {
		return &types.Result{Content: err.Error(), IsError: true}, nil
	}
	return &types.Result{Content: output, IsError: false}, nil
}

// ServerName returns the MCP server name for this tool.
func (t *MCPTool) ServerName() string {
	return t.serverName
}

// ToolName returns the original MCP tool name.
func (t *MCPTool) ToolName() string {
	return t.toolName
}

// buildDescription constructs the tool description with input schema information.
func (t *MCPTool) buildDescription() string {
	var sb strings.Builder
	sb.WriteString(t.description)
	if len(t.schema.Properties) > 0 {
		sb.WriteString("\n\nParameters:\n")
		for name, prop := range t.schema.Properties {
			sb.WriteString(fmt.Sprintf("- %s", name))
			if prop.Type != "" {
				sb.WriteString(fmt.Sprintf(" (%s)", prop.Type))
			}
			if prop.Description != "" {
				sb.WriteString(fmt.Sprintf(": %s", prop.Description))
			}
			// Check if required
			for _, req := range t.schema.Required {
				if req == name {
					sb.WriteString(" (required)")
					break
				}
			}
			sb.WriteString("\n")
		}
	}
	return sb.String()
}

// convertSchema converts MCP InputSchema (map[string]any) to types.ParameterSchema.
func convertSchema(inputSchema map[string]any) types.ParameterSchema {
	schema := types.ParameterSchema{
		Type:       "object",
		Properties: make(map[string]types.PropSchema),
	}

	if inputSchema == nil {
		return schema
	}

	// Extract type
	if typ, ok := inputSchema["type"].(string); ok {
		schema.Type = typ
	}

	// Extract properties
	if props, ok := inputSchema["properties"].(map[string]any); ok {
		for name, prop := range props {
			if pm, ok := prop.(map[string]any); ok {
				ps := types.PropSchema{}
				if typ, ok := pm["type"].(string); ok {
					ps.Type = typ
				}
				if desc, ok := pm["description"].(string); ok {
					ps.Description = desc
				}
				if def, ok := pm["default"]; ok {
					ps.Default = def
				}
				schema.Properties[name] = ps
			}
		}
	}

	// Extract required
	if reqs, ok := inputSchema["required"].([]any); ok {
		schema.Required = make([]string, 0, len(reqs))
		for _, r := range reqs {
			if rs, ok := r.(string); ok {
				schema.Required = append(schema.Required, rs)
			}
		}
	}

	return schema
}