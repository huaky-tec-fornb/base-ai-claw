# claw

A minimal AI coding agent that runs in your terminal. It reads, writes, edits files, and executes shell commands — all driven by a large language model.

一个极简的 AI 编程助手，在终端中运行。可以读取、写入、编辑文件，执行 shell 命令，全部由大模型驱动。

---

## Features / 功能

- **Terminal CLI / 终端交互** — readline-powered prompt with history, arrow keys, backspace / 支持历史记录、方向键、退格的交互式命令行
- **Progress spinner / 进度动画** — braille animation during thinking and tool execution, no verbose noise / 思考和工具执行时显示 braille 旋转动画，无冗余输出
- **4 built-in tools / 内置工具** — `read_file`, `write_file`, `edit_file` (fuzzy match), `bash`
- **Background processes / 后台进程** — bash supports `background: true` for dev servers and daemons; output captured to log files; auto cleanup on exit / bash 支持后台模式启动开发服务器等常驻进程，日志自动捕获，退出自动清理
- **DeepSeek API** — reasoning chain support (thinking mode), adaptive to model context window / 推理链支持，自适应模型上下文窗口
- **Session management / 会话管理** — multi-turn conversation with working memory and thread-safe history / 多轮对话与工作记忆，线程安全
- **Dynamic system prompt / 动态提示词** — auto-assembles core rules + AGENTS.md + Skills on each run / 每轮自动组装核心规则 + 项目规范 + 技能
- **Skills system / 技能系统** — SKILL.md-based progressive loading, plaintext + AES-256-GCM encrypted dual mode / 基于 SKILL.md 的技能加载，支持明文和加密双模式
- **Plan mode / 计划模式** — PLAN.md / TODO.md state externalization for long-running tasks with checkpoint resume / 长任务状态外部化，支持断点续传
- **Self-healing / 自愈** — RecoveryManager injects fix hints when tool calls fail / 工具调用失败时自动注入修复提示
- **Adaptive context compaction / 自适应压缩** — dual-budget working memory (message count + char limit) with API token-budget-driven compression / 双维度工作记忆 + 基于实时 Token 消耗的自适应压缩
- **Safe sandbox / 沙箱安全** — all file operations confined to `workspace/` under the binary directory / 所有文件操作限制在二进制目录下的 workspace/ 中
- **Cross-platform / 跨平台** — macOS, Linux, Windows

---

## Quick Start / 快速开始

### 1. Configuration / 配置

Edit `config.json` / 编辑 `config.json`:

```json
{
    "deepseek_api": "sk-your-api-key",
    "model": "deepseek-v4-pro",
    "max_context_tokens": 0,
    "skill_key": ""
}
```

| Field / 字段 | Required / 必填 | Description / 说明 |
|---|---|---|
| `deepseek_api` | Yes / 是 | DeepSeek API key / API 密钥 |
| `model` | No / 否 | Model name, defaults to `deepseek-v4-pro` (1M context) / 模型名，默认 deepseek-v4-pro（1M 上下文） |
| `max_context_tokens` | No / 否 | Model max context window. 0 = use default (1,000,000) / 模型最大上下文窗口，0 则用默认值 |
| `skill_key` | No / 否 | Base64-encoded 32-byte AES-256 key for encrypted skills / 加密技能的 AES-256 密钥（base64 编码），详见下文 |

### 2. Build / 编译

```bash
go build -o build/claw ./cmd/claw/
```

### 3. Run / 运行

```bash
./build/claw
```

Type `/quit` or `/exit` to leave. Ctrl+C also exits. / 输入 `/quit` 或 `/exit` 退出，Ctrl+C 也可退出。

---

## Project Structure / 项目结构

