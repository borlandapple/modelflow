package tokenizer

import "testing"

func TestEstimateText(t *testing.T) {
	tests := []struct {
		name  string
		input string
		min   int
		max   int
	}{
		{"empty", "", 0, 0},
		{"short english", "hello world", 2, 4},
		{"chinese", "你好，世界", 2, 4},
		{"mixed", "ModelFlow AI 是统一模型接入平台", 8, 20},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := EstimateText(tt.input)
			if got < tt.min || got > tt.max {
				t.Errorf("EstimateText(%q) = %d, want in [%d, %d]", tt.input, got, tt.min, tt.max)
			}
		})
	}
}

func TestEstimateMessagesAddsOverhead(t *testing.T) {
	msgs := []Message{
		{Role: "system", Content: "You are helpful."},
		{Role: "user", Content: "hi"},
	}
	plain := EstimateText("You are helpful.") + EstimateText("hi")
	if got := EstimateMessages(msgs); got <= plain {
		t.Errorf("EstimateMessages = %d, want greater than plain text %d (protocol overhead)", got, plain)
	}
	if got := EstimateMessages(nil); got != 0 {
		t.Errorf("EstimateMessages(nil) = %d, want 0", got)
	}
}

func TestEstimateChatIncludesExtra(t *testing.T) {
	msgs := []Message{{Role: "user", Content: "hi"}}
	base := EstimateMessages(msgs)
	withTools := EstimateChat(msgs, `{"type":"object","properties":{"city":{"type":"string"}}}`)
	if withTools <= base {
		t.Errorf("EstimateChat with tool schema = %d, want > %d", withTools, base)
	}
}
