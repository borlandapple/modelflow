package types

// FragmentType 是保护片段的分类（与设计文档 MF-05-002 的表 1 对齐）。
type FragmentType string

const (
	FragmentCodeBlock     FragmentType = "code_block"
	FragmentInlineCode    FragmentType = "inline_code"
	FragmentURL           FragmentType = "url"
	FragmentAPIPath       FragmentType = "api_path"
	FragmentFilePath      FragmentType = "file_path"
	FragmentFileName      FragmentType = "file_name"
	FragmentIdentifier    FragmentType = "identifier"
	FragmentConstant      FragmentType = "constant"
	FragmentNumber        FragmentType = "number"
	FragmentMoney         FragmentType = "money"
	FragmentDate          FragmentType = "date"
	FragmentVersion       FragmentType = "version"
	FragmentID            FragmentType = "id"
	FragmentJSONSchema    FragmentType = "json_schema"
	FragmentProtectedMark FragmentType = "protected_marker"
	FragmentCustomKeyword FragmentType = "custom_keyword"
)

// 保护优先级：数字越小优先级越高，重叠时保留高优先级片段。
const (
	PriorityProtectedMarker = 1
	PriorityJSONSchema      = 2
	PriorityCodeBlock       = 4
	PriorityInlineCode      = 6
	PriorityURL             = 7
	PriorityAPIPath         = 7
	PriorityFilePath        = 8
	PriorityCustomKeyword   = 8
	PriorityFileName        = 9
	PriorityMoney           = 9
	PriorityDate            = 9
	PriorityVersion         = 10
	PriorityID              = 10
	PriorityIdentifier      = 11
	PriorityNumber          = 12
)

// ProtectedFragment 是一个保护片段及其在原文中的位置（字节偏移）。
type ProtectedFragment struct {
	ID           string       `json:"id"`
	MessageIndex int          `json:"message_index"`
	Type         FragmentType `json:"type"`
	Start        int          `json:"start"`
	End          int          `json:"end"`
	Original     string       `json:"original"`
	Placeholder  string       `json:"placeholder,omitempty"`
	Reasons      []string     `json:"reasons,omitempty"`
	Priority     int          `json:"priority"`
	// AllowedRemoval 仅在显式启用「移除 System 示例代码」时为 true，
	// 表示该片段是有意删除的示例；验证器对这类片段不做零丢失检查。
	AllowedRemoval bool `json:"allowed_removal,omitempty"`
}
