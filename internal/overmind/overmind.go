package overmind

import (
	"errors"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
)

// socketName is overmind's default control socket, relative to its working directory.
const socketName = ".overmind.sock"

// ClearStaleSocket removes the control socket that an overmind killed without a clean
// shutdown leaves behind. Overmind refuses to start while the file exists ("it looks like
// Overmind is already running"). The file is removed only when a connection to it is
// refused, so a live overmind is never touched. Reports whether it removed the file.
func ClearStaleSocket(dir string) (bool, error) {
	path := filepath.Join(dir, socketName)
	if _, err := os.Lstat(path); err != nil {
		return false, nil
	}
	conn, err := net.Dial("unix", path)
	if err == nil {
		conn.Close()
		return false, nil
	}
	if !errors.Is(err, syscall.ECONNREFUSED) {
		return false, nil
	}
	if err := os.Remove(path); err != nil {
		return false, fmt.Errorf("removing stale overmind socket: %w", err)
	}
	return true, nil
}

// IsRunning checks if overmind is currently running in the given directory
func IsRunning(dir string) bool {
	cmd := exec.Command("overmind", "status")
	cmd.Dir = dir
	return cmd.Run() == nil
}

// Restart restarts the specified overmind processes in the given directory
func Restart(dir string, procs ...string) error {
	if len(procs) == 0 {
		return fmt.Errorf("no processes specified")
	}

	args := append([]string{"restart"}, procs...)
	cmd := exec.Command("overmind", args...)
	cmd.Dir = dir
	output, err := cmd.CombinedOutput()
	if err != nil {
		if len(output) > 0 {
			return fmt.Errorf("restarting processes: %s", strings.TrimSpace(string(output)))
		}
		return fmt.Errorf("restarting processes: %w", err)
	}
	return nil
}
