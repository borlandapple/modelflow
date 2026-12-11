package validator

import (
	"encoding/json"
	"fmt"
	"math"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"
)

// SchemaError 是一条 Schema 违规，带 JSONPath 风格错误路径（TASK-P08-002）。
type SchemaError struct {
	Path    string `json:"path"`
	Message string `json:"message"`
}

func (e SchemaError) Error() string { return e.Path + ": " + e.Message }

// schemaRoot 携带 $defs 解析所需的根 Schema。
type schemaRoot struct {
	defs map[string]any
}

// ValidateSchema 用 JSON Schema 子集验证已解析的 JSON 值（value 来自 ParseJSONStrict，
// 数字为 json.Number）。支持关键字：
// type / properties / required / items / enum / const / pattern /
// minLength / maxLength / minimum / maximum / additionalProperties / $ref(#/$defs/...)。
// 未支持的关键字（allOf/anyOf/format 等）被跳过——由调用方标注为未评估。
func ValidateSchema(value any, schema map[string]any) []SchemaError {
	root := &schemaRoot{}
	if defs, ok := schema["$defs"].(map[string]any); ok {
		root.defs = defs
	}
	var errs []SchemaError
	validateNode(value, schema, root, "$", 0, &errs)
	return errs
}

const maxSchemaDepth = 64

func validateNode(value any, schema map[string]any, root *schemaRoot, path string, depth int, errs *[]SchemaError) {
	if schema == nil || depth > maxSchemaDepth {
		return
	}

	// $ref 解析（仅允许本地 #/$defs/name）
	if ref, ok := schema["$ref"].(string); ok {
		target, ok := resolveRef(ref, root)
		if !ok {
			*errs = append(*errs, SchemaError{Path: path, Message: "unsupported $ref: " + ref})
			return
		}
		validateNode(value, target, root, path, depth+1, errs)
		return
	}

	if t, ok := schema["type"].(string); ok {
		if !typeMatches(value, t) {
			*errs = append(*errs, SchemaError{Path: path,
				Message: fmt.Sprintf("type mismatch: want %s, got %s", t, jsonTypeOf(value))})
			return // 类型不符时不再检查子结构
		}
	}

	if en, ok := schema["enum"].([]any); ok && !inEnum(value, en) {
		*errs = append(*errs, SchemaError{Path: path,
			Message: "value not in enum: " + renderScalar(value)})
	}
	if c, ok := schema["const"]; ok && !jsonEqual(value, c) {
		*errs = append(*errs, SchemaError{Path: path,
			Message: "value != const: " + renderScalar(value)})
	}

	switch v := value.(type) {
	case map[string]any:
		validateObject(v, schema, root, path, depth, errs)
	case []any:
		validateArray(v, schema, root, path, depth, errs)
	case string:
		validateString(v, schema, path, errs)
	}
	// 数字范围
	if isNumber(value) {
		validateNumberRange(value, schema, path, errs)
	}
}

func validateObject(obj map[string]any, schema map[string]any, root *schemaRoot, path string, depth int, errs *[]SchemaError) {
	for _, req := range stringSlice(schema["required"]) {
		if _, ok := obj[req]; !ok {
			*errs = append(*errs, SchemaError{Path: path, Message: "required field missing: " + req})
		}
	}
	props, _ := schema["properties"].(map[string]any)
	for key, val := range obj {
		sub, ok := props[key]
		if !ok {
			if ap, present := schema["additionalProperties"]; present {
				if b, isBool := ap.(bool); isBool && !b {
					*errs = append(*errs, SchemaError{Path: path + "." + key, Message: "unexpected property"})
					continue
				}
				if subSchema, isObj := ap.(map[string]any); isObj {
					validateNode(val, subSchema, root, path+"."+key, depth+1, errs)
				}
			}
			continue
		}
		if subSchema, ok := sub.(map[string]any); ok {
			validateNode(val, subSchema, root, path+"."+key, depth+1, errs)
		}
	}
}

func validateArray(arr []any, schema map[string]any, root *schemaRoot, path string, depth int, errs *[]SchemaError) {
	items, ok := schema["items"].(map[string]any)
	if !ok {
		return
	}
	for i, el := range arr {
		validateNode(el, items, root, fmt.Sprintf("%s[%d]", path, i), depth+1, errs)
	}
}

