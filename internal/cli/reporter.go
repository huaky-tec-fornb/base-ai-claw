package cli

import (
	"bufio"
	"context"
	"fmt"
	"log"
	"os"
	"strings"

	"base-ai-claw/internal/engine"
)

type CLIReporter struct{}

var _ engine.Reporter = (*CLIReporter)(nil)

func (r *CLIReporter) OnThinking(ctx context.Context) {
	fmt.Print("\n[Thinking] 模型正在慢思考...\n\n")
}

func (r *CLIReporter) OnToolCall(ctx context.Context, toolName string, args string) {
	fmt.Printf("\n--- 工具调用: %s ---\n参数: %s\n", toolName, args)
}

func (r *CLIReporter) OnToolResult(ctx context.Context, toolName string, result string, isError bool) {
	if isError {
		fmt.Printf("[错误] %s: %s\n", toolName, result)
	} else {
		fmt.Printf("[完成] %s: %s\n", toolName, result)
	}
}

func (r *CLIReporter) OnMessage(ctx context.Context, content string) {
	fmt.Printf("\n%s\n", content)
}

func RunCLI(eng *engine.AgentEngine) {
	reporter := &CLIReporter{}
	scanner := bufio.NewScanner(os.Stdin)

	fmt.Println("🚀 go-tiny-claw CLI 模式已启动，输入 /quit 退出")
	fmt.Println("工作区:", eng.WorkDir)
	fmt.Println()

	for {
		fmt.Print("> ")
		if !scanner.Scan() {
			break
		}

		input := strings.TrimSpace(scanner.Text())
		if input == "" {
			continue
		}
		if input == "/quit" || input == "/exit" {
			fmt.Println("再见！")
			return
		}

		err := eng.Run(context.Background(), input, reporter)
		if err != nil {
			log.Printf("Agent 运行错误: %v\n", err)
		}

		fmt.Println()
	}
}
