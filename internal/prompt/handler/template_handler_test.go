package handler

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/modelflow/modelflow/internal/prompt/service"
	"github.com/modelflow/modelflow/internal/prompt/types"
)

func newTemplateHandler() *TemplateHandler {
	return NewTemplateHandler(service.NewTemplateService(nil))
}

func TestTemplateHandler_GetBuiltin(t *testing.T) {
	h := newTemplateHandler()
	req := httptest.NewRequest(http.MethodGet, "/api/v1/prompts/templates/"+types.BuiltinTemplateSystemRefine, nil)
	req.SetPathValue("id", types.BuiltinTemplateSystemRefine)
	w := httptest.NewRecorder()

	h.Get(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("内置模板详情应返回 200，实际 %d: %s", w.Code, w.Body.String())
	}
	var env struct {
		Code string `json:"code"`
		Data struct {
			Template struct {
				ID      string `json:"id"`
				Builtin bool   `json:"builtin"`
			} `json:"template"`
			Versions []struct {
				Version int `json:"version"`
			} `json:"versions"`
		} `json:"data"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &env); err != nil {
		t.Fatalf("响应不是合法 JSON: %v", err)
	}
	if env.Code != "OK" || env.Data.Template.ID != types.BuiltinTemplateSystemRefine || !env.Data.Template.Builtin {
		t.Fatalf("内置模板详情内容错误: %+v", env)
	}
	if len(env.Data.Versions) != 1 || env.Data.Versions[0].Version != 1 {
		t.Fatalf("内置模板应返回版本 1: %+v", env.Data.Versions)
	}
}

func TestTemplateHandler_RenderBuiltin(t *testing.T) {
	h := newTemplateHandler()
	body := `{"variables":{"task_description":"写测试","protected_list":"无","system_prompt":"简洁回答"}}`
	req := httptest.NewRequest(http.MethodPost,
		"/api/v1/prompts/templates/"+types.BuiltinTemplateSystemRefine+"/render", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.SetPathValue("id", types.BuiltinTemplateSystemRefine)
	w := httptest.NewRecorder()

	h.Render(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("内置模板渲染应返回 200，实际 %d: %s", w.Code, w.Body.String())
	}
	var env struct {
		Code string `json:"code"`
		Data struct {
			Content string `json:"content"`
		} `json:"data"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &env); err != nil {
		t.Fatalf("响应不是合法 JSON: %v", err)
	}
	if env.Code != "OK" || !strings.Contains(env.Data.Content, "写测试") {
		t.Fatalf("渲染结果未包含变量值: %+v", env)
	}
}

func TestTemplateHandler_GetCustomRejectsNonUUID(t *testing.T) {
	h := newTemplateHandler()
	req := httptest.NewRequest(http.MethodGet, "/api/v1/prompts/templates/not-a-uuid", nil)
	req.SetPathValue("id", "not-a-uuid")
	w := httptest.NewRecorder()

	// handler 已不做 UUID 前置校验，Service 层应返回 ErrInvalidParam（400），
	// 而不是放行到存储层，也不是未知模板 404。
	h.Get(w, req)

	if w.Code != http.StatusBadRequest {
		t.Fatalf("非法自定义模板 ID 应返回 400，实际 %d: %s", w.Code, w.Body.String())
	}
}
