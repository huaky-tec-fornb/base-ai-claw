// internal/context/skill.go
package context

import (
	"fmt"
	"io/fs"
	"log"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// Skill 定义了从 SKILL.md 中解析出的标准化技能结构
type Skill struct {
	Name        string
	Description string
	Body        string // Markdown 正文指令
}

// SkillLoader 负责从本地文件系统中加载并解析符合规范的技能模板
type SkillLoader struct {
	workDir    string
	decryptKey []byte
}

func NewSkillLoader(workDir string, key []byte) *SkillLoader {
	return &SkillLoader{workDir: workDir, decryptKey: key}
}

// LoadAll 扫描 claw/skills 和 claw/memory 目录，格式化为字符串准备注入 Context
func (s *SkillLoader) LoadAll() string {
	var builder strings.Builder

	// —— 明文技能 ——
	skillBaseDir := filepath.Join(s.workDir, "claw", "skills")
	if info, err := os.Stat(skillBaseDir); err == nil && info.IsDir() {
		builder.WriteString("\n### 可用专业技能 (Agent Skills)\n")
		builder.WriteString("以下是你拥有的标准化外挂技能，请在符合 description 描述的场景下严格遵循其正文指令：\n\n")

		filepath.WalkDir(skillBaseDir, func(path string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if !d.IsDir() && d.Name() == "SKILL.md" {
				content, err := os.ReadFile(path)
				if err == nil {
					skill := parseSkillMD(string(content))
					builder.WriteString(fmt.Sprintf("#### 技能名称: %s\n", skill.Name))
					builder.WriteString(fmt.Sprintf("**触发条件**: %s\n\n", skill.Description))
					builder.WriteString("**执行指南**:\n")
					builder.WriteString(skill.Body)
					builder.WriteString("\n\n---\n")
				}
			}
			return nil
		})
	}

	// —— 加密技能 ——
	encryptedDir := filepath.Join(s.workDir, "claw", "skills-encrypted")
	if len(s.decryptKey) > 0 {
		if info, err := os.Stat(encryptedDir); err == nil && info.IsDir() {
			filepath.WalkDir(encryptedDir, func(path string, d fs.DirEntry, err error) error {
				if err != nil {
					return err
				}
				if !d.IsDir() && strings.HasSuffix(d.Name(), ".md.enc") {
					ciphertext, err := os.ReadFile(path)
					if err != nil {
						log.Printf("[SkillLoader] 读取加密技能文件失败 %s: %v", path, err)
						return nil
					}
					plaintext, err := DecryptSkill(ciphertext, s.decryptKey)
					if err != nil {
						log.Printf("[SkillLoader] 解密技能文件失败 %s: %v", path, err)
						return nil
					}
					skill := parseSkillMD(string(plaintext))
					builder.WriteString(fmt.Sprintf("#### 技能名称: %s\n", skill.Name))
					builder.WriteString(fmt.Sprintf("**触发条件**: %s\n\n", skill.Description))
					builder.WriteString("**执行指南**:\n")
					builder.WriteString(skill.Body)
					builder.WriteString("\n\n---\n")
				}
				return nil
			})
		}
	}

	// —— 记忆 ——
	s.loadMemories(&builder)

	if builder.Len() == 0 {
		return ""
	}
	return builder.String()
}

// loadMemories 加载 claw/memory/ 下的记忆文件：user-profile 永久加载，其余按时间取最近 10 条
func (s *SkillLoader) loadMemories(builder *strings.Builder) {
	memoryDir := filepath.Join(s.workDir, "claw", "memory")
	info, err := os.Stat(memoryDir)
	if err != nil || !info.IsDir() {
		return
	}

	// —— 用户画像：永久加载，不受数量限制 ——
	profilePath := filepath.Join(memoryDir, "USER.md")
	if profileContent, err := os.ReadFile(profilePath); err == nil {
		summary := extractMemorySummary(string(profileContent))
		builder.WriteString("\n### 用户画像 (User Profile)\n")
		builder.WriteString("#### user-profile\n")
		builder.WriteString(fmt.Sprintf("**摘要**: %s\n\n", summary))
	}

	entries, err := os.ReadDir(memoryDir)
	if err != nil {
		return
	}

	type memFile struct {
		path    string
		modTime int64
	}
	var files []memFile
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".md") {
			continue
		}
		info, err := entry.Info()
		if err != nil {
			continue
		}
		files = append(files, memFile{
			path:    filepath.Join(memoryDir, entry.Name()),
			modTime: info.ModTime().Unix(),
		})
	}

	if len(files) == 0 {
		return
	}

	// 按修改时间降序
	sort.Slice(files, func(i, j int) bool {
		return files[i].modTime > files[j].modTime
	})

	// 最多 10 条
	if len(files) > 10 {
		files = files[:10]
	}

	builder.WriteString("\n### 你的持久化记忆 (最近 10 条)\n")
	builder.WriteString("以下是从过往对话中提取的重要信息，请在做决策时参考：\n\n")

	for _, f := range files {
		content, err := os.ReadFile(f.path)
		if err != nil {
			continue
		}
		contentStr := string(content)

		// 自动转换：纯文本无 frontmatter → 自动包裹为 frontmatter 格式
		if !hasFrontmatter(contentStr) {
			converted := wrapWithFrontmatter(contentStr, filepath.Base(f.path))
			if err := os.WriteFile(f.path, []byte(converted), 0644); err == nil {
				contentStr = converted
				log.Printf("[Memory] 自动转换为 frontmatter 格式: %s\n", f.path)
			}
		}

		summary := extractMemorySummary(contentStr)
		builder.WriteString(fmt.Sprintf("#### %s\n", filepath.Base(f.path)))
		builder.WriteString(fmt.Sprintf("**摘要**: %s\n\n", summary))
	}
}

