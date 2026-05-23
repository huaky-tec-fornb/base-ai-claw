package context

import (
	"fmt"
	"log"

	"base-ai-claw/internal/schema"
)

// Compactor 基于剩余 Token 预算进行自适应上下文压缩
type Compactor struct {
	RetainLastMsgs int // 保护区：最近的 N 条消息不会被完全掩码
}

func NewCompactor(retainLastMsgs int) *Compactor {
	return &Compactor{RetainLastMsgs: retainLastMsgs}
}

// Compact 接收消息数组和剩余 Token 预算，按需分级压缩。
// remainingBudget: 模型剩余可用的 Token 数（maxWindow × 安全系数 - 已消耗）。
func (c *Compactor) Compact(msgs []schema.Message, remainingBudget int) []schema.Message {
	currentChars := estimateLength(msgs)
	// 粗略换算：1 token ≈ 4 chars（中英文混合场景偏保守估计）
	budgetChars := remainingBudget * 4

	if budgetChars <= 0 || currentChars < budgetChars {
		return msgs
	}

	ratio := float64(budgetChars) / float64(currentChars)
	log.Printf("[Compactor] ⚠️ 触发自适应压缩：当前 %d 字符，预算 %d 字符 (%.0f%%)\n",
		currentChars, budgetChars, ratio*100)

	var compacted []schema.Message
	msgCount := len(msgs)
	protectStartIndex := msgCount - c.RetainLastMsgs
	if protectStartIndex < 0 {
		protectStartIndex = 0
	}

	for i, msg := range msgs {
		// 系统提示词绝对不能动
		if msg.Role == schema.RoleSystem {
			compacted = append(compacted, msg)
			continue
		}

		newMsg := msg
		isInWorkingMemory := i >= protectStartIndex

		if (msg.Role == schema.RoleTool || msg.Role == schema.RoleUser) && msg.ToolCallID != "" {
			if !isInWorkingMemory {
				// 远期工具输出：全量掩码
				if len(msg.Content) > 200 {
					newMsg.Content = fmt.Sprintf("...[早期工具输出已清理，原始长度: %d 字节]...", len(msg.Content))
				}
			} else {
				// 近期工具输出：根据压缩率分级截断
				maxKeep := c.truncationLimit(ratio)
				if len(msg.Content) > maxKeep {
					half := maxKeep / 2
					head := msg.Content[:half]
					tail := msg.Content[len(msg.Content)-half:]
					newMsg.Content = fmt.Sprintf("%s\n\n...[中间 %d 字节已截断]...\n\n%s",
						head, len(msg.Content)-maxKeep, tail)
				}
			}
		} else if msg.Role == schema.RoleAssistant && msg.Content != "" {
			// 模型推理内容
			if !isInWorkingMemory && len(msg.Content) > 200 {
				if ratio < 0.3 {
					newMsg.Content = "...[早期推理已折叠]..."
				} else {
					newMsg.Content = msg.Content[:200] + "\n...[早期推理已截断]..."
				}
			}
		}

		// ToolCalls 永远不动，这是逻辑链的关键
		compacted = append(compacted, newMsg)
	}

	newChars := estimateLength(compacted)
	log.Printf("[Compactor] ✅ 压缩完成：%d → %d 字符\n", currentChars, newChars)
	return compacted
}

// truncationLimit 根据压缩率返回近期工具输出的截断上限
func (c *Compactor) truncationLimit(ratio float64) int {
	switch {
	case ratio > 0.5:
		return 2000 // 轻度：保留头尾各 1000
	case ratio > 0.2:
		return 1000 // 中度：保留头尾各 500
	default:
		return 500 // 激进：保留头尾各 250
	}
}

// estimateLength 粗略计算消息数组的总字符数
func estimateLength(msgs []schema.Message) int {
	length := 0
	for _, msg := range msgs {
		length += len(msg.Content) + len(msg.ReasoningContent)
		for _, tc := range msg.ToolCalls {
			length += len(tc.Name) + len(tc.Arguments)
		}
	}
	return length
}
