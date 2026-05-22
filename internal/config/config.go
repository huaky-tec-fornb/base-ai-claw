package config

import (
	"encoding/json"
	"fmt"
	"os"
)

type Config struct {
	DeepSeekAPI      string `json:"deepseek_api"`
	Model            string `json:"model"`
	SkillKey         string `json:"skill_key"`          // base64 编码的 AES-256 密钥，为空则跳过加密技能
	MaxContextTokens int    `json:"max_context_tokens"` // 模型最大上下文窗口，0 则使用默认值 (131072)
}

func Load(path string) (*Config, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("读取配置文件失败 (%s): %w", path, err)
	}

	cfg := &Config{}
	if err := json.Unmarshal(data, cfg); err != nil {
		return nil, fmt.Errorf("解析配置文件失败: %w", err)
	}

	if cfg.DeepSeekAPI == "" {
		return nil, fmt.Errorf("配置项 deepseek_api 不能为空")
	}
	if cfg.Model == "" {
		cfg.Model = "deepseek-v4-pro"
	}

	return cfg, nil
}
