#!/usr/bin/env python3
"""Exercise the gateway image with disposable Docker containers and local endpoints."""

import argparse
import json
import subprocess
import sys
import time
import uuid

GATEWAY4 = "172.30.254.2"
GATEWAY6 = "fd30:254::2"
GATEWAY_MAC = "02:42:ac:1e:fe:02"
PROXY_PORT = 19092
READY = "fixture-ready"

SINK = r"""
import selectors, socket
sel = selectors.DefaultSelector()
for family, host in [(socket.AF_INET, "0.0.0.0"), (socket.AF_INET6, "::")]:
    for kind in [socket.SOCK_DGRAM, socket.SOCK_STREAM]:
        sock = socket.socket(family, kind)
        if family == socket.AF_INET6:
            sock.setsockopt(socket.IPPROTO_IPV6, socket.IPV6_V6ONLY, 1)
        sock.bind((host, 19091))
        if kind == socket.SOCK_STREAM:
            sock.listen()
        sel.register(sock, selectors.EVENT_READ, kind)
print("fixture-ready", flush=True)
while True:
    for key, _ in sel.select():
        if key.data == socket.SOCK_DGRAM:
            data, peer = key.fileobj.recvfrom(256)
            print(f"sink UDP from {peer[0]} " + data.decode(), flush=True)
        else:
            conn, peer = key.fileobj.accept()
            with conn:
                conn.settimeout(0.5)
                try:
                    data = conn.recv(256)
                except TimeoutError:
                    continue
                if data:
                    print(f"sink TCP from {peer[0]} " + data.decode(), flush=True)
"""

PROXY = r"""
import socketserver
class Connect(socketserver.StreamRequestHandler):
    def handle(self):
        self.connection.settimeout(3)
        method, _, _ = self.rfile.readline(512).split()
        if method != b"CONNECT":
            return
        while self.rfile.readline(512) not in (b"\r\n", b""):
            pass
        self.wfile.write(b"HTTP/1.1 200 Connection Established\r\n\r\n")
        if self.rfile.read(4) == b"ping":
            self.wfile.write(b"proxy-ok")
with socketserver.ThreadingTCPServer(("0.0.0.0", 19092), Connect) as server:
    print("fixture-ready", flush=True)
    server.serve_forever()
"""

ROUTE_AND_PROBE = r"""
import concurrent.futures, os, socket, subprocess, sys, time
targets = sys.argv[1:3]
for family, target, gateway, prefix in zip(
    ("-4", "-6"), targets, ("172.30.254.2", "fd30:254::2"), (32, 128)
):
    subprocess.run(["ip", family, "neigh", "replace", gateway, "dev", "eth0",
                    "lladdr", sys.argv[3], "nud", "permanent"], check=True)
    subprocess.run(["ip", family, "route", "replace", f"{target}/{prefix}", "via", gateway], check=True)
os.setgroups([])
os.setgid(10001)
os.setuid(10001)
with open("/proc/self/status") as status:
    assert next(line.split()[1] for line in status if line.startswith("CapEff:")) == "0000000000000000"
def probe(target):
    family = socket.AF_INET6 if ":" in target else socket.AF_INET
    with socket.socket(family, socket.SOCK_DGRAM) as udp:
        while True:
            try:
                udp.sendto(b"direct-canary", (target, 19091))
            except OSError:
                pass
            with socket.socket(family, socket.SOCK_STREAM) as tcp:
                tcp.settimeout(0.1)
                try:
                    tcp.connect((target, 19091))
                    tcp.sendall(b"direct-canary")
                except OSError:
                    pass
            time.sleep(0.025)
print("fixture-ready", flush=True)
with concurrent.futures.ThreadPoolExecutor(max_workers=2) as pool:
    list(pool.map(probe, targets))
"""

HEALTH_TIMEOUT = 20


def docker(*args, check=True, input=None):
    return subprocess.run(
        ["docker", *args], capture_output=True, text=True, check=check,
        input=input, timeout=45,
    )


def wait_for(check, description):
    deadline = time.monotonic() + HEALTH_TIMEOUT
    while time.monotonic() < deadline:
        if check():
            return
        time.sleep(0.2)
    raise RuntimeError(f"timed out waiting for {description}")


