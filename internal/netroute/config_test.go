package netroute

import (
	"encoding/json"
	"testing"
)

func TestMandatoryProxyConfig(t *testing.T) {
	for _, proxy := range []string{"", "socks5://user:pass@host.docker.internal:24985"} {
		data, err := Config(proxy, []string{"172.30.254.0/24"})
		if err != nil {
			t.Fatal(err)
		}
		var config struct {
			DNS struct {
				Final   string
				Servers []struct{ Tag, Detour string }
				Rules   []map[string]any
			}
			Route struct {
				Final string
				Rules []map[string]any
			}
			Outbounds []map[string]any
		}
		if err := json.Unmarshal(data, &config); err != nil {
			t.Fatal(err)
		}
		if proxy == "" {
			if config.DNS.Final != "docker" || config.Route.Rules[1]["action"] != "reject" || config.DNS.Rules[1]["action"] != "reject" {
				t.Fatal("an unconfigured gateway must block traffic and external DNS")
			}
		} else if config.Route.Final != "global" || config.DNS.Servers[0].Detour != "global" || config.Outbounds[1]["server_port"] != float64(24985) {
			t.Fatal("traffic and DNS must both use the configured proxy")
		}
	}
}

func TestInvalidProxyRejected(t *testing.T) {
	for _, raw := range []string{"http://", "direct://host", "socks5://host:0"} {
		if _, err := Config(raw, nil); err == nil {
			t.Fatalf("accepted %q", raw)
		}
	}
}
