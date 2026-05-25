# claw

A minimal AI coding agent that runs in your terminal. It reads, writes, edits files, and executes shell commands — all driven by a large language model.

一个极简的 AI 编程助手，在终端中运行。可以读取、写入、编辑文件，执行 shell 命令，全部由大模型驱动。

---

## Features / 功能

- **Interactive REPL / 交互式终端** — arrow keys, history search, and native bracketed paste via ergochat/readline / 方向键、历史搜索、原生粘贴支持
- **Progress spinner / 进度动画** — braille animation during thinking and tool execution / 思考和工具执行时 braile 旋转动画
- **Turn separators / 轮次分割线** — each response ends with a labelled turn separator / 每次回复末尾显示轮次分割线
- **4 built-in tools / 内置工具** — `read_file`, `write_file`, `edit_file` (fuzzy match), `bash`
- **Background processes / 后台进程** — `background: true` for dev servers, output captured to log files, auto cleanup / 后台模式启动开发服务器，日志自动捕获
- **DeepSeek V4 Pro** — 1M context window, thinking mode, adaptive token tracking / 1M 上下文，推理链支持，Token 消耗追踪
- **Persistent memory / 持久化记忆** — rotating memory files (recent 10) + permanent USER.md profile / 旋转记忆 + 永久用户画像
- **Auto memory maintenance / 自动记忆维护** — plain-text auto-conversion to frontmatter, 5-step lifecycle protocol / 纯文本自动转换，5步生命周期协议
- **Dynamic system prompt / 动态提示词** — core + AGENTS.md + USER.md + Skills + memory on each run / 每轮自动组装五层提示词
- **Skills system / 技能系统** — SKILL.md-based, plaintext + AES-256-GCM encrypted dual mode / 明文+加密双模式
- **Plan mode / 计划模式** — PLAN.md + TODO.md state externalization with checkpoint resume / 状态外部化，断点续传
- **Self-healing / 自愈** — RecoveryManager injects fix hints on tool failures / 工具失败自动注入修复提示
- **Dead-loop prevention / 死循环防护** — ReminderInjector detects repeated failures and injects intervention nudges / 连续失败≥3次自动注入打断指令
- **Adaptive compaction / 自适应压缩** — dual-budget working memory + real token-budget-driven compression / 双维度工作记忆 + 实时 Token 自适应压缩
- **Safe sandbox / 沙箱安全** — all file operations confined to `workspace/` / 文件操作限制在 workspace 内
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
| `model` | No / 否 | Model name, defaults to `deepseek-v4-pro` (1M context) / 模型名，默认 deepseek-v4-pro |
| `max_context_tokens` | No / 否 | Model max context window. 0 = use default (1,000,000) / 模型最大上下文窗口，0 则用默认值 |
| `skill_key` | No / 否 | Base64-encoded 32-byte AES-256 key for encrypted skills / 加密技能的 AES-256 密钥，详见下文 |

### 2. Build / 编译

```bash
go build -o build/claw ./cmd/claw/
```

### 3. Run / 运行

```bash
./build/claw
```

Type `/quit` or `/exit` to leave. Ctrl+C also exits. / 输入 `/quit` 或 `/exit` 退出，Ctrl+C 也可退出。

On first run, claw auto-creates: / 首次运行自动创建:

```
workspace/
├── AGENTS.md              ← 项目规范模板（Project guidelines template）
├── USER.md                ← 用户画像模板（User profile template）
└── claw/
    ├── skills/            ← 明文技能目录
    ├── skills-encrypted/  ← 加密技能目录
    ├── memory/            ← 旋转记忆目录
    └── background/        ← 后台进程日志
```

---

## Project Structure / 项目结构

