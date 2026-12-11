package handler

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/modelflow/modelflow/internal/worker/types"
)

type captureNotifier struct {
	url  string
	body []byte
	err  error
}

func (c *captureNotifier) Send(_ context.Context, url string, body []byte) error {
	c.url, c.body = url, body
	return c.err
}

func TestWebhookHandle(t *testing.T) {
	body, _ := json.Marshal(map[string]string{"event": "alert.fired"})
	payload, _ := json.Marshal(WebhookPayload{URL: "https://example.com/hook", Body: body, RuleID: "r1", EventID: "e1"})
	capture := &captureNotifier{}
	h := NewWebhook(capture)
	if err := h.Handle(context.Background(), &types.Task{Payload: payload}); err != nil {
		t.Fatal(err)
	}
	if capture.url != "https://example.com/hook" || string(capture.body) != string(body) {
		t.Errorf("unexpected delivery: url=%s body=%s", capture.url, capture.body)
	}
}

func TestWebhookHandleErrors(t *testing.T) {
	h := NewWebhook(&captureNotifier{})
	if err := h.Handle(context.Background(), &types.Task{Payload: []byte("{bad")}); err == nil {
		t.Error("bad json should fail")
	}
	empty, _ := json.Marshal(WebhookPayload{})
	if err := h.Handle(context.Background(), &types.Task{Payload: empty}); err == nil {
		t.Error("empty url should fail")
	}
	if err := (&Webhook{}).Handle(context.Background(), &types.Task{Payload: empty}); err == nil {
		t.Error("nil notifier should fail")
	}
}
