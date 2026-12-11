package service

import (
	"context"
	"strings"
	"testing"

	"github.com/modelflow/modelflow/internal/prompt/types"
)

const testTemplateID = "11111111-1111-1111-1111-111111111111"

type fakeTemplateStore struct {
	items        []types.Template
	createdInput types.TemplateInput
	updatedInput types.TemplateInput
	createdID    string
	updatedID    string
}

func (f *fakeTemplateStore) List(context.Context, string) ([]types.Template, error) {
	return f.items, nil
}

func (f *fakeTemplateStore) Get(context.Context, string, string) (*types.TemplateDetail, error) {
	return &types.TemplateDetail{Template: &types.Template{ID: testTemplateID}}, nil
}

func (f *fakeTemplateStore) Create(_ context.Context, _ string, in types.TemplateInput) (*types.Template, error) {
	f.createdInput = in
	f.createdID = testTemplateID
	return &types.Template{ID: f.createdID, Name: in.Name, Content: in.Content, Variables: in.Variables, Version: 1}, nil
}

func (f *fakeTemplateStore) Update(_ context.Context, _, id string, in types.TemplateInput) (*types.Template, error) {
	f.updatedInput = in
	f.updatedID = id
	return &types.Template{ID: id, Name: in.Name, Content: in.Content, Variables: in.Variables, Version: 2}, nil
}

func TestRenderTemplate_ReplacesVariables(t *testing.T) {
	out, err := RenderTemplate("任务：{{task_description}}；保护：{{ protected_list }}", map[string]string{
		"task_description": "写周报",
		"protected_list":   "接口签名",
	})
	if err != nil {
		t.Fatalf("渲染失败：%v", err)
	}
	if out != "任务：写周报；保护：接口签名" {
		t.Fatalf("渲染结果不正确：%q", out)
	}
}

func TestRenderTemplate_MissingVariablesFails(t *testing.T) {
	_, err := RenderTemplate("{{task_description}} {{history}}", map[string]string{"task_description": "写周报"})
	if err == nil {
		t.Fatal("缺少变量时应返回错误")
	}
	if !strings.Contains(err.Error(), "history") {
		t.Fatalf("错误应指出缺失变量：%v", err)
	}
}

func TestExtractTemplateVariables(t *testing.T) {
	vars := ExtractTemplateVariables("{{b}} {{a}} {{b}} {{ spaced_var }}")
	want := []string{"b", "a", "spaced_var"}
	if len(vars) != len(want) {
		t.Fatalf("变量数量不正确：%v", vars)
	}
	for i := range want {
		if vars[i] != want[i] {
			t.Fatalf("变量顺序/去重不正确：%v", vars)
		}
	}
}

func TestTemplateService_ListMergesBuiltinAndCustom(t *testing.T) {
	store := &fakeTemplateStore{items: []types.Template{{ID: "custom-1", Name: "自定义"}}}
	svc := NewTemplateService(store)

	items, err := svc.List(context.Background(), "tenant-1")
	if err != nil {
		t.Fatalf("查询模板失败：%v", err)
	}
	if len(items) != len(types.BuiltinTemplates())+1 {
		t.Fatalf("应返回内置模板 + 自定义模板，实际 %d", len(items))
	}
	if !items[0].Builtin {
		t.Fatal("内置模板应排在最前")
	}
}

func TestTemplateService_ListWithoutStore(t *testing.T) {
	items, err := NewTemplateService(nil).List(context.Background(), "tenant-1")
	if err != nil {
		t.Fatalf("无存储时也应返回内置模板：%v", err)
	}
	if len(items) != len(types.BuiltinTemplates()) {
		t.Fatalf("应仅返回内置模板，实际 %d", len(items))
	}
}

