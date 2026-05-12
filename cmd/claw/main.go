package main

import (
	"base-ai-claw/internal/cli"
	"base-ai-claw/internal/config"
	"base-ai-claw/internal/engine"
	"base-ai-claw/internal/provider"
	"base-ai-claw/internal/tools"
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

	cfg, err := config.Load(filepath.Join(exeDir, "config.json"))
	if err != nil {
		log.Fatalf("加载配置失败: %v", err)
	}

	cwd, _ := os.Getwd()
	workDir := filepath.Join(cwd, "工作空间")
	os.MkdirAll(workDir, 0755)

	llmProvider := provider.NewZhipuOpenAIProvider(cfg.DeepSeekAPI, cfg.Model)
	registry := tools.NewRegistry()

	registry.Register(tools.NewReadFileTool(workDir))
	registry.Register(tools.NewWriteFileTool(workDir))
	registry.Register(tools.NewBashTool(workDir))
	registry.Register(tools.NewEditFileTool(workDir))

	eng := engine.NewAgentEngine(llmProvider, registry, workDir, false)
	cli.RunCLI(eng)
}
