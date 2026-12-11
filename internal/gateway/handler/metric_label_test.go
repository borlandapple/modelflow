package handler

import (
	"strings"
	"testing"
)

// F2-10：用户输入的 model 名不得把换行/引号/空格注入 Prometheus label，
// 也不得因超长导致基数与内存问题。
func TestMetricModelLabelSanitises(t *testing.T) {
	cases := map[string]string{
		"qwen3.5:9b":                  "qwen3.5:9b",
		"ollama/dengcao/Qwen3:Q4_K_M": "ollama/dengcao/Qwen3:Q4_K_M",
		"bad\nmodel\"x\\y":            "bad_model_x_y",
		"has space":                   "has_space",
		"":                            "unknown",
		strings.Repeat("a", 100):      strings.Repeat("a", 64),
		strings.Repeat("长", 100):      strings.Repeat("_", 0) + strings.Repeat("_", 64),
	}
	for in, want := range cases {
		got := metricModelLabel(in)
		if got != want {
			t.Errorf("metricModelLabel(%q) = %q, want %q", in, got, want)
		}
		// 归一后只含安全字符。
		for _, r := range got {
			if !((r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') ||
				(r >= '0' && r <= '9') || strings.ContainsRune("._:/-", r)) {
				t.Errorf("unsafe char %q in label %q", r, got)
				break
			}
		}
	}
}
