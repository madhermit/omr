package overmind

import (
	"net"
	"os"
	"path/filepath"
	"testing"
)

func TestClearStaleSocket(t *testing.T) {
	t.Run("no socket", func(t *testing.T) {
		removed, err := ClearStaleSocket(t.TempDir())
		if removed || err != nil {
			t.Fatalf("got %v, %v; want false, nil", removed, err)
		}
	})

	t.Run("live socket is kept", func(t *testing.T) {
		dir := t.TempDir()
		ln, err := net.Listen("unix", filepath.Join(dir, socketName))
		if err != nil {
			t.Fatal(err)
		}
		defer ln.Close()
		removed, err := ClearStaleSocket(dir)
		if removed || err != nil {
			t.Fatalf("got %v, %v; want false, nil", removed, err)
		}
		if _, err := os.Stat(filepath.Join(dir, socketName)); err != nil {
			t.Fatalf("live socket was removed: %v", err)
		}
	})

	t.Run("stale socket is removed", func(t *testing.T) {
		dir := t.TempDir()
		ln, err := net.Listen("unix", filepath.Join(dir, socketName))
		if err != nil {
			t.Fatal(err)
		}
		// Keep the file but stop listening, like an overmind killed without cleanup.
		ln.(*net.UnixListener).SetUnlinkOnClose(false)
		ln.Close()
		removed, err := ClearStaleSocket(dir)
		if !removed || err != nil {
			t.Fatalf("got %v, %v; want true, nil", removed, err)
		}
		if _, err := os.Lstat(filepath.Join(dir, socketName)); !os.IsNotExist(err) {
			t.Fatalf("stale socket still exists: %v", err)
		}
	})
}
