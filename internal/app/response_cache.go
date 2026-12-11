package app

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"log/slog"
	"strings"
	"time"

	"github.com/modelflow/modelflow/internal/database"
	gwife "github.com/modelflow/modelflow/internal/gateway/interface"
)

// CachedResponse 是响应缓存的回放载荷。
// Kind 为 "completion" 时 Response 是 ChatResponse JSON；
// Kind 为 "stream" 时 Chunks 是 []ChatChunk JSON（含 usage 帧）。
type CachedResponse struct {
	Kind         string
	Response     json.RawMessage
	Chunks       json.RawMessage
	InputTokens  int
	OutputTokens int
	CachedTokens int
}

// ResponseCache 是响应缓存端口。所有实现必须按租户隔离；
// 查询失败一律降级为未命中（缓存是优化，不得影响主链路）。
type ResponseCache interface {
	Get(ctx context.Context, tenantID, key string) (*CachedResponse, error)
	Put(ctx context.Context, tenantID, key string, entry *CachedResponse) error
}

// dbResponseCache 把缓存条目存进 response_cache_entries。
// 迁移未执行 / DB 不可用时自动降级为 no-op。
type dbResponseCache struct {
	db  *database.DB
	ttl time.Duration
}

func NewDBResponseCache(db *database.DB, ttl time.Duration) ResponseCache {
	if ttl <= 0 {
		ttl = 10 * time.Minute
	}
	return &dbResponseCache{db: db, ttl: ttl}
}

func (c *dbResponseCache) Get(ctx context.Context, tenantID, key string) (*CachedResponse, error) {
	if c == nil || c.db == nil || tenantID == "" || key == "" {
		return nil, nil
	}
	const query = `
		SELECT payload::text, kind, input_tokens, output_tokens, cached_tokens
		FROM response_cache_entries
		WHERE tenant_id = $1 AND cache_key = $2 AND expires_at > NOW()`
	var payload, kind string
	var in, out, cached int64
	if err := c.db.QueryRowContext(ctx, query, tenantID, key).
		Scan(&payload, &kind, &in, &out, &cached); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, nil
		}
		return nil, err
	}
	entry := &CachedResponse{
		Kind:         kind,
		InputTokens:  int(in),
		OutputTokens: int(out),
		CachedTokens: int(cached),
	}
	if kind == "stream" {
		entry.Chunks = json.RawMessage(payload)
	} else {
		entry.Response = json.RawMessage(payload)
	}
	return entry, nil
}

func (c *dbResponseCache) Put(ctx context.Context, tenantID, key string, entry *CachedResponse) error {
	if c == nil || c.db == nil || tenantID == "" || key == "" || entry == nil {
		return nil
	}
	payload := entry.Response
	kind := "completion"
	if entry.Kind == "stream" {
		kind = "stream"
		payload = entry.Chunks
	}
	if len(payload) == 0 {
		return nil
	}
	const query = `
		INSERT INTO response_cache_entries
		    (tenant_id, cache_key, kind, payload, input_tokens, output_tokens, cached_tokens, expires_at)
		VALUES ($1, $2, $3, $4::jsonb, $5, $6, $7, NOW() + ($8::bigint * interval '1 second'))
		ON CONFLICT (tenant_id, cache_key) DO UPDATE SET
		    kind = EXCLUDED.kind,
		    payload = EXCLUDED.payload,
		    input_tokens = EXCLUDED.input_tokens,
		    output_tokens = EXCLUDED.output_tokens,
		    cached_tokens = EXCLUDED.cached_tokens,
		    created_at = NOW(),
		    expires_at = EXCLUDED.expires_at`
	_, err := c.db.ExecContext(ctx, query, tenantID, key, kind, string(payload),
		entry.InputTokens, entry.OutputTokens, entry.CachedTokens, int64(c.ttl/time.Second))
	return err
}

// canonicalCacheRequest 固定字段顺序，保证同一逻辑请求生成同一 JSON。
type canonicalCacheRequest struct {
	Model          string                `json:"model"`
	Messages       []gwife.Message       `json:"messages"`
	Temperature    *float64              `json:"temperature,omitempty"`
	TopP           *float64              `json:"top_p,omitempty"`
	MaxTokens      *int                  `json:"max_tokens,omitempty"`
	Stream         bool                  `json:"stream"`
	ResponseFormat *gwife.ResponseFormat `json:"response_format,omitempty"`
	IncludeUsage   bool                  `json:"include_usage,omitempty"`
}

// responseCacheKey 返回归一化请求的 sha256 key；第二个返回值为 false 表示不可缓存。
// 不可缓存：工具调用、空消息、metadata.modelflow_cache 显式关闭。
func responseCacheKey(req gwife.ChatRequest) (string, bool) {
	if !cacheEnabledByMetadata(req.Metadata) || len(req.Messages) == 0 || len(req.Tools) > 0 {
		return "", false
	}
	canonical := canonicalCacheRequest{
		Model:          strings.ToLower(strings.TrimSpace(req.Model)),
		Messages:       req.Messages,
		Temperature:    req.Temperature,
		TopP:           req.TopP,
		MaxTokens:      req.MaxTokens,
		Stream:         req.Stream,
		ResponseFormat: req.ResponseFormat,
	}
	if req.StreamOptions != nil {
		canonical.IncludeUsage = req.StreamOptions.IncludeUsage
	}
	body, err := json.Marshal(canonical)
	if err != nil {
		return "", false
	}
	sum := sha256.Sum256(body)
	return hex.EncodeToString(sum[:]), true
}

