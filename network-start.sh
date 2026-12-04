#!/bin/sh
set -eu

if [ -z "${ARTEX_EGRESS_URL:-}" ]; then
  exec /app/start.sh "$@"
fi

# Route the isolated app network through the gateway, then drop network admin
# capabilities before handing off to the supervisor.
iface=$(ip -4 route show default | awk '{print $5; exit}')
gateway_mac=02:42:ac:1e:fe:02
ip -4 neigh replace 172.30.254.2 dev "$iface" lladdr "$gateway_mac" nud permanent
ip -6 neigh replace fd30:254::2 dev "$iface" lladdr "$gateway_mac" nud permanent
ip route replace table 1000 default via 172.30.254.2 dev "$iface" onlink
ip -6 route replace table 1000 default via fd30:254::2 dev "$iface" onlink

for family in -4 -6; do
  ip "$family" rule add pref 1000 fwmark 0x8790 lookup main
  ip "$family" rule add pref 1000 fwmark 0x8792 lookup main
  ip "$family" rule add pref 1001 lookup 1000
done

nft -f - <<'EOF'
table inet artex_app {
  chain dns {
    type nat hook output priority -100;
    meta mark 0x8792 return
    ip daddr 127.0.0.11 udp dport 53 dnat ip to 172.30.255.2
    ip daddr 127.0.0.11 tcp dport 53 dnat ip to 172.30.255.2
  }
  chain dns_source {
    type nat hook postrouting priority 100;
    ip saddr 127.0.0.0/8 ip daddr 172.30.255.2 masquerade
  }
  chain server_reply {
    type route hook output priority -150;
    tcp sport { 8787, 8788 } ct state established meta mark set 0x8790
  }
  chain backend_only {
    type filter hook output priority 0;
    meta mark 0x8792 accept
    ip daddr 172.30.254.2 tcp dport 8790 reject with tcp reset
    ip6 daddr fd30:254::2 tcp dport 8790 reject with tcp reset
    ip daddr { 127.0.0.0/8, 172.30.254.4 } tcp dport 8787 reject with tcp reset
    ip6 daddr { ::1, fd30:254::4 } tcp dport 8787 reject with tcp reset
    ip daddr 172.30.254.3 tcp dport 5432 reject with tcp reset
    ip6 daddr fd30:254::3 tcp dport 5432 reject with tcp reset
  }
}
EOF

printf 'nameserver 172.30.255.2\noptions timeout:2 attempts:2\n' > /etc/resolv.conf
exec setpriv --no-new-privs --bounding-set=-net_admin --inh-caps=-all --ambient-caps=-all /app/start.sh "$@"
