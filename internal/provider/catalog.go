package provider

import (
	"context"

	gwife "github.com/modelflow/modelflow/internal/gateway/interface"
	"github.com/modelflow/modelflow/internal/provider/repository"
	ptypes "github.com/modelflow/modelflow/internal/provider/types"
)

// Catalog 把 Provider 模块的 model_registry 适配为 Gateway 定义的 ModelQuerier 端口，
// 供 OpenAI 兼容端点 GET /v1/models 与 GET /v1/models/{id} 读取真实模型（P0-5）。
//
// 这里不设缓存：管理员在 /api/v1/models 启停模型必须即时反映到数据面列表。
type Catalog struct {
	repo *repository.ModelRegistryRepo
}

// NewCatalog 创建 Model Registry 查询适配器。
func NewCatalog(repo *repository.ModelRegistryRepo) *Catalog {
	return &Catalog{repo: repo}
}

// Catalog 返回可注入 Gateway 的模型查询端口。
func (m *Module) Catalog() gwife.ModelQuerier {
	return NewCatalog(m.models)
}

// ListModels 返回指定租户在数据面可用的真实模型。
func (c *Catalog) ListModels(ctx context.Context, tenantID string) ([]gwife.ModelInfo, error) {
	models, err := c.repo.ListEnabled(ctx, tenantID)
	if err != nil {
		return nil, err
	}
	out := make([]gwife.ModelInfo, 0, len(models))
	seen := make(map[string]bool, len(models))
	for _, m := range models {
		id := publicModelID(m)
		if seen[id] {
			continue // 同一外部模型 ID 可能在多个 Provider 下注册，列表只出现一次
		}
		seen[id] = true
		out = append(out, toModelInfo(m, id))
	}
	return out, nil
}

// GetModel 按注册表 UUID 或外部模型 ID 查询单个可用模型，限定在 tenantID 内。
func (c *Catalog) GetModel(ctx context.Context, tenantID, modelID string) (*gwife.ModelInfo, error) {
	m, err := c.repo.GetEnabled(ctx, tenantID, modelID)
	if err != nil || m == nil {
		return nil, err
	}
	info := toModelInfo(m, publicModelID(m))
	return &info, nil
}

// publicModelID 选用外部模型 ID 作为 OpenAI 兼容端点的 model id：
// 它既可直接回传给 /v1/chat/completions，也符合 OpenAI 客户端的可读命名习惯。
func publicModelID(m *ptypes.AdminModel) string {
	if m.ExternalModelID != "" {
		return m.ExternalModelID
	}
	return m.ID
}

func toModelInfo(m *ptypes.AdminModel, publicID string) gwife.ModelInfo {
	return gwife.ModelInfo{
		ID:            publicID,
		ExternalID:    m.ExternalModelID,
		ProviderID:    m.ProviderID,
		RegistryID:    m.ID,
		ProviderName:  m.ProviderName,
		DisplayName:   m.DisplayName,
		ContextWindow: m.ContextWindow,
		Capabilities:  m.Capabilities,
		Enabled:       m.Enabled,
		CreatedAt:     m.CreatedAt,
	}
}
