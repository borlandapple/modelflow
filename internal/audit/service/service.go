// Package service 提供审计事件写入（脱敏 + 自校验哈希）与完整性校验。
package service

import (
	"context"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/modelflow/modelflow/internal/audit/repository"
	"github.com/modelflow/modelflow/internal/audit/types"
	"github.com/modelflow/modelflow/pkg/idgen"
)

// Input 是一次审计写入的输入，字段与 Event 对齐但快照为任意可序列化值。
type Input struct {
	TenantID      string
	ActorUserID   string
	ActorAPIKeyID string
	ActorType     string
	ActorEmail    string
	EventCode     string
	Category      string
	Severity      string
	Action        string
	ResourceType  string
	ResourceID    string
	RequestID     string
	TraceID       string
	SourceIP      string
	UserAgent     string
	Result        string
	StatusCode    int
	ReasonCode    string
	Description   string
	Before        any
	After         any
	Metadata      any
}

// Writer 是审计写入的窄接口，供网关中间件依赖（便于测试注入）。
type Writer interface {
	Write(ctx context.Context, in Input) error
	WriteBestEffort(ctx context.Context, in Input)
}

// Service 实现 Writer。
type Service struct {
	repo *repository.Repo
}

func New(repo *repository.Repo) *Service { return &Service{repo: repo} }

// Write 执行脱敏并同步落库。审计写入使用脱离请求取消的短超时上下文：
// 请求被客户端断开时仍需完成记录，但不能无限阻塞业务响应。
func (s *Service) Write(ctx context.Context, in Input) error {
	if in.ActorType == "" {
		in.ActorType = types.ActorSystem
	}
	if in.EventCode == "" {
		in.EventCode = types.EventEndpointAccessed
	}
	if in.Category == "" {
		in.Category = types.CategorySystem
	}
	if in.Severity == "" {
		in.Severity = types.SeverityInfo
	}
	if in.Action == "" {
		in.Action = "READ"
	}
	if in.ResourceType == "" {
		in.ResourceType = "endpoint"
	}
	if in.Result == "" {
		in.Result = types.ResultSuccess
	}
	if in.StatusCode == 0 && in.Result == types.ResultSuccess {
		in.StatusCode = 200
	}

	e := &types.Event{
		ID:             idgen.New(),
		TenantID:       in.TenantID,
		ActorUserID:    in.ActorUserID,
		ActorAPIKeyID:  in.ActorAPIKeyID,
		ActorType:      in.ActorType,
		ActorEmail:     in.ActorEmail,
		EventCode:      in.EventCode,
		Category:       in.Category,
		Severity:       in.Severity,
		Action:         in.Action,
		ResourceType:   in.ResourceType,
		ResourceID:     in.ResourceID,
		RequestID:      in.RequestID,
		TraceID:        in.TraceID,
		SourceIP:       repository.NormalizeIP(in.SourceIP),
		UserAgent:      in.UserAgent,
		Result:         in.Result,
		StatusCode:     in.StatusCode,
		ReasonCode:     in.ReasonCode,
		Description:    in.Description,
		BeforeData:     Sanitize(in.Before),
		AfterData:      Sanitize(in.After),
		Metadata:       Sanitize(in.Metadata),
	}

	writeCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 3*time.Second)
	defer cancel()
	if err := s.repo.Insert(writeCtx, e); err != nil {
		return fmt.Errorf("write audit event: %w", err)
	}
	return nil
}

// WriteBestEffort 用于业务链路：审计失败只记日志，不改变业务结果。
func (s *Service) WriteBestEffort(ctx context.Context, in Input) {
	if err := s.Write(ctx, in); err != nil {
		slog.Error("audit write failed", "event_code", in.EventCode, "error", err)
	}
}

// RecordDenial 记录认证/授权中间件直接返回的拒绝（请求未到达业务 handler）。
// 实现 gateway/interface.DenialAuditor。
func (s *Service) RecordDenial(ctx context.Context, method, path, reason, requestID, traceID string, isAPIKey bool) {
	inf := types.Infer(method, path)
	code, severity := types.EventCodeForResult(inf, types.ResultDenied, isAPIKey)
	status := 401
	if strings.Contains(reason, "permission") || strings.Contains(reason, "chat:execute") {
		status = 403
	}
	actorType := types.ActorSystem
	if isAPIKey {
		actorType = types.ActorAPIKey
	}
	s.WriteBestEffort(ctx, Input{
		ActorType:    actorType,
		EventCode:    code,
		Category:     inf.Category,
		Severity:     severity,
		Action:       inf.Action,
		ResourceType: inf.ResourceType,
		ResourceID:   inf.ResourceID,
		RequestID:    requestID,
		TraceID:      traceID,
		Result:       types.ResultDenied,
		StatusCode:   status,
		ReasonCode:   "ACCESS_DENIED",
		Description:  reason,
	})
}

// Verify 校验单条审计记录的哈希完整性。
func (s *Service) Verify(ctx context.Context, id string) (bool, error) {
	return s.repo.Verify(ctx, id)
}

// List / Count / Stats 转发给仓库，供管理 API 使用。
func (s *Service) GetByID(ctx context.Context, id string) (*types.Event, error) {
	return s.repo.GetByID(ctx, id)
}

func (s *Service) List(ctx context.Context, q repository.Query) ([]*types.Event, error) {
	return s.repo.List(ctx, q)
}

func (s *Service) Count(ctx context.Context, q repository.Query) (int64, error) {
	return s.repo.Count(ctx, q)
}

func (s *Service) Stats(ctx context.Context, tenantID string) (map[string]int64, error) {
	return s.repo.Stats(ctx, tenantID)
}
