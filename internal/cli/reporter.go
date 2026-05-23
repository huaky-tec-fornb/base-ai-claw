package cli

import (
	"context"
	"fmt"
	"io"
	"log"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/ergochat/readline"

	ctxpkg "base-ai-claw/internal/context"
	"base-ai-claw/internal/engine"
	"base-ai-claw/internal/schema"
)

// —— spinner ——

var spinnerFrames = []string{"⠋", "⠙", "⠹", "⠸", "⠼", "⠴", "⠦", "⠧", "⠇", "⠏"}

type spinner struct {
	quit   chan struct{}
	done   chan struct{}
	msg    string
	mu     sync.Mutex
	active bool
}

func (s *spinner) start(msg string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.msg = msg
	if s.active {
		return
	}
	s.active = true
	s.quit = make(chan struct{})
	s.done = make(chan struct{})
	go func() {
		i := 0
		for {
			select {
			case <-s.quit:
				fmt.Print("\r\033[K")
				os.Stdout.Sync()
				close(s.done)
				return
			default:
				s.mu.Lock()
				m := s.msg
				s.mu.Unlock()
				fmt.Printf("\r%s %s", spinnerFrames[i], m)
				os.Stdout.Sync()
				i = (i + 1) % len(spinnerFrames)
				time.Sleep(100 * time.Millisecond)
			}
		}
	}()
}

func (s *spinner) halt() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.active {
		return
	}
	s.active = false
	close(s.quit)
	<-s.done
}

// —— Reporter ——

type CLIReporter struct {
	spin   spinner
	silent bool // 静默模式：不打印模型回复
}

var _ engine.Reporter = (*CLIReporter)(nil)

func (r *CLIReporter) OnThinking(ctx context.Context) {
	if !r.silent {
		r.spin.start("正在思考...")
	}
}
func (r *CLIReporter) OnToolCall(ctx context.Context, toolName string, args string) {
	if !r.silent {
		r.spin.start(fmt.Sprintf("正在执行: %s", toolName))
	}
}
func (r *CLIReporter) OnToolResult(ctx context.Context, toolName string, result string, isError bool) {}
func (r *CLIReporter) OnMessage(ctx context.Context, content string) {
	r.spin.halt()
	if !r.silent {
		fmt.Print(content)
		fmt.Println()
	}
}

// —— CLI Loop ——

func RunCLI(eng *engine.AgentEngine, workDir string) {
	reporter := &CLIReporter{}

	rl, err := readline.NewEx(&readline.Config{
		Prompt:      "\033[32m> \033[0m",
		HistoryFile: filepath.Join(workDir, "claw", ".history"),
	})
	if err != nil {
		log.Fatalf("初始化 readline 失败: %v", err)
	}
	defer rl.Close()

	sess := ctxpkg.GlobalSessionMgr.GetOrCreate("cli", workDir)

	fmt.Println("      _____________  _______  __.    ____.      _________.__                         \n     /   _____/\\   \\/  /    |/ _|   |    |     /   _____/|  |__   ______  _  ________\n     \\_____  \\  \\     /|      <     |    |     \\_____  \\ |  |  \\ /  _ \\ \\/ \\/ /  ___/\n     /        \\ /     \\|    |  \\/\\__|    |     /        \\|   Y  (  <_> )     /\\___ \\ \n    /_______  //___/\\  \\____|__ \\________|    /_______  /|___|  /\\____/ \\/\\_//____  >\n            \\/       \\_/       \\/                     \\/      \\/                  \\/ ")
	fmt.Println("工作区:", workDir)
	reporter.spin.start("正在加载技能与记忆...")
	eng.PreLoad(workDir)
	reporter.spin.halt()
	fmt.Println("Shows CLI 已启动")
	fmt.Println()

	// —— 启动巡检：仅在 memory 目录有文件时才调 LLM ——
	memoryDir := filepath.Join(workDir, "claw", "memory")
	if entries, _ := os.ReadDir(memoryDir); len(entries) > 0 {
		reporter.spin.start("正在巡检记忆...")
		silentReporter := &CLIReporter{silent: true}
		sess.Append(schema.Message{Role: schema.RoleUser, Content: "[系统指令] 检查 claw/memory/ 目录，执行启动巡检：检查 [待确认] 项目是否可澄清、是否有重叠超过50%的记忆文件需要合并。完成后不要输出任何解释，直接结束。"})
		eng.Run(context.Background(), sess, silentReporter)
		reporter.spin.halt()
		fmt.Println("记忆巡检完成")
	}

	for {
		input, err := rl.Readline()
		if err != nil {
			if err == readline.ErrInterrupt {
				if len(input) == 0 {
					fmt.Println("再见！")
					return
				}
				continue
			}
			if err == io.EOF {
				fmt.Println("再见！")
				return
			}
			break
		}

		input = strings.TrimSpace(input)
		if input == "" {
			continue
		}
		if input == "/quit" || input == "/exit" {
			fmt.Println("再见！")
			return
		}

		reporter.spin.start("正在处理...")
		sess.Append(schema.Message{Role: schema.RoleUser, Content: input})
		err = eng.Run(context.Background(), sess, reporter)
		reporter.spin.halt()
		if err != nil {
			log.Printf("运行错误: %v\n", err)
		}
		fmt.Println()
	}
}
