package netroute

import (
	"encoding/json"
	"testing"
)

func TestMandatoryProxyConfig(t *testing.T) {
	for _, proxy := range []string{"", "socks5://user:pass@host.docker.internal:24985"} {
		data, err := Config(proxy)
		if err != nil {
			t.Fatal(err)
		}
		var cfg struct {
			DNS struct {
				Final   string
				Servers []struct{ Tag, Detour string }
				Rules   []map[string]any
			}
			Inbounds []struct {
				Type       string `json:"type"`
				Listen     string `json:"listen"`
				ListenPort int    `json:"listen_port"`
			}
			Route struct {
				Final string
				Rules []map[string]any
			}
			Outbounds []map[string]any
		}
		if err := json.Unmarshal(data, &cfg); err != nil {
			t.Fatal(err)
		}
		if len(cfg.Inbounds) != 2 || cfg.Inbounds[0].Type != "tproxy" || cfg.Inbounds[0].ListenPort != ProxyPort ||
			cfg.Inbounds[1].Type != "socks" || cfg.Inbounds[1].Listen != "172.30.254.2" || cfg.Inbounds[1].ListenPort != SandboxProxyPort {
			t.Fatalf("unexpected inbounds: %+v", cfg.Inbounds)
		}
		if proxy == "" {
			if cfg.DNS.Final != "docker" || cfg.Route.Rules[1]["action"] != "reject" || cfg.DNS.Rules[1]["action"] != "reject" {
				t.Fatal("unconfigured gateway must block traffic and external DNS")
			}
		} else if cfg.Route.Final != "global" || cfg.DNS.Servers[0].Detour != "global" || cfg.Outbounds[1]["server_port"] != float64(24985) {
			t.Fatal("traffic and DNS must both use the configured proxy")
		}
	}
}

func TestInvalidProxyRejected(t *testing.T) {
	for _, raw := range []string{"http://", "direct://host", "socks5://host:0"} {
		if _, err := Config(raw); err == nil {
			t.Fatalf("accepted %q", raw)
		}
	}
}
