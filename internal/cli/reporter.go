package cli

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"log"
	"os"
	"strings"
	"sync"
	"time"

	"golang.org/x/term"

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

	sess := ctxpkg.GlobalSessionMgr.GetOrCreate("cli", workDir)

	fmt.Println("      _____________  _______  __.    ____.      _________.__                         \n     /   _____/\\   \\/  /    |/ _|   |    |     /   _____/|  |__   ______  _  ________\n     \\_____  \\  \\     /|      <     |    |     \\_____  \\ |  |  \\ /  _ \\ \\/ \\/ /  ___/\n     /        \\ /     \\|    |  \\/\\__|    |     /        \\|   Y  (  <_> )     /\\___ \\ \n    /_______  //___/\\  \\____|__ \\________|    /_______  /|___|  /\\____/ \\/\\_//____  >\n            \\/       \\_/       \\/                     \\/      \\/                  \\/ ")
	fmt.Println("工作区:", workDir)
	reporter.spin.start("正在加载技能与记忆...")
	eng.PreLoad(workDir)
	reporter.spin.halt()
	fmt.Println("Shows CLI 已启动")
	fmt.Println()

	reader := newRawReader()
	defer reader.Close()

	for {
		fmt.Print("\033[32m> \033[0m")
		input, err := reader.ReadLine()
		if err != nil {
			fmt.Println("再见！")
			return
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

// —— rawReader: 自主 raw mode 输入，原生支持 bracketed paste ——

type rawReader struct {
	fd       int
	oldState *term.State
	stdin    *bufio.Reader
}

func newRawReader() *rawReader {
	fd := int(os.Stdin.Fd())
	oldState, err := term.MakeRaw(fd)
	if err != nil {
		log.Fatalf("设置终端 raw mode 失败: %v", err)
	}
	fmt.Print("\x1b[?2004h") // 终端端开启 bracketed paste
	return &rawReader{fd: fd, oldState: oldState, stdin: bufio.NewReader(os.Stdin)}
}

func (r *rawReader) Close() {
	fmt.Print("\x1b[?2004l") // 关闭 bracketed paste
	term.Restore(r.fd, r.oldState)
}

func (r *rawReader) ReadLine() (string, error) {
	var buf []byte
	pasting := false

	for {
		b, err := r.stdin.ReadByte()
		if err != nil {
			if err == io.EOF {
				return "", fmt.Errorf("eof")
			}
			return "", err
		}

		// ESC 序列处理
		if b == 0x1b {
			seq := r.tryReadEscape()
			switch seq {
			case "[200~": // paste start
				pasting = true
				continue
			case "[201~": // paste end
				pasting = false
				continue
			default:
				// 未知 ESC 序列，忽略
				continue
			}
		}

		// Ctrl+C
		if b == 3 {
			fmt.Print("^C\r\n")
			return "", fmt.Errorf("interrupted")
		}

		// Ctrl+D（行首无内容时退出）
		if b == 4 && len(buf) == 0 {
			return "", fmt.Errorf("eof")
		}

		// Enter
		if b == '\r' && !pasting {
			fmt.Print("\r\n")
			break
		}
		if b == '\n' && !pasting {
			// raw mode 下 \n 可能单独出现
			fmt.Print("\r\n")
			break
		}

		// Backspace
		if b == 0x7f || b == '\b' {
			if len(buf) > 0 {
				buf = buf[:len(buf)-1]
				fmt.Print("\b \b")
			}
			continue
		}

		// Tab
		if b == '\t' {
			buf = append(buf, '\t')
			fmt.Print("\t")
			continue
		}

		// 粘贴模式下的换行：作为字面量保留
		if (b == '\r' || b == '\n') && pasting {
			// \r\n 配对
			if b == '\r' {
				next, _ := r.stdin.Peek(1)
				if len(next) > 0 && next[0] == '\n' {
					r.stdin.ReadByte()
				}
			}
			buf = append(buf, '\n')
			fmt.Print("\r\n")
			continue
		}

		// 其他控制字符，忽略
		if b < 32 {
			continue
		}

		// 可打印字符
		buf = append(buf, b)
		fmt.Print(string(b))
	}

	return string(buf), nil
}

// tryReadEscape 尝试读取一个 ESC 序列（不包含开头的 0x1b），超时或无法识别则返回空。
func (r *rawReader) tryReadEscape() string {
	// 先读第二个字节（通常是 '['）
	second, err := r.stdin.ReadByte()
	if err != nil {
		return ""
	}
	if second != '[' {
		// 可能是 ESC + 单字符（如 ESC O 等），简单返回
		return string(second)
	}

	// 读取 CSI 参数部分和终结符（如 ~）
	var seq strings.Builder
	seq.WriteByte('[')
	for {
		b, err := r.stdin.ReadByte()
		if err != nil {
			return seq.String()
		}
		seq.WriteByte(b)
		// CSI 序列以 0x40-0x7e 范围的字符结束
		if b >= 0x40 && b <= 0x7e {
			return seq.String()
		}
	}
}
