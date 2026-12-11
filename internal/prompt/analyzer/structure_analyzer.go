package analyzer

import (
	"fmt"
	"unicode/utf8"

	"github.com/modelflow/modelflow/internal/prompt/types"
	"github.com/modelflow/modelflow/pkg/tokenizer"
)

// StructureAnalyzer 负责识别角色、System 段、历史消息、Tool 定义并输出标准化结构。
type StructureAnalyzer struct {
	detector *Detector
}

// NewStructureAnalyzer 创建结构分析器。
func NewStructureAnalyzer(detector *Detector) *StructureAnalyzer {
	return &StructureAnalyzer{detector: detector}
}

// Analyze 分析请求的 Prompt 结构。
func (a *StructureAnalyzer) Analyze(req *types.PromptRequest, cfg types.RuleConfig) *types.AnalyzedPrompt {
	ap := &types.AnalyzedPrompt{
		RequestID: req.RequestID,
		Tools:     req.Tools,
		HasTools:  len(req.Tools) > 0,
	}

	lastUser := -1
	for i, m := range req.Messages {
		if types.NormalizeRole(m.Role) == types.RoleUser {
			lastUser = i
		}
	}

	est := make([]tokenizer.Message, 0, len(req.Messages))
	for i, m := range req.Messages {
		role := types.NormalizeRole(m.Role)
		am := types.AnalyzedMessage{
			Index:      i,
			Role:       role,
			Tokens:     tokenizer.EstimateText(m.Content),
			CharLength: utf8.RuneCountInString(m.Content),
		}
		ap.Stats.TotalMessages++

		switch role {
		case types.RoleSystem:
			am.Category = types.CategorySystem
			am.Protected = !cfg.OptimizeSystem
			am.Reason = "System Prompt 默认受保护"
			ap.HasSystem = true
			ap.Stats.SystemMessages++
		case types.RoleDeveloper:
			am.Category = types.CategoryDeveloper
			am.Protected = !cfg.OptimizeSystem
			am.Reason = "Developer 指令默认受保护"
			ap.Stats.DeveloperMessages++
		case types.RoleTool:
			am.Category = types.CategoryTool
			am.Protected = true
			am.Reason = "Tool 结果不可改写"
			ap.Stats.ToolMessages++
		case types.RoleAssistant:
			am.Category = types.CategoryHistory
			am.Protected = !cfg.CompressHistory
			if am.Protected {
				am.Reason = "assistant 历史消息默认受保护"
			}
			ap.Stats.AssistantMessages++
			ap.Stats.HistoryMessages++
		case types.RoleUser:
			ap.Stats.UserMessages++
			ap.UserTurns++
			if i == lastUser {
				am.Category = types.CategoryCurrentUser
			} else {
				am.Category = types.CategoryHistory
				am.Protected = !cfg.CompressHistory
				if am.Protected {
					am.Reason = "较早历史消息默认受保护"
				}
				ap.Stats.HistoryMessages++
			}
		default:
			am.Category = types.CategoryUnknown
			am.Protected = true
			am.Reason = "未知角色整体受保护"
		}

		if m.Content != "" {
			frags, warnings := a.detector.DetectWithWarnings(m.Content)
			for k := range frags {
				frags[k].MessageIndex = i
			}
			am.Fragments = frags
			ap.Stats.ProtectedFragments += len(frags)
			for _, w := range warnings {
				ap.Warnings = append(ap.Warnings, fmt.Sprintf("消息 %d：%s", i, w))
			}
			// 整条消息是 JSON Schema 时强制整体保护。
			for _, f := range frags {
				if f.Type == types.FragmentJSONSchema {
					am.Protected = true
					am.Reason = "消息内容为 JSON Schema，整体受保护"
					break
				}
			}
		}

		est = append(est, tokenizer.Message{Role: role, Content: m.Content})
		ap.Messages = append(ap.Messages, am)
	}

	ap.Stats.TotalTokens = tokenizer.EstimateMessages(est)
	for _, raw := range req.Tools {
		ap.Stats.TotalTokens += tokenizer.EstimateText(string(raw))
	}

	return ap
}