func TestTemplateService_GetBuiltin(t *testing.T) {
	detail, err := NewTemplateService(nil).Get(context.Background(), "", types.BuiltinTemplateSystemRefine)
	if err != nil {
		t.Fatalf("查询内置模板失败：%v", err)
	}
	if !detail.Template.Builtin {
		t.Fatal("内置模板标记缺失")
	}
	if len(detail.Versions) != 1 || detail.Versions[0].Version != 1 {
		t.Fatalf("内置模板应返回版本 1：%+v", detail.Versions)
	}
}

func TestTemplateService_CreateNormalizesInput(t *testing.T) {
	store := &fakeTemplateStore{}
	svc := NewTemplateService(store)

	created, err := svc.Create(context.Background(), "tenant-1", types.TemplateInput{
		Name:    "  我的模板  ",
		Content: "任务：{{task_description}}",
	})
	if err != nil {
		t.Fatalf("创建模板失败：%v", err)
	}
	if store.createdInput.Name != "我的模板" {
		t.Fatalf("名称应被裁剪空白：%q", store.createdInput.Name)
	}
	if store.createdInput.Type != types.TemplateTypeCustom {
		t.Fatalf("类型应默认为 custom：%q", store.createdInput.Type)
	}
	if len(store.createdInput.Variables) != 1 || store.createdInput.Variables[0] != "task_description" {
		t.Fatalf("应从内容推导变量：%v", store.createdInput.Variables)
	}
	if created.Version != 1 {
		t.Fatalf("新建模板版本应为 1")
	}
}

func TestTemplateService_CreateRejectsInvalidType(t *testing.T) {
	svc := NewTemplateService(&fakeTemplateStore{})
	_, err := svc.Create(context.Background(), "tenant-1", types.TemplateInput{
		Name:    "模板",
		Type:    "unknown",
		Content: "内容",
	})
	if err == nil {
		t.Fatal("未知模板类型应被拒绝")
	}
}

func TestTemplateService_UpdateDelegates(t *testing.T) {
	store := &fakeTemplateStore{}
	svc := NewTemplateService(store)

	updated, err := svc.Update(context.Background(), "tenant-1", testTemplateID, types.TemplateInput{
		Name:      "模板",
		Content:   "新内容 {{history}}",
		Variables: []string{"history", "history", " "},
	})
	if err != nil {
		t.Fatalf("更新模板失败：%v", err)
	}
	if store.updatedID != testTemplateID {
		t.Fatalf("更新目标 ID 不正确：%s", store.updatedID)
	}
	if len(store.updatedInput.Variables) != 1 || store.updatedInput.Variables[0] != "history" {
		t.Fatalf("变量应去重去空：%v", store.updatedInput.Variables)
	}
	if updated.Version != 2 {
		t.Fatalf("更新后版本应递增")
	}
}

func TestTemplateService_UpdateBuiltinRejected(t *testing.T) {
	store := &fakeTemplateStore{}
	_, err := NewTemplateService(store).Update(context.Background(), "tenant-1", types.BuiltinTemplateHistoryCompress, types.TemplateInput{
		Name:    "模板",
		Content: "内容",
	})
	if err == nil {
		t.Fatal("内置模板应拒绝更新")
	}
	if store.updatedID != "" {
		t.Fatal("内置模板不应触达存储层")
	}
}

func TestTemplateService_RenderBuiltin(t *testing.T) {
	rendered, err := NewTemplateService(nil).Render(context.Background(), "", types.BuiltinTemplateHistoryCompress, map[string]string{
		"task_description": "整理会议纪要",
		"protected_list":   "参会人名单",
		"history":          "用户：你好\n助手：你好",
	})
	if err != nil {
		t.Fatalf("渲染内置模板失败：%v", err)
	}
	for _, want := range []string{"整理会议纪要", "参会人名单", "用户：你好"} {
		if !strings.Contains(rendered, want) {
			t.Fatalf("渲染结果缺少 %q：%q", want, rendered)
		}
	}
	if strings.Contains(rendered, "{{") {
		t.Fatalf("渲染后不应残留占位符：%q", rendered)
	}
}