```
base-ai-claw/
├── cmd/
│   ├── claw/main.go              # Entry point / 入口
│   └── encrypt-skill/main.go     # Skill encryption CLI / 加密工具
├── internal/
│   ├── cli/reporter.go           # CLI loop + spinner + readline / 交互循环
│   ├── config/config.go          # JSON config loader / 配置加载
│   ├── context/
│   │   ├── compactor.go          # Adaptive token-budget compaction / 自适应压缩
│   │   ├── composer.go           # Dynamic system prompt builder / 动态提示词组装
│   │   ├── crypto.go             # AES-256-GCM encrypt/decrypt / 技能加解密
│   │   ├── recovery.go           # Self-healing hint injection / 自愈锦囊
│   │   ├── session.go            # Session + dual-budget working memory / 会话+双维度记忆
│   │   └── skill.go              # SKILL.md + memory loader / 技能+记忆加载
│   ├── engine/
│   │   ├── loop.go               # Think → Act → Execute loop / Agent 主循环
│   │   ├── reminder.go           # Dead-loop detection & intervention / 死循环检测与打断
│   │   ├── reporter.go           # Reporter interface / 报告器接口
│   │   └── terminal_reporter.go  # Terminal output reporter / 终端输出器
│   ├── provider/
│   │   ├── interface.go          # LLM provider (with token usage) / 模型接口
│   │   └── deepseek.go           # DeepSeek adapter / DeepSeek 适配
│   ├── schema/message.go         # Message, TokenUsage, tool types / 消息与工具类型
│   └── tools/
│       ├── bash.go               # Shell execution + background mode / 命令执行+后台
│       ├── bgmanager.go          # Background process lifecycle / 后台进程管理
│       ├── shell_unix.go         # Unix shell helper (bash -c) / Unix 平台
│       ├── shell_windows.go      # Windows shell helper (cmd /c) / Windows 平台
│       ├── registry.go           # Tool registry / 工具注册中心
│       ├── read_file.go          # Read file / 读文件
│       ├── write_file.go         # Write file / 写文件
│       └── edit_file.go          # Fuzzy string replace / 模糊匹配替换
├── build/                        # Compiled binaries (4 platforms) / 四端编译产物
├── config.json                   # Dev config / 开发时配置
├── go.mod
└── .gitignore
```

---

## Architecture / 架构

### System Prompt Assembly / 提示词组装

```
composer.Build()
  ├── 核心身份 (Core Identity)
  ├── AGENTS.md (项目规范，人维护)
  ├── USER.md   (用户画像，模型维护)
  ├── Skills    (claw/skills/，全部加载)
  ├── Memory    (claw/memory/，最近10条摘要)
  └── 文件管理约定 (File management rules)
```

### Agent Loop / Agent 循环

```
用户输入 → Session 累积
    ↓
GetWorkingMemory(20, 50000)   ← 双维度滑动窗口
    ↓
+ System Prompt
    ↓
Compactor.Compact(budget)     ← 实时 Token 预算驱动
    ↓
Phase 1: Thinking (无工具，纯推理)
    ↓
Phase 2: Action (带工具，并行执行)
    ↓
工具结果 → Session → ReminderInjector 死循环检测
    ↓
无干预 / 注入打断消息 → 循环直到无工具调用
    ↓
API usage.prompt_tokens → 回写 Session → 下轮预算重算
```

### File Management / 文件管理约定

| File | Who maintains / 维护者 | Model behavior / 模型行为 |
|---|---|---|
| `AGENTS.md` | User / 用户 | Read-only / 只读 |
| `USER.md` | Model / 模型 | Free update / 自由更新 |
| `claw/skills/` | User + Model | Create on demand / 按需创建 |
| `claw/memory/` | Model / 模型 | 5-step lifecycle / 五步生命周期 |

---

## Memory System / 记忆系统

claw 持久化记忆分为两层 / Two-tier memory:

### Permanent Profile / 永久画像 — USER.md

位于 `workspace/USER.md`，与 AGENTS.md 同级，全文注入 system prompt，不受数量限制。记录用户偏好、性格、习惯。模型在对话中自由更新。

Located at `workspace/USER.md`, injected in full into every prompt. Stores user preferences, personality, and habits.

### Rotating Memory / 旋转记忆 — claw/memory/

位于 `claw/memory/`，YAML frontmatter 格式的 `.md` 文件。启动时按修改时间排序，取最近 10 条的 `description` 摘要注入 prompt。正文保留在磁盘，模型通过 `read_file` 按需查阅。

Located in `claw/memory/`, `.md` files with YAML frontmatter. Top 10 by mtime, summaries only in prompt.

**Memory File Format / 记忆文件格式**:

```markdown
---
name: 记忆名称
description: 一句话摘要（≤80字，注入 prompt）
---
正文详情（≤800字，按需查阅）
```

