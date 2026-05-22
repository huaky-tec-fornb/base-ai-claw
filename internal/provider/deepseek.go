package provider

import (
	"base-ai-claw/internal/schema"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"time"
)

// —— DeepSeek API wire types (unexported) ——

type deepSeekRequest struct {
	Model           string            `json:"model"`
	Messages        []deepSeekMessage `json:"messages"`
	Tools           []deepSeekTool    `json:"tools,omitempty"`
	ReasoningEffort string            `json:"reasoning_effort,omitempty"`
}

// deepSeekMessage is reused for both request and response since the wire format is identical.
type deepSeekMessage struct {
	Role             string             `json:"role"`
	Content          string             `json:"content"`
	ReasoningContent string             `json:"reasoning_content,omitempty"`
	ToolCallID       string             `json:"tool_call_id,omitempty"`
	ToolCalls        []deepSeekToolCall `json:"tool_calls,omitempty"`
}

type deepSeekToolCall struct {
	ID       string           `json:"id"`
	Type     string           `json:"type"`
	Function deepSeekFuncCall `json:"function"`
}

type deepSeekFuncCall struct {
	Name      string `json:"name"`
	Arguments string `json:"arguments"` // JSON string, NOT object
}

type deepSeekTool struct {
	Type     string          `json:"type"`
	Function deepSeekFuncDef `json:"function"`
}

type deepSeekFuncDef struct {
	Name        string      `json:"name"`
	Description string      `json:"description"`
	Parameters  interface{} `json:"parameters"`
}

type deepSeekUsage struct {
	PromptTokens     int `json:"prompt_tokens"`
	CompletionTokens int `json:"completion_tokens"`
	TotalTokens      int `json:"total_tokens"`
}

type deepSeekResponse struct {
	Choices []deepSeekChoice `json:"choices"`
	Usage   deepSeekUsage    `json:"usage"`
}

type deepSeekChoice struct {
	Message deepSeekMessage `json:"message"`
}

type deepSeekErrorResponse struct {
	Error struct {
		Message string `json:"message"`
		Type    string `json:"type"`
	} `json:"error"`
}

// —— Provider ——

type DeepSeekProvider struct {
	apiKey     string
	model      string
	baseURL    string
	httpClient *http.Client
}

func NewDeepSeekProvider(apiKey, model string) *DeepSeekProvider {
	return &DeepSeekProvider{
		apiKey:  apiKey,
		model:   model,
		baseURL: "https://api.deepseek.com/v1/chat/completions",
		httpClient: &http.Client{
			Timeout: 120 * time.Second,
		},
	}
}

func (p *DeepSeekProvider) Generate(ctx context.Context, msgs []schema.Message, availableTools []schema.ToolDefinition) (*schema.Message, *schema.TokenUsage, error) {
	// 1. Translate messages
	dsMsgs := make([]deepSeekMessage, 0, len(msgs))
	for _, msg := range msgs {
		dsMsg := deepSeekMessage{
			Role:             string(msg.Role),
			Content:          msg.Content,
			ReasoningContent: msg.ReasoningContent,
			ToolCallID:       msg.ToolCallID,
		}
		for _, tc := range msg.ToolCalls {
			dsMsg.ToolCalls = append(dsMsg.ToolCalls, deepSeekToolCall{
				ID:   tc.ID,
				Type: "function",
				Function: deepSeekFuncCall{
					Name:      tc.Name,
					Arguments: string(tc.Arguments),
				},
			})
		}
		dsMsgs = append(dsMsgs, dsMsg)
	}

	// 2. Translate tool definitions
	var dsTools []deepSeekTool
	if len(availableTools) > 0 {
		for _, td := range availableTools {
			dsTools = append(dsTools, deepSeekTool{
				Type: "function",
				Function: deepSeekFuncDef{
					Name:        td.Name,
					Description: td.Description,
					Parameters:  td.InputSchema,
				},
			})
		}
	}

	// 3. Build request
	req := deepSeekRequest{
		Model:           p.model,
		Messages:        dsMsgs,
		ReasoningEffort: "max",
	}
	if len(dsTools) > 0 {
		req.Tools = dsTools
	}

	body, err := json.Marshal(req)
	if err != nil {
		return nil, nil, fmt.Errorf("序列化请求失败: %w", err)
	}

	// 4. Send HTTP request
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, p.baseURL, bytes.NewReader(body))
	if err != nil {
		return nil, nil, fmt.Errorf("创建 HTTP 请求失败: %w", err)
	}
	httpReq.Header.Set("Authorization", "Bearer "+p.apiKey)
	httpReq.Header.Set("Content-Type", "application/json")

	resp, err := p.httpClient.Do(httpReq)
	if err != nil {
		return nil, nil, fmt.Errorf("API 请求失败: %w", err)
	}
	defer resp.Body.Close()

	respBody, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, nil, fmt.Errorf("读取响应失败: %w", err)
	}

	// 5. Handle errors
	if resp.StatusCode != http.StatusOK {
		var errResp deepSeekErrorResponse
		if json.Unmarshal(respBody, &errResp) == nil && errResp.Error.Message != "" {
			return nil, nil, fmt.Errorf("API 错误 (%d): %s", resp.StatusCode, errResp.Error.Message)
		}
		return nil, nil, fmt.Errorf("API 错误 (%d): %s", resp.StatusCode, string(respBody))
	}

	// 6. Parse response
	var dsResp deepSeekResponse
	if err := json.Unmarshal(respBody, &dsResp); err != nil {
		return nil, nil, fmt.Errorf("解析响应 JSON 失败: %w", err)
	}
	if len(dsResp.Choices) == 0 {
		return nil, nil, fmt.Errorf("API 返回了空的 Choices")
	}

	// 7. Translate back
	choice := dsResp.Choices[0].Message
	resultMsg := &schema.Message{
		Role:             schema.Role(choice.Role),
		Content:          choice.Content,
		ReasoningContent: choice.ReasoningContent,
	}

	for _, tc := range choice.ToolCalls {
		if tc.Type == "function" {
			resultMsg.ToolCalls = append(resultMsg.ToolCalls, schema.ToolCall{
				ID:        tc.ID,
				Name:      tc.Function.Name,
				Arguments: json.RawMessage(tc.Function.Arguments),
			})
		}
	}

	usage := &schema.TokenUsage{
		PromptTokens:     dsResp.Usage.PromptTokens,
		CompletionTokens: dsResp.Usage.CompletionTokens,
		TotalTokens:      dsResp.Usage.TotalTokens,
	}

	return resultMsg, usage, nil
}
