# claw

A minimal AI coding agent that runs in your terminal. It reads, writes, edits files, and executes shell commands — all driven by a large language model.

一个极简的 AI 编程助手，在终端中运行。可以读取、写入、编辑文件，执行 shell 命令，全部由大模型驱动。

---

## Features / 功能

- **Terminal CLI** — readline-powered prompt with history, arrow keys, backspace
- **Progress spinner** — braille animation during thinking and tool execution, no verbose noise
- **4 built-in tools** — `read_file`, `write_file`, `edit_file` (fuzzy match), `bash`
- **Background processes** — bash supports `background: true` for dev servers and daemons; output captured to log files; auto cleanup on exit
- **DeepSeek API** — reasoning chain support (thinking mode), adaptive to model context window
- **Session management** — multi-turn conversation with working memory and thread-safe history
- **Dynamic system prompt** — auto-assembles core rules + AGENTS.md + Skills on each run
- **Skills system** — SKILL.md-based progressive loading, plaintext + AES-256-GCM encrypted dual mode
- **Plan mode** — PLAN.md / TODO.md state externalization for long-running tasks with checkpoint resume
- **Self-healing** — RecoveryManager injects fix hints when tool calls fail
- **Adaptive context compaction** — dual-budget working memory (message count + char limit) with API token-budget-driven compression
- **Safe sandbox** — all file operations confined to `workspace/` under the binary directory
- **Cross-platform** — macOS, Linux, Windows

---

## Quick Start / 快速开始

### 1. Configuration / 配置

Edit `config.json`:

```json
{
    "deepseek_api": "sk-your-api-key",
    "model": "deepseek-v4-pro",
    "max_context_tokens": 0,
    "skill_key": ""
}
```

| Field | Required | Description |
|-------|----------|-------------|
| `deepseek_api` | Yes | DeepSeek API key |
| `model` | No | Model name, defaults to `deepseek-v4-pro` (1M context) |
| `max_context_tokens` | No | Model max context window. 0 = use default (1,000,000 for DeepSeek V4 Pro) |
| `skill_key` | No | Base64-encoded 32-byte AES-256 key for encrypted skills (see below) |

### 2. Build / 编译

```bash
go build -o build/claw ./cmd/claw/
```

### 3. Run / 运行

```bash
./build/claw
```

Type `/quit` or `/exit` to leave. Ctrl+C also exits.

---

## Project Structure / 项目结构

```
base-ai-claw/
├── cmd/
│   ├── claw/main.go              # Entry point / 入口
│   └── encrypt-skill/main.go     # Skill encryption CLI tool / 技能加密工具
├── internal/
│   ├── cli/reporter.go           # CLI loop + spinner + readline
│   ├── config/config.go          # JSON config loader / 配置加载
│   ├── context/
│   │   ├── compactor.go          # Adaptive token-budget compaction / 自适应压缩
│   │   ├── composer.go           # Dynamic system prompt builder / 动态提示词组装
│   │   ├── crypto.go             # AES-256-GCM encrypt/decrypt for skills / 技能加解密
│   │   ├── recovery.go           # Self-healing hint injection / 自愈锦囊
│   │   ├── session.go            # Session, SessionManager, dual-budget working memory / 会话+双维度记忆
│   │   └── skill.go              # SKILL.md loader (plaintext + encrypted) / 技能加载
│   ├── engine/
│   │   ├── loop.go               # Agent main loop (Think → Act → Execute) / Agent 主循环
│   │   ├── reporter.go           # Reporter interface / 报告器接口
│   │   └── terminal_reporter.go  # Terminal output reporter / 终端输出器
│   ├── provider/
│   │   ├── interface.go          # LLM provider interface (with token usage) / 模型接口
│   │   └── deepseek.go           # DeepSeek adapter / DeepSeek 适配
│   ├── schema/message.go         # Message, TokenUsage, tool types / 消息与工具类型
│   └── tools/
│       ├── registry.go           # Tool registry / 工具注册中心
│       ├── bash.go               # Shell execution + background process support / 命令执行+后台进程
│       ├── bgmanager.go          # Background process lifecycle manager / 后台进程管理
│       ├── read_file.go          # Read file / 读文件
│       ├── write_file.go         # Write file / 写文件
│       └── edit_file.go          # Fuzzy string replace / 模糊匹配替换
├── workspace/
│   ├── AGENTS.md                 # Project-specific guidelines / 项目专属规范
│   └── .claw/
│       ├── skills/               # Plaintext skills / 明文技能
│       ├── skills-encrypted/     # Encrypted skills / 加密技能 (optional)
│       └── background/           # Background process logs / 后台进程日志
├── build/                        # Compiled binaries / 编译产物
├── config.json                   # Dev config / 开发时配置
├── go.mod
└── .gitignore
```

---

## Architecture / 架构

### High-Level Flow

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
│  Session                 │  Multi-turn conversation state
│  (internal/context)      │  Token tracking + thread-safe history
└──────────┬───────────────┘
           │
           ▼
┌──────────────────────────┐
│  Agent Engine            │  Loop: Think → Act → Execute → Repeat
│  (internal/engine)       │  + Dual-budget memory + Adaptive compaction + Recovery
└──────────┬───────────────┘
           │
     ┌─────┴─────────────┐
     ▼                   ▼
┌─────────┐         ┌──────────┐
│ DeepSeek│         │  Tools   │  read_file / write_file / edit_file
│  (API)  │         │ Registry │  bash (foreground + background)
└─────────┘         └──────────┘
```

### Context Management Pipeline / 上下文管理流水线

```
Session History (all messages)
    │
    ▼
