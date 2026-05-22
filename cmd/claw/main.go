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
	clawDir := filepath.Join(workDir, ".claw")
	os.MkdirAll(filepath.Join(clawDir, "skills"), 0755)
	os.MkdirAll(filepath.Join(clawDir, "skills-encrypted"), 0755)

	llmProvider := provider.NewDeepSeekProvider(cfg.DeepSeekAPI, cfg.Model)
	registry := tools.NewRegistry()

	bgManager := tools.NewBackgroundManager(filepath.Join(workDir, ".claw", "background"))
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