// cacheEnabledByMetadata 支持单次请求关闭缓存：
// metadata.modelflow_cache = false / "off" / {"enabled":false}。
func cacheEnabledByMetadata(metadata map[string]any) bool {
	if metadata == nil {
		return true
	}
	v, ok := metadata["modelflow_cache"]
	if !ok {
		return true
	}
	switch x := v.(type) {
	case bool:
		return x
	case string:
		return x != "off" && x != "false" && x != "disabled"
	case map[string]any:
		if e, ok := x["enabled"].(bool); ok {
			return e
		}
	}
	return true
}

// cacheGet 包装缓存查询：任何异常都降级为未命中，并记日志便于排查。
func (s *ChatService) cacheGet(ctx context.Context, tenantID, key, kind string) *CachedResponse {
	if s.cache == nil || key == "" {
		return nil
	}
	entry, err := s.cache.Get(ctx, tenantID, key)
	if err != nil {
		slog.Warn("response cache lookup failed; falling through", "error", err)
		return nil
	}
	if entry == nil || entry.Kind != kind {
		return nil
	}
	return entry
}

// cachePut 包装缓存写回：失败只记日志，不影响已经成功的响应。
func (s *ChatService) cachePut(ctx context.Context, tenantID, key string, entry *CachedResponse) {
	if s.cache == nil || key == "" || entry == nil {
		return
	}
	tenant := tenantID
	if tenant == "" {
		tenant = defaultTenantID
	}
	if err := s.cache.Put(ctx, tenant, key, entry); err != nil {
		slog.Warn("response cache write failed", "error", err)
	}
}

// cacheChunkCollector 在不改动流式函数签名的前提下，收集本次请求发出的所有帧，
// 供成功后写回缓存。通过 context 传递，AUTO 与非 AUTO 两条流式路径自动覆盖。
type cacheChunkCollector struct {
	chunks []*gwife.ChatChunk
}

type cacheCollectorCtxKey struct{}

func withCacheChunkCollector(ctx context.Context) context.Context {
	return context.WithValue(ctx, cacheCollectorCtxKey{}, &cacheChunkCollector{})
}

func collectCacheChunk(ctx context.Context, chunk *gwife.ChatChunk) {
	if chunk == nil {
		return
	}
	if c, ok := ctx.Value(cacheCollectorCtxKey{}).(*cacheChunkCollector); ok {
		c.chunks = append(c.chunks, chunk)
	}
}

func cachedChunksFrom(ctx context.Context) []*gwife.ChatChunk {
	if c, ok := ctx.Value(cacheCollectorCtxKey{}).(*cacheChunkCollector); ok {
		return c.chunks
	}
	return nil
}

// replayCachedStream 把命中的流式帧写回 channel；客户端断开时立即停止。
func replayCachedStream(ctx context.Context, chunkCh chan<- *gwife.ChatChunk,
	chunks []*gwife.ChatChunk) bool {
	for _, c := range chunks {
		select {
		case <-ctx.Done():
			return false
		case chunkCh <- c:
		}
	}
	return true
}

// rememberCompletion 在非流式请求成功后写回缓存；key 为空表示本次不可缓存。
func (s *ChatService) rememberCompletion(ctx context.Context, req gwife.ChatRequest, key string,
	resp *gwife.ChatResponse, in, out, cached int) {
	if key == "" || resp == nil || s.cache == nil {
		return
	}
	payload, err := json.Marshal(resp)
	if err != nil {
		return
	}
	s.cachePut(ctx, req.TenantID, key, &CachedResponse{
		Kind: "completion", Response: payload,
		InputTokens: in, OutputTokens: out, CachedTokens: cached,
	})
}

// rememberStream 在流式请求成功后写回缓存；key 为空表示本次不可缓存。
func (s *ChatService) rememberStream(ctx context.Context, req gwife.ChatRequest, key string,
	chunks []*gwife.ChatChunk, in, out, cached int) {
	if key == "" || len(chunks) == 0 || s.cache == nil {
		return
	}
	payload, err := json.Marshal(chunks)
	if err != nil {
		return
	}
	s.cachePut(ctx, req.TenantID, key, &CachedResponse{
		Kind: "stream", Chunks: payload,
		InputTokens: in, OutputTokens: out, CachedTokens: cached,
	})
}

// decodeCachedCompletion 回放缓存的非流式响应；覆盖本次请求的 ID 与 model。
func decodeCachedCompletion(raw json.RawMessage, req gwife.ChatRequest) (*gwife.ChatResponse, bool) {
	var resp gwife.ChatResponse
	if err := json.Unmarshal(raw, &resp); err != nil || len(resp.Choices) == 0 {
		return nil, false
	}
	if req.RequestID != "" {
		resp.ID = req.RequestID
	}
	resp.Model = req.Model
	return &resp, true
}

// decodeCachedChunks 回放缓存的流式帧；覆盖本次请求的 ID 与 model。
func decodeCachedChunks(raw json.RawMessage, req gwife.ChatRequest) ([]*gwife.ChatChunk, bool) {
	var chunks []*gwife.ChatChunk
	if err := json.Unmarshal(raw, &chunks); err != nil || len(chunks) == 0 {
		return nil, false
	}
	for _, c := range chunks {
		if req.RequestID != "" {
			c.ID = req.RequestID
		}
		c.Model = req.Model
	}
	return chunks, true
}
