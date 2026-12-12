package handler

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"time"

	"github.com/modelflow/modelflow/internal/worker/types"
	"github.com/modelflow/modelflow/pkg/netguard"
)

// HTTPWebhookNotifier 是默认的 Webhook 投递器（stdlib net/http）。
type HTTPWebhookNotifier struct {
	client  *http.Client
	timeout time.Duration
}

func NewHTTPWebhookNotifier(timeout time.Duration) *HTTPWebhookNotifier {
	if timeout <= 0 {
		timeout = 5 * time.Second
	}
	// SSRF guard: internal endpoints allowed, cloud metadata blocked, resolved
	// IPs re-checked at dial time (DNS rebinding / redirect protection).
	return &HTTPWebhookNotifier{
		client:  &http.Client{Transport: netguard.GuardedTransport(nil, netguard.Local)},
		timeout: timeout,
	}
}

// Send 实现 WebhookNotifier：POST JSON body，非 2xx 视为失败（由 Worker 重试）。
func (n *HTTPWebhookNotifier) Send(ctx context.Context, url string, body []byte) error {
	if err := netguard.ValidateOutboundURL(url, netguard.Local); err != nil {
		return fmt.Errorf("unsafe webhook url: %w", err)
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

// WebhookNotifier 是通知投递器（由 alert/service.WebhookNotifier 满足）。
type WebhookNotifier interface {
	Send(ctx context.Context, url string, payload []byte) error
}

// WebhookPayload 是 notify_webhook 任务的 payload。
type WebhookPayload struct {
	URL     string            `json:"url"`
	Headers map[string]string `json:"headers,omitempty"`
	Body    json.RawMessage   `json:"body"`
	RuleID  string            `json:"rule_id,omitempty"`
	EventID string            `json:"event_id,omitempty"`
}

// Webhook 处理告警通知投递任务。
type Webhook struct {
	notifier WebhookNotifier
}

func NewWebhook(notifier WebhookNotifier) *Webhook {
	return &Webhook{notifier: notifier}
}

// Handle 向目标 URL 投递一次通知；失败由 Worker 退避重试，达到上限进死信。
func (w *Webhook) Handle(ctx context.Context, task *types.Task) error {
	if w == nil || w.notifier == nil {
		return fmt.Errorf("webhook notifier not configured")
	}
	var p WebhookPayload
	if err := json.Unmarshal(task.Payload, &p); err != nil {
		return fmt.Errorf("decode webhook payload: %w", err)
	}
	if p.URL == "" {
		return fmt.Errorf("webhook url empty")
	}
	if err := w.notifier.Send(ctx, p.URL, p.Body); err != nil {
		return fmt.Errorf("deliver webhook to %s: %w", p.URL, err)
	}
	slog.Info("alert webhook delivered", "event_id", p.EventID, "rule_id", p.RuleID)
	return nil
}
