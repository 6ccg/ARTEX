package netroute

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"time"
)

const transparentMark = "0x8793"

func isolatedInterface() (string, error) {
	interfaces, err := net.Interfaces()
	if err != nil {
		return "", err
	}
	for _, iface := range interfaces {
		addrs, err := iface.Addrs()
		if err != nil {
			return "", err
		}
		for _, addr := range addrs {
			if addr.String() == "172.30.254.2/24" {
				return iface.Name, nil
			}
		}
	}
	return "", fmt.Errorf("isolated app interface is missing")
}

func setupGateway() error {
	iface, err := isolatedInterface()
	if err != nil {
		return err
	}
	for _, family := range []string{"-4", "-6"} {
		if out, err := exec.Command("ip", family, "route", "replace", "local", "default", "dev", "lo", "table", "2022").CombinedOutput(); err != nil {
			return fmt.Errorf("configure transparent local route: %w: %s", err, strings.TrimSpace(string(out)))
		}
		_ = exec.Command("ip", family, "rule", "del", "pref", "8999").Run()
		if out, err := exec.Command("ip", family, "rule", "add", "pref", "8999", "fwmark", transparentMark, "lookup", "2022").CombinedOutput(); err != nil {
			return fmt.Errorf("configure transparent local routing: %w: %s", err, strings.TrimSpace(string(out)))
		}
	}
	rules := fmt.Sprintf(`add table inet artex_egress
flush table inet artex_egress
table inet artex_egress {
  chain ingress {
    type filter hook prerouting priority mangle; policy accept;
    iifname %q ip daddr 172.30.254.2 return
    iifname %q ip6 daddr fd30:254::2 return
    iifname %q meta l4proto { tcp, udp } tproxy to :%d meta mark set %s accept
  }
  chain forward {
    type filter hook forward priority 0; policy drop;
  }
  chain proxy_input {
    type filter hook input priority 0;
    meta l4proto { tcp, udp } th dport %d meta mark != %s drop
  }
}
`, iface, iface, iface, ProxyPort, transparentMark, ProxyPort, transparentMark)
	cmd := exec.Command("nft", "-f", "-")
	cmd.Stdin = strings.NewReader(rules)
	if out, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("install mandatory proxy rules: %w: %s", err, strings.TrimSpace(string(out)))
	}
	return nil
}

type gateway struct {
	mu     sync.Mutex
	binary string
	dir    string
	cmd    *exec.Cmd
	ready  chan struct{}
	done   chan error
	closed bool
	raw    string
}

func openGateway(raw string) (*gateway, error) {
	binary, err := exec.LookPath("sing-box")
	if err != nil {
		return nil, err
	}
	if err := setupGateway(); err != nil {
		return nil, err
	}
	dir, err := os.MkdirTemp("/run", "artex-network-")
	if err != nil {
		return nil, err
	}
	g := &gateway{
		binary: binary,
		dir:    dir,
		ready:  make(chan struct{}, 1),
		done:   make(chan error, 1),
	}
	if err := g.apply(raw, false); err != nil {
		g.close()
		return nil, err
	}
	return g, nil
}

func (g *gateway) apply(raw string, persist bool) error {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.closed {
		return fmt.Errorf("transparent proxy has stopped")
	}
	if g.cmd == nil || g.raw != raw {
		cfg, err := Config(raw)
		if err != nil {
			return err
		}
		next := filepath.Join(g.dir, "next.json")
		if err := os.WriteFile(next, cfg, 0o600); err != nil {
			return err
		}
		if out, err := exec.Command(g.binary, "check", "--disable-color", "-c", next).CombinedOutput(); err != nil {
			return fmt.Errorf("transparent proxy config: %w: %s", err, strings.TrimSpace(string(out)))
		}
		path := filepath.Join(g.dir, "config.json")
		if err := os.Rename(next, path); err != nil {
			return err
		}
		if g.cmd == nil {
			if err := g.start(path); err != nil {
				return err
			}
		} else {
			select {
			case <-g.ready:
			default:
			}
			if err := g.cmd.Process.Signal(syscall.SIGHUP); err != nil {
				return err
			}
		}
		select {
		case <-g.ready:
			g.raw = raw
		case err := <-g.done:
			return fmt.Errorf("transparent proxy failed to start: %v", err)
		case <-time.After(10 * time.Second):
			return fmt.Errorf("transparent proxy did not become ready")
		}
	}
	if persist {
		return os.WriteFile("/run/artex-proxy", []byte(raw), 0o600)
	}
	return nil
}

func (g *gateway) start(path string) error {
	cmd := exec.Command(g.binary, "run", "--disable-color", "-c", path)
	setParentDeathSignal(cmd)
	output, err := cmd.StdoutPipe()
	if err != nil {
		return err
	}
	cmd.Stderr = cmd.Stdout
	if err := cmd.Start(); err != nil {
		return err
	}
	g.cmd = cmd
	go func() {
		scanner := bufio.NewScanner(output)
		for scanner.Scan() {
			line := scanner.Text()
			if strings.Contains(line, "sing-box started") {
				select {
				case g.ready <- struct{}{}:
				default:
				}
				log.Printf("[network] container transparent routing ready")
			} else if strings.Contains(line, "ERROR") || strings.Contains(line, "WARN") || strings.Contains(line, "FATAL") {
				log.Printf("[network] %s", line)
			}
		}
	}()
	go func() {
		err := cmd.Wait()
		g.done <- err
		close(g.done)
		g.mu.Lock()
		closed := g.closed
		g.mu.Unlock()
		if !closed {
			log.Fatalf("[network] transparent routing stopped: %v", err)
		}
	}()
	return nil
}

func (g *gateway) close() {
	if g == nil {
		return
	}
	g.mu.Lock()
	g.closed = true
	cmd := g.cmd
	g.mu.Unlock()
	if cmd != nil {
		_ = cmd.Process.Signal(syscall.SIGTERM)
		select {
		case <-g.done:
		case <-time.After(5 * time.Second):
			_ = cmd.Process.Kill()
			<-g.done
		}
	}
	_ = os.RemoveAll(g.dir)
}

// Serve runs the mandatory proxy gateway inside the dedicated egress container.
// A new container starts blocked; process restarts retain the applied proxy.
func Serve(ctx context.Context) error {
	stored, _ := os.ReadFile("/run/artex-proxy")
	gw, err := openGateway(strings.TrimSpace(string(stored)))
	if err != nil {
		return err
	}
	defer gw.close()

	mux := http.NewServeMux()
	mux.HandleFunc("GET /health", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	})
	mux.HandleFunc("PUT /proxy", func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Proxy string `json:"global_proxy"`
		}
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 8192)).Decode(&req); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		if err := gw.apply(strings.TrimSpace(req.Proxy), true); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})

	srv := &http.Server{Addr: "172.30.254.2:8790", Handler: mux, ReadHeaderTimeout: 5 * time.Second}
	defer srv.Close()
	done := make(chan error, 1)
	go func() { done <- srv.ListenAndServe() }()
	select {
	case err := <-done:
		return err
	case <-ctx.Done():
		stop, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		return srv.Shutdown(stop)
	}
}
