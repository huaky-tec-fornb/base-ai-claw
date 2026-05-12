# go-tiny-claw

A minimal AI coding agent that runs in your terminal. It reads, writes, edits files, and executes shell commands — all driven by a large language model.

一个极简的 AI 编程助手，在终端中运行。可以读取、写入、编辑文件，执行 shell 命令，全部由大模型驱动。

---

## Features / 功能

- **Terminal CLI** — readline-powered prompt with history, arrow keys, backspace
- **Progress spinner** — braille animation during thinking and tool execution, no verbose noise
- **4 built-in tools** — `read_file`, `write_file`, `edit_file` (fuzzy match), `bash`
- **DeepSeek API** — OpenAI-compatible, with reasoning chain support
- **Safe sandbox** — all file operations confined to `工作空间/` under the binary directory
- **30s command timeout** — prevents runaway processes
- **Minimal dependencies** — only `go-openai` + `liner` (readline) beyond the standard library
- **macOS double-click launch** — `.command` launcher opens Terminal automatically

---

## Quick Start / 快速开始

### 1. Configuration / 配置

Edit `config.json` and set your API key:

```json
{
    "deepseek_api": "sk-your-api-key",
    "model": "deepseek-v4-pro"
}
```

### 2. Build / 编译

```bash
go build -o build/claw ./cmd/claw/
```

### 3. Run / 运行

```bash
# Terminal / 终端
./build/claw

# macOS: double-click claw.command / 双击 claw.command
```

Type `/quit` or `/exit` to leave. Ctrl+C also exits.

---

## Project Structure / 项目结构

```
base-ai-claw/
├── cmd/claw/main.go              # Entry point / 入口
├── internal/
│   ├── cli/reporter.go           # CLI loop + spinner + readline
│   ├── config/config.go          # JSON config loader / 配置加载
│   ├── engine/
│   │   ├── loop.go               # Agent main loop / Agent 主循环
│   │   └── reporter.go           # Reporter interface / 报告器接口
│   ├── provider/
│   │   ├── interface.go          # LLM provider interface / 模型接口
│   │   └── openai.go             # DeepSeek adapter / DeepSeek 适配
│   ├── schema/message.go         # Message & tool types / 消息与工具类型
│   └── tools/
│       ├── registry.go           # Tool registry / 工具注册中心
│       ├── read_file.go          # Read file / 读文件
│       ├── write_file.go         # Write file / 写文件
│       ├── edit_file.go          # Fuzzy string replace / 模糊匹配替换
│       └── bash.go               # Shell command execution / 命令执行
├── build/
│   ├── claw                      # Compiled binary / 编译产物
│   ├── claw.command              # macOS launcher / macOS 启动脚本
│   └── config.json               # Runtime config / 运行时配置
├── config.json                   # Dev config / 开发时配置
├── go.mod
└── .gitignore
```

## Architecture / 架构

```
User Input (readline: arrow keys, history, backspace)
    │
    ▼
┌──────────────────────────┐
│  CLI Reporter            │  Spinner animation during work
│  (internal/cli)          │  Only shows final model response
└──────────┬───────────────┘
           │
           ▼
┌──────────────────────────┐
│  Agent Engine            │  Loop: Think → Act → Execute → Repeat
│  (internal/engine)       │  Until no more tool calls
└──────────┬───────────────┘
           │
     ┌─────┴─────┐
     ▼           ▼
┌─────────┐ ┌──────────┐
│ DeepSeek│ │  Tools   │  read_file / write_file
│  (API)  │ │ Registry │  edit_file / bash
└─────────┘ └──────────┘
```

## How It Works / 工作原理

1. You type a prompt at `> ` (with full readline support)
2. A spinner starts immediately — no verbose tool call noise
3. The engine sends your prompt to DeepSeek with available tool definitions
4. The model decides which tools to call (in parallel)
5. Tools execute locally in `工作空间/`, results go back to the model
6. Loop until the model responds with text only
7. Final response is displayed, spinner cleared, ready for next prompt

## Requirements / 依赖

- Go 1.26+
- DeepSeek API key

## License

MIT
