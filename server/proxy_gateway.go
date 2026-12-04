package server

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/Autumn-27/artex/internal/netroute"
)

func (m *Manager) initProxyGateway() error {
	m.network = netroute.FromEnvironment()
	return m.applyProxyGateway(m.globalProxy)
}

func (m *Manager) applyProxyGateway(raw string) error {
	if m.network == nil {
		return nil
	}
	return m.network.Apply(raw)
}

// The transparent gateway already proxies these sockets. Feeding the same
// proxy into the recording proxy or a tool would create a redundant hop.
func (m *Manager) proxyUpstream(raw string) string {
	if m.network != nil {
		return ""
	}
	return raw
}

const settingShowEgressIP = "show_egress_ip"

// egressIP probes the outbound exit IP over an unmarked socket so it traverses
// the same route as agent tools (transparent gateway in Docker, or GlobalProxy
// when running natively).
func (s *Server) egressIP(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 12*time.Second)
	defer cancel()
	transport := http.DefaultTransport.(*http.Transport).Clone()
	transport.Proxy = nil
	if raw := s.m.proxyUpstream(s.m.GlobalProxy()); raw != "" {
		if pu, err := url.Parse(proxyURLString(raw)); err == nil {
			transport.Proxy = http.ProxyURL(pu)
		}
	}
	defer transport.CloseIdleConnections()
	client := &http.Client{Transport: transport, Timeout: 6 * time.Second}
	ip, err := fetchEgressIP(ctx, client)
	if err != nil {
		writeErr(w, http.StatusBadGateway, err.Error())
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, map[string]string{"ip": ip})
}

func fetchEgressIP(ctx context.Context, client *http.Client) (string, error) {
	for _, address := range []string{"https://api.ipify.org?format=json", "https://ifconfig.me/ip"} {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
		if err != nil {
			return "", err
		}
		resp, err := client.Do(req)
		if err != nil {
			continue
		}
		body, readErr := io.ReadAll(io.LimitReader(resp.Body, 1024))
		resp.Body.Close()
		if readErr != nil || resp.StatusCode != http.StatusOK {
			continue
		}
		ip := strings.TrimSpace(string(body))
		var result struct {
			IP string `json:"ip"`
		}
		if json.Unmarshal(body, &result) == nil && result.IP != "" {
			ip = result.IP
		}
		if parsed := net.ParseIP(ip); parsed != nil {
			return parsed.String(), nil
		}
	}
	return "", fmt.Errorf("exit IP unavailable; check the configured proxy")
}