**5-step Lifecycle / 五步生命周期**:

| Step | Action |
|---|---|
| SCAN | `bash ls claw/memory/` 扫描已有文件 |
| DECIDE | 新建 / 合并 / 跳过 |
| MERGE | 先读后改，追加标注日期，矛盾标记 [待确认] |
| RECONCILE | 用户澄清后，删除伪证，合并确认 |
| NAMING | `memory-<中文>-<english>.md` |

**Auto-conversion / 自动转换**: 纯文本（无 frontmatter）的记忆文件在加载时自动包裹为标准格式。

---

## Skills System / 技能系统

### Skill File Format / 技能文件格式

```markdown
---
name: my-skill
description: 当用户要求做某事时触发此技能
---

# 操作指南
1. 先用 `bash` 检查当前状态
2. 再用 `write_file` 创建输出
```

Place `SKILL.md` files under `workspace/claw/skills/`, any depth supported.

### Encrypted Skills / 加密技能

```bash
# 生成密钥
openssl rand -base64 32

# 加密
go run ./cmd/encrypt-skill/ -in SKILL.md -out secret.md.enc

# 放入加密目录
cp secret.md.enc workspace/claw/skills-encrypted/
```

| `skill_key` | Plaintext | Encrypted |
|---|---|---|
| Empty | Loaded | Skipped |
| Valid | Loaded | Decrypted |
| Wrong | Loaded | Skipped (warning) |

---

## Background Processes / 后台进程

| Action / 操作 | Tool Call / 工具调用 |
|---|---|
| Start dev server / 启动服务 | `bash {command: "npm run dev", background: true}` |
| List processes / 列出进程 | `bash {bg_list: true}` |
| Check logs / 查看日志 | `bash {command: "tail -50 claw/background/bg_xxx.log"}` |
| Stop / 终止 | `bash {command: "kill <PID>"}` |

---

## Plan Mode / 计划模式

Enable via `planMode=true`. Agent externalizes state into `PLAN.md` + `TODO.md` with checkpoint resume.

通过 `planMode=true` 开启。Agent 将任务状态外部化到 `PLAN.md` + `TODO.md`，支持断点续传。

---

## Self-Healing / 自愈

工具调用失败时，RecoveryManager 向错误消息注入修复提示，引导模型重新读文件、核对内容、重试。

---

## Dead-Loop Prevention / 死循环防护

模型有时会陷入"执念"——同一个工具调用反复失败，却不断用相同参数重试。ReminderInjector 在每个 Agent 循环末尾检测这种模式并强力打断。

The model sometimes gets fixated — retrying the same failing tool call with identical arguments. ReminderInjector detects this pattern after each agent loop and forcefully intervenes.

### How it works / 工作原理

```
工具执行 → normalizeArgs (JSON 标准化 + 路径归一化)
    ↓
generateFingerprint (MD5 hash of toolName + normalizedArgs)
    ↓
成功 → 清除该指纹计数，放行
失败 → 累加计数
    ↓
连续失败 ≥ 3 次 → 注入强制 User 消息到 Session 末尾
```

**Arguments normalization / 参数标准化**: JSON keys sorted, path fields normalized to absolute, string fields trimmed. This ensures `read_file("workspace/foo")` and `read_file("/Users/x/workspace/foo")` produce the same fingerprint.

**Intervention message / 干预消息**: 一条严厉的 SYSTEM REMINDER 警告，告知模型已连续失败 N 次，要求立即改变策略或向用户求助。

**Map protection / 内存保护**: 指纹 map 超过 100 条时自动重置，防止长会话内存膨胀。

### When it triggers / 触发条件

| Condition / 条件 | Action / 行为 |
|---|---|
| Tool succeeds / 工具成功 | Reset fingerprint counter / 重置该指纹计数 |
| Failure 1-2 / 第1-2次失败 | Count, no intervention / 仅计数，不干预 |
| Failure ≥3 with same fingerprint / 同一指纹≥3次失败 | Inject interruption nudge / 注入打断提示 |
| Map > 100 entries / 超过100条 | Full reset / 全量重置 |

---

## Requirements / 依赖

- Go 1.21+
- DeepSeek API key / DeepSeek API 密钥

## License

MIT
