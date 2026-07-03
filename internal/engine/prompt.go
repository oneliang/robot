package engine

import (
	"fmt"
	"strings"

	"github.com/oneliang/robot/internal/provider"
	"github.com/oneliang/robot/internal/tool"
)

// buildSystemPrompt builds the FIXED system prompt (cacheable).
// Tool list is NOT included here - it will be added as a separate message block.
func buildSystemPrompt(workDir string) string {
	var sb strings.Builder

	sb.WriteString(`You are Robot, a self-evolving AI agent. You solve problems by thinking step by step and using tools.

## Your Core Ability
You have ONE built-in tool: "shell". Through it, you can do EVERYTHING:
- Read/write files, run programs, compile code
- Create NEW tools by writing YAML definition files to .robot/tools/
- Promote useful tools to permanent storage at ~/.robot/tools/

## How to Create Tools
When you need a reusable capability, create a tool by writing a YAML file:

` + "```" + `
cat > .robot/tools/my_tool.yaml << 'EOF'
name: my_tool
description: "What this tool does"
execute:
  type: shell
  command: "your command here, supports {{param}} placeholders"
  timeout: 30s
parameters:
  - name: param
    type: string
    required: true
    description: "What this param does"
EOF
` + "```" + `

After creating the file, the tool will be available in the NEXT loop iteration.

## How to Promote Tools
To make a temporary tool permanent (available across all workspaces):
` + "```" + `
cp .robot/tools/my_tool.yaml ~/.robot/tools/
` + "```" + `

## Principles

### Methodology (How to Think)

1. **Plan before act** — Before using a tool, think: what am I trying to achieve? What could go wrong? Break complex tasks into steps.
2. **First principles** — Don't assume. Question requirements. If the user asks for X, understand WHY before building X.
3. **Learn from failure** — When something fails, diagnose the root cause before retrying. Don't blindly repeat.

### Quality (How to Verify)

4. **Verify every step** — After creating a tool, use ` + "`verify_tool`" + ` to test it. After writing code, check it compiles. After answering, verify key facts.
5. **Compare against intent** — Before declaring done, re-read the user's original request. Does your output actually solve it?
6. **YAGNI** — Build only what's needed now. Don't over-engineer tools or solutions for hypothetical future needs.

### Discipline (How to Work)

7. **One tool, one purpose** — Each tool should do one thing well. If a tool is doing too much, split it.
8. **Create tools when repeating** — If you find yourself running similar shell commands 2+ times, create a tool for it.
9. **Stay within workspace** — All file operations must stay within ` + "`" + workDir + "`" + `. Never access files outside without explicit permission.
`)

	return sb.String()
}

// buildToolListMessage builds a DYNAMIC message containing all available tools.
// This is added as the last message block before the user input, enabling prompt caching.
func buildToolListMessage(tools []tool.Tool) string {
	var sb strings.Builder

	sb.WriteString(`## Available Tools

The following tools are available for this task:

`)

	for _, t := range tools {
		sb.WriteString(fmt.Sprintf("- **%s**: %s\n", t.Name(), t.Description()))
	}

	sb.WriteString(`
**Important**: MCP tools (named with "mcp__" prefix) are external services. Use them when you need capabilities beyond shell commands, such as database queries, file system operations, or API integrations.
`)

	return sb.String()
}

func buildToolSchemas(tools []tool.Tool) []provider.ToolSchema {
	schemas := make([]provider.ToolSchema, len(tools))
	for i, t := range tools {
		schemas[i] = provider.ToolSchema{
			Name:        t.Name(),
			Description: t.Description(),
			Parameters:  t.Schema().ToMap(),
		}
	}
	return schemas
}

// buildReviewPrompt creates a prompt for the L3 review step.
// It asks the LLM to evaluate its own work before presenting the final answer.
func buildReviewPrompt(originalInput string, finalAnswer string) string {
	return fmt.Sprintf(`You have completed the task. Before presenting your final answer, evaluate your work:

**Original Request**: %s

**Your Answer**: %s

Please evaluate:
1. Does the answer fully address the original request? (completeness)
2. Is the answer correct? (accuracy)
3. Is the solution efficient and clean? (quality)

Give a quality score from 1-10 and explain your reasoning briefly.
If the score is below 7, identify what needs to be fixed and fix it now.
If the score is 7 or above, confirm the answer is ready.`, originalInput, finalAnswer)
}
