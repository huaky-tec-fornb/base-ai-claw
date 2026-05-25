package engine

import (
	"context"
	"fmt"
	"strings"
	"sync"

	ctxpkg "base-ai-claw/internal/context"
	"base-ai-claw/internal/provider"
	"base-ai-claw/internal/schema"
	"base-ai-claw/internal/tools"
)

// DefaultModelMaxTokens 默认模型最大上下文窗口
const DefaultModelMaxTokens = 1_000_000 // DeepSeek V4 Pro = 1M

// SafetyMargin 安全系数：仅使用模型窗口的 80%，为 completion 和 tool call 留空间
const SafetyMargin = 0.8

type AgentEngine struct {
	provider       provider.LLMProvider
	registry       tools.Registry
	EnableThinking bool
	PlanMode       bool
	skillKey       []byte // AES-256 密钥，用于解密加密技能
	modelMaxTokens int    // 模型最大上下文窗口
	compactor      *ctxpkg.Compactor
	recovery       *ctxpkg.RecoveryManager
	injector       *ReminderInjector // 【新增】提醒注入器
}

func NewAgentEngine(p provider.LLMProvider, r tools.Registry, enableThinking bool, planMode bool, skillKey []byte, modelMaxTokens int) *AgentEngine {
	if modelMaxTokens <= 0 {
		modelMaxTokens = DefaultModelMaxTokens
	}
	return &AgentEngine{
		provider:       p,
		registry:       r,
		EnableThinking: enableThinking,
		PlanMode:       planMode,
		skillKey:       skillKey,
		modelMaxTokens: modelMaxTokens,
		compactor:      ctxpkg.NewCompactor(6),
		recovery:       ctxpkg.NewRecoveryManager(),
		injector:       NewReminderInjector(), // 【初始化注入器】
	}
}

func (e *AgentEngine) Run(ctx context.Context, session *ctxpkg.Session, reporter Reporter) error {
	//log.Printf("[Engine] 唤醒会话 [%s]，锁定工作区: %s (PlanMode: %v)\n", session.ID, session.WorkDir, e.PlanMode)

	composer := ctxpkg.NewPromptComposer(session.WorkDir, e.PlanMode, e.skillKey)
	systemMsg := composer.Build()

	for {
		availableTools := e.registry.GetAvailableTools()

		// —— 双维度工作记忆提取：最近 20 条，最多 50000 字符 ——
		workingMemory := session.GetWorkingMemory(20, 50000)

		var contextHistory []schema.Message
		contextHistory = append(contextHistory, systemMsg)
		contextHistory = append(contextHistory, workingMemory...)

		// —— 自适应压缩：基于真实 Token 消耗计算剩余预算 ——
		remainingBudget := int(float64(e.modelMaxTokens)*SafetyMargin) - session.TotalPromptTokens
		if remainingBudget < 0 {
			remainingBudget = 0
		}
		compactedContext := e.compactor.Compact(contextHistory, remainingBudget)

		var currentTurnThinkingContent string

		// ================= Phase 1: Thinking =================
		if e.EnableThinking {
			if reporter != nil {
				reporter.OnThinking(ctx)
			}

			thinkResp, thinkUsage, err := e.provider.Generate(ctx, compactedContext, nil)
			if err != nil {
				return fmt.Errorf("Thinking 阶段失败: %w", err)
			}
			e.accumulateUsage(session, thinkUsage)

			if thinkResp.Content != "" {
				currentTurnThinkingContent = thinkResp.Content
				compactedContext = append(compactedContext, *thinkResp)
			}
		}

		// ================= Phase 2: Action =================
		actionResp, actionUsage, err := e.provider.Generate(ctx, compactedContext, availableTools)
		if err != nil {
			return fmt.Errorf("Action 阶段失败: %w", err)
		}
		e.accumulateUsage(session, actionUsage)

		finalAssistantMsg := schema.Message{
			Role:             schema.RoleAssistant,
			Content:          strings.TrimSpace(currentTurnThinkingContent + "\n" + actionResp.Content),
			ReasoningContent: actionResp.ReasoningContent,
			ToolCalls:        actionResp.ToolCalls,
		}
		session.Append(finalAssistantMsg)

		if actionResp.Content != "" && reporter != nil {
			reporter.OnMessage(ctx, actionResp.Content)
		}

		if len(actionResp.ToolCalls) == 0 {
			break
		}

		// ================= 执行工具并注入自愈模板 =================
		observationMsgs := make([]schema.Message, len(actionResp.ToolCalls))
		var wg sync.WaitGroup

		// 用于收集本轮执行的最后一个工具，供 Reminder 探测器分析
		//(在真实的工业级架构中，如果并发调用了多个工具，我们可以逐个分析或仅分析报错的那个。这里简化为取第一个)
		var lastToolCall schema.ToolCall
		var lastToolResult schema.ToolResult

		for i, toolCall := range actionResp.ToolCalls {
			wg.Add(1)

			go func(idx int, call schema.ToolCall) {
				defer wg.Done()

				if reporter != nil {
					reporter.OnToolCall(ctx, call.Name, string(call.Arguments))
				}

				result := e.registry.Execute(ctx, call)

				finalOutput := result.Output
				if result.IsError {
					finalOutput = e.recovery.AnalyzeAndInject(call.Name, result.Output)
					//log.Printf("  -> [Go-%d] ❌ 注入救援指南: %s\n", idx, finalOutput)
				} else {
					//log.Printf("  -> [Go-%d] ✅ 工具执行成功 (返回 %d 字节)\n", idx, len(result.Output))
				}

				if reporter != nil {
					displayOutput := finalOutput
					if len(displayOutput) > 200 {
						displayOutput = displayOutput[:200] + "... (已截断)"
					}
					reporter.OnToolResult(ctx, call.Name, displayOutput, result.IsError)
				}

				observationMsgs[idx] = schema.Message{
					Role:       schema.RoleTool,
					Content:    finalOutput,
					ToolCallID: call.ID,
				}

				// 捕获状态供外部探测器使用
				if idx == 0 {
					lastToolCall = call
					lastToolResult = result
				}
			}(i, toolCall)
		}

		wg.Wait()
		session.Append(observationMsgs...)

		// 2. 【核心防线】：在准备进入下一轮之前，进行死循环探测！
		reminderMsg := e.injector.CheckAndInject(lastToolCall, lastToolResult, session.WorkDir)
		if reminderMsg != nil {
			// 如果触发了干预规则，将这条严厉的提醒作为 User 消息，强制追加到 Session 的最末尾！
			//大模型在下一轮被唤醒时，第一眼就会看到这句话，从而打破局部执念。
			session.Append(*reminderMsg)
		}

	}

	return nil
}

// accumulateUsage 将 API 返回的真实 Token 消耗累加到 Session
func (e *AgentEngine) accumulateUsage(session *ctxpkg.Session, usage *schema.TokenUsage) {
	if usage == nil {
		return
	}
	session.TotalPromptTokens += usage.PromptTokens
	session.TotalCompTokens += usage.CompletionTokens
	session.LastPromptTokens = usage.PromptTokens
}

// PreLoad 触发技能和记忆的文件扫描，用于启动时预热。
func (e *AgentEngine) PreLoad(workDir string) {
	composer := ctxpkg.NewPromptComposer(workDir, e.PlanMode, e.skillKey)
	composer.Build()
}
