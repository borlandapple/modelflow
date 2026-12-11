package sandbox

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"strings"

	"github.com/modelflow/modelflow/internal/sandbox/repository"
	wtypes "github.com/modelflow/modelflow/internal/worker/types"
	"github.com/modelflow/modelflow/pkg/validate"
)

// SubmitInput 是 Quality 评估层提交的不可信代码作业。
type SubmitInput struct {
	TenantID     string
	RequestID    string
	CallRecordID string
	ModelID      string
	Language     string
	Source       string
}

// Submission 只暴露作业 ID 与状态；调用方不得据此声称沙箱已验证通过。
type Submission struct {
	JobID  string `json:"job_id"`
	Status string `json:"status"`
}

type outboxWriter interface {
	Emit(ctx context.Context, in *wtypes.CompensationInput) error
}

// Manager 把代码作业写入 sandbox_jobs 并通过 P0-1 Outbox 交给独立 Worker。
// API 服务只依赖此组件，不接触 Docker。
type Manager struct {
	repo    *repository.JobRepo
	emitter outboxWriter
}

func NewManager(repo *repository.JobRepo, emitter outboxWriter) *Manager {
	return &Manager{repo: repo, emitter: emitter}
}

func (m *Manager) Submit(ctx context.Context, in SubmitInput) (*Submission, error) {
	if m == nil || m.repo == nil {
		return nil, fmt.Errorf("sandbox manager not initialized")
	}
	if !validate.IsUUID(in.TenantID) {
		return nil, fmt.Errorf("invalid tenant_id for sandbox job")
	}
	lang := normalizeLanguage(in.Language)
	if lang == "" || len(in.Source) == 0 {
		return nil, fmt.Errorf("sandbox requires explicit language and non-empty source")
	}
	id, err := newJobID()
	if err != nil {
		return nil, err
	}
	sum := sha256.Sum256([]byte(in.Source))
	job := &repository.JobRecord{
		ID: id, TenantID: in.TenantID, RequestID: in.RequestID,
		CallRecordID: in.CallRecordID, ModelID: in.ModelID,
		Language: lang, Source: in.Source,
		SourceSHA256: hex.EncodeToString(sum[:]), SourceBytes: len(in.Source),
	}
	if err := m.repo.Create(ctx, job); err != nil {
		return nil, err
	}
	payload := map[string]string{"job_id": id, "tenant_id": in.TenantID}
	if m.emitter != nil {
		err = m.emitter.Emit(ctx, &wtypes.CompensationInput{
			TenantID:       in.TenantID,
			EventType:      wtypes.EventCodeSandboxRequested,
			AggregateType:  "sandbox_job",
			AggregateID:    id,
			IdempotencyKey: "sandbox:" + id,
			Payload:        payload,
			TaskType:       wtypes.TaskCodeSandboxRun,
			TaskPayload:    payload,
		})
		if err != nil {
			// 作业已落库但无人消费，标记 error 后返回，Quality 层降级为"未验证"。
			_ = m.repo.Finish(ctx, id, repository.StatusError, nil, "emit sandbox task: "+err.Error())
			return nil, fmt.Errorf("emit sandbox task: %w", err)
		}
	}
	return &Submission{JobID: id, Status: repository.StatusQueued}, nil
}

func newJobID() (string, error) {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", fmt.Errorf("generate sandbox job id: %w", err)
	}
	b[6] = (b[6] & 0x0f) | 0x40 // version 4
	b[8] = (b[8] & 0x3f) | 0x80 // RFC 4122 variant
	h := hex.EncodeToString(b[:])
	return strings.ToLower(h[0:8] + "-" + h[8:12] + "-" + h[12:16] + "-" + h[16:20] + "-" + h[20:32]), nil
}
