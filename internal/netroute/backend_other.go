//go:build !linux

package netroute

import (
	"os/exec"
	"syscall"
)

func backendSocketControl(_, _ string, _ syscall.RawConn) error { return nil }
func LockdownBackend() error                                    { return nil }
func setParentDeathSignal(_ *exec.Cmd)                          {}
