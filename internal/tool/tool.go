// Package tool provides the tool system for Robot.
package tool

import (
	"github.com/oneliang/robot/internal/types"
)

// Tool is the interface all tools must implement.
// Alias to types.Tool for backward compatibility.
type Tool = types.Tool

// Result represents a tool execution result.
// Alias to types.Result for backward compatibility.
type Result = types.Result

// ParameterSchema describes tool parameters as a JSON Schema.
// Alias to types.ParameterSchema for backward compatibility.
type ParameterSchema = types.ParameterSchema

// PropSchema describes a single parameter.
// Alias to types.PropSchema for backward compatibility.
type PropSchema = types.PropSchema
