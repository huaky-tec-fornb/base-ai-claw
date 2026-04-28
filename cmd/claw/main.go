package main

import (
	"context"
	"log"
	"os"

	"base-ai-claw/internal/engine"
	"base-ai-claw/internal/provider"
	"base-ai-claw/internal/tools"
)

func main() {
	if os.Getenv("DEEP-SEEK-API") == "" {
		log.Fatal("请先导出环境变量")
	}

	workDir, _ := os.Getwd()

	llmProvider := provider.NewZhipuOpenAIProvider("deepseek-v4-flash")

	registry := tools.NewRegistry()

	readFileTool := tools.NewReadFileTool(workDir)
	registry.Register(readFileTool)

	eng := engine.NewAgentEngine(llmProvider, registry, workDir, false)

	prompt := "请调用工具读取一下当前工作区目录下lsn.txt文件的内容，并用一句话向我总结它说了什么。"

	err := eng.Run(context.Background(), prompt)
	if err != nil {
		log.Fatalf("引擎运行崩溃: %v", err)
	}
}
