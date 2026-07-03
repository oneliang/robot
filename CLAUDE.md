# CLAUDE.md

This file provides guidance to Claude Code (claude.ai/code) when working with code in this repository.

## Build & Development Commands

**IMPORTANT**: Always use `make build` to compile. Do NOT use `go build` directly — it creates binaries in the project root instead of `bin/`.

```bash
# Build (outputs to bin/robot)
make build

# Run
make run

# Test all
make test

# Test single package
go test ./internal/tool

# Test with coverage (generates coverage.html)
make test-coverage

# Lint
make lint

# Format
make fmt

# Clean build artifacts
make clean
```

## Architecture Overview

Robot is a self-evolving AI agent that creates its own tools during the ReAct loop.

### Core Loop: ReAct Engine (`internal/engine/`)

The engine implements a **Think → Act → Observe → Repeat** cycle:

1. **Think**: LLM receives system prompt + tool list + conversation history
2. **Act**: LLM can use tools (shell or YAML-defined dynamic tools)
3. **Observe**: Tool results are added to conversation history
4. **Repeat**: Loop continues until LLM provides final answer (no tool calls)
5. **Review**: After final answer, engine triggers a quality review step

**Key files**:
- [engine.go](internal/engine/engine.go): Main ReAct loop, step counter, tool execution
- [blocks.go](internal/engine/blocks.go): ContentBlock types (Text/Thinking/ToolUse/ToolResult)
- [prompt.go](internal/engine/prompt.go): Dynamic system prompt generation
- [events.go](internal/engine/events.go): Event bus for real-time UI updates

### Provider Abstraction (`internal/provider/`)

Unified LLM interface with **decorator pattern**:

```
LoggingDecorator → RetryDecorator → ActualClient
```

**Client interface** (`client.go`):
- `Complete()`: Single response
- `Stream()`: Real-time chunks (thinking, text, tool call deltas)

**ContentBlock system**: Application uses structured blocks (ThinkingBlock, TextBlock, ToolUseBlock, ToolResultBlock). Each provider converts these to their API format.

**Providers**:
- `openai/`: OpenAI-compatible APIs (default: gpt-4o)
- `anthropic/`: Claude models (default: claude-sonnet-4-20250514)
- `ollama/`: Local models (default: qwen3:8b)

### Tool System (`internal/tool/`)

**Seed tool**: `shell` (sandboxed)
- Executes shell commands within workspace directory
- Dangerous command blacklist: `rm -rf /`, `dd if=`, `mkfs`, fork bombs
- 60s timeout, path confinement

**Dynamic tools**: YAML-defined
- LLM creates tools by writing YAML to `.robot/tools/*.yaml`
- Hot-reload: Each ReAct step reloads tool registry
- Tool lifecycle:
  - **Temporary**: `<workspace>/.robot/tools/*.yaml` (workspace-specific)
  - **Permanent**: `~/.robot/tools/*.yaml` (cross-workspace)
  - **Override**: Temporary tools override permanent同名工具

**Tool definition format**:
```yaml
name: search_code
description: "搜索包含关键词的文件"
execute:
  type: shell
  command: "grep -rn '{{pattern}}' {{directory}}"
  timeout: 30s
parameters:
  - name: pattern
    type: string
    required: true
    description: "搜索关键词"
```

**Registry** (`registry.go`):
- `Load()`: Scans permanent + temporary directories + MCP tools
- `Reload()`: Hot-reload each ReAct step
- `Promote()`: Move temporary tool to permanent

### MCP Integration (`internal/mcp/`)

Robot supports **Model Context Protocol (MCP)** servers for external tool integration.

**Architecture**:
```
MCP Server (external) → Client (stdio/HTTP) → Manager → Registry → Engine
```

**Key files**:
- [client.go](internal/mcp/client.go): MCP client wrapper (stdio + HTTP/SSE transport)
- [manager.go](internal/mcp/manager.go): Server lifecycle management
- [mcptool.go](internal/mcp/mcptool.go): Tool adapter (implements Tool interface)
- [loader.go](internal/mcp/loader.go): Configuration loader
- [config.go](internal/mcp/config.go): Configuration types

**Configuration** (`~/.robot/mcp.json`):
```json
{
  "mcpServers": {
    "filesystem": {
      "command": "npx",
      "args": ["-y", "@modelcontextprotocol/server-filesystem", "/path/to/dir"],
      "timeout": "60s"
    },
    "fetch": {
      "type": "http",
      "url": "http://localhost:3000/sse",
      "headers": {"Authorization": "Bearer token"}
    }
  }
}
```

**Tool naming**: `mcp__{server}__{tool}` (e.g., `mcp__filesystem__read_file`)

**REPL commands**:
- `/mcp add <name> -- <command> [args...]`: Add and start server
- `/mcp list`: List configured servers
- `/mcp remove <name>`: Remove server
- `/mcp status [name]`: Show server status
- `/mcp reload`: Reload all servers

**Lifecycle**:
- Servers start on `Registry.Load()` (parallel initialization, 10s timeout per server)
- Tools registered alongside YAML tools (transparent to Engine)
- Graceful shutdown on SIGINT/SIGTERM (3s timeout per server)

### Configuration (`cmd/robot/config.go`)

**Priority** (high → low):
1. Environment variables: `ROBOT_PROVIDER`, `ROBOT_BASE_URL`, `ROBOT_MODEL`, `ROBOT_API_KEY`
2. Workspace config: `<cwd>/.robot/config.yaml`
3. Global config: `~/.robot/config.yaml`
4. Defaults: openai + gpt-4o

### Key Design Patterns

1. **Message Blocks**: Use `ContentBlock` interface for all message content. Never use raw strings in message content — wrap as `TextBlock`.

2. **Streaming First**: Default to `Stream()` API. Accumulate chunks internally, emit events in real-time.

3. **Decorator Chain**: Wrap providers with `NewLoggingClient(NewRetryClient(actualClient))`.

4. **Tool Hot-Reload**: Call `registry.Reload()` at each ReAct step to pick up newly created tools.

5. **Conversation Persistence**: Engine stores `messages []Message` after run completes. Can resume with `RunWithHistory()`.

## Testing

- Tests located alongside source files (`*_test.go`)
- Use standard Go testing patterns
- Mock providers for engine tests
- Shell tool tests verify sandbox restrictions

## Runtime Directories

- `~/.robot/config.yaml`: Configuration
- `~/.robot/mcp.json`: MCP server configuration
- `~/.robot/logs/robot.log`: Application logs
- `~/.robot/tools/*.yaml`: Permanent tools
- `<workspace>/.robot/tools/*.yaml`: Temporary tools
- `<workspace>/.robot/.conversation`: Conversation persistence
- `<workspace>/.robot/.history`: REPL command history

## Provider Registration

Providers are registered via **blank imports** in `cmd/robot/main.go`:

```go
import (
    _ "github.com/oneliang/robot/internal/provider/anthropic"
    _ "github.com/oneliang/robot/internal/provider/ollama"
    _ "github.com/oneliang/robot/internal/provider/openai"
)
```

Each provider's `init()` function registers itself in the global registry.