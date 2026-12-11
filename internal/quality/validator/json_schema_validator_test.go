package validator

import (
	"encoding/json"
	"strings"
	"testing"
)

func mustParse(t *testing.T, s string) any {
	t.Helper()
	v, err := ParseJSONStrict(s)
	if err != nil {
		t.Fatalf("ParseJSONStrict(%q): %v", s, err)
	}
	return v
}

func TestParseJSONStrict(t *testing.T) {
	if _, err := ParseJSONStrict(`{"a": 1}`); err != nil {
		t.Errorf("valid object rejected: %v", err)
	}
	if _, err := ParseJSONStrict(`{"a": 1, "a": 2}`); err == nil || !strings.Contains(err.Error(), "duplicate") {
		t.Errorf("duplicate key should fail, got %v", err)
	}
	if _, err := ParseJSONStrict(`{"a":1} {"b":2}`); err == nil || !strings.Contains(err.Error(), "multiple") {
		t.Errorf("multiple top-level values should fail, got %v", err)
	}
	// 大整数保精度
	v := mustParse(t, `{"n": 9007199254740993}`)
	num, ok := v.(map[string]any)["n"].(json.Number)
	if !ok || num.String() != "9007199254740993" {
		t.Errorf("big int lost precision: %#v", v.(map[string]any)["n"])
	}
	// 深度限制
	deep := strings.Repeat("[", 70) + strings.Repeat("]", 70)
	if _, err := ParseJSONStrict(deep); err == nil {
		t.Error("depth over limit should fail")
	}
	// 合法空容器
	mustParse(t, `{"a": {}, "b": []}`)
}

func TestValidateSchema(t *testing.T) {
	tests := []struct {
		name     string
		doc      string
		schema   map[string]any
		wantErrs int    // 期望违规数
		wantPath string // 首个违规的期望路径（可选）
	}{
		{"合规文档", `{"name":"x","age":30}`,
			map[string]any{
				"type": "object",
				"properties": map[string]any{
					"name": map[string]any{"type": "string"},
					"age":  map[string]any{"type": "integer"},
				},
				"required": []any{"name", "age"},
			}, 0, ""},
		{"缺必需字段", `{"name":"x"}`,
			map[string]any{"type": "object", "required": []any{"name", "age"}}, 1, "$"},
		{"类型不符", `[1,2]`,
			map[string]any{"type": "object"}, 1, "$"},
		{"嵌套数组路径", `{"users":[{"age":"bad"}]}`,
			map[string]any{
				"type": "object",
				"properties": map[string]any{
					"users": map[string]any{"type": "array", "items": map[string]any{
						"type":       "object",
						"properties": map[string]any{"age": map[string]any{"type": "integer"}},
					}},
				},
			}, 1, "$.users[0].age"},
		{"enum 违规", `{"c":"red"}`,
			map[string]any{"properties": map[string]any{
				"c": map[string]any{"enum": []any{"green", "blue"}}}}, 1, "$.c"},
		{"enum 通过", `{"c":"green"}`,
			map[string]any{"properties": map[string]any{
				"c": map[string]any{"enum": []any{"green", "blue"}}}}, 0, ""},
		{"const 违规", `{"v":2}`,
			map[string]any{"properties": map[string]any{
				"v": map[string]any{"const": float64(1)}}}, 1, "$.v"},
		{"pattern 违规", `{"id":"abc"}`,
			map[string]any{"properties": map[string]any{
				"id": map[string]any{"type": "string", "pattern": `^\d+$`}}}, 1, "$.id"},
		{"长度边界(CJK 按字符)", `{"s":"你好"}`,
			map[string]any{"properties": map[string]any{
				"s": map[string]any{"minLength": float64(3)}}}, 1, "$.s"},
		{"数值范围", `{"n":11}`,
			map[string]any{"properties": map[string]any{
				"n": map[string]any{"type": "number", "maximum": float64(10)}}}, 1, "$.n"},
		{"additionalProperties false", `{"a":1,"b":2}`,
			map[string]any{"properties": map[string]any{"a": map[string]any{}},
				"additionalProperties": false}, 1, "$.b"},
		{"additionalProperties schema", `{"x":"str"}`,
			map[string]any{"additionalProperties": map[string]any{"type": "number"}}, 1, "$.x"},
		{"$ref defs 通过", `{"u":{"name":"a"}}`,
			map[string]any{
				"$defs": map[string]any{
					"User": map[string]any{"type": "object", "required": []any{"name"}},
				},
				"properties": map[string]any{"u": map[string]any{"$ref": "#/$defs/User"}},
			}, 0, ""},
		{"$ref defs 违规", `{"u":{}}`,
			map[string]any{
				"$defs": map[string]any{
					"User": map[string]any{"type": "object", "required": []any{"name"}},
				},
				"properties": map[string]any{"u": map[string]any{"$ref": "#/$defs/User"}},
			}, 1, "$.u"},
		{"外部 $ref 拒绝", `{"u":{}}`,
			map[string]any{"properties": map[string]any{
				"u": map[string]any{"$ref": "https://evil/schema"}}}, 1, "$.u"},
		{"integer 1.0 合法", `{"n":1.0}`,
			map[string]any{"properties": map[string]any{
				"n": map[string]any{"type": "integer"}}}, 0, ""},
		{"integer 1.5 非法", `{"n":1.5}`,
			map[string]any{"properties": map[string]any{
				"n": map[string]any{"type": "integer"}}}, 1, "$.n"},
		{"未支持关键字跳过", `{"n":1}`,
			map[string]any{"allOf": []any{}, "anyOf": []any{}, "type": "object"}, 0, ""},
		{"null 类型", `{"v":null}`,
			map[string]any{"properties": map[string]any{
				"v": map[string]any{"type": "null"}}}, 0, ""},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			value := mustParse(t, tt.doc)
			errs := ValidateSchema(value, tt.schema)
			if len(errs) != tt.wantErrs {
				t.Fatalf("got %d errors %v, want %d", len(errs), errs, tt.wantErrs)
			}
			if tt.wantPath != "" && errs[0].Path != tt.wantPath {
				t.Errorf("first error path = %q, want %q", errs[0].Path, tt.wantPath)
			}
		})
	}
}
