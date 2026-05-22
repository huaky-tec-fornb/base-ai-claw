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

// —— rawReader: 自主 raw mode 输入，原生支持 bracketed paste + 基本行编辑 ——

type rawReader struct {
	fd       int
	oldState *term.State
	stdin    *bufio.Reader
	history  []string
}

func newRawReader() *rawReader {
	fd := int(os.Stdin.Fd())
	oldState, err := term.MakeRaw(fd)
	if err != nil {
		log.Fatalf("设置终端 raw mode 失败: %v", err)
	}
	fmt.Print("\x1b[?2004h")
	return &rawReader{fd: fd, oldState: oldState, stdin: bufio.NewReader(os.Stdin)}
}

func (r *rawReader) Close() {
	fmt.Print("\x1b[?2004l")
	term.Restore(r.fd, r.oldState)
}

func (r *rawReader) ReadLine() (string, error) {
	var chars []rune // 当前行内容（rune 数组，支持 UTF-8）
	pos := 0         // 光标在 chars 中的位置
	pasting := false

	for {
		b, err := r.stdin.ReadByte()
		if err != nil {
			if err == io.EOF {
				return "", fmt.Errorf("eof")
			}
			return "", err
		}

		// ESC 序列
		if b == 0x1b {
			seq := r.readESC()
			switch {
			case seq == "[200~": // paste start
				pasting = true
			case seq == "[201~": // paste end
				pasting = false
			case seq == "[D" || seq == "[C" || seq == "[B" || seq == "[A":
				r.handleArrow(seq, &chars, &pos)
			case seq == "[H": // Home
				moveCursor(-pos)
				pos = 0
			case seq == "[F" || seq == "OF": // End
				dist := len(chars) - pos
				moveCursor(dist)
				pos = len(chars)
			case seq == "[3~": // Delete
				if pos < len(chars) {
					chars = append(chars[:pos], chars[pos+1:]...)
					redraw(chars, pos)
				}
			}
			continue
		}

		// Ctrl+C
		if b == 3 {
			fmt.Print("^C\r\n")
			return "", fmt.Errorf("interrupted")
		}

		// Ctrl+D（行首无内容时退出）
		if b == 4 && len(chars) == 0 {
			return "", fmt.Errorf("eof")
		}

		// Ctrl+A: 跳到行首
		if b == 1 {
			moveCursor(-pos)
			pos = 0
			continue
		}

		// Ctrl+E: 跳到行尾
		if b == 5 {
			dist := len(chars) - pos
			moveCursor(dist)
			pos = len(chars)
			continue
		}

		// Ctrl+K: 删除到行尾
		if b == 11 {
			chars = chars[:pos]
			redraw(chars, pos)
			continue
		}

		// Enter
		if b == '\r' && !pasting {
			fmt.Print("\r\n")
			break
		}
		if b == '\n' && !pasting {
			fmt.Print("\r\n")
			break
		}

		// Backspace
		if b == 0x7f || b == '\b' {
			if pos > 0 {
				chars = append(chars[:pos-1], chars[pos:]...)
				pos--
				redraw(chars, pos)
			}
			continue
		}

		// Tab
		if b == '\t' {
			r.insertChar(&chars, &pos, '\t')
			continue
		}

		// 粘贴模式下的换行：字面量保留
		if (b == '\r' || b == '\n') && pasting {
			if b == '\r' {
				next, _ := r.stdin.Peek(1)
				if len(next) > 0 && next[0] == '\n' {
					r.stdin.ReadByte()
				}
			}
			r.insertChar(&chars, &pos, '\n')
			fmt.Print("\r\n")
			continue
		}

		// 控制字符，忽略
		if b < 32 {
			continue
		}

		// UTF-8 编码的可打印字符：累积到完整 rune
		runeBytes := []byte{b}
		if b >= 0xc0 { // 多字节 UTF-8 起始字节
			more := utf8BytesFromLead(b) - 1
			for i := 0; i < more; i++ {
				nb, err := r.stdin.ReadByte()
				if err != nil {
					break
				}
				runeBytes = append(runeBytes, nb)
			}
		}
		ru := decodeRune(runeBytes)
		r.insertChar(&chars, &pos, ru)
	}

	return string(chars), nil
}

// readESC 读取 ESC 序列（不包含开头的 0x1b）
func (r *rawReader) readESC() string {
	second, err := r.stdin.ReadByte()
	if err != nil {
		return ""
	}
	if second == 'O' {
		// ESC O 序列（如 Fn 键）
		third, _ := r.stdin.ReadByte()
		return string([]byte{'O', third})
	}
	if second != '[' {
		return string(second)
	}
	var seq strings.Builder
	seq.WriteByte('[')
	for {
		b, err := r.stdin.ReadByte()
		if err != nil {
			return seq.String()
		}
		seq.WriteByte(b)
		if b >= 0x40 && b <= 0x7e {
			return seq.String()
		}
	}
}

func (r *rawReader) handleArrow(seq string, chars *[]rune, pos *int) {
	switch seq {
	case "[D": // Left
		if *pos > 0 {
			*pos--
			moveCursor(-1)
		}
	case "[C": // Right
		if *pos < len(*chars) {
			*pos++
			moveCursor(1)
		}
	}
}

func (r *rawReader) insertChar(chars *[]rune, pos *int, ru rune) {
	// 在光标位置插入
	if *pos == len(*chars) {
		*chars = append(*chars, ru)
	} else {
		*chars = append((*chars)[:*pos], append([]rune{ru}, (*chars)[*pos:]...)...)
	}
	*pos++
	redraw(*chars, *pos)
}

// —— 终端渲染辅助 ——

func moveCursor(delta int) {
	if delta < 0 {
		fmt.Printf("\033[%dD", -delta)
	} else if delta > 0 {
		fmt.Printf("\033[%dC", delta)
	}
}

func redraw(chars []rune, cursorPos int) {
	// 清行 → 打印内容 → 光标归位
	fmt.Print("\r\033[K")
	fmt.Print(string(chars))
	// 把光标移到正确位置
	dist := len(chars) - cursorPos
	if dist > 0 {
		fmt.Printf("\033[%dD", dist)
	}
}

// —— UTF-8 辅助 ——

func utf8BytesFromLead(b byte) int {
	switch {
	case b&0x80 == 0:
		return 1
	case b&0xe0 == 0xc0:
		return 2
	case b&0xf0 == 0xe0:
		return 3
	case b&0xf8 == 0xf0:
		return 4
	default:
		return 1
	}
}

func decodeRune(b []byte) rune {
	if len(b) == 1 {
		return rune(b[0])
	}
	r, _, _ := bufio.NewReader(strings.NewReader(string(b))).ReadRune()
	return r
}