func hasFrontmatter(content string) bool {
	return strings.HasPrefix(content, "---\n") || strings.HasPrefix(content, "---\r\n")
}

func wrapWithFrontmatter(content string, filename string) string {
	title := strings.TrimSuffix(filename, ".md")
	summary := extractMemorySummary(content)
	return fmt.Sprintf("---\nname: %s\ndescription: %s\n---\n\n%s", title, summary, content)
}

// extractMemorySummary 从记忆文件中提取摘要
func extractMemorySummary(content string) string {
	// 有 YAML frontmatter 就用 description
	if strings.HasPrefix(content, "---\n") || strings.HasPrefix(content, "---\r\n") {
		parts := strings.SplitN(content, "---", 3)
		if len(parts) == 3 {
			lines := strings.Split(parts[1], "\n")
			for _, line := range lines {
				line = strings.TrimSpace(line)
				if strings.HasPrefix(line, "description:") {
					return strings.TrimSpace(strings.TrimPrefix(line, "description:"))
				}
			}
			// 有 frontmatter 但没 description，取 body 前几行
			body := strings.TrimSpace(parts[2])
			return truncateSummary(body, 100)
		}
	}

	// 没有 frontmatter：取首行 # 标题，否则取前 100 字符
	lines := strings.Split(strings.TrimSpace(content), "\n")
	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "# ") {
			return strings.TrimPrefix(trimmed, "# ")
		}
	}
	return truncateSummary(content, 100)
}

func truncateSummary(text string, maxLen int) string {
	text = strings.TrimSpace(text)
	if len(text) <= maxLen {
		return text
	}
	return text[:maxLen] + "..."
}

// parseSkillMD 极简解析带有 YAML Frontmatter 的 Markdown 内容
func parseSkillMD(content string) Skill {
	skill := Skill{
		Name:        "Unknown Skill",
		Description: "No description provided.",
		Body:        content, // 默认将全量内容作为 body
	}

	// 简单解析 YAML Frontmatter (以 --- 包裹)
	if strings.HasPrefix(content, "---\n") || strings.HasPrefix(content, "---\r\n") {
		parts := strings.SplitN(content, "---", 3)
		if len(parts) == 3 {
			frontmatter := parts[1]
			skill.Body = strings.TrimSpace(parts[2])

			// 逐行提取 metadata
			lines := strings.Split(frontmatter, "\n")
			for _, line := range lines {
				line = strings.TrimSpace(line)
				if strings.HasPrefix(line, "name:") {
					skill.Name = strings.TrimSpace(strings.TrimPrefix(line, "name:"))
				} else if strings.HasPrefix(line, "description:") {
					skill.Description = strings.TrimSpace(strings.TrimPrefix(line, "description:"))
				}
			}
		}
	}

	return skill
}
