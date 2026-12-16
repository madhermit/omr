package overmind

import (
	"bufio"
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
)

// Orphan is the tmux server of an overmind that died without a clean shutdown. The server
// keeps the overmind processes alive, so they hold their ports and the next start fails.
type Orphan struct {
	Socket string // tmux -L name; `tmux -L <Socket> kill-server` stops the server and its processes
	PID    int
	Procs  []Proc // descendants of the tmux server
}

type Proc struct {
	PID     int
	Command string
}

// KillCommand is the shell command that stops the orphan and all its processes.
func (o Orphan) KillCommand() string {
	return "tmux -L " + o.Socket + " kill-server"
}

// FindOrphans returns the overmind tmux sessions that were started from root or from a folder under
// it and that no live overmind owns.
func FindOrphans(root string) ([]Orphan, error) {
	out, err := exec.Command("ps", "-axo", "pid=,ppid=,command=").Output()
	if err != nil {
		return nil, fmt.Errorf("listing processes: %w", err)
	}
	return findOrphans(root, parsePS(out), processCwd), nil
}

func findOrphans(root string, procs []psRow, cwd func(int) string) []Orphan {
	if resolved, err := filepath.EvalSymlinks(root); err == nil {
		root = resolved
	}
	byPID := map[int]psRow{}
	children := map[int][]psRow{}
	for _, p := range procs {
		byPID[p.pid] = p
		children[p.ppid] = append(children[p.ppid], p)
	}

	// A live overmind is the parent of a tmux client on its socket. When overmind dies, the
	// client and the server move to init or to a subreaper, so no tmux of the socket has an overmind parent.
	live := map[string]bool{}
	sessions := map[string][]psRow{}
	var order []string
	for _, p := range procs {
		socket := overmindSocket(p.command)
		if socket == "" {
			continue
		}
		if parent, ok := byPID[p.ppid]; ok && isOvermind(parent.command) {
			live[socket] = true
		}
		if _, seen := sessions[socket]; !seen {
			order = append(order, socket)
		}
		sessions[socket] = append(sessions[socket], p)
	}

	var orphans []Orphan
	for _, socket := range order {
		tmuxes := sessions[socket]
		if live[socket] || !under(cwd(tmuxes[0].pid), root) {
			continue
		}
		o := Orphan{Socket: socket, PID: tmuxes[0].pid}
		var queue []psRow
		for _, t := range tmuxes {
			queue = append(queue, children[t.pid]...)
		}
		for len(queue) > 0 {
			c := queue[0]
			queue = append(queue[1:], children[c.pid]...)
			o.Procs = append(o.Procs, Proc{PID: c.pid, Command: c.command})
		}
		orphans = append(orphans, o)
	}
	return orphans
}

func isOvermind(command string) bool {
	f := strings.Fields(command)
	return len(f) > 0 && filepath.Base(f[0]) == "overmind"
}

type psRow struct {
	pid, ppid int
	command   string
}

func parsePS(out []byte) []psRow {
	var rows []psRow
	sc := bufio.NewScanner(bytes.NewReader(out))
	sc.Buffer(make([]byte, 0, 64*1024), 1024*1024)
	for sc.Scan() {
		f := strings.Fields(sc.Text())
		if len(f) < 3 {
			continue
		}
		pid, err1 := strconv.Atoi(f[0])
		ppid, err2 := strconv.Atoi(f[1])
		if err1 != nil || err2 != nil {
			continue
		}
		rows = append(rows, psRow{pid: pid, ppid: ppid, command: strings.Join(f[2:], " ")})
	}
	return rows
}

// overmindSocket returns the -L name of a tmux command that overmind started, or "".
func overmindSocket(command string) string {
	f := strings.Fields(command)
	if len(f) == 0 || filepath.Base(f[0]) != "tmux" {
		return ""
	}
	for i := 1; i+1 < len(f); i++ {
		if f[i] == "-L" && strings.HasPrefix(f[i+1], "overmind-") {
			return f[i+1]
		}
	}
	return ""
}

func under(dir, root string) bool {
	if dir == "" {
		return false
	}
	dir = filepath.Clean(strings.TrimSuffix(dir, " (deleted)"))
	return dir == root || strings.HasPrefix(dir, root+string(filepath.Separator))
}

// processCwd returns the working directory of pid, or "" when it cannot be read.
func processCwd(pid int) string {
	if runtime.GOOS == "linux" {
		dir, _ := os.Readlink(fmt.Sprintf("/proc/%d/cwd", pid))
		return dir
	}
	out, err := exec.Command("lsof", "-a", "-p", strconv.Itoa(pid), "-d", "cwd", "-Fn").Output()
	if err != nil {
		return ""
	}
	for _, line := range strings.Split(string(out), "\n") {
		if strings.HasPrefix(line, "n") {
			return line[1:]
		}
	}
	return ""
}

// ReportOrphans finds the orphans of root and passes each line of the report to warn.
func ReportOrphans(root string, warn func(string)) {
	orphans, err := FindOrphans(root)
	if err != nil {
		warn(err.Error())
		return
	}
	for _, line := range orphanReport(orphans) {
		warn(line)
	}
}

func orphanReport(orphans []Orphan) []string {
	var lines []string
	for _, o := range orphans {
		lines = append(lines, fmt.Sprintf("An overmind that did not exit cleanly left processes running (tmux pid %d). They can hold the dev ports:", o.PID))
		for _, p := range o.Procs {
			lines = append(lines, fmt.Sprintf("    %d  %s", p.PID, p.Command))
		}
		lines = append(lines, "  Stop them with: "+o.KillCommand())
	}
	return lines
}
