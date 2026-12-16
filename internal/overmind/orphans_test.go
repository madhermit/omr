package overmind

import "testing"

func TestFindOrphans(t *testing.T) {
	ps := []byte(`
    1     0 /sbin/init
   50     1 systemd --user
  100    50 tmux -C -L overmind-current-AAA new -n api -s current
  101   100 sh /tmp/overmind-current-AAA/api
  102   101 puma 7.2.1 (tcp://[::1]:9000) [api]
  200     1 tmux -C -L overmind-current-BBB new -n web -s current
  201   200 node nuxt dev
  298     9 overmind start
  299   298 tmux -C -L overmind-current-CCC new -n api -s current
  300     1 tmux -C -L overmind-current-CCC new -n api -s current
  301   300 puma [api]
  400     1 tmux new -s mine
`)
	cwds := map[int]string{
		100: "/code/app/feature-x", // orphan of this project, under a subreaper
		200: "/code/other/main",    // orphan of another project
		299: "/code/app/main",      // client of a live overmind
		300: "/code/app/main",      // server of that live overmind
		400: "/code/app/main",      // a plain tmux server
	}
	orphans := findOrphans("/code/app", parsePS(ps), func(pid int) string { return cwds[pid] })

	if len(orphans) != 1 {
		t.Fatalf("got %d orphans, want 1: %+v", len(orphans), orphans)
	}
	o := orphans[0]
	if o.Socket != "overmind-current-AAA" || o.PID != 100 || len(o.Procs) != 2 || o.Procs[1].PID != 102 {
		t.Fatalf("unexpected orphan: %+v", o)
	}
	if got := o.KillCommand(); got != "tmux -L overmind-current-AAA kill-server" {
		t.Fatalf("KillCommand = %q", got)
	}
}

func TestUnder(t *testing.T) {
	for dir, want := range map[string]bool{
		"/code/app":                true,
		"/code/app/main":           true,
		"/code/app/main (deleted)": true,
		"/code/application":        false,
		"":                         false,
	} {
		if got := under(dir, "/code/app"); got != want {
			t.Errorf("under(%q) = %v, want %v", dir, got, want)
		}
	}
}
