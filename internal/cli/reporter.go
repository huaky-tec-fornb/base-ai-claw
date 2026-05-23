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
	// raw mode 下 \n 不会自动转 \r\n，需要手动修复，否则光标偏移
	fmt.Print(strings.ReplaceAll(content, "\n", "\r\n"))
	fmt.Print("\r\n")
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
	var chars []rune
	pos := 0 // 光标在 chars 中的位置 (rune index)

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
				r.readPasteContent(&chars, &pos)
			case seq == "[D": // Left
				if pos > 0 {
					pos--
					cursorToDisplayCol(chars, pos)
				}
			case seq == "[C": // Right
				if pos < len(chars) {
					pos++
					cursorToDisplayCol(chars, pos)
				}
			case seq == "[H": // Home
				pos = 0
				fmt.Print("\r")
			case seq == "[F" || seq == "OF": // End
				pos = len(chars)
				fmt.Print("\r")
				fmt.Print(string(chars))
			case seq == "[3~": // Delete
				if pos < len(chars) {
					chars = append(chars[:pos], chars[pos+1:]...)
					r.redrawLine(chars, pos)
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
			pos = 0
			fmt.Print("\r")
			continue
		}

		// Ctrl+E: 跳到行尾
		if b == 5 {
			pos = len(chars)
			fmt.Print("\r")
			fmt.Print(string(chars))
			continue
		}

		// Ctrl+K: 删除到行尾
		if b == 11 {
			chars = chars[:pos]
			r.redrawLine(chars, pos)
			continue
		}

		// Enter
		if b == '\r' || b == '\n' {
			fmt.Print("\r\n")
			break
		}

		// Backspace
		if b == 0x7f || b == '\b' {
			if pos > 0 {
				chars = append(chars[:pos-1], chars[pos:]...)
				pos--
				r.redrawLine(chars, pos)
			}
			continue
		}

		// Tab
		if b == '\t' {
			r.insertAt(&chars, &pos, '\t')
			continue
		}

		// 控制字符，忽略
		if b < 32 {
			continue
		}

		// UTF-8 累积
		runeBytes := []byte{b}
		if b >= 0xc0 {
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
		r.insertAt(&chars, &pos, ru)
	}

	return string(chars), nil
}

// readPasteContent 在 paste 模式下读取，直到 \x1b[201~。
func (r *rawReader) readPasteContent(chars *[]rune, pos *int) {
	buf := make([]byte, 0, 4096)
	for {
		b, err := r.stdin.ReadByte()
		if err != nil {
			break
		}

		if b == 0x1b {
			if r.tryMatchPasteEnd(&buf) {
				break
			}
			continue
		}

		// \r\n → \n
		if b == '\r' {
			buf = append(buf, '\n')
			if next, _ := r.stdin.Peek(1); len(next) > 0 && next[0] == '\n' {
				r.stdin.ReadByte()
			}
			continue
		}

		buf = append(buf, b)
	}

	pasted := []rune(string(buf))
	newChars := make([]rune, 0, len(*chars)+len(pasted))
	newChars = append(newChars, (*chars)[:*pos]...)
	newChars = append(newChars, pasted...)
	newChars = append(newChars, (*chars)[*pos:]...)
	*chars = newChars
	*pos += len(pasted)

	r.redrawLine(*chars, *pos)
}

// tryMatchPasteEnd 检查并消费 \x1b[201~（开头 \x1b 已读）。
// 匹配成功返回 true；失败则把已读的字节追加到 buf。
func (r *rawReader) tryMatchPasteEnd(buf *[]byte) bool {
	marker := []byte{'[', '2', '0', '1', '~'}
	read := make([]byte, 0, len(marker))
	for _, expected := range marker {
		b, err := r.stdin.ReadByte()
		if err != nil {
			*buf = append(*buf, read...)
			return false
		}
		read = append(read, b)
		if b != expected {
			*buf = append(*buf, read...)
			return false
		}
	}
	return true
}


// readESC 读取 ESC 序列（不包含开头的 0x1b）
func (r *rawReader) readESC() string {
	second, err := r.stdin.ReadByte()
	if err != nil {
		return ""
	}
	if second == 'O' {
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

func (r *rawReader) insertAt(chars *[]rune, pos *int, ru rune) {
	if *pos == len(*chars) {
		*chars = append(*chars, ru)
	} else {
		*chars = append((*chars)[:*pos], append([]rune{ru}, (*chars)[*pos:]...)...)
	}
	*pos++
	r.redrawLine(*chars, *pos)
}

// —— 终端渲染（按显示列宽计算） ——

func cursorToDisplayCol(chars []rune, pos int) {
	// 从最后一个换行之后算起（多行内容支持）
	fmt.Print("\r")
	pre := chars[:pos]
	// 找到 pos 之前最后一个 \n，只算其后的列宽
	lastNL := -1
	for i := len(pre) - 1; i >= 0; i-- {
		if pre[i] == '\n' {
			lastNL = i
			break
		}
	}
	col := displayWidth(pre[lastNL+1:])
	if col > 0 {
		fmt.Printf("\033[%dC", col)
	}
}

func (r *rawReader) redrawLine(chars []rune, pos int) {
	fmt.Print("\r\033[K")
	// raw mode 下 \n 需要配套 \r
	s := strings.ReplaceAll(string(chars), "\n", "\r\n")
	fmt.Print(s)
	cursorToDisplayCol(chars, pos)
}

// displayWidth 计算 rune 数组的终端显示列宽
func displayWidth(chars []rune) int {
	w := 0
	for _, ru := range chars {
		w += runeDisplayWidth(ru)
	}
	return w
}

// runeDisplayWidth 计算单个 rune 的显示宽度（CJK/全角=2，其他=1）
func runeDisplayWidth(ru rune) int {
	if ru == '\t' {
		return 4 // tab 按 4 列算
	}
	if ru == '\n' {
		return 0
	}
	// CJK 统一表意文字、全角字符、表情符号等
	if (ru >= 0x1100 && ru <= 0x115f) || // Hangul Jamo
		(ru >= 0x2e80 && ru <= 0xa4cf) || // CJK Radicals .. Yi
		(ru >= 0xac00 && ru <= 0xd7a3) || // Hangul Syllables
		(ru >= 0xf900 && ru <= 0xfaff) || // CJK Compatibility
		(ru >= 0xfe10 && ru <= 0xfe19) || // Vertical forms
		(ru >= 0xfe30 && ru <= 0xfe6f) || // CJK Compatibility Forms
		(ru >= 0xff00 && ru <= 0xff60) || // Fullwidth Forms
		(ru >= 0xffe0 && ru <= 0xffe6) || // Fullwidth Signs
		(ru >= 0x1f300 && ru <= 0x1f64f) || // Misc Symbols / Emoticons
		(ru >= 0x1f680 && ru <= 0x1f6ff) || // Transport Symbols
		(ru >= 0x20000 && ru <= 0x2fffd) || // CJK Unified Extension
		(ru >= 0x30000 && ru <= 0x3fffd) { // CJK Unified Extension
		return 2
	}
	return 1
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
