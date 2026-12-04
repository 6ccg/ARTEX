//go:build linux

package netroute

import (
	"fmt"
	"os"
	"os/exec"
	"syscall"
	"unsafe"

	"golang.org/x/sys/unix"
)

const backendMark = 0x8792

func backendSocketControl(_, _ string, raw syscall.RawConn) error {
	var sockErr error
	if err := raw.Control(func(fd uintptr) {
		sockErr = unix.SetsockoptInt(int(fd), unix.SOL_SOCKET, unix.SO_MARK, backendMark)
	}); err != nil {
		return err
	}
	return sockErr
}

// LockdownBackend keeps CAP_NET_RAW effective only in this Go process so it
// can mark control sockets. Dropping bounding, inheritable and ambient sets on
// all runtime threads ensures child processes never inherit CAP_NET_RAW.
func LockdownBackend() error {
	if os.Getenv("ARTEX_EGRESS_URL") == "" {
		return nil
	}
	all := func(trap, a, b, c uintptr) error {
		if _, _, errno := syscall.AllThreadsSyscall(trap, a, b, c); errno != 0 {
			return errno
		}
		return nil
	}
	for _, cap := range []uintptr{unix.CAP_NET_RAW, unix.CAP_SETPCAP} {
		if err := all(unix.SYS_PRCTL, unix.PR_CAPBSET_DROP, cap, 0); err != nil {
			return fmt.Errorf("drop child network capabilities: %w", err)
		}
	}
	if err := all(unix.SYS_PRCTL, unix.PR_CAP_AMBIENT, unix.PR_CAP_AMBIENT_CLEAR_ALL, 0); err != nil {
		return fmt.Errorf("clear ambient capabilities: %w", err)
	}
	header := unix.CapUserHeader{Version: unix.LINUX_CAPABILITY_VERSION_3}
	var data [2]unix.CapUserData
	if err := unix.Capget(&header, &data[0]); err != nil {
		return fmt.Errorf("read backend capabilities: %w", err)
	}
	if data[0].Permitted&(1<<unix.CAP_NET_RAW) == 0 {
		return fmt.Errorf("backend control sockets require CAP_NET_RAW")
	}
	keep := uint32(1<<unix.CAP_NET_RAW | 1<<unix.CAP_SETUID | 1<<unix.CAP_SETGID | 1<<unix.CAP_CHOWN |
		1<<unix.CAP_DAC_OVERRIDE | 1<<unix.CAP_FOWNER | 1<<unix.CAP_FSETID | 1<<unix.CAP_KILL)
	data[0] = unix.CapUserData{Effective: data[0].Permitted & keep, Permitted: data[0].Permitted & keep}
	data[1] = unix.CapUserData{}
	if err := all(unix.SYS_CAPSET, uintptr(unsafe.Pointer(&header)), uintptr(unsafe.Pointer(&data[0])), 0); err != nil {
		return fmt.Errorf("restrict backend capabilities: %w", err)
	}
	if err := all(unix.SYS_PRCTL, unix.PR_SET_DUMPABLE, 0, 0); err != nil {
		return fmt.Errorf("protect backend control sockets: %w", err)
	}
	return nil
}

func setParentDeathSignal(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{Pdeathsig: syscall.SIGTERM}
}
