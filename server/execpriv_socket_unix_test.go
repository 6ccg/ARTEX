//go:build unix

package server

import (
	"net"
	"os"
	"path/filepath"
	"testing"
)

func TestShareWithExecGroupSkipsUnixSockets(t *testing.T) {
	// Keep the path short enough for AF_UNIX sun_path limits.
	dir, err := os.MkdirTemp("", "artex-sock-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(dir) })

	regular := filepath.Join(dir, "file")
	if err := os.WriteFile(regular, []byte("ok"), 0o600); err != nil {
		t.Fatal(err)
	}

	live := filepath.Join(dir, "live.sock")
	ln, err := net.ListenUnix("unix", &net.UnixAddr{Name: live, Net: "unix"})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = ln.Close() })

	stale := filepath.Join(dir, "stale.sock")
	staleLn, err := net.ListenUnix("unix", &net.UnixAddr{Name: stale, Net: "unix"})
	if err != nil {
		t.Fatal(err)
	}
	staleLn.SetUnlinkOnClose(false)
	_ = staleLn.Close()

	for _, sock := range []string{live, stale} {
		if err := os.Chmod(sock, 0o600); err != nil {
			t.Fatal(err)
		}
	}

	gid := os.Getegid()
	if os.Geteuid() == 0 {
		gid = DefaultExecGID
	}
	if err := shareWithExecGroup(stale, gid); err != nil {
		t.Fatalf("direct socket: %v", err)
	}
	if err := shareWithExecGroup(dir, gid); err != nil {
		t.Fatalf("directory with sockets: %v", err)
	}

	for _, sock := range []string{live, stale} {
		fi, err := os.Lstat(sock)
		if err != nil {
			t.Fatal(err)
		}
		if fi.Mode().Perm() != 0o600 {
			t.Fatalf("socket %s mode changed to %04o", filepath.Base(sock), fi.Mode().Perm())
		}
	}
	fi, err := os.Stat(regular)
	if err != nil {
		t.Fatal(err)
	}
	if fi.Mode().Perm() != 0o660 {
		t.Fatalf("regular file mode = %04o, want 0660", fi.Mode().Perm())
	}
}
