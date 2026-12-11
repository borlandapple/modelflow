package openai_compatible

import (
	"encoding/json"
	"testing"
)

func TestChatUsageCachedTokens(t *testing.T) {
	tests := []struct {
		name string
		body string
		want int
	}{
		{
			name: "openai prompt_tokens_details",
			body: `{"prompt_tokens":120,"completion_tokens":10,"prompt_tokens_details":{"cached_tokens":80}}`,
			want: 80,
		},
		{
			name: "gateway top-level cached_tokens",
			body: `{"prompt_tokens":120,"cached_tokens":60}`,
			want: 60,
		},
		{
			name: "anthropic style cache_read_input_tokens",
			body: `{"prompt_tokens":120,"cache_read_input_tokens":30}`,
			want: 30,
		},
		{
			name: "no cache info",
			body: `{"prompt_tokens":120}`,
			want: 0,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var u chatUsage
			if err := json.Unmarshal([]byte(tt.body), &u); err != nil {
				t.Fatal(err)
			}
			if got := u.cached(); got != tt.want {
				t.Errorf("cached() = %d, want %d", got, tt.want)
			}
		})
	}
}
