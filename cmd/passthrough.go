package cmd

import (
	"fmt"
	"os"
	"os/exec"
	"syscall"

	"github.com/madhermit/omr/internal/overmind"
	"github.com/spf13/cobra"
)

// Seams for tests: the real values run overmind and replace the omr process.
var (
	overmindRunning  = overmind.IsRunning
	clearStaleSocket = overmind.ClearStaleSocket
	reportOrphans    = overmind.ReportOrphans
	lookPath         = exec.LookPath
	execProcess      = syscall.Exec
)

var startCmd = &cobra.Command{
	Use:   "start [overmind flags...]",
	Short: "Start overmind in the root directory",
	Long: `Start overmind from the root directory, from any folder.

Before the start, omr stops if overmind already runs, removes a stale
.overmind.sock, and warns about processes that an earlier overmind left running.
All arguments go to 'overmind start' unchanged, for example: omr start -l api,web`,
	DisableFlagParsing: true,
	RunE: func(cmd *cobra.Command, args []string) error {
		if err := cfg.ValidateRoot(); err != nil {
			return err
		}
		if err := preflightStart(cfg.Root); err != nil {
			return err
		}
		return execOvermind(cfg.Root, "start", args)
	},
}

var connectCmd = &cobra.Command{
	Use:   "connect [overmind args...]",
	Short: "Connect to an overmind process (overmind connect)",
	Long: `Run 'overmind connect' from the root directory, from any folder.
All arguments go to overmind unchanged.`,
	DisableFlagParsing: true,
	RunE: func(cmd *cobra.Command, args []string) error {
		if err := cfg.ValidateRoot(); err != nil {
			return err
		}
		if !overmindRunning(cfg.Root) {
			return fmt.Errorf("overmind is not running; start it with: omr start")
		}
		return execOvermind(cfg.Root, "connect", args)
	},
}

var killCmd = &cobra.Command{
	Use:   "kill [overmind args...]",
	Short: "Stop overmind and its processes (overmind kill)",
	Long: `Run 'overmind kill' from the root directory, from any folder.
All arguments go to overmind unchanged.`,
	DisableFlagParsing: true,
	RunE: func(cmd *cobra.Command, args []string) error {
		if err := cfg.ValidateRoot(); err != nil {
			return err
		}
		return execOvermind(cfg.Root, "kill", args)
	},
}

func init() {
	rootCmd.AddCommand(startCmd, connectCmd, killCmd)
}

// preflightStart stops a second overmind in root and clears what a crashed one left.
// Orphaned processes only cause a warning: they may not hold the ports overmind needs,
// and the report gives the command that stops them.
func preflightStart(root string) error {
	if overmindRunning(root) {
		return fmt.Errorf("overmind is already running in %s; use 'omr connect' or 'omr kill'", root)
	}
	removed, err := clearStaleSocket(root)
	if err != nil {
		return err
	}
	if removed {
		logln("Removed a stale .overmind.sock left by an overmind that did not exit cleanly.")
	}
	reportOrphans(root, func(line string) { warn("%s", line) })
	return nil
}

// execOvermind replaces omr with `overmind <sub> <args...>` running in root, so overmind
// owns the terminal, the signals and the exit code. It returns only on failure.
func execOvermind(root, sub string, args []string) error {
	bin, err := lookPath("overmind")
	if err != nil {
		return fmt.Errorf("overmind not found in PATH: %w", err)
	}
	if err := os.Chdir(root); err != nil {
		return fmt.Errorf("changing to root directory: %w", err)
	}
	argv := append([]string{"overmind", sub}, args...)
	if err := execProcess(bin, argv, os.Environ()); err != nil {
		return fmt.Errorf("running overmind %s: %w", sub, err)
	}
	return nil
}
