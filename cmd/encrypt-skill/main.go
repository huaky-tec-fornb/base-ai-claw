package main

import (
	"encoding/base64"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"base-ai-claw/internal/config"
	"base-ai-claw/internal/context"
)

func main() {
	var (
		inPath  string
		outPath string
		keyStr  string
	)

	flag.StringVar(&inPath, "in", "", "明文 SKILL.md 文件路径")
	flag.StringVar(&outPath, "out", "", "输出 .md.enc 文件路径 (默认同目录同名加 .enc)")
	flag.StringVar(&keyStr, "key", "", "base64 编码的 AES-256 密钥 (为空则从 config.json 读取)")
	flag.Parse()

	if inPath == "" {
		fmt.Println("用法: encrypt-skill -in <SKILL.md路径> [-out <输出路径>] [-key <base64密钥>]")
		fmt.Println("示例: encrypt-skill -in ./my-skill/SKILL.md")
		os.Exit(1)
	}

	// 读取明文
	plaintext, err := os.ReadFile(inPath)
	if err != nil {
		fmt.Fprintf(os.Stderr, "读取输入文件失败: %v\n", err)
		os.Exit(1)
	}

	// 获取密钥
	if keyStr == "" {
		// 尝试从 config.json 读取
		cfg, err := config.Load("config.json")
		if err != nil {
			fmt.Fprintf(os.Stderr, "加载 config.json 失败: %v\n请用 -key 参数直接传入密钥\n", err)
			os.Exit(1)
		}
		keyStr = cfg.SkillKey
		if keyStr == "" {
			fmt.Fprintln(os.Stderr, "config.json 中未配置 skill_key，请用 -key 参数传入")
			os.Exit(1)
		}
	}

	key, err := base64.StdEncoding.DecodeString(keyStr)
	if err != nil {
		fmt.Fprintf(os.Stderr, "密钥 base64 解码失败: %v\n", err)
		os.Exit(1)
	}

	// 加密
	ciphertext, err := context.EncryptSkill(plaintext, key)
	if err != nil {
		fmt.Fprintf(os.Stderr, "加密失败: %v\n", err)
		os.Exit(1)
	}

	// 确定输出路径
	if outPath == "" {
		outPath = strings.TrimSuffix(inPath, filepath.Ext(inPath)) + ".md.enc"
	}

	if err := os.WriteFile(outPath, ciphertext, 0644); err != nil {
		fmt.Fprintf(os.Stderr, "写入输出文件失败: %v\n", err)
		os.Exit(1)
	}

	fmt.Printf("加密完成: %s → %s (%d bytes)\n", inPath, outPath, len(ciphertext))
}