GetWorkingMemory(limit=20, maxChars=50000)
    │  双维度滑动窗口：条数 + 字符数双重约束
    │  从后往前遍历，任一预算触顶即停
    │  去除前端孤儿 ToolResult
    │
    ▼
+ System Prompt (core + AGENTS.md + Skills)
    │
    ▼
Compactor.Compact(msgs, remainingBudget)
    │  remainingBudget = modelMaxTokens × 0.8 - session.TotalPromptTokens
    │  基于实时 API Token 消耗的自适应分级压缩：
    │    ratio > 0.5  → 轻度：掩码远期工具输出
    │    ratio 0.2-0.5 → 中度：掩码远期 + 近期掐头去尾
    │    ratio < 0.2  → 激进：全量掩码 + 近期强截断
    │
    ▼
Sent to LLM API
    │
    ▼
API Response → usage.prompt_tokens 回写 Session.TotalPromptTokens
    │
    ▼
Next turn: budget dynamically recalculated
```

### Agent Loop / Agent 循环

```
Phase 1: Thinking (no tools, reasoning only)
    → Phase 2: Action (with tools, may call tools in parallel)
        → Tool Execution (parallel goroutines)
            → Error? → RecoveryManager injects fix hints
                → Observation appended to session
                    → Repeat until no more tool calls
```

---

## Skills System / 技能系统

Skills are markdown files that teach the agent reusable behaviors. They are injected directly into the system prompt.

### Skill File Format / 技能文件格式

Each skill is a `SKILL.md` file with YAML frontmatter:

```markdown
---
name: my-skill
description: When the user asks to do X, you must use this skill.
---

# Step-by-step Guide

1. First, use `bash` to check the current state.
2. Then use `write_file` to create the output.
3. Always end with a summary in Chinese.
```

- `name` — skill identifier
- `description` — trigger condition (when the model should follow this skill)
- Body (after second `---`) — the actual instructions to follow

### Plaintext Skills / 明文技能

Place `SKILL.md` files under `workspace/.claw/skills/`. Any directory depth is supported — the loader recursively scans for files named `SKILL.md`.

```
workspace/.claw/skills/
├── git-workflow/
│   └── SKILL.md
├── code-review/
│   └── SKILL.md
└── category/
    └── subcategory/
        └── SKILL.md
```

No code changes needed. Just add the file and restart.

### Encrypted Skills / 加密技能

For sensitive skills you don't want others to read, use AES-256-GCM encryption.

**Step 1: Generate a key / 生成密钥**

```bash
openssl rand -base64 32
# Example output: 0EhD6oDs3MbqdD7BiFR2FdfQWASG4v4u1JNCKTqmUh4=
```

**Step 2: Add key to config / 配置密钥**

```json
{
    "deepseek_api": "sk-xxx",
    "model": "deepseek-v4-pro",
    "skill_key": "0EhD6oDs3MbqdD7BiFR2FdfQWASG4v4u1JNCKTqmUh4="
}
```

**Step 3: Encrypt a skill file / 加密技能文件**

```bash
# Using key from config.json:
go run ./cmd/encrypt-skill/ -in my-skill/SKILL.md -out my-skill.md.enc

# Or pass key directly:
go run ./cmd/encrypt-skill/ -in my-skill/SKILL.md -key "<base64-key>"
```

If `-out` is not specified, the tool writes to the same path with `.md.enc` extension.

**Step 4: Place encrypted file / 放入加密目录**

```
workspace/.claw/skills-encrypted/
├── secret-workflow.md.enc
└── proprietary-setup.md.enc
```

**Behavior / 行为说明**:

| `skill_key` config | Plaintext skills | Encrypted skills |
|---|---|---|
| Empty / not set | Loaded normally | Skipped (no error) |
| Valid key | Loaded normally | Decrypted and loaded |
| Wrong key | Loaded normally | Skipped with log warning |

- Decryption happens in memory only — the plaintext never touches disk
- Encrypted files use `.md.enc` extension
- Failed decryption logs a warning and skips that file; other skills work normally

---

## Background Processes / 后台进程

The bash tool supports starting long-running processes (dev servers, daemons) without blocking the agent loop.

### Usage (by the model)

| Action | Tool Call |
|---|---|
| Start dev server | `bash {command: "npm run dev", background: true}` |
| List background processes | `bash {bg_list: true}` |
| Check background logs | `bash {command: "tail -50 .claw/background/bg_xxx.log"}` |
| Stop background process | `bash {command: "kill <PID>"}` |

- Foreground commands keep the 30-second timeout
- Background process logs are written to `workspace/.claw/background/<id>.log`
- All background processes are automatically killed on exit
- If a foreground command times out, the tool hints the model to use `background: true`

---

## Plan Mode / 计划模式

When enabled, the agent externalizes its state into `PLAN.md` and `TODO.md` for long-running tasks:

- **STEP 1: Bootstrapping** — checks if `PLAN.md`/`TODO.md` exist; creates them for new tasks or resumes from checkpoint
- **STEP 2: Single-step execution** — completes one TODO item, then immediately marks it `[x]` before moving on
- **STEP 3: Self-rescue** — re-reads `TODO.md` if lost or encountering errors

Enable via `planMode=true` in engine constructor.

---

## Self-Healing / 自愈

When a tool call fails (e.g., `edit_file` with wrong `old_text`), the `RecoveryManager` injects fix hints into the error message sent back to the model, guiding it to re-read files, check exact content, and retry with corrected parameters.

---

## Requirements / 依赖

- Go 1.21+
- DeepSeek API key

## License

MIT
