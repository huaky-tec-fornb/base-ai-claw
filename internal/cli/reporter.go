package cli

import (
	"bufio"
	"context"
	"fmt"
	"log"
	"os"
	"strings"
	"sync"
	"time"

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
	spin spinner
}

var _ engine.Reporter = (*CLIReporter)(nil)

func (r *CLIReporter) OnThinking(ctx context.Context) {
	r.spin.start("正在思考...")
}
func (r *CLIReporter) OnToolCall(ctx context.Context, toolName string, args string) {
	r.spin.start(fmt.Sprintf("正在执行: %s", toolName))
}
func (r *CLIReporter) OnToolResult(ctx context.Context, toolName string, result string, isError bool) {}
func (r *CLIReporter) OnMessage(ctx context.Context, content string) {
	r.spin.halt()
	fmt.Print(content)
	fmt.Println()
}

// —— CLI Loop ——

func RunCLI(eng *engine.AgentEngine, workDir string) {
	reporter := &CLIReporter{}
	scanner := bufio.NewScanner(os.Stdin)

	sess := ctxpkg.GlobalSessionMgr.GetOrCreate("cli", workDir)

	fmt.Println("      _____________  _______  __.    ____.      _________.__                         \n     /   _____/\\   \\/  /    |/ _|   |    |     /   _____/|  |__   ______  _  ________\n     \\_____  \\  \\     /|      <     |    |     \\_____  \\ |  |  \\ /  _ \\ \\/ \\/ /  ___/\n     /        \\ /     \\|    |  \\/\\__|    |     /        \\|   Y  (  <_> )     /\\___ \\ \n    /_______  //___/\\  \\____|__ \\________|    /_______  /|___|  /\\____/ \\/\\_//____  >\n            \\/       \\_/       \\/                     \\/      \\/                  \\/ ")
	fmt.Println("工作区:", workDir)
	reporter.spin.start("正在加载技能与记忆...")
	eng.PreLoad(workDir)
	reporter.spin.halt()
	fmt.Println("Shows CLI 已启动")
	fmt.Println()

	for {
		fmt.Print("> ")
		if !scanner.Scan() {
			fmt.Println("再见！")
			return
		}
		input := strings.TrimSpace(scanner.Text())

		if input == "" {
			continue
		}
		if input == "/quit" || input == "/exit" {
			fmt.Println("再见！")
			return
		}
		if input == "/paste" {
			input = readPaste(scanner)
			if input == "" {
				continue
			}
		}

		reporter.spin.start("正在处理...")
		sess.Append(schema.Message{Role: schema.RoleUser, Content: input})
		err := eng.Run(context.Background(), sess, reporter)
		reporter.spin.halt()
		if err != nil {
			log.Printf("运行错误: %v\n", err)
		}
		fmt.Println()
	}
}

func readPaste(scanner *bufio.Scanner) string {
	fmt.Println("(多行粘贴模式，粘贴内容后输入 . 回车结束)")
	var lines []string
	for {
		fmt.Print(".. ")
		if !scanner.Scan() {
			break
		}
		line := scanner.Text()
		if line == "." {
			break
		}
		lines = append(lines, line)
	}
	return strings.Join(lines, "\n")
}
