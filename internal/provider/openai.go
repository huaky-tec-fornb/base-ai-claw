package provider

import (
	"base-ai-claw/internal/schema"
	"context"
	"encoding/json"
	"fmt"
	"os"

	"github.com/sashabaranov/go-openai"
)
	
type OpenAIProvider struct {
	client *openai.Client
	model  string
}

// NewZhipuOpenAIProvider 基于 sashabaranov/go-openai 对接 DeepSeek
func NewZhipuOpenAIProvider(model string) *OpenAIProvider {
	apiKey := os.Getenv("DEEP-SEEK-API")
	if apiKey == "" {
		panic("请设置环境变量 DEEP-SEEK-API")
	}

	config := openai.DefaultConfig(apiKey)
	config.BaseURL = "https://api.deepseek.com"

	return &OpenAIProvider{
		client: openai.NewClientWithConfig(config),
		model:  model,
	}
}

func (p *OpenAIProvider) Generate(ctx context.Context, msgs []schema.Message, availableTools []schema.ToolDefinition) (*schema.Message, error) {
	var openaiMsgs []openai.ChatCompletionMessage

	// 1. 翻译上下文消息（核心：reasoning_content 必须原样回传）
	for _, msg := range msgs {
		switch msg.Role {
		case schema.RoleSystem:
			openaiMsgs = append(openaiMsgs, openai.ChatCompletionMessage{
				Role:    openai.ChatMessageRoleSystem,
				Content: msg.Content,
			})

		case schema.RoleUser:
			openaiMsgs = append(openaiMsgs, openai.ChatCompletionMessage{
				Role:    openai.ChatMessageRoleUser,
				Content: msg.Content,
			})

		case schema.RoleAssistant:
			astMsg := openai.ChatCompletionMessage{
				Role:             openai.ChatMessageRoleAssistant,
				Content:          msg.Content,
				ReasoningContent: msg.ReasoningContent, // 【关键】回传思维链
			}
			if len(msg.ToolCalls) > 0 {
				for _, tc := range msg.ToolCalls {
					astMsg.ToolCalls = append(astMsg.ToolCalls, openai.ToolCall{
						ID:   tc.ID,
						Type: openai.ToolTypeFunction,
						Function: openai.FunctionCall{
							Name:      tc.Name,
							Arguments: string(tc.Arguments),
						},
					})
				}
			}
			openaiMsgs = append(openaiMsgs, astMsg)

		case schema.RoleTool:
			openaiMsgs = append(openaiMsgs, openai.ChatCompletionMessage{
				Role:       openai.ChatMessageRoleTool,
				Content:    msg.Content,
				ToolCallID: msg.ToolCallID,
			})
		}
	}

	// 2. 翻译工具定义
	var openaiTools []openai.Tool
	for _, toolDef := range availableTools {
		var params map[string]interface{}
		if m, ok := toolDef.InputSchema.(map[string]interface{}); ok {
			params = m
		} else {
			b, _ := json.Marshal(toolDef.InputSchema)
			_ = json.Unmarshal(b, &params)
		}

		openaiTools = append(openaiTools, openai.Tool{
			Type: openai.ToolTypeFunction,
			Function: &openai.FunctionDefinition{
				Name:        toolDef.Name,
				Description: toolDef.Description,
				Parameters:  params,
			},
		})
	}

	// 3. 构建请求
	req := openai.ChatCompletionRequest{
		Model:    p.model,
		Messages: openaiMsgs,
	}
	if len(openaiTools) > 0 {
		req.Tools = openaiTools
	}

	// 4. 发送请求
	resp, err := p.client.CreateChatCompletion(ctx, req)
	if err != nil {
		return nil, fmt.Errorf("API 请求失败: %w", err)
	}
	if len(resp.Choices) == 0 {
		return nil, fmt.Errorf("API 返回了空的 Choices")
	}

	// 5. 反向翻译（核心：提取 reasoning_content）
	choice := resp.Choices[0].Message
	resultMsg := &schema.Message{
		Role:             schema.RoleAssistant,
		Content:          choice.Content,
		ReasoningContent: choice.ReasoningContent, // 【关键】提取思维链
	}

	for _, tc := range choice.ToolCalls {
		if tc.Type == openai.ToolTypeFunction {
			resultMsg.ToolCalls = append(resultMsg.ToolCalls, schema.ToolCall{
				ID:        tc.ID,
				Name:      tc.Function.Name,
				Arguments: []byte(tc.Function.Arguments),
			})
		}
	}

	return resultMsg, nil
}
