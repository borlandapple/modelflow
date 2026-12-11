package types

import "testing"

// TestInferAPIKeyDeleteVsRevoke 确保永久删除端点被识别为独立事件，
// 不被 DELETE /api/v1/api-keys/{id} 的吊销规则抢先匹配。
func TestInferAPIKeyDeleteVsRevoke(t *testing.T) {
	const id = "11111111-2222-3333-4444-555555555555"
	del := Infer("DELETE", "/api/v1/api-keys/"+id+"/permanent")
	if del.EventCode != EventAPIKeyDeleted {
		t.Fatalf("permanent delete inferred %q, want %q", del.EventCode, EventAPIKeyDeleted)
	}
	rev := Infer("DELETE", "/api/v1/api-keys/"+id)
	if rev.EventCode != EventAPIKeyRevoked {
		t.Fatalf("revoke inferred %q, want %q", rev.EventCode, EventAPIKeyRevoked)
	}
}
