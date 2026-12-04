package server

import "github.com/Autumn-27/artex/internal/netroute"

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
