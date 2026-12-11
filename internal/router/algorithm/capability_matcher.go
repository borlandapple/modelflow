package algorithm

import (
	"fmt"

	rtypes "github.com/modelflow/modelflow/internal/router/types"
)

// RequiredCapabilities 返回任务画像推导出的必需能力标签（TASK-P07-003）。
func RequiredCapabilities(p rtypes.TaskProfile) []string {
	var req []string
	if p.NeedsCode {
		req = append(req, rtypes.CapSupportsCode)
	}
	if p.NeedsJSON {
		req = append(req, rtypes.CapSupportsJSONOutput)
	}
	if p.NeedsTools {
		req = append(req, rtypes.CapSupportsTools)
	}
	if p.NeedsVision {
		req = append(req, rtypes.CapSupportsImages)
	}
	return req
}

// MatchResult 是能力匹配结果；Excluded 时 Reason 记入决策日志。
type MatchResult struct {
	Excluded bool
	Reason   string
}

// MatchCapabilities 做能力硬过滤。
// 未声明任何能力标签的模型视为「未知」，不做硬排除（避免 capabilities='[]' 时全军覆没）。
func MatchCapabilities(c *rtypes.ModelCandidate, required []string) MatchResult {
	if len(required) == 0 || !c.CapabilitiesKnown() {
		return MatchResult{}
	}
	for _, r := range required {
		if !c.HasCapability(r) {
			return MatchResult{Excluded: true, Reason: fmt.Sprintf("capability_missing:%s", r)}
		}
	}
	return MatchResult{}
}
