// internal/engine/reminder.go
package engine

import (
	"bytes"
	"crypto/md5"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"log"
	"path/filepath"
	"strings"

	"base-ai-claw/internal/schema"
)

// ReminderObserver 可选监控回调，调试/指标收集用。生产环境不设则零开销。
type ReminderObserver func(event string, toolName string, failCount int, fingerprint string)

// ReminderInjector 负责在运行时监控上下文，并在模型陷入执念时动态注入强力打断信息
type ReminderInjector struct {
	consecutiveFailures map[string]int
	pathFieldNames      map[string]bool
	trimStringFields    map[string]bool
	observer            ReminderObserver
}

func NewReminderInjector() *ReminderInjector {
	return &ReminderInjector{
		consecutiveFailures: make(map[string]int),
		pathFieldNames:      map[string]bool{"path": true},
		trimStringFields: map[string]bool{
			"command":  true,
			"content":  true,
			"old_text": true,
			"new_text": true,
		},
	}
}

// SetObserver 注册监控回调，用于调试和指标收集
func (r *ReminderInjector) SetObserver(obs ReminderObserver) {
	r.observer = obs
}

// normalizePath 对路径字段做标准化：TrimSpace → 转绝对路径 → Clean
func normalizePath(p, workDir string) string {
	trimmed := strings.TrimSpace(p)
	if trimmed == "" {
		if workDir != "" {
			return filepath.Clean(workDir)
		}
		return ""
	}
	if filepath.IsAbs(trimmed) {
		return filepath.Clean(trimmed)
	}
	return filepath.Clean(filepath.Join(workDir, trimmed))
}

// normalizeObject 遍历 JSON 对象字段做语义标准化
func normalizeObject(obj map[string]any, workDir string, pathFields, trimFields map[string]bool) map[string]any {
	normalized := make(map[string]any, len(obj))
	for key, val := range obj {
		switch {
		case pathFields[key]:
			if s, ok := val.(string); ok {
				normalized[key] = normalizePath(s, workDir)
			} else {
				normalized[key] = val
			}
		case trimFields[key]:
			if s, ok := val.(string); ok {
				normalized[key] = strings.TrimSpace(s)
			} else {
				normalized[key] = val
			}
		default:
			normalized[key] = normalizeValue(val, workDir, pathFields, trimFields)
		}
	}
	return normalized
}

// normalizeValue 递归标准化已解析的 JSON 值
func normalizeValue(v any, workDir string, pathFields, trimFields map[string]bool) any {
	switch val := v.(type) {
	case map[string]any:
		return normalizeObject(val, workDir, pathFields, trimFields)
	case []any:
		normalized := make([]any, len(val))
		for i, elem := range val {
			normalized[i] = normalizeValue(elem, workDir, pathFields, trimFields)
		}
		return normalized
	default:
		return val
	}
}

// normalizeArgs 将工具参数 JSON 字节规范化为确定性形式
// 维度：JSON 键排序 + 路径标准化 + 非路径字符串 TrimSpace
// 解析失败时回退到 bytes.TrimSpace(args)
func (r *ReminderInjector) normalizeArgs(args []byte, workDir string) []byte {
	if len(args) == 0 || bytes.Equal(args, []byte("null")) {
		return []byte("{}")
	}

	var parsed any
	if err := json.Unmarshal(args, &parsed); err != nil {
		return bytes.TrimSpace(args)
	}

	normalized := normalizeValue(parsed, workDir, r.pathFieldNames, r.trimStringFields)

	result, err := json.Marshal(normalized)
	if err != nil {
		return bytes.TrimSpace(args)
	}
	return result
}

// generateFingerprint 生成工具调用的唯一指纹，判断模型是否在重复相同的动作
func generateFingerprint(toolName string, normalizedArgs []byte) string {
	hasher := md5.New()
	hasher.Write([]byte(toolName))
	hasher.Write(normalizedArgs)
	return hex.EncodeToString(hasher.Sum(nil))
}

// CheckAndInject 分析本轮的执行结果，决定是否要在 Context 尾部追加 Reminder
func (r *ReminderInjector) CheckAndInject(lastToolCall schema.ToolCall, lastResult schema.ToolResult, workDir string) *schema.Message {
	normalizedArgs := r.normalizeArgs(lastToolCall.Arguments, workDir)
	fingerprint := generateFingerprint(lastToolCall.Name, normalizedArgs)

	// map 上限保护：防止长会话中失败指纹无限膨胀（每次调用都检查，不限成败）
	if len(r.consecutiveFailures) > 100 {
		r.consecutiveFailures = make(map[string]int)
	}

	// 工具执行成功——仅清除当前指纹的计数，不影响其他指纹
	if !lastResult.IsError {
		delete(r.consecutiveFailures, fingerprint)
		if r.observer != nil {
			r.observer("success_reset", lastToolCall.Name, 0, fingerprint)
		}
		return nil
	}

	r.consecutiveFailures[fingerprint]++
	failCount := r.consecutiveFailures[fingerprint]

	log.Printf("[Reminder] 监控到工具 %s 执行失败，该参数特征连续失败次数: %d\n", lastToolCall.Name, failCount)

	if r.observer != nil {
		r.observer("failure_counted", lastToolCall.Name, failCount, fingerprint)
	}

	if failCount >= 3 {
		log.Println("[Reminder] 触发死循环干预！注入强力修正指令。")

		nudgeMsg := fmt.Sprintf(`[SYSTEM REMINDER 警告]
你似乎陷入了死循环。你刚刚连续 %d 次使用相同的参数调用了 '%s' 工具，并且都失败了。
请立即停止这种无效的重试！你的注意力被当前的报错过度吸引了。
你需要：
1. 停止猜测参数。跳出当前的局部思维。
2. 彻底改变你的策略。
3. 如果你确实无法通过系统工具解决当前问题，请直接结束任务并向用户说明你需要什么人工帮助，而不是继续盲目消耗 API 资源尝试。`, failCount, lastToolCall.Name)

		if r.observer != nil {
			r.observer("triggered", lastToolCall.Name, failCount, fingerprint)
		}

		return &schema.Message{
			Role:    schema.RoleUser,
			Content: nudgeMsg,
		}
	}

	return nil
}
