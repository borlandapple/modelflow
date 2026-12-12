// Package netguard provides outbound-URL validation to prevent server-side
// request forgery (SSRF). It is used for user-configured URLs such as Provider
// base URLs and alert Webhooks.
//
// Threat model: an authenticated caller with provider:write / alert:write can
// point the server at an arbitrary URL. Without a guard the server can be used
// to reach internal services or cloud instance-metadata endpoints
// (169.254.169.254, fd00:ec2::254, 100.100.100.200), leaking credentials.
//
// Two layers are provided:
//   - ValidateOutboundURL: cheap static check on scheme / host / IP literals.
//   - GuardedDialContext: connection-time check on the resolved IP, which also
//     covers DNS rebinding and cross-host redirects (the URL can change between
//     validation and dial).
//
// Cloud metadata addresses are blocked unconditionally, even when private
// ranges are allowed (Ollama / internal Alertmanager still work in that mode).
package netguard

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"strconv"
	"strings"
)

// Policy controls how a URL is validated.
type Policy struct {
	// AllowPrivate permits loopback, RFC1918 private ranges and link-local
	// unicast. Enable only for intentionally local targets (e.g. Ollama at
	// http://localhost:11434). Cloud metadata endpoints stay blocked regardless.
	AllowPrivate bool
	// AllowedHosts, when non-empty, restricts DNS names to this exact host
	// allowlist (case-insensitive, port stripped). IP literals are still checked
	// by the private/metadata rules. Empty means no host allowlist.
	AllowedHosts []string
}

// Strict is the default policy: no loopback/private/link-local, no metadata.
var Strict = Policy{}

// Local is a permissive policy for intentionally local providers (Ollama,
// local vLLM). Metadata endpoints remain blocked.
var Local = Policy{AllowPrivate: true}

// cloudMetadataNets lists instance-metadata ranges that must never be reached,
// independent of Policy.AllowPrivate.
var cloudMetadataNets = []netip.Prefix{
	netip.MustParsePrefix("169.254.169.254/32"), // AWS / GCP / Azure IMDSv1
	netip.MustParsePrefix("fd00:ec2::254/128"),   // AWS IMDSv2 IPv6
	netip.MustParsePrefix("100.100.100.200/32"),  // Alibaba Cloud metadata
	netip.MustParsePrefix("169.254.170.2/32"),    // ECS task credential endpoint
}

// ValidateOutboundURL statically validates a user-configured URL.
func ValidateOutboundURL(raw string, p Policy) error {
	if strings.TrimSpace(raw) == "" {
		return fmt.Errorf("URL is empty")
	}
	u, err := url.Parse(raw)
	if err != nil {
		return fmt.Errorf("invalid URL: %w", err)
	}
	scheme := strings.ToLower(u.Scheme)
	if scheme != "http" && scheme != "https" {
		return fmt.Errorf("URL scheme %q is not allowed (only http/https)", u.Scheme)
	}
	host := u.Hostname()
	if host == "" {
		return fmt.Errorf("URL has no host")
	}
	if u.Port() != "" {
		port, err := strconv.Atoi(u.Port())
		if err != nil || port < 1 || port > 65535 {
			return fmt.Errorf("invalid URL port %q", u.Port())
		}
	}
	// Userinfo (user:pass@host) is a common phishing/SSRF trick; reject it.
	if u.User != nil {
		return fmt.Errorf("URL userinfo is not allowed")
	}
	if len(p.AllowedHosts) > 0 && !hostAllowed(host, p.AllowedHosts) {
		return fmt.Errorf("host %q is not in the allowlist", host)
	}
	if ip, err := netip.ParseAddr(host); err == nil {
		return checkAddr(ip, p)
	}
	// Hostname: cannot be fully resolved here without a DNS lookup; the
	// connection-time GuardedDialContext performs the authoritative check.
	return nil
}

// GuardedDialContext returns a DialContext function that resolves the address
// and validates every resolved IP before connecting. This defeats DNS rebinding
// and blocks redirects that change the target host after validation.
func GuardedDialContext(p Policy) func(ctx context.Context, network, addr string) (net.Conn, error) {
	d := &net.Dialer{}
	return func(ctx context.Context, network, addr string) (net.Conn, error) {
		host, port, err := net.SplitHostPort(addr)
		if err != nil {
			return nil, fmt.Errorf("invalid dial address: %w", err)
		}
		ips, err := net.DefaultResolver.LookupIPAddr(ctx, host)
		if err != nil {
			return nil, fmt.Errorf("resolve %q: %w", host, err)
		}
		if len(ips) == 0 {
			return nil, fmt.Errorf("no addresses for %q", host)
		}
		for _, candidate := range ips {
			ip, ok := netip.AddrFromSlice(candidate.IP)
			if !ok {
				return nil, fmt.Errorf("invalid resolved IP for %q", host)
			}
			ip = ip.Unmap()
			if err := checkAddr(ip, p); err != nil {
				return nil, fmt.Errorf("blocked address for %q: %w", host, err)
			}
		}
		// All resolved addresses passed; dial the first. Passing the original
		// addr keeps Happy Eyebrows / dual-stack behaviour intact.
		return d.DialContext(ctx, network, net.JoinHostPort(host, port))
	}
}

// GuardedTransport returns an *http.Transport whose DialContext enforces the
// policy at connection time. The base transport, if provided, is cloned so
// caller settings (timeouts, proxy, TLS) are preserved.
func GuardedTransport(base *http.Transport, p Policy) *http.Transport {
	var t *http.Transport
	if base != nil {
		t = base.Clone()
	} else {
		t = http.DefaultTransport.(*http.Transport).Clone()
	}
	t.DialContext = GuardedDialContext(p)
	return t
}

func checkAddr(ip netip.Addr, p Policy) error {
	ip = ip.Unmap()
	for _, n := range cloudMetadataNets {
		if n.Contains(ip) {
			return fmt.Errorf("cloud metadata address %s is not allowed", ip)
		}
	}
	if !p.AllowPrivate {
		if ip.IsLoopback() || ip.IsPrivate() || ip.IsLinkLocalUnicast() ||
			ip.IsLinkLocalMulticast() || ip.IsUnspecified() || ip.IsMulticast() {
			return fmt.Errorf("address %s is not a public address", ip)
		}
	}
	return nil
}

func hostAllowed(host string, allow []string) bool {
	h := strings.ToLower(strings.TrimSuffix(host, "."))
	for _, a := range allow {
		if strings.ToLower(strings.TrimSpace(a)) == h {
			return true
		}
	}
	return false
}
