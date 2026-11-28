package netroute

import (
	"context"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/exec"
	"strings"
	"sync"
	"time"
)

const transparentMark = "0x8793"

func installGatewayRoutes() error {
	for _, family := range []string{"-4", "-6"} {
		if output, err := exec.Command("ip", family, "route", "replace", "local", "default", "dev", "lo", "table", "2022").CombinedOutput(); err != nil {
			return fmt.Errorf("configure transparent local route: %w: %s", err, output)
		}
		// Existing identical rules can remain during a process restart. Only
		// marked, locally intercepted packets use this table.
		_ = exec.Command("ip", family, "rule", "del", "pref", "8999").Run()
		if output, err := exec.Command("ip", family, "rule", "add", "pref", "8999", "fwmark", transparentMark, "lookup", "2022").CombinedOutput(); err != nil {
			return fmt.Errorf("configure transparent local routing: %w: %s", err, output)
		}
	}
	return nil
}

func installIngressRoutes() error {
	interfaces, err := net.Interfaces()
	if err != nil {
		return err
	}
	for _, iface := range interfaces {
		addresses, err := iface.Addrs()
		if err != nil {
			return err
		}
		for _, address := range addresses {
			if address.String() != "172.30.254.2/24" {
				continue
			}
			// Replace the chain in one transaction. Packets remain blocked by
			// disabled forwarding until a live transparent socket receives them.
			rules := fmt.Sprintf(`add chain inet artex_egress ingress { type filter hook prerouting priority mangle; policy accept; }
flush chain inet artex_egress ingress
add rule inet artex_egress ingress iifname %q fib daddr type local return
add rule inet artex_egress ingress iifname %q meta l4proto { tcp, udp } tproxy to :%d meta mark set %s accept
`, iface.Name, iface.Name, ProxyPort, transparentMark)
			return applyGatewayRules(rules)
		}
	}
	return fmt.Errorf("isolated app interface is missing")
}

func requireForwardingDisabled(readFile func(string) ([]byte, error)) error {
	for _, path := range []string{"/proc/sys/net/ipv4/ip_forward", "/proc/sys/net/ipv6/conf/all/forwarding"} {
		value, err := readFile(path)
		if err != nil {
			return fmt.Errorf("check disabled forwarding %s: %w", path, err)
		}
		if strings.TrimSpace(string(value)) != "0" {
			return fmt.Errorf("%s must be disabled through Docker sysctls", path)
		}
	}
	return nil
}

func installForwardGuard() error {
	if err := requireForwardingDisabled(os.ReadFile); err != nil {
		return err
	}
	// All changes commit together. Never delete a live guard in a separate
	// command, and never write to /proc/sys or enable kernel forwarding.
	return applyGatewayRules(fmt.Sprintf(`add table inet artex_egress
flush table inet artex_egress
table inet artex_egress {
  chain forward {
    type filter hook forward priority 0; policy drop;
  }
  chain proxy_input {
    type filter hook input priority 0;
    meta l4proto { tcp, udp } th dport %d meta mark != %s drop
  }
  chain control_guard {
    type filter hook output priority 0;
    meta mark 0x8791 accept
    ct direction reply accept
    tcp dport { 8790, 8787, 5432 } reject with tcp reset
  }
}
`, ProxyPort, transparentMark))
}

func applyGatewayRules(rules string) error {
	cmd := exec.Command("nft", "-f", "-")
	cmd.Stdin = strings.NewReader(rules)
	if output, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("install mandatory proxy rules: %w: %s", err, strings.TrimSpace(string(output)))
	}
	return nil
}

// A new container starts blocked; process restarts retain the applied proxy.
// No direct fallback, proxy pool, or independent model/search channels exist.
func Serve(ctx context.Context) error {
	stored, _ := os.ReadFile("/run/artex-proxy")
	core, err := Open(string(stored))
	if err != nil {
		return err
	}
	defer core.Close()
	var proxyMu sync.Mutex
	mux := http.NewServeMux()
	mux.HandleFunc("GET /health", func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusOK) })
	mux.HandleFunc("PUT /proxy", func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Proxy string `json:"global_proxy"`
		}
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 8192)).Decode(&req); err != nil {
			http.Error(w, err.Error(), 400)
			return
		}
		proxyMu.Lock()
		defer proxyMu.Unlock()
		if err := core.Apply(strings.TrimSpace(req.Proxy)); err != nil {
			http.Error(w, err.Error(), 400)
			return
		}
		if err := os.WriteFile("/run/artex-proxy", []byte(strings.TrimSpace(req.Proxy)), 0600); err != nil {
			http.Error(w, err.Error(), 500)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})
	server := &http.Server{Addr: "172.30.254.2:8790", Handler: mux, ReadHeaderTimeout: 5 * time.Second}
	defer server.Close()
	done := make(chan error, 1)
	go func() { done <- server.ListenAndServe() }()
	select {
	case err := <-done:
		return err
	case <-ctx.Done():
		stop, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		return server.Shutdown(stop)
	}
}
