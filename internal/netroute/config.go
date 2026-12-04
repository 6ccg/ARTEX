// Package netroute enforces the Docker container's mandatory proxy route.
package netroute

import (
	"encoding/json"
	"fmt"
	"net/url"
	"strconv"
	"strings"
)

const (
	ProxyPort  = 17893
	DNSAddress = "172.30.255.2"
)

func Config(raw string) ([]byte, error) {
	dockerDomains := []string{"postgres", "egress", "host.docker.internal", "gateway.docker.internal"}
	dockerDNS := map[string]any{"type": "udp", "tag": "docker", "server": "127.0.0.11", "bind_interface": "lo"}
	inbounds := []any{
		map[string]any{"type": "tproxy", "tag": "container", "listen": "::", "listen_port": ProxyPort},
		map[string]any{"type": "socks", "tag": "sandbox", "listen": "172.30.254.2", "listen_port": SandboxProxyPort},
	}
	outbounds := []map[string]any{{"type": "direct", "tag": "direct"}}

	if raw == "" {
		return json.MarshalIndent(map[string]any{
			"log": map[string]any{"level": "info", "disabled": false},
			"dns": map[string]any{
				"servers":  []any{dockerDNS},
				"final":    "docker",
				"strategy": "prefer_ipv4",
				"rules": []any{
					map[string]any{"domain": dockerDomains, "action": "route", "server": "docker"},
					map[string]any{"action": "reject"},
				},
			},
			"inbounds":  inbounds,
			"outbounds": outbounds,
			"route": map[string]any{
				"auto_detect_interface": true,
				"final":                 "direct",
				"rules": []any{
					map[string]any{"port": 53, "action": "hijack-dns"},
					map[string]any{"action": "reject"},
				},
			},
		}, "", "  ")
	}

	out, err := parseProxyOutbound(raw, dockerDomains)
	if err != nil {
		return nil, err
	}
	outbounds = append(outbounds, out)

	doh := func(tag, detour string) map[string]any {
		s := map[string]any{
			"type":   "https",
			"tag":    tag,
			"server": "1.1.1.1",
			"tls":    map[string]any{"enabled": true, "server_name": "cloudflare-dns.com"},
		}
		if detour != "" {
			s["detour"] = detour
		}
		return s
	}
	return json.MarshalIndent(map[string]any{
		"log": map[string]any{"level": "info", "disabled": false},
		"dns": map[string]any{
			"servers":  []any{doh("remote", "global"), doh("bootstrap", ""), dockerDNS},
			"final":    "remote",
			"strategy": "prefer_ipv4",
			"rules":    []any{map[string]any{"domain": dockerDomains, "action": "route", "server": "docker"}},
		},
		"inbounds":  inbounds,
		"outbounds": outbounds,
		"route": map[string]any{
			"auto_detect_interface":   true,
			"default_domain_resolver": "remote",
			"final":                   "global",
			"rules":                   []any{map[string]any{"port": 53, "action": "hijack-dns"}},
		},
	}, "", "  ")
}

func parseProxyOutbound(raw string, dockerDomains []string) (map[string]any, error) {
	u, err := url.Parse(raw)
	if err != nil || u.Hostname() == "" {
		return nil, fmt.Errorf("invalid global proxy URL")
	}
	resolver := "bootstrap"
	for _, domain := range dockerDomains {
		if strings.EqualFold(strings.TrimSuffix(u.Hostname(), "."), domain) {
			resolver = "docker"
			break
		}
	}
	out := map[string]any{
		"tag":             "global",
		"server":          u.Hostname(),
		"domain_resolver": resolver,
	}
	port := 1080
	switch u.Scheme {
	case "socks5":
		out["type"], out["version"] = "socks", "5"
	case "http", "https":
		out["type"], port = "http", 80
		if u.Scheme == "https" {
			port = 443
			out["tls"] = map[string]any{"enabled": true, "server_name": u.Hostname()}
		}
	default:
		return nil, fmt.Errorf("unsupported global proxy scheme %q", u.Scheme)
	}
	if u.Port() != "" {
		port, err = strconv.Atoi(u.Port())
		if err != nil || port < 1 || port > 65535 {
			return nil, fmt.Errorf("invalid global proxy port")
		}
	}
	out["server_port"] = port
	if u.User != nil {
		out["username"] = u.User.Username()
		out["password"], _ = u.User.Password()
	}
	return out, nil
}