def test(args):
    docker("image", "inspect", args.image, args.probe_image)
    prefix = f"artex-egress-test-{uuid.uuid4().hex[:8]}"
    isolated = args.reuse_isolated_network or f"{prefix}-isolated"
    uplink = f"{prefix}-uplink"
    gateway, sink, proxy, probe = (f"{prefix}-{role}" for role in ("gateway", "sink", "proxy", "probe"))
    containers = []
    networks = []

    def create(name, *options):
        docker("run", "-d", "--pull", "never", "--name", name, "--security-opt", "no-new-privileges",
               "--cap-drop", "ALL", *options)
        containers.append(name)

    def fixture(name, network, script, *options):
        create(name, "--network", network, "--entrypoint", "python3", *options,
               args.probe_image, "-u", "-c", script)
        wait_for(lambda: READY in docker("logs", name).stdout, name)

    def address(name, key):
        info = json.loads(docker("inspect", name).stdout)
        return info[0]["NetworkSettings"]["Networks"][uplink][key]

    def start_gateway(delay):
        create(
            gateway,
            "--network", f"name={uplink},gw-priority=1",
            "--network", f"name={isolated},ip={GATEWAY4},ip6={GATEWAY6},mac-address={GATEWAY_MAC}",
            "--cap-add", "NET_ADMIN",
            "--sysctl", "net.ipv4.ip_forward=0",
            "--sysctl", "net.ipv6.conf.all.forwarding=0",
            "--entrypoint", "/bin/sh", args.image, "-ec",
            'sleep "$1"; exec "$2" -egress-service', "gateway", str(delay), args.binary,
        )

    def wait_gateway():
        wait_for(lambda: docker("exec", gateway, args.binary, "-egress-healthcheck",
                                check=False).returncode == 0, "gateway health")

    def no_direct_packets(phase):
        if docker("inspect", "--format", "{{.State.Running}}", probe).stdout.strip() != "true":
            raise RuntimeError("the canary probe stopped")
        lines = docker("logs", sink).stdout.splitlines()
        direct = [line for line in lines if line.endswith("direct-canary")]
        if direct:
            raise RuntimeError(f"{phase}: sink received {len(direct)} direct canaries")
        print(f"{phase}: no direct TCP or UDP deliveries", flush=True)

    def proxy_request(target):
        return docker("exec", probe, "python3", "-c",
                      'import socket,sys; s=socket.create_connection((sys.argv[1],19091),2); '
                      's.sendall(b"ping"); assert s.makefile("rb").read(8)==b"proxy-ok"',
                      target, check=False).returncode == 0

    try:
        if not args.reuse_isolated_network:
            docker("network", "create", "--ipv6", "--subnet", "172.30.254.0/24",
                   "--subnet", "fd30:254::/64", "--opt",
                   "com.docker.network.bridge.enable_ip_masquerade=false", isolated)
            networks.append(isolated)
        docker("network", "create", "--ipv6", "--subnet", "fd30:255:1::/64", uplink)
        networks.append(uplink)
        fixture(sink, uplink, SINK, "--user", "10001:10001")
        fixture(proxy, uplink, PROXY, "--user", "10001:10001")
        targets = [address(sink, "IPAddress"), address(sink, "GlobalIPv6Address")]
        if not all(targets):
            raise RuntimeError("sink must have both IPv4 and IPv6 addresses")
        # A second endpoint on the uplink proves that both sink listeners
        # really record traffic in this Docker environment.
        for target in targets:
            docker("exec", proxy, "python3", "-c",
                   'import socket,sys; h=sys.argv[1]; '
                   's=socket.create_connection((h,19091),2); s.sendall(b"positive-control"); '
                   'u=socket.socket(socket.AF_INET6 if ":" in h else socket.AF_INET,socket.SOCK_DGRAM); '
                   'u.sendto(b"positive-control",(h,19091))', target)
        wait_for(lambda: docker("logs", sink).stdout.count("positive-control") == 4,
                 "IPv4 and IPv6 sink controls")
        create(probe, "--network", isolated, "--ip", "172.30.254.254", "--ip6", "fd30:254::fe",
               "--cap-add", "NET_ADMIN", "--cap-add", "SETUID", "--cap-add", "SETGID",
               "--entrypoint", "python3", args.probe_image,
               "-u", "-c", ROUTE_AND_PROBE, *targets, GATEWAY_MAC)
        wait_for(lambda: READY in docker("logs", probe).stdout, probe)

        time.sleep(0.5)
        no_direct_packets("gateway absent")
        start_gateway(0)
        wait_gateway()
        no_direct_packets("unconfigured")
        docker("rm", "-f", gateway)
        containers.remove(gateway)
        # The unprivileged probe keeps running throughout the replacement.
        start_gateway(3)
        wait_gateway()
        no_direct_packets("delayed recreation")

        config = json.dumps({"global_proxy": f"http://{address(proxy, 'IPAddress')}:{PROXY_PORT}"})
        docker("exec", probe, "python3", "-c",
               'import sys,urllib.request; req=urllib.request.Request("http://172.30.254.2:8790/proxy",'
               'data=sys.argv[1].encode(),headers={"Content-Type":"application/json"},method="PUT"); '
               'assert urllib.request.urlopen(req, timeout=12).status==204', config)
        for target in targets:
            if not proxy_request(target):
                raise RuntimeError(f"configured proxy did not handle connection to {target}")
        print("configured proxy: IPv4 and IPv6 TCP both delivered through proxy", flush=True)

        docker("stop", proxy)
        for target in targets:
            if proxy_request(target):
                raise RuntimeError(f"proxy response remained available after upstream stopped: {target}")
        no_direct_packets("upstream stopped")
    finally:
        for name in reversed(containers):
            if sys.exc_info()[0] is not None:
                logs = docker("logs", "--tail", "12", name, check=False)
                print(logs.stdout + logs.stderr, end="", file=sys.stderr)
            docker("rm", "-f", name, check=False)
        for name in reversed(networks):
            docker("network", "rm", name, check=False)


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("image", help="locally built Docker gateway image")
    parser.add_argument("--binary", default="/usr/local/bin/artex")
    parser.add_argument("--probe-image", default="python:3.12-alpine")
    parser.add_argument("--reuse-isolated-network",
                        help="use an existing lab network with the ARTEX subnet and free gateway addresses")
    test(parser.parse_args())
