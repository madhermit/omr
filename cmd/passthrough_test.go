package cmd

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

type execCall struct {
	bin  string
	argv []string
	cwd  string
}

// stubOvermind replaces the seams of passthrough.go and returns the recorded exec calls.
func stubOvermind(t *testing.T, running bool) *[]execCall {
	t.Helper()
	oldRunning, oldClear, oldReport, oldLook, oldExec := overmindRunning, clearStaleSocket, reportOrphans, lookPath, execProcess
	wd, _ := os.Getwd()
	t.Cleanup(func() {
		overmindRunning, clearStaleSocket, reportOrphans, lookPath, execProcess = oldRunning, oldClear, oldReport, oldLook, oldExec
		os.Chdir(wd)
		cfgFile = ""
	})

	var calls []execCall
	overmindRunning = func(string) bool { return running }
	clearStaleSocket = func(string) (bool, error) { return false, nil }
	reportOrphans = func(string, func(string)) {}
	lookPath = func(string) (string, error) { return "/bin/overmind", nil }
	execProcess = func(bin string, argv, env []string) error {
		cwd, _ := os.Getwd()
		calls = append(calls, execCall{bin, argv, cwd})
		return nil
	}
	return &calls
}

// newRoot makes a root with a .omr.toml and chdirs into a worktree under it.
func newRoot(t *testing.T) string {
	t.Helper()
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, ".omr.toml"), []byte("[services.web]\ndir = \"current\"\nprocs = [\"web\"]\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	wt := filepath.Join(root, "feature")
	if err := os.Mkdir(wt, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Chdir(wt); err != nil {
		t.Fatal(err)
	}
	return root
}

func run(args ...string) error {
	rootCmd.SetArgs(args)
	return rootCmd.Execute()
}

func TestPassthroughExecsOvermindInRoot(t *testing.T) {
	for _, tc := range []struct {
		args []string
		want []string
	}{
		{[]string{"start", "-l", "api,web"}, []string{"overmind", "start", "-l", "api,web"}},
		{[]string{"start"}, []string{"overmind", "start"}},
		{[]string{"connect", "web"}, []string{"overmind", "connect", "web"}},
		{[]string{"kill", "--help"}, []string{"overmind", "kill", "--help"}},
	} {
		t.Run(strings.Join(tc.args, " "), func(t *testing.T) {
			calls := stubOvermind(t, tc.args[0] == "connect")
			root := newRoot(t)
			if err := run(tc.args...); err != nil {
				t.Fatal(err)
			}
			want := []execCall{{"/bin/overmind", tc.want, root}}
			if !reflect.DeepEqual(*calls, want) {
				t.Fatalf("got %+v, want %+v", *calls, want)
			}
		})
	}
}

func TestStartRefusesWhenOvermindRuns(t *testing.T) {
	calls := stubOvermind(t, true)
	newRoot(t)
	err := run("start")
	if err == nil || !strings.Contains(err.Error(), "already running") {
		t.Fatalf("got %v, want an already running error", err)
	}
	if len(*calls) != 0 {
		t.Fatalf("overmind ran: %+v", *calls)
	}
}

func TestStartStopsWhenStaleSocketCannotBeRemoved(t *testing.T) {
	calls := stubOvermind(t, false)
	newRoot(t)
	clearStaleSocket = func(string) (bool, error) { return false, errors.New("permission denied") }
	if err := run("start"); err == nil {
		t.Fatal("want an error")
	}
	if len(*calls) != 0 {
		t.Fatalf("overmind ran: %+v", *calls)
	}
}

func TestStartWarnsAboutOrphansAndStarts(t *testing.T) {
	calls := stubOvermind(t, false)
	root := newRoot(t)
	var checked []string
	clearStaleSocket = func(dir string) (bool, error) { checked = append(checked, "socket:"+dir); return true, nil }
	reportOrphans = func(dir string, warn func(string)) { checked = append(checked, "orphans:"+dir); warn("orphan") }
	if err := run("start"); err != nil {
		t.Fatal(err)
	}
	if want := []string{"socket:" + root, "orphans:" + root}; !reflect.DeepEqual(checked, want) {
		t.Fatalf("checked %v, want %v", checked, want)
	}
	if len(*calls) != 1 {
		t.Fatalf("got %d exec calls, want 1", len(*calls))
	}
}

func TestConnectNeedsRunningOvermind(t *testing.T) {
	calls := stubOvermind(t, false)
	newRoot(t)
	err := run("connect")
	if err == nil || !strings.Contains(err.Error(), "not running") {
		t.Fatalf("got %v, want a not running error", err)
	}
	if len(*calls) != 0 {
		t.Fatalf("overmind ran: %+v", *calls)
	}
}

func TestRootFlagsDoNotReachOvermind(t *testing.T) {
	calls := stubOvermind(t, true)
	root := newRoot(t)
	t.Cleanup(func() { quiet = false })
	if err := run("-q", "-c", filepath.Join(root, ".omr.toml"), "kill", "-s", "TERM"); err != nil {
		t.Fatal(err)
	}
	if want := []string{"overmind", "kill", "-s", "TERM"}; len(*calls) != 1 || !reflect.DeepEqual((*calls)[0].argv, want) {
		t.Fatalf("got %+v, want argv %v", *calls, want)
	}
}
