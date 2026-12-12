package netguard

import (
	"context"
	"net/netip"
	"strings"
	"testing"
)

func TestValidateOutboundURLStrict(t *testing.T) {
	cases := []struct {
		name    string
		url     string
		wantErr bool
	}{
		{"public https", "https://api.openai.com/v1", false},
		{"public http", "http://example.com", false},
		{"loopback v4", "http://127.0.0.1:8080", true},
		// DNS names are intentionally not resolved by the static check; the
		// connection-time GuardedDialContext blocks them (see separate test).
		{"private 10", "http://10.0.0.5", true},
		{"private 192.168", "http://192.168.1.1", true},
		{"private 172.16", "http://172.16.0.1", true},
		{"link-local metadata", "http://169.254.169.254/latest/meta-data/", true},
		{"alibaba metadata", "http://100.100.100.200/latest/meta-data", true},
		{"ipv6 metadata", "http://[fd00:ec2::254]/", true},
		{"ipv6 loopback", "http://[::1]:8080", true},
		{"unspecified", "http://0.0.0.0", true},
		{"file scheme", "file:///etc/passwd", true},
		{"gopher scheme", "gopher://127.0.0.1", true},
		{"userinfo", "https://user:pass@example.com", true},
		{"no host", "http:///path", true},
		{"bad port", "http://example.com:99999", true},
		{"empty", "", true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := ValidateOutboundURL(tc.url, Strict)
			if (err != nil) != tc.wantErr {
				t.Errorf("ValidateOutboundURL(%q) err=%v, wantErr=%v", tc.url, err, tc.wantErr)
			}
		})
	}
}

func TestValidateOutboundURLLocal(t *testing.T) {
	// Local policy allows private/loopback for Ollama & internal Alertmanager,
	// but metadata must remain blocked.
	for _, u := range []string{"http://localhost:11434", "http://127.0.0.1:8080", "http://192.168.1.10:9093"} {
		if err := ValidateOutboundURL(u, Local); err != nil {
			t.Errorf("Local policy should allow %q, got %v", u, err)
		}
	}
	for _, u := range []string{"http://169.254.169.254/", "http://100.100.100.200/", "http://[fd00:ec2::254]/"} {
		if err := ValidateOutboundURL(u, Local); err == nil {
			t.Errorf("Local policy must still block metadata %q", u)
		}
	}
}

func TestGuardedDialContextBlocksResolvedPrivateIP(t *testing.T) {
	ctx := context.Background()
	dial := GuardedDialContext(Strict)
	// localhost resolves to 127.0.0.1 / ::1 -> must be blocked under Strict.
	if _, err := dial(ctx, "tcp", "localhost:8080"); err == nil ||
		!strings.Contains(err.Error(), "blocked address") {
		t.Errorf("strict dial should block localhost, got %v", err)
	}
	// A literal public IP passes validation but we don't actually dial here
	// (no listener); ensure it's not rejected by the guard itself.
	if err := checkAddr(mustAddr("93.184.216.34"), Strict); err != nil {
		t.Errorf("public IP unexpectedly blocked: %v", err)
	}
	if err := checkAddr(mustAddr("169.254.169.254"), Local); err == nil {
		t.Error("metadata IP must be blocked even under Local policy")
	}
}

func mustAddr(s string) netip.Addr {
	a, err := netip.ParseAddr(s)
	if err != nil {
		panic(err)
	}
	return a
}

func TestValidateOutboundURLAllowlist(t *testing.T) {
	p := Policy{AllowPrivate: true, AllowedHosts: []string{"alertmanager.internal"}}
	if err := ValidateOutboundURL("http://alertmanager.internal:9093", p); err != nil {
		t.Errorf("allowlisted host rejected: %v", err)
	}
	if err := ValidateOutboundURL("http://evil.example.com", p); err == nil || !strings.Contains(err.Error(), "allowlist") {
		t.Errorf("non-allowlisted host should be rejected, got %v", err)
	}
	// Allowlist matches hostname, case-insensitive.
	if err := ValidateOutboundURL("http://ALERTMANAGER.INTERNAL:9093", p); err != nil {
		t.Errorf("case-insensitive allowlist failed: %v", err)
	}
}
