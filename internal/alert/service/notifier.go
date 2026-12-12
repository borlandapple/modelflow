package service

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"time"

	atypes "github.com/modelflow/modelflow/internal/alert/types"
	"github.com/modelflow/modelflow/pkg/netguard"
)

// WebhookNotifier 向外部 URL POST 告警 JSON。client 可注入便于 httptest。
type WebhookNotifier struct {
	client  *http.Client
	timeout time.Duration
}

func NewWebhookNotifier(client *http.Client, timeout time.Duration) *WebhookNotifier {
	if client == nil {
		// Default client is SSRF-guarded: internal Alertmanager/Webhook endpoints
		// are allowed (Local), but cloud metadata endpoints are always blocked and
		// resolved IPs are re-checked at dial time to defeat DNS rebinding.
		client = &http.Client{Transport: netguard.GuardedTransport(nil, netguard.Local)}
	}
	if timeout <= 0 {
		timeout = 5 * time.Second
	}
	return &WebhookNotifier{client: client, timeout: timeout}
}

// Send 向单个 URL 投递告警事件。返回非 2xx 视为错误（由 Outbox 重试）。
func (n *WebhookNotifier) Send(ctx context.Context, url string, payload *atypes.WebhookPayload) error {
	if url == "" {
		return fmt.Errorf("empty webhook url")
	}
	if err := netguard.ValidateOutboundURL(url, netguard.Local); err != nil {
		return fmt.Errorf("unsafe webhook url: %w", err)
	}
	body, err := json.Marshal(payload)
	if err != nil {
		return fmt.Errorf("marshal webhook payload: %w", err)
	}
	cctx, cancel := context.WithTimeout(ctx, n.timeout)
	defer cancel()
	req, err := http.NewRequestWithContext(cctx, http.MethodPost, url, bytes.NewReader(body))
	if err != nil {
		return fmt.Errorf("build webhook request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("User-Agent", "ModelFlow-Alert/1.0")
	resp, err := n.client.Do(req)
	if err != nil {
		return fmt.Errorf("send webhook: %w", err)
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, resp.Body)
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("webhook status %d", resp.StatusCode)
	}
	return nil
}
