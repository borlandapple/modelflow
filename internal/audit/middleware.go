// Package audit 提供 HTTP 请求的通用审计埋点中间件与模块装配。
package audit

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"strings"

	"github.com/modelflow/modelflow/internal/audit/service"
	"github.com/modelflow/modelflow/internal/audit/types"
	gwmw "github.com/modelflow/modelflow/internal/gateway/middleware"
)

// WithAudit 为控制面 /api/v1 请求记录审计事件。
// 必须置于 NewAuth 内层（读取 AuthContext），且在业务 handler 外层（捕获状态码与耗时）。
func WithAudit(writer service.Writer) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if !shouldAudit(r.URL.Path) || writer == nil {
				next.ServeHTTP(w, r)
				return
			}

			inferred := types.Infer(r.Method, r.URL.Path)
			meta := &types.Meta{
				EventCode: inferred.EventCode, Category: inferred.Category,
				Severity: inferred.Severity, ResourceType: inferred.ResourceType,
				ResourceID: inferred.ResourceID,
			}

			// 写请求统一窥探 JSON 请求体作为操作快照（随后由脱敏器过滤），并原样还原给 handler。
			// 登录尝试也从这里取得 email（成功与失败均记录）。
			if isWriteMethod(r.Method) {
				body, restored := peekJSONBody(r)
				if restored != nil {
					r.Body = restored
				}
				if r.Method == http.MethodDelete {
					meta.Before = body
				} else if len(body) > 0 {
					meta.After = body
				}
				if email, ok := body["email"].(string); ok {
					meta.ActorEmail = email
				}
			}

			if authz := gwmw.AuthContextFromContext(r.Context()); authz != nil {
				meta.ActorUserID = authz.UserID
				meta.ActorAPIKeyID = authz.APIKeyID
				if authz.APIKeyID != "" {
					meta.ActorType = types.ActorAPIKey
				} else if authz.UserID != "" {
					meta.ActorType = types.ActorUser
				}
			}

			ctx := types.WithMeta(r.Context(), meta)
			rec := &statusRecorder{ResponseWriter: w, status: http.StatusOK}
			next.ServeHTTP(rec, r.WithContext(ctx))

			if meta.Skip {
				return
			}
			result := meta.Result
			if result == "" {
				result = types.ResultFromStatus(rec.status)
			}
			code, severity := types.EventCodeForResult(inferred, result, meta.ActorType == types.ActorAPIKey)
			if meta.EventCode != inferred.EventCode {
				code = meta.EventCode // handler 显式指定的事件码优先
			}
			if meta.Severity != inferred.Severity {
				severity = meta.Severity
			}

			tenantID := meta.TenantID
			if tenantID == "" {
				tenantID = gwmw.TenantIDFromContext(ctx)
			}
			writer.WriteBestEffort(ctx, service.Input{
				TenantID:      tenantID,
				ActorUserID:   meta.ActorUserID,
				ActorAPIKeyID: meta.ActorAPIKeyID,
				ActorType:     meta.ActorType,
				ActorEmail:    meta.ActorEmail,
				EventCode:     code,
				Category:      meta.Category,
				Severity:      severity,
				Action:        inferred.Action,
				ResourceType:  meta.ResourceType,
				ResourceID:    meta.ResourceID,
				RequestID:     gwmw.RequestIDFromContext(ctx),
				TraceID:       gwmw.TraceIDFromContext(ctx),
				SourceIP:      r.RemoteAddr,
				UserAgent:     r.UserAgent(),
				Result:        result,
				StatusCode:    rec.status,
				ReasonCode:    meta.ReasonCode,
				Description:   meta.Description,
				Before:        meta.Before,
				After:         meta.After,
				Metadata:      meta.Metadata,
			})
		})
	}
}

func shouldAudit(path string) bool {
	if !strings.HasPrefix(path, "/api/v1/") {
		return false
	}
	if path == "/api/v1/config/public" {
		return false
	}
	return true
}

func isWriteMethod(method string) bool {
	switch strings.ToUpper(method) {
	case http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete:
		return true
	default:
		return false
	}
}

// maxBodyPeekBytes 是审计快照最多解析的请求体字节数。
// 注意：这是「快照上限」而非「请求上限」——请求体必须完整读完并原样还原给 handler，
// 否则长 prompt 模板/批量规则等合法写请求会被静默截断（F0-2）。
const maxBodyPeekBytes = 64 * 1024

// maxBodyReadBytes 是审计中间件读取请求体的硬上限，防止超大 body 打爆内存。
// 超限时不还原截断数据，而是把未读部分重新拼回 body，交由 handler 的
// MaxBytesReader / JSON 解码器给出正常的 413/400 响应。
const maxBodyReadBytes = 16 << 20 // 16 MiB

// peekJSONBody 读取 JSON 请求体并返回快照与**完整**还原的 body。
// 快照只解析前 maxBodyPeekBytes 字节；超过部分不参与审计摘要，但仍完整交还 handler。
func peekJSONBody(r *http.Request) (map[string]any, io.ReadCloser) {
	empty := make(map[string]any)
	if r.Body == nil {
		return empty, nil
	}

	// 先读上限+1 字节，判断是否超过硬上限；未超过则 data 即完整请求体。
	data, err := io.ReadAll(io.LimitReader(r.Body, maxBodyReadBytes+1))
	if err != nil {
		// 读取失败时尽力把已读部分还原，避免请求体凭空丢失。
		return empty, io.NopCloser(bytes.NewReader(data))
	}
	full := len(data) <= maxBodyReadBytes

	// 快照只取前 maxBodyPeekBytes 字节，避免解析大对象拖慢主链路。
	snapshotData := data
	if len(snapshotData) > maxBodyPeekBytes {
		snapshotData = snapshotData[:maxBodyPeekBytes]
	}
	var body map[string]any
	if len(snapshotData) > 0 && json.Unmarshal(snapshotData, &body) == nil && body != nil {
		// 快照解析成功；超出快照窗口的字段不会进入摘要（脱敏器另有总量上限）。
		_ = body
	} else {
		body = empty
	}

	if full {
		return body, io.NopCloser(bytes.NewReader(data))
	}
	// 超过硬上限：把未读部分接回，handler 仍看到与原始一致的字节流（只是更大）。
	return body, io.NopCloser(io.MultiReader(bytes.NewReader(data), r.Body))
}

// statusRecorder 捕获响应状态码；Unwrap 保持 http.ResponseController 兼容。
type statusRecorder struct {
	http.ResponseWriter
	status int
	wrote  bool
}

func (r *statusRecorder) WriteHeader(code int) {
	if !r.wrote {
		r.status = code
		r.wrote = true
	}
	r.ResponseWriter.WriteHeader(code)
}

func (r *statusRecorder) Write(b []byte) (int, error) {
	if !r.wrote {
		r.WriteHeader(http.StatusOK)
	}
	return r.ResponseWriter.Write(b)
}

func (r *statusRecorder) Flush() {
	if f, ok := r.ResponseWriter.(http.Flusher); ok {
		f.Flush()
	}
}

func (r *statusRecorder) Unwrap() http.ResponseWriter { return r.ResponseWriter }

// Enrich 是 handler 补充审计元数据的便捷入口。
func Enrich(r *http.Request, fn func(*types.Meta)) {
	types.Enrich(r.Context(), fn)
}
