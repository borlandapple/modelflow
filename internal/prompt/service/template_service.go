package service

import (
	"context"
	"fmt"
	"regexp"
	"strings"

	"github.com/modelflow/modelflow/internal/prompt/types"
	apperrors "github.com/modelflow/modelflow/pkg/errors"
)

// TemplateStore 是模板持久化接口（由 repository 实现）。
type TemplateStore interface {
	List(ctx context.Context, tenantID string) ([]types.Template, error)
	Get(ctx context.Context, tenantID, id string) (*types.TemplateDetail, error)
	Create(ctx context.Context, tenantID string, in types.TemplateInput) (*types.Template, error)
	Update(ctx context.Context, tenantID, id string, in types.TemplateInput) (*types.Template, error)
}

// TemplateService 编排内置模板与自定义模板的查询、写入与渲染。
type TemplateService struct {
	store TemplateStore
}

// NewTemplateService 创建模板服务；store 允许为 nil（仅内置模板可用）。
func NewTemplateService(store TemplateStore) *TemplateService {
	return &TemplateService{store: store}
}

var templateVarRe = regexp.MustCompile(`\{\{\s*([A-Za-z0-9_.-]+)\s*\}\}`)

var templateIDRe = regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$`)

// List 返回内置模板与租户自定义模板。
func (s *TemplateService) List(ctx context.Context, tenantID string) ([]types.Template, error) {
	out := types.BuiltinTemplates()
	if s.store == nil {
		return out, nil
	}
	custom, err := s.store.List(ctx, tenantID)
	if err != nil {
		return nil, err
	}
	return append(out, custom...), nil
}

// Get 查询模板详情；内置模板不落库。
func (s *TemplateService) Get(ctx context.Context, tenantID, id string) (*types.TemplateDetail, error) {
	if builtin := findBuiltinTemplate(id); builtin != nil {
		return &types.TemplateDetail{
			Template: builtin,
			Versions: []types.TemplateVersion{{
				TemplateID: builtin.ID,
				Version:    builtin.Version,
				Content:    builtin.Content,
				Variables:  builtin.Variables,
			}},
		}, nil
	}
	if err := validateTemplateID(id); err != nil {
		return nil, err
	}
	if s.store == nil {
		return nil, apperrors.New(apperrors.ErrNotFound, "prompt template not found", nil)
	}
	return s.store.Get(ctx, tenantID, id)
}

// Create 创建自定义模板。
func (s *TemplateService) Create(ctx context.Context, tenantID string, in types.TemplateInput) (*types.Template, error) {
	normalized, err := normalizeTemplateInput(in)
	if err != nil {
		return nil, err
	}
	if s.store == nil {
		return nil, apperrors.New(apperrors.ErrInternal, "prompt template store unavailable", nil)
	}
	return s.store.Create(ctx, tenantID, normalized)
}

// Update 更新自定义模板并生成新版本。
func (s *TemplateService) Update(ctx context.Context, tenantID, id string, in types.TemplateInput) (*types.Template, error) {
	if findBuiltinTemplate(id) != nil {
		return nil, apperrors.New(apperrors.ErrInvalidParam, "builtin template is read-only", nil)
	}
	if err := validateTemplateID(id); err != nil {
		return nil, err
	}
	normalized, err := normalizeTemplateInput(in)
	if err != nil {
		return nil, err
	}
	if s.store == nil {
		return nil, apperrors.New(apperrors.ErrInternal, "prompt template store unavailable", nil)
	}
	return s.store.Update(ctx, tenantID, id, normalized)
}

// Render 用变量渲染模板；缺少变量时报错，不做静默替换。
func (s *TemplateService) Render(ctx context.Context, tenantID, id string, vars map[string]string) (string, error) {
	detail, err := s.Get(ctx, tenantID, id)
	if err != nil {
		return "", err
	}
	return RenderTemplate(detail.Template.Content, vars)
}

// RenderTemplate 替换 {{variable}} 占位符；存在未提供的变量时返回错误。
func RenderTemplate(content string, vars map[string]string) (string, error) {
	missing := make([]string, 0)
	seen := make(map[string]bool)
	out := templateVarRe.ReplaceAllStringFunc(content, func(match string) string {
		name := strings.TrimSpace(templateVarRe.FindStringSubmatch(match)[1])
		value, ok := vars[name]
		if !ok {
			if !seen[name] {
				seen[name] = true
				missing = append(missing, name)
			}
			return match
		}
		return value
	})
	if len(missing) > 0 {
		return "", apperrors.New(apperrors.ErrInvalidParam,
			"missing template variables: "+strings.Join(missing, ", "), nil)
	}
	return out, nil
}

// ExtractTemplateVariables 按出现顺序返回模板中的变量名（去重）。
func ExtractTemplateVariables(content string) []string {
	matches := templateVarRe.FindAllStringSubmatch(content, -1)
	out := make([]string, 0, len(matches))
	seen := make(map[string]bool, len(matches))
	for _, m := range matches {
		name := strings.TrimSpace(m[1])
		if name == "" || seen[name] {
			continue
		}
		seen[name] = true
		out = append(out, name)
	}
	return out
}

func findBuiltinTemplate(id string) *types.Template {
	for _, t := range types.BuiltinTemplates() {
		if t.ID == id {
			builtin := t
			return &builtin
		}
	}
	return nil
}

func validateTemplateID(id string) error {
	if !templateIDRe.MatchString(id) {
		return apperrors.New(apperrors.ErrInvalidParam, "invalid template id", nil)
	}
	return nil
}

func normalizeTemplateInput(in types.TemplateInput) (types.TemplateInput, error) {
	in.Name = strings.TrimSpace(in.Name)
	in.Description = strings.TrimSpace(in.Description)
	in.Type = strings.TrimSpace(in.Type)
	if in.Name == "" {
		return in, apperrors.New(apperrors.ErrInvalidParam, "template name is required", nil)
	}
	if strings.TrimSpace(in.Content) == "" {
		return in, apperrors.New(apperrors.ErrInvalidParam, "template content is required", nil)
	}
	if in.Type == "" {
		in.Type = types.TemplateTypeCustom
	}
	switch in.Type {
	case types.TemplateTypeSystemRefine, types.TemplateTypeHistoryCompress, types.TemplateTypeCustom:
	default:
		return in, apperrors.New(apperrors.ErrInvalidParam, fmt.Sprintf("unsupported template type: %s", in.Type), nil)
	}

	if len(in.Variables) == 0 {
		in.Variables = ExtractTemplateVariables(in.Content)
	} else {
		seen := make(map[string]bool, len(in.Variables))
		vars := make([]string, 0, len(in.Variables))
		for _, v := range in.Variables {
			v = strings.TrimSpace(v)
			if v == "" || seen[v] {
				continue
			}
			seen[v] = true
			vars = append(vars, v)
		}
		in.Variables = vars
	}
	return in, nil
}