```
base-ai-claw/
├── cmd/
│   ├── claw/main.go              # Entry point / 入口
│   └── encrypt-skill/main.go     # Skill encryption CLI tool / 技能加密工具
├── internal/
│   ├── cli/reporter.go           # CLI loop + spinner + readline / 交互循环
│   ├── config/config.go          # JSON config loader / 配置加载
│   ├── context/
│   │   ├── compactor.go          # Adaptive token-budget compaction / 自适应压缩
│   │   ├── composer.go           # Dynamic system prompt builder / 动态提示词组装
│   │   ├── crypto.go             # AES-256-GCM encrypt/decrypt for skills / 技能加解密
│   │   ├── recovery.go           # Self-healing hint injection / 自愈锦囊
│   │   ├── session.go            # Session, SessionManager, dual-budget memory / 会话+双维度记忆
│   │   └── skill.go              # SKILL.md loader (plaintext + encrypted) / 技能加载
│   ├── engine/
│   │   ├── loop.go               # Agent main loop (Think → Act → Execute) / Agent 主循环
│   │   ├── reporter.go           # Reporter interface / 报告器接口
│   │   └── terminal_reporter.go  # Terminal output reporter / 终端输出器
│   ├── provider/
│   │   ├── interface.go          # LLM provider interface (with token usage) / 模型接口
│   │   └── deepseek.go           # DeepSeek adapter / DeepSeek 适配器
│   ├── schema/message.go         # Message, TokenUsage, tool types / 消息与工具类型
│   └── tools/
│       ├── registry.go           # Tool registry / 工具注册中心
│       ├── bash.go               # Shell execution + background process / 命令执行+后台进程
│       ├── bgmanager.go          # Background process lifecycle manager / 后台进程管理
│       ├── read_file.go          # Read file / 读文件
│       ├── write_file.go         # Write file / 写文件
│       └── edit_file.go          # Fuzzy string replace / 模糊匹配替换
├── workspace/
│   ├── AGENTS.md                 # Project-specific guidelines / 项目专属规范
│   └── .claw/
│       ├── skills/               # Plaintext skills / 明文技能
│       ├── skills-encrypted/     # Encrypted skills (optional) / 加密技能（可选）
│       └── background/           # Background process logs / 后台进程日志
├── build/                        # Compiled binaries / 编译产物
├── config.json                   # Dev config / 开发时配置
├── go.mod
└── .gitignore
```

---

## Architecture / 架构

### High-Level Flow / 整体流程

```
用户输入 (readline: 方向键, 历史记录, 退格)
    │
    ▼
┌──────────────────────────┐
│  CLI Reporter            │  工作时显示旋转动画
│  (internal/cli)          │  仅展示模型最终回复
└──────────┬───────────────┘
           │
           ▼
┌──────────────────────────┐
│  Session                 │  多轮对话状态
│  (internal/context)      │  Token 追踪 + 线程安全历史
└──────────┬───────────────┘
           │
           ▼
┌──────────────────────────┐
│  Agent Engine            │  循环: 思考 → 行动 → 执行 → 重复
│  (internal/engine)       │  + 双维度记忆 + 自适应压缩 + 自愈
└──────────┬───────────────┘
           │
     ┌─────┴─────────────┐
     ▼                   ▼
┌─────────┐         ┌──────────┐
│ DeepSeek│         │  Tools   │  read_file / write_file / edit_file
│  (API)  │         │ Registry │  bash (前台 + 后台)
└─────────┘         └──────────┘
```

### Context Management Pipeline / 上下文管理流水线

```
Session History (全部历史消息)
    │
    ▼
GetWorkingMemory(limit=20, maxChars=50000)
    │  双维度滑动窗口：条数 + 字符数双重约束
    │  从后往前遍历，任一预算触顶即停
    │  去除前端孤儿 ToolResult
    │
    ▼
+ System Prompt (核心身份 + AGENTS.md + Skills)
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
发送至 LLM API
    │
    ▼
API Response → usage.prompt_tokens 回写 Session.TotalPromptTokens
    │
    ▼
下一轮: 预算动态重算
```

### Agent Loop / Agent 循环

```
Phase 1: Thinking (无工具, 纯推理)
    → Phase 2: Action (带上工具, 支持并行调用)
        → Tool Execution (并行 goroutine 执行)
            → 出错? → RecoveryManager 注入修复提示
                → Observation 追加到 Session
                    → 循环直到无工具调用
```

---

## Skills System / 技能系统

技能是教 Agent 可复用行为的 Markdown 文件，直接注入 system prompt。Skills are markdown files that teach the agent reusable behaviors, injected directly into the system prompt.

### Skill File Format / 技能文件格式

每条技能是一个带 YAML frontmatter 的 `SKILL.md` 文件 / Each skill is a `SKILL.md` file with YAML frontmatter:

```markdown
---
name: my-skill
description: 当用户要求做某事时触发此技能 / When the user asks to do X, use this skill.
---

# 操作指南 / Step-by-step Guide

1. 先用 `bash` 检查当前状态 / First, use `bash` to check the current state.
2. 再用 `write_file` 创建输出 / Then use `write_file` to create the output.
3. 用中文总结 / Always end with a summary in Chinese.
```

- `name` — 技能标识 / skill identifier
- `description` — 触发条件，模型据此判断何时使用 / trigger condition
- Body（第二个 `---` 之后）— 具体执行指令 / the actual instructions