func validateString(s string, schema map[string]any, path string, errs *[]SchemaError) {
	if min, ok := toFloat(schema["minLength"]); ok && utf8.RuneCountInString(s) < int(min) {
		*errs = append(*errs, SchemaError{Path: path,
			Message: fmt.Sprintf("string shorter than minLength %v", min)})
	}
	if max, ok := toFloat(schema["maxLength"]); ok && utf8.RuneCountInString(s) > int(max) {
		*errs = append(*errs, SchemaError{Path: path,
			Message: fmt.Sprintf("string longer than maxLength %v", max)})
	}
	if pat, ok := schema["pattern"].(string); ok {
		re, err := regexp.Compile(pat)
		if err != nil {
			*errs = append(*errs, SchemaError{Path: path, Message: "invalid schema pattern: " + pat})
		} else if !re.MatchString(s) {
			*errs = append(*errs, SchemaError{Path: path, Message: "string does not match pattern " + pat})
		}
	}
}

func validateNumberRange(value any, schema map[string]any, path string, errs *[]SchemaError) {
	n, err := numberToFloat(value)
	if err != nil {
		return
	}
	if min, ok := toFloat(schema["minimum"]); ok && n < min {
		*errs = append(*errs, SchemaError{Path: path,
			Message: fmt.Sprintf("value %v below minimum %v", n, min)})
	}
	if max, ok := toFloat(schema["maximum"]); ok && n > max {
		*errs = append(*errs, SchemaError{Path: path,
			Message: fmt.Sprintf("value %v above maximum %v", n, max)})
	}
}

// --- helpers ---

func resolveRef(ref string, root *schemaRoot) (map[string]any, bool) {
	const prefix = "#/$defs/"
	if !strings.HasPrefix(ref, prefix) {
		return nil, false
	}
	name := ref[len(prefix):]
	if name == "" || strings.Contains(name, "/") {
		return nil, false
	}
	target, ok := root.defs[name].(map[string]any)
	return target, ok
}

func typeMatches(value any, want string) bool {
	switch want {
	case "object":
		_, ok := value.(map[string]any)
		return ok
	case "array":
		_, ok := value.([]any)
		return ok
	case "string":
		_, ok := value.(string)
		return ok
	case "boolean":
		_, ok := value.(bool)
		return ok
	case "null":
		return value == nil
	case "number":
		return isNumber(value)
	case "integer":
		num, ok := value.(json.Number)
		if !ok {
			return false
		}
		if _, err := num.Int64(); err == nil {
			return true
		}
		f, err := num.Float64()
		return err == nil && f == math.Trunc(f)
	}
	return true // 未知 type 值不拦截
}

func jsonTypeOf(value any) string {
	switch v := value.(type) {
	case map[string]any:
		return "object"
	case []any:
		return "array"
	case string:
		return "string"
	case bool:
		return "boolean"
	case nil:
		return "null"
	case json.Number:
		if _, err := v.Int64(); err == nil {
			return "integer"
		}
		return "number"
	}
	return "unknown"
}

func isNumber(value any) bool {
	_, ok := value.(json.Number)
	return ok
}

func numberToFloat(value any) (float64, error) {
	num, ok := value.(json.Number)
	if !ok {
		return 0, strconv.ErrSyntax
	}
	return num.Float64()
}

func toFloat(v any) (float64, bool) {
	switch n := v.(type) {
	case json.Number:
		f, err := n.Float64()
		return f, err == nil
	case float64: // schema 来自客户端 JSON 解析时也可能是 float64
		return n, true
	}
	return 0, false
}

func inEnum(value any, en []any) bool {
	for _, candidate := range en {
		if jsonEqual(value, candidate) {
			return true
		}
	}
	return false
}

// jsonEqual 比较解析值与 schema 字面值；schema 字面值可能已被编码为 float64，
// 数字按值比较（json.Number vs float64）。
func jsonEqual(a, b any) bool {
	if an, ok := a.(json.Number); ok {
		if bf, ok := toFloatValue(b); ok {
			af, err := an.Float64()
			return err == nil && af == bf
		}
	}
	if a == nil || b == nil {
		return a == nil && b == nil
	}
	return fmt.Sprintf("%v", a) == fmt.Sprintf("%v", b)
}

func toFloatValue(v any) (float64, bool) {
	switch n := v.(type) {
	case float64:
		return n, true
	case json.Number:
		f, err := n.Float64()
		return f, err == nil
	case int:
		return float64(n), true
	}
	return 0, false
}

func renderScalar(v any) string {
	switch t := v.(type) {
	case string:
		return strconv.Quote(t)
	default:
		return fmt.Sprintf("%v", v)
	}
}

func stringSlice(v any) []string {
	arr, ok := v.([]any)
	if !ok {
		return nil
	}
	var out []string
	for _, el := range arr {
		if s, ok := el.(string); ok {
			out = append(out, s)
		}
	}
	return out
}
