package service

import (
	"context"
	"errors"
	"strings"
	"testing"

	qiface "github.com/modelflow/modelflow/internal/quality/interface"
)

type fakeSandboxSubmitter struct {
	calls int
	in    qiface.SandboxRequest
	sub   *qiface.SandboxSubmission
	err   error
}

func (f *fakeSandboxSubmitter) Submit(_ context.Context, in qiface.SandboxRequest) (*qiface.SandboxSubmission, error) {
	f.calls++
	f.in = in
	return f.sub, f.err
}

func codeQualityRequest() qiface.QualityRequest {
	return qiface.QualityRequest{
		RequestID: "req-sandbox", TenantID: "00000000-0000-0000-0000-000000000001",
		ModelID: "model-1", OutputFormat: "code", CodeLanguage: "python",
		ModelOutput: "```python\nprint('hello')\n```",
	}
}

func hasSandboxCheck(res *qiface.QualityResult, name string) bool {
	for _, c := range res.Checks {
		if c.Name == name {
			return true
		}
	}
	return false
}

func TestQualityServiceSubmitsExplicitCodeToSandbox(t *testing.T) {
	fake := &fakeSandboxSubmitter{sub: &qiface.SandboxSubmission{JobID: "job-1", Status: "queued"}}
	svc := NewQualityService(nil, 0)
	svc.UseSandbox(fake)

	res, err := svc.Evaluate(context.Background(), codeQualityRequest())
	if err != nil {
		t.Fatal(err)
	}
	if fake.calls != 1 || fake.in.Language != "python" || !strings.Contains(fake.in.Source, "print") {
		t.Errorf("submit input = %+v (calls=%d)", fake.in, fake.calls)
	}
	if res.SandboxJobID != "job-1" || res.SandboxStatus != "queued" {
		t.Errorf("sandbox metadata = %s/%s", res.SandboxJobID, res.SandboxStatus)
	}
	if !hasSandboxCheck(res, "sandbox:queued") {
		t.Errorf("queued check missing: %+v", res.Checks)
	}
	// queued 不能改变通过判定，也不能被误报为执行通过。
	for _, c := range res.Checks {
		if c.Name == "sandbox:queued" && (!c.Skipped || c.Passed) {
			t.Errorf("queued check must be skipped: %+v", c)
		}
	}
}

func TestQualityServiceSandboxSkippedWhenDisabledOrMissingLanguage(t *testing.T) {
	cases := []struct {
		name string
		mut  func(*qiface.QualityRequest)
	}{
		{name: "single request flag", mut: func(q *qiface.QualityRequest) { q.DisableSandbox = true }},
		{name: "no explicit language", mut: func(q *qiface.QualityRequest) { q.CodeLanguage = "" }},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			fake := &fakeSandboxSubmitter{sub: &qiface.SandboxSubmission{JobID: "job-1", Status: "queued"}}
			svc := NewQualityService(nil, 0)
			svc.UseSandbox(fake)
			req := codeQualityRequest()
			tc.mut(&req)
			if _, err := svc.Evaluate(context.Background(), req); err != nil {
				t.Fatal(err)
			}
			if fake.calls != 0 {
				t.Errorf("sandbox must not be submitted: calls=%d", fake.calls)
			}
		})
	}
}

func TestQualityServiceDegradesWhenSandboxSubmitFails(t *testing.T) {
	fake := &fakeSandboxSubmitter{err: errors.New("outbox unavailable")}
	svc := NewQualityService(nil, 0)
	svc.UseSandbox(fake)
	res, err := svc.Evaluate(context.Background(), codeQualityRequest())
	if err != nil {
		t.Fatalf("quality evaluation must not fail: %v", err)
	}
	if res.SandboxJobID != "" {
		t.Errorf("failed submit must not expose job id: %s", res.SandboxJobID)
	}
	if !hasSandboxCheck(res, "sandbox:queued") {
		t.Errorf("submit failure must be visible as skipped check: %+v", res.Checks)
	}
}
