package main

import (
	"base-ai-claw/internal/cli"
	"base-ai-claw/internal/config"
	"base-ai-claw/internal/engine"
	"base-ai-claw/internal/provider"
	"base-ai-claw/internal/tools"
	"encoding/base64"
	"log"
	"os"
	"path/filepath"
)

func main() {
	exe, err := os.Executable()
	if err != nil {
		log.Fatalf("获取可执行文件路径失败: %v", err)
	}
	exeDir := filepath.Dir(exe)

	// 配置和工作空间的基础目录：优先二进制所在目录，go run 时回退到当前目录
	baseDir := exeDir
	cfg, err := config.Load(filepath.Join(baseDir, "config.json"))
	if err != nil {
		baseDir, _ = os.Getwd()
		cfg, err = config.Load(filepath.Join(baseDir, "config.json"))
		if err != nil {
			log.Fatalf("加载配置失败: 在 %s 和 %s 下均未找到 config.json", exeDir, baseDir)
		}
	}

	workDir := filepath.Join(baseDir, "workspace")
	os.MkdirAll(workDir, 0755)

	// 初始化 .claw 目录结构
	clawDir := filepath.Join(workDir, "claw")
	os.MkdirAll(filepath.Join(clawDir, "skills"), 0755)
	os.MkdirAll(filepath.Join(clawDir, "skills-encrypted"), 0755)
	os.MkdirAll(filepath.Join(clawDir, "memory"), 0755)

	// 如果 AGENTS.md 不存在，创建默认模板
	agentsPath := filepath.Join(workDir, "AGENTS.md")
	if _, err := os.Stat(agentsPath); os.IsNotExist(err) {
		defaultAgents := `# AGENTS.md — 项目专属规范

在此文件中编写你的项目架构规范、编码约定和技术栈说明。
claw 会在每次对话时自动读取此文件，并将其注入 system prompt。

## 示例

- 项目使用 Go 1.21+，模块名为 base-ai-claw
- API 返回格式统一为 JSON: { "code": 0, "message": "ok", "data": ... }
- 所有错误提示使用中文
- 编辑文件前必须先 read_file 确认当前内容
`
		if err := os.WriteFile(agentsPath, []byte(defaultAgents), 0644); err != nil {
			log.Printf("警告: 创建默认 AGENTS.md 失败: %v", err)
		}
	}

	// 如果 USER.md 不存在，创建空模板
	userPath := filepath.Join(clawDir, "memory", "USER.md")
	if _, err := os.Stat(userPath); os.IsNotExist(err) {
		defaultUser := `---
name: 用户画像
description: 用户偏好、性格与习惯（永久加载，不受数量限制）
---

## 编程偏好
（由模型在对话中自动更新）

## 沟通风格
（由模型在对话中自动更新）

## 其他习惯
（由模型在对话中自动更新）
`
		if err := os.WriteFile(userPath, []byte(defaultUser), 0644); err != nil {
			log.Printf("警告: 创建默认 USER.md 失败: %v", err)
		}
	}

	llmProvider := provider.NewDeepSeekProvider(cfg.DeepSeekAPI, cfg.Model)
	registry := tools.NewRegistry()

	bgManager := tools.NewBackgroundManager(filepath.Join(workDir, "claw", "background"))
	defer bgManager.KillAll()

	registry.Register(tools.NewReadFileTool(workDir))
	registry.Register(tools.NewWriteFileTool(workDir))
	registry.Register(tools.NewBashTool(workDir, bgManager))
	registry.Register(tools.NewEditFileTool(workDir))

	var skillKeyBytes []byte
	if cfg.SkillKey != "" {
		skillKeyBytes, err = base64.StdEncoding.DecodeString(cfg.SkillKey)
		if err != nil {
			log.Printf("警告: skill_key base64 解码失败，加密技能将被跳过: %v", err)
			skillKeyBytes = nil
		}
	}

	eng := engine.NewAgentEngine(llmProvider, registry, false, false, skillKeyBytes, cfg.MaxContextTokens)
	cli.RunCLI(eng, workDir)
}
