package types

import "time"

// 模板类型。
const (
	TemplateTypeSystemRefine    = "system_refine"
	TemplateTypeHistoryCompress = "history_compress"
	TemplateTypeCustom          = "custom"
)

// 模板状态。
const (
	TemplateStatusActive   = "active"
	TemplateStatusArchived = "archived"
)

// 内置模板 ID（不落库，由代码提供）。
const (
	BuiltinTemplateSystemRefine    = "builtin-system-refine"
	BuiltinTemplateHistoryCompress = "builtin-history-compress"
)

// Template 是 Prompt 模板当前版本。
type Template struct {
	ID          string    `json:"id"`
	TenantID    string    `json:"tenant_id,omitempty"`
	Name        string    `json:"name"`
	Type        string    `json:"type"`
	Description string    `json:"description,omitempty"`
	Content     string    `json:"content"`
	Variables   []string  `json:"variables"`
	Version     int       `json:"version"`
	Status      string    `json:"status"`
	Builtin     bool      `json:"builtin"`
	CreatedAt   time.Time `json:"created_at,omitempty"`
	UpdatedAt   time.Time `json:"updated_at,omitempty"`
}

// TemplateVersion 是模板的历史版本快照。
type TemplateVersion struct {
	ID         string    `json:"id"`
	TemplateID string    `json:"template_id"`
	Version    int       `json:"version"`
	Content    string    `json:"content"`
	Variables  []string  `json:"variables"`
	CreatedAt  time.Time `json:"created_at"`
}

// TemplateDetail 是模板与全部历史版本。
type TemplateDetail struct {
	Template *Template         `json:"template"`
	Versions []TemplateVersion `json:"versions"`
}

// TemplateInput 是创建 / 更新模板的输入。
type TemplateInput struct {
	Name        string   `json:"name"`
	Type        string   `json:"type"`
	Description string   `json:"description"`
	Content     string   `json:"content"`
	Variables   []string `json:"variables"`
}

// BuiltinTemplates 返回内置优化模板。
//
// 内置模板不落库，作为只读模板与自定义模板一起返回。
func BuiltinTemplates() []Template {
	return []Template{
		{
			ID:          BuiltinTemplateSystemRefine,
			Name:        "System Prompt 精炼",
			Type:        TemplateTypeSystemRefine,
			Description: "在保留约束与保护片段的前提下精简 System Prompt",
			Content: "请在不改变任务目标、约束、否定条件和受保护内容的前提下精简以下 System Prompt。\n\n" +
				"任务描述：{{task_description}}\n" +
				"受保护内容：{{protected_list}}\n\n" +
				"原始 System Prompt：\n{{system_prompt}}\n\n" +
				"仅输出精炼后的 System Prompt 正文。",
			Variables: []string{"task_description", "protected_list", "system_prompt"},
			Version:   1,
			Status:    TemplateStatusActive,
			Builtin:   true,
		},
		{
			ID:          BuiltinTemplateHistoryCompress,
			Name:        "历史对话压缩",
			Type:        TemplateTypeHistoryCompress,
			Description: "把较早的历史对话压缩为保留关键事实的摘要",
			Content: "请把以下历史对话压缩为事实摘要，保留关键事实、执行结果、未完成事项与用户约束，" +
				"不得编造内容。\n\n" +
				"当前任务：{{task_description}}\n" +
				"受保护内容：{{protected_list}}\n\n" +
				"历史对话：\n{{history}}\n\n" +
				"仅输出摘要正文。",
			Variables: []string{"task_description", "protected_list", "history"},
			Version:   1,
			Status:    TemplateStatusActive,
			Builtin:   true,
		},
	}
}
