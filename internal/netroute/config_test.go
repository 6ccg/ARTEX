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
		if _, err := Config(raw); err == nil {
			t.Fatalf("accepted %q", raw)
		}
	}
}

func TestTransparentProxyNeedsNoForwardingOrTUN(t *testing.T) {
	data, err := Config("http://proxy.example:8080")
	if err != nil {
		t.Fatal(err)
	}
	var config struct {
		Inbounds []struct {
			Type       string `json:"type"`
			Listen     string `json:"listen"`
			ListenPort int    `json:"listen_port"`
			Network    string `json:"network"`
		}
	}
	if err := json.Unmarshal(data, &config); err != nil {
		t.Fatal(err)
	}
	if len(config.Inbounds) != 1 {
		t.Fatalf("expected one TCP/UDP transparent listener: %s", data)
	}
	inbound := config.Inbounds[0]
	if inbound.Type != "tproxy" || inbound.Listen != "::" || inbound.ListenPort != ProxyPort || inbound.Network != "" {
		t.Fatalf("expected a dual-stack TCP/UDP TPROXY listener: %+v", inbound)
	}
}
