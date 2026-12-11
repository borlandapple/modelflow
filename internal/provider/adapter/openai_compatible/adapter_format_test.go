package openai_compatible

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/modelflow/modelflow/internal/provider/types"
)

func TestBuildChatRequestResponseFormat(t *testing.T) {
	schema := map[string]any{"type": "object", "required": []any{"answer"}}

	// 未设置：字段应省略
	body, err := json.Marshal(buildChatRequest(types.ProviderRequest{Model: "m"}, false))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(body), "response_format") {
		t.Errorf("response_format should be omitted when nil: %s", body)
	}

	// 设置后：透传 type 与 json_schema
	req := types.ProviderRequest{
		Model: "m",
		ResponseFormat: &types.ResponseFormat{
			Type:       "json_schema",
			JSONSchema: map[string]any{"name": "answer", "schema": schema},
		},
	}
	body, err = json.Marshal(buildChatRequest(req, false))
	if err != nil {
		t.Fatal(err)
	}
	var back chatRequest
	if err := json.Unmarshal(body, &back); err != nil {
		t.Fatal(err)
	}
	if back.ResponseFormat == nil || back.ResponseFormat.Type != "json_schema" {
		t.Fatalf("response_format missing: %s", body)
	}
	inner, ok := back.ResponseFormat.JSONSchema["schema"].(map[string]any)
	if !ok || inner["type"] != "object" {
		t.Errorf("nested schema lost: %v", back.ResponseFormat.JSONSchema)
	}
}
