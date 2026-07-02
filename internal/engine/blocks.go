package engine

import (
	"github.com/oneliang/AgentProjects/robot/internal/provider"
)

// Re-export provider block types for convenience.
type (
	ContentBlock    = provider.ContentBlock
	TextBlock       = provider.TextBlock
	ThinkingBlock   = provider.ThinkingBlock
	ToolUseBlock    = provider.ToolUseBlock
	ToolResultBlock = provider.ToolResultBlock
	Message         = provider.Message
)
