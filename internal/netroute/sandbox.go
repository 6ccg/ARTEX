package netroute

import (
	"context"
	"fmt"
	"net"
	"net/netip"
	"net/url"
	"os"
	"strconv"
	"time"

	"golang.org/x/net/proxy"
)

const SandboxProxyPort = 17894

// SandboxDialContext keeps the upstream task proxy's pinned destination while
// sending its connection through the same mandatory gateway as the panel.
func SandboxDialContext(ctx context.Context, network, address string) (net.Conn, error) {
	u, err := url.Parse(os.Getenv("ARTEX_EGRESS_URL"))
	if err != nil || u.Hostname() == "" {
		return nil, fmt.Errorf("mandatory proxy gateway is not configured")
	}
	dialer, err := proxy.SOCKS5("tcp", net.JoinHostPort(u.Hostname(), strconv.Itoa(SandboxProxyPort)), nil,
		&net.Dialer{Timeout: 15 * time.Second, KeepAlive: 30 * time.Second})
	if err != nil {
		return nil, err
	}
	return dialer.(proxy.ContextDialer).DialContext(ctx, network, address)
}

// DNS is handled by sing-box's existing DNS rule and follows the saved proxy.
// Neither lookup nor connection failure falls back to the task's Docker route.
func SandboxLookupIP(ctx context.Context, host string) ([]netip.Addr, error) {
	resolver := &net.Resolver{PreferGo: true, Dial: func(ctx context.Context, _, _ string) (net.Conn, error) {
		return SandboxDialContext(ctx, "tcp", net.JoinHostPort(DNSAddress, "53"))
	}}
	return resolver.LookupNetIP(ctx, "ip", host)
}
