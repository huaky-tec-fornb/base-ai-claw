package tools

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"log"
	"os"
	"os/exec"
	"sync"
	"time"
)

// BgProcess 记录一个后台进程的元信息
type BgProcess struct {
	ID        string    `json:"id"`
	Command   string    `json:"command"`
	PID       int       `json:"pid"`
	StartedAt time.Time `json:"started_at"`
	Running   bool      `json:"running"`
	LogFile   string    `json:"log_file"`
	cmd       *exec.Cmd
}

// BackgroundManager 负责后台进程的生命周期管理
type BackgroundManager struct {
	mu     sync.Mutex
	procs  map[string]*BgProcess
	logDir string
}

func NewBackgroundManager(logDir string) *BackgroundManager {
	os.MkdirAll(logDir, 0755)
	return &BackgroundManager{
		procs:  make(map[string]*BgProcess),
		logDir: logDir,
	}
}

// Start 启动一个后台命令，立即返回。stdout/stderr 重定向到日志文件。
func (m *BackgroundManager) Start(command string, workDir string) (*BgProcess, error) {
	id := generateID()

	logFile := fmt.Sprintf("%s/%s.log", m.logDir, id)
	f, err := os.Create(logFile)
	if err != nil {
		return nil, fmt.Errorf("创建日志文件失败: %w", err)
	}

	cmd := exec.Command("bash", "-c", command)
	cmd.Dir = workDir
	cmd.Stdout = f
	cmd.Stderr = f

	if err := cmd.Start(); err != nil {
		f.Close()
		return nil, fmt.Errorf("启动后台进程失败: %w", err)
	}

	proc := &BgProcess{
		ID:        id,
		Command:   command,
		PID:       cmd.Process.Pid,
		StartedAt: time.Now(),
		Running:   true,
		LogFile:   logFile,
		cmd:       cmd,
	}

	m.mu.Lock()
	m.procs[id] = proc
	m.mu.Unlock()

	// 异步 Wait 收尸，防止僵尸进程
	go func() {
		err := cmd.Wait()
		f.Close()
		m.mu.Lock()
		proc.Running = false
		m.mu.Unlock()
		if err != nil {
			log.Printf("[BgManager] 后台进程 %s (PID=%d) 退出: %v\n", id, proc.PID, err)
		} else {
			log.Printf("[BgManager] 后台进程 %s (PID=%d) 正常退出\n", id, proc.PID)
		}
	}()

	log.Printf("[BgManager] 后台进程已启动: id=%s, pid=%d, cmd=%s\n", id, proc.PID, command)
	return proc, nil
}

// List 返回所有后台进程（含已退出的）
func (m *BackgroundManager) List() []BgProcess {
	m.mu.Lock()
	defer m.mu.Unlock()

	var list []BgProcess
	for _, p := range m.procs {
		list = append(list, BgProcess{
			ID:        p.ID,
			Command:   p.Command,
			PID:       p.PID,
			StartedAt: p.StartedAt,
			Running:   p.Running,
			LogFile:   p.LogFile,
		})
	}
	return list
}

// KillAll 关停所有还在运行的后台进程。用于 engine 退出时清理。
func (m *BackgroundManager) KillAll() {
	m.mu.Lock()
	defer m.mu.Unlock()

	for id, proc := range m.procs {
		if !proc.Running || proc.cmd == nil || proc.cmd.Process == nil {
			continue
		}
		if err := proc.cmd.Process.Kill(); err != nil {
			log.Printf("[BgManager] 终止后台进程 %s 失败: %v\n", id, err)
		} else {
			proc.Running = false
			log.Printf("[BgManager] 已终止后台进程 %s (PID=%d)\n", id, proc.PID)
		}
	}
}

func generateID() string {
	b := make([]byte, 4)
	rand.Read(b)
	return "bg_" + hex.EncodeToString(b)
}
