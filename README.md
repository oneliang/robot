# Robot

自我进化 AI Agent — 能自己造工具的 Agent。

传统 Agent 是"先装工具再干活"，Robot 是"需要工具时自己造"。它只有一个种子工具 `shell`，通过 shell 写 YAML 工具定义，下一轮 ReAct 循环即可使用新工具。有用的工具可以提升为永久工具，跨工作空间复用。

## 快速开始

```bash
# 编译（推荐使用 make build，避免在根目录产生二进制文件）
make build

# 运行（首次运行自动创建 ~/.robot/config.yaml）
make run          # 或 ./bin/robot
```

**注意**: 请勿直接使用 `go build`，这会在项目根目录产生二进制文件。始终使用 `make build` 以确保构建产物统一输出到 `bin/` 目录。

## 配置

配置文件 `~/.robot/config.yaml`（首次运行自动创建模板）：

```yaml
provider: openai          # openai | ollama | anthropic
base_url: https://api.openai.com/v1
model: gpt-4o
api_key: sk-xxx
```

**配置优先级**（高→低）：

| 来源 | 说明 |
|---|---|
| 环境变量 | `ROBOT_PROVIDER`, `ROBOT_BASE_URL`, `ROBOT_MODEL`, `ROBOT_API_KEY` |
| 工作空间配置 | `<cwd>/.robot/config.yaml` |
| 全局配置 | `~/.robot/config.yaml` |
| 默认值 | provider=openai, model=gpt-4o |

**环境变量示例**：
```bash
export ROBOT_BASE_URL=https://your-api-endpoint/v1
export ROBOT_API_KEY=sk-xxx
export ROBOT_PROVIDER=openai
./robot
```

工作目录始终为运行 `robot` 的当前目录，临时工具存放在 `<cwd>/.robot/tools/`。

## 工具系统

Robot 的核心能力：LLM 在 ReAct 循环中自主创建工具。

### 工具定义格式（YAML）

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
  - name: directory
    type: string
    default: "."
    description: "搜索目录"
```

### 工具生命周期

1. **临时工具**：写入 `<workspace>/.robot/tools/*.yaml`，仅当前工作空间可用
2. **永久工具**：写入 `~/.robot/tools/*.yaml`，跨工作空间可用
3. **工具提升**：临时 → 永久（LLM 通过 `cp` 命令实现）
4. **同名覆盖**：临时工具覆盖同名永久工具

### Shell 沙箱

唯一的种子工具 `shell` 有安全限制：
- 危险命令黑名单：`rm -rf /`, `dd if=`, `mkfs`, fork bomb 等
- 路径约束：工作目录限制在 workspace 内
- 超时：默认 60 秒

## 架构

```
cmd/robot/          CLI 入口：配置加载 + 事件渲染
internal/
├── engine/         ReAct 循环引擎
│   ├── engine.go   主循环：Think → Act → Observe → Repeat
│   ├── prompt.go   动态系统提示词（注入工具列表）
│   └── events.go   事件总线（pub/sub）
├── provider/       LLM Provider 层
│   ├── client.go   统一接口 + Message Blocks
│   ├── retry.go    指数退避重试装饰器
│   ├── logging.go  日志装饰器
│   ├── openai/     OpenAI 兼容 API
│   ├── ollama/     Ollama 本地模型
│   └── anthropic/  Anthropic Claude
└── tool/           工具系统
    ├── tool.go     Tool 接口
    ├── shell.go    种子工具（沙箱化 shell）
    ├── definition.go   YAML 工具定义解析
    ├── registry.go 工具注册表（热加载）
    └── workspace.go 临时/永久目录管理
```

**关键设计**：
- **Message Blocks**：应用层统一使用 `ContentBlock`（TextBlock/ThinkingBlock/ToolUseBlock/ToolResultBlock），各 Provider 负责转为 API 格式
- **流式优先**：默认使用 Stream API，工具调用增量在 Provider 内部累积，流结束后一次性输出
- **装饰器链**：Logging(Retry(Provider))

## 测试

```bash
make test            # 运行所有测试
make test-v          # 详细输出
make test-coverage   # 带覆盖率报告（生成 coverage.html）
make vet             # go vet 静态检查
```

## 常用命令

```bash
make build           # 编译到 bin/robot（推荐，避免根目录产生二进制文件）
make run             # 编译并运行
make fmt             # 格式化代码
make lint            # 代码检查（需安装 golangci-lint）
make clean           # 清理构建产物
make help            # 查看所有可用命令
```

## 支持的 Provider

| Provider | 默认模型 | 默认 Base URL |
|---|---|---|
| OpenAI | gpt-4o | https://api.openai.com/v1 |
| Ollama | qwen3:8b | http://localhost:11434 |
| Anthropic | claude-sonnet-4-20250514 | https://api.anthropic.com |
