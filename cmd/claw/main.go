// cmd/claw/main.go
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

	// 挂载极简工具集
	registry.Register(tools.NewReadFileTool(workDir))
	registry.Register(tools.NewWriteFileTool(workDir))
	registry.Register(tools.NewBashTool(workDir))

	// 实例化核心引擎，关闭慢思考阶段，享受 YOLO 急速模式
	eng := engine.NewAgentEngine(llmProvider, registry, workDir, false)

	// 发起一个需要连贯物理动作的任务
	//prompt := `
	//请帮我执行以下操作：
	//1. 用 bash 查看一下我当前电脑的 Go 版本。
	//2. 帮我写一个简单的 test.go 文件，输出 "test 你好，我是ai私人助理!"。
	//3. 用 bash 编译并运行这个 go 文件，确认它能正常工作。
	//`
	prompt := `
	查看一下当前路径下有没有test.go文件和test_binary二进制文件，如果存在，先把他们删除
	`

	err := eng.Run(context.Background(), prompt)
	if err != nil {
		log.Fatalf("引擎运行崩溃: %v", err)
	}
}
