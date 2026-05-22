package tools

import (
	"context"
	"encoding/json"
	"fmt"
	"os/exec"
	"strings"
	"time"

	"base-ai-claw/internal/schema"
)

type BashTool struct {
	workDir   string
	bgManager *BackgroundManager
}

func NewBashTool(workDir string, bgManager *BackgroundManager) *BashTool {
	return &BashTool{workDir: workDir, bgManager: bgManager}
}

func (t *BashTool) Name() string {
	return "bash"
}

func (t *BashTool) Definition() schema.ToolDefinition {
	return schema.ToolDefinition{
		Name: t.Name(),
		Description: "在当前工作区执行任意的 bash 命令。支持链式命令(如 &&)。" +
			" 对于 npm run dev、python server.py 等需要持续运行的常驻服务，请设置 background 为 true，系统会将其转入后台并返回日志路径。" +
			" 设置 bg_list 为 true 可查看所有后台进程的状态。",
		InputSchema: map[string]interface{}{
			"type": "object",
			"properties": map[string]interface{}{
				"command": map[string]interface{}{
					"type":        "string",
					"description": "要执行的 bash 命令，例如: ls -la 或 go test ./...",
				},
				"background": map[string]interface{}{
					"type":        "boolean",
					"description": "设为 true 将命令转入后台运行(用于启动开发服务器等常驻进程)，立即返回进程 ID 和日志路径。默认为 false。",
					"default":     false,
				},
				"bg_list": map[string]interface{}{
					"type":        "boolean",
					"description": "设为 true 列出所有后台进程及其运行状态。",
					"default":     false,
				},
			},
			"required": []string{"command"},
		},
	}
}

type bashArgs struct {
	Command    string `json:"command"`
	Background bool   `json:"background"`
	BgList     bool   `json:"bg_list"`
}

func (t *BashTool) Execute(ctx context.Context, args json.RawMessage) (string, error) {
	var input bashArgs
	if err := json.Unmarshal(args, &input); err != nil {
		return "", fmt.Errorf("参数解析失败: %w", err)
	}

	// —— bg_list：列出所有后台进程 ——
	if input.BgList {
		return t.handleBgList(), nil
	}

	// —— background：启动后台进程，不等待 ——
	if input.Background {
		return t.handleBackground(input.Command)
	}

	// —— 默认：前台执行，30 秒超时 ——
	return t.handleForeground(ctx, input.Command)
}

func (t *BashTool) handleBgList() string {
	procs := t.bgManager.List()
	if len(procs) == 0 {
		return "当前没有后台进程。"
	}
	var sb strings.Builder
	sb.WriteString("后台进程列表:\n\n")
	for _, p := range procs {
		status := "运行中"
		if !p.Running {
			status = "已退出"
		}
		sb.WriteString(fmt.Sprintf(
			"  [%s] PID=%d  状态=%s  启动=%s\n  命令: %s\n  日志: %s\n\n",
			p.ID, p.PID, status,
			p.StartedAt.Format("15:04:05"),
			p.Command, p.LogFile,
		))
	}
	return sb.String()
}

func (t *BashTool) handleBackground(command string) (string, error) {
	proc, err := t.bgManager.Start(command, t.workDir)
	if err != nil {
		return "", err
	}
	return fmt.Sprintf(
		"[后台进程已启动]\nID: %s\nPID: %d\n日志文件: %s\n\n提示: 后续可通过 bash tail 或 read_file 查看日志；通过 bash kill %d 终止进程。",
		proc.ID, proc.PID, proc.LogFile, proc.PID,
	), nil
}

func (t *BashTool) handleForeground(ctx context.Context, command string) (string, error) {
	timeoutCtx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()

	cmd := exec.CommandContext(timeoutCtx, "bash", "-c", command)
	cmd.Dir = t.workDir

	out, err := cmd.CombinedOutput()
	outputStr := string(out)

	if timeoutCtx.Err() == context.DeadlineExceeded {
		return outputStr + "\n[警告: 命令执行超时(30s)，已被系统强制终止。如果是启动常驻服务，请尝试 background: true 转入后台运行。]", nil
	}

	if err != nil {
		return fmt.Sprintf("执行报错: %v\n输出:\n%s", err, outputStr), nil
	}

	if outputStr == "" {
		return "命令执行成功，无终端输出。", nil
	}

	const maxLen = 8000
	if len(outputStr) > maxLen {
		return fmt.Sprintf("%s\n\n...[终端输出过长，已截断至前 %d 字节]...", outputStr[:maxLen], maxLen), nil
	}

	return outputStr, nil
}