### Plaintext Skills / 明文技能

将 `SKILL.md` 放在 `workspace/.claw/skills/` 下，支持任意嵌套深度——加载器递归扫描所有名为 `SKILL.md` 的文件。Place `SKILL.md` files under `workspace/.claw/skills/`. Any directory depth is supported.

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

无需改代码，放文件重启即可。No code changes needed. Just add the file and restart.

### Encrypted Skills / 加密技能

对不想让别人看到的敏感技能，使用 AES-256-GCM 加密。For sensitive skills, use AES-256-GCM encryption.

**Step 1: Generate a key / 生成密钥**

```bash
openssl rand -base64 32
# 示例输出 / Example: 0EhD6oDs3MbqdD7BiFR2FdfQWASG4v4u1JNCKTqmUh4=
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
# 从 config.json 读取密钥 / Using key from config.json:
go run ./cmd/encrypt-skill/ -in my-skill/SKILL.md -out my-skill.md.enc

# 或直接传密钥 / Or pass key directly:
go run ./cmd/encrypt-skill/ -in my-skill/SKILL.md -key "<base64-key>"
```

未指定 `-out` 时默认输出到同路径加 `.md.enc` 后缀。If `-out` is omitted, writes to same path with `.md.enc` extension.

**Step 4: Place encrypted file / 放入加密目录**

```
workspace/.claw/skills-encrypted/
├── secret-workflow.md.enc
└── proprietary-setup.md.enc
```

**Behavior / 行为说明**:

| `skill_key` 配置 | 明文技能 / Plaintext | 加密技能 / Encrypted |
|---|---|---|
| 不配或为空 / Empty | 正常加载 | 跳过，无报错 |
| 正确密钥 / Valid key | 正常加载 | 解密后正常加载 |
| 错误密钥 / Wrong key | 正常加载 | 跳过，log warning |

- 解密仅在内存中进行，明文不落盘 / Decryption in memory only, never touches disk
- 加密文件使用 `.md.enc` 后缀 / Encrypted files use `.md.enc` extension
- 解密失败仅跳过该文件，其他技能不受影响 / Failed decryption skips that file only

---

## Background Processes / 后台进程

bash 工具支持启动长期运行进程（开发服务器、守护进程）而不阻塞 Agent 循环。The bash tool supports starting long-running processes without blocking the agent loop.

### Usage / 模型使用方式

| 操作 / Action | 工具调用 / Tool Call |
|---|---|
| 启动开发服务器 / Start dev server | `bash {command: "npm run dev", background: true}` |
| 列出后台进程 / List background | `bash {bg_list: true}` |
| 查看后台日志 / Check logs | `bash {command: "tail -50 .claw/background/bg_xxx.log"}` |
| 终止后台进程 / Stop process | `bash {command: "kill <PID>"}` |

- 前台命令保持 30 秒超时 / Foreground commands keep the 30s timeout
- 后台进程日志写入 `workspace/.claw/background/<id>.log` / Logs written to that path
- 所有后台进程在程序退出时自动清理 / All background processes auto-killed on exit
- 前台命令超时后，工具会提示模型使用 `background: true` / Timeout hints model to retry with background mode

---

## Plan Mode / 计划模式

开启后，Agent 将状态外部化到 `PLAN.md` 和 `TODO.md`，适合长任务。When enabled, the agent externalizes state for long-running tasks:

- **STEP 1: Bootstrapping / 启动嗅探** — 检查是否存在 PLAN/TODO；不存在则创建，存在则断点续传 / checks if PLAN/TODO exist; creates or resumes
- **STEP 2: Single-step execution / 单步执行** — 完成一个 TODO 项立即打 `[x]`，再做下一个 / completes one item, marks it done, then moves on
- **STEP 3: Self-rescue / 迷失自救** — 遇到报错或忘记进度时重新读取 TODO.md / re-reads TODO.md if lost or encountering errors

通过 `planMode=true` 开启。Enable via `planMode=true` in engine constructor.

---

## Self-Healing / 自愈

当工具调用失败（如 `edit_file` 的 old_text 不匹配），`RecoveryManager` 向返回给模型的错误消息中注入修复提示，引导模型重新读文件、核对内容、修正参数后重试。When a tool call fails, RecoveryManager injects fix hints into the error message, guiding the model to re-read files and retry.

---

## Requirements / 依赖

- Go 1.21+
- DeepSeek API key / DeepSeek API 密钥

## License

MIT
