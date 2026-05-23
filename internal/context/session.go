// internal/engine/session.go
package context

import (
	"sync"
	"time"

	"base-ai-claw/internal/schema"
)

// Session 代表了一次持续的人机交互过程。它负责维护该会话的完整历史。
type Session struct {
	ID        string
	WorkDir   string // 该会话绑定的物理工作区
	CreatedAt time.Time
	UpdatedAt time.Time

	// 存放此 Session 中所有的用户输入、大模型回复和工具调用结果
	history []schema.Message
	mu      sync.RWMutex // 读写锁，防止并发读写历史时发生 Data Race

	// Token 消耗追踪（由 Engine 在每次 API 调用后累加）
	TotalPromptTokens int
	TotalCompTokens   int
	LastPromptTokens  int
}

func NewSession(id string, workDir string) *Session {
	return &Session{
		ID:        id,
		WorkDir:   workDir,
		CreatedAt: time.Now(),
		UpdatedAt: time.Now(),
		history:   make([]schema.Message, 0),
	}
}

// Append 线程安全地向 Session 中追加消息
func (s *Session) Append(msgs ...schema.Message) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.history = append(s.history, msgs...)
	s.UpdatedAt = time.Now()

	// 【持久化预留点】：在真实的工业级实现中（如 Claude Code），
	// 我们会在这里将 s.history 以 JSONL 的格式 Append 到 workDir/.claw/sessions/xxx.jsonl 中。
	// s.SaveToDisk()
}

// GetWorkingMemory 是驾驭工程的核心！
// 采用双维度滑动窗口：limit 控制条数，maxChars 控制字符总量。
// 从历史尾部向前扫描，任一预算触顶即停，确保不超出模型上下文窗口。
// maxChars <= 0 时不限制字符数，退化为纯条数截取。
func (s *Session) GetWorkingMemory(limit int, maxChars int) []schema.Message {
	s.mu.RLock()
	defer s.mu.RUnlock()

	total := len(s.history)
	if total == 0 {
		return nil
	}

	// 从后往前收集，优先保留最近的消息
	var result []schema.Message
	totalChars := 0

	for i := total - 1; i >= 0; i-- {
		msg := s.history[i]

		// 条数预算触顶
		if len(result) >= limit && limit > 0 {
			break
		}

		// 字符预算触顶（但至少保证一条消息不丢）
		chars := msgChars(msg)
		if maxChars > 0 && len(result) > 0 && totalChars+chars > maxChars {
			break
		}

		result = append([]schema.Message{msg}, result...)
		totalChars += chars
	}

	// 去掉前端的孤儿 Tool 消息（没有对应的 assistant tool_calls）
	for len(result) > 0 {
		first := result[0]
		if first.Role == schema.RoleTool && first.ToolCallID != "" {
			result = result[1:]
		} else if first.Role == schema.RoleUser && first.ToolCallID != "" {
			// 兼容旧数据（早期版本用 RoleUser 存 tool 结果）
			result = result[1:]
		} else {
			break
		}
	}

	return result
}

// msgChars 估算单条消息的字符数
func msgChars(msg schema.Message) int {
	n := len(msg.Content) + len(msg.ReasoningContent) + len(msg.ToolCallID)
	for _, tc := range msg.ToolCalls {
		n += len(tc.Name) + len(tc.Arguments)
	}
	return n
}

// ==========================================
// 全局 Session Manager: 用于多用户/多终端隔离
// ==========================================

type SessionManager struct {
	sessions map[string]*Session
	mu       sync.RWMutex
}

var GlobalSessionMgr = &SessionManager{
	sessions: make(map[string]*Session),
}

// GetOrCreate 获取或创建一个会话
func (sm *SessionManager) GetOrCreate(id string, workDir string) *Session {
	sm.mu.Lock()
	defer sm.mu.Unlock()

	if sess, exists := sm.sessions[id]; exists {
		return sess
	}
	sess := NewSession(id, workDir)
	sm.sessions[id] = sess
	return sess
}
