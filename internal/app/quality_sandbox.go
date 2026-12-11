package app

import (
	"context"

	qiface "github.com/modelflow/modelflow/internal/quality/interface"
	"github.com/modelflow/modelflow/internal/sandbox"
)

// QualitySandbox 把 Quality 层的窄端口适配到 Sandbox Manager。
// 只写作业与 Outbox，不接触 Docker；Docker 只在 cmd/worker 中可用。
type QualitySandbox struct {
	manager *sandbox.Manager
}

func NewQualitySandbox(manager *sandbox.Manager) *QualitySandbox {
	return &QualitySandbox{manager: manager}
}

func (q *QualitySandbox) Submit(ctx context.Context, in qiface.SandboxRequest) (*qiface.SandboxSubmission, error) {
	if q == nil || q.manager == nil {
		return nil, nil
	}
	sub, err := q.manager.Submit(ctx, sandbox.SubmitInput{
		TenantID: in.TenantID, RequestID: in.RequestID, CallRecordID: in.CallRecordID,
		ModelID: in.ModelID, Language: in.Language, Source: in.Source,
	})
	if err != nil {
		return nil, err
	}
	return &qiface.SandboxSubmission{JobID: sub.JobID, Status: sub.Status}, nil
}
