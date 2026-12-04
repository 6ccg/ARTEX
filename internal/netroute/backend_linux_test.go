//go:build linux

package netroute

import (
	"net"
	"os"
	"os/exec"
	"testing"

	"golang.org/x/sys/unix"
)

func TestBackendCapabilityIsolation(t *testing.T) {
	switch os.Getenv("ARTEX_TEST_CAPABILITY_ROLE") {
	case "":
		header := unix.CapUserHeader{Version: unix.LINUX_CAPABILITY_VERSION_3}
		var caps [2]unix.CapUserData
		want := uint32(1<<unix.CAP_SETPCAP | 1<<unix.CAP_NET_RAW)
		if err := unix.Capget(&header, &caps[0]); err != nil || caps[0].Effective&want != want {
			t.Skip("requires NET_RAW and SETPCAP")
		}
		cmd := exec.Command(os.Args[0], "-test.run=^TestBackendCapabilityIsolation$")
		cmd.Env = append(os.Environ(), "ARTEX_EGRESS_URL=http://172.30.254.2:8790", "ARTEX_TEST_CAPABILITY_ROLE=backend")
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("backend lockdown failed: %v\n%s", err, out)
		}
	case "backend":
		if err := LockdownBackend(); err != nil {
			t.Fatal(err)
		}
		if err := probeBackendMark(); err != nil {
			t.Fatalf("backend lost socket mark capability: %v", err)
		}
		cmd := exec.Command(os.Args[0], "-test.run=^TestBackendCapabilityIsolation$")
		cmd.Env = append(os.Environ(), "ARTEX_TEST_CAPABILITY_ROLE=child")
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("child isolation check failed: %v\n%s", err, out)
		}
	case "child":
		if err := probeBackendMark(); err == nil {
			t.Fatal("child process inherited backend socket mark capability")
		}
	}
}

func probeBackendMark() error {
	pc, err := net.ListenPacket("udp", "127.0.0.1:0")
	if err != nil {
		return err
	}
	defer pc.Close()
	raw, err := pc.(*net.UDPConn).SyscallConn()
	if err != nil {
		return err
	}
	return backendSocketControl("", "", raw)
}
