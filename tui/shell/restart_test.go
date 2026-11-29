package shell

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
)

func TestShellRestartDelay(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		quickExits int
		want       time.Duration
		again      bool
	}{
		{0, 0, true},
		{1, 0, true},
		{2, time.Second, true},
		{3, 2 * time.Second, true},
		{4, 4 * time.Second, true},
		{5, 0, false},
		{9, 0, false},
	} {
		got, again := shellRestartDelay(tc.quickExits, time.Second)
		if got != tc.want || again != tc.again {
			t.Errorf("shellRestartDelay(%d) = %s, %v; want %s, %v", tc.quickExits, got, again, tc.want, tc.again)
		}
	}
}

// termLoop runs a terminal the way a Bubble Tea program does: each
// command in its own goroutine, each message back through Lifecycle and
// Update on the test goroutine. It keeps the events it saw.
type termLoop struct {
	t     *testing.T
	term  *Terminal
	msgs  chan tea.Msg
	done  chan struct{}
	exits []Exit
	dones []Done
}

func newTermLoop(t *testing.T, cfg Config) *termLoop {
	t.Helper()
	l := &termLoop{t: t, term: New(t.Context(), cfg), msgs: make(chan tea.Msg), done: make(chan struct{})}
	t.Cleanup(func() {
		close(l.done)
		_ = l.term.Close()
	})
	return l
}

func (l *termLoop) run(cmd tea.Cmd) {
	if cmd == nil {
		return
	}
	go func() {
		msg := cmd()
		select {
		case l.msgs <- msg:
		case <-l.done:
		}
	}()
}

// until handles messages until cond holds, and fails after timeout.
func (l *termLoop) until(timeout time.Duration, what string, cond func() bool) {
	l.t.Helper()
	deadline := time.After(timeout)
	for !cond() {
		select {
		case msg := <-l.msgs:
			l.handle(msg)
		case <-deadline:
			l.t.Fatalf("after %s: %s did not happen (exits %+v, dones %+v); screen:\n%s", timeout, what, l.exits, l.dones, l.shown())
		}
	}
}

// during handles messages for d.
func (l *termLoop) during(d time.Duration) {
	end := time.After(d)
	for {
		select {
		case msg := <-l.msgs:
			l.handle(msg)
		case <-end:
			return
		}
	}
}

func (l *termLoop) handle(msg tea.Msg) {
	switch msg := msg.(type) {
	case nil:
	case tea.BatchMsg:
		for _, c := range msg {
			l.run(c)
		}
	default:
		cmd, ev, ok := l.term.Lifecycle(msg)
		if !ok {
			cmd = l.term.Update(msg)
		}
		if ev.Exit != nil {
			l.exits = append(l.exits, *ev.Exit)
		}
		if ev.Done != nil {
			l.dones = append(l.dones, *ev.Done)
		}
		l.run(cmd)
	}
}

// screen is the emulator's whole screen, whatever the terminal shows.
func (l *termLoop) screen() string {
	s, _ := l.term.terminalView()
	return s
}

// shown is the screen without blank lines, for a failure message.
func (l *termLoop) shown() string {
	var lines []string
	for line := range strings.SplitSeq(l.screen(), "\n") {
		if line = strings.TrimRight(line, " "); line != "" {
			lines = append(lines, line)
		}
	}
	return strings.Join(lines, "\n")
}

// shellScript writes an executable shell for the terminal to start and
// returns its path; body runs in /bin/sh with $dir set to the script's
// directory.
func shellScript(t *testing.T, body string) (path, dir string) {
	t.Helper()
	dir = t.TempDir()
	path = filepath.Join(dir, "shell")
	// #nosec G306 -- the test shell must be executable.
	if err := os.WriteFile(path, []byte("#!/bin/sh\ndir="+dir+"\n"+body), 0o700); err != nil {
		t.Fatal(err)
	}
	return path, dir
}

func countStarts(t *testing.T, dir string) int {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(dir, "starts"))
	if err != nil {
		return 0
	}
	return strings.Count(string(b), "\n")
}

// When the shell exits, the terminal starts a new one and reports the end
// (kc's #375). In kc, the exit used to quit the program.
func TestShellExitStartsANewShell(t *testing.T) {
	shell, dir := shellScript(t, `echo x >> "$dir/starts"
n=$(wc -l < "$dir/starts" | tr -d ' ')
echo "kc-shell-$n"
read line
exit 0
`)
	t.Setenv("SHELL", shell)
	l := newTermLoop(t, Config{})
	l.term.shell.quickExit = 50 * time.Millisecond
	l.run(l.term.Init())
	l.until(10*time.Second, "the first shell shows its line", func() bool { return strings.Contains(l.screen(), "kc-shell-1") })
	time.Sleep(100 * time.Millisecond) // past quickExit: a normal exit

	// The shell's read returns and the shell exits, as with exit or C-d.
	if err := l.term.terminal.GetEmulator().SendKey("\r"); err != nil {
		t.Fatal(err)
	}
	l.until(10*time.Second, "a second shell shows its line", func() bool { return strings.Contains(l.screen(), "kc-shell-2") })
	if want := (Exit{Command: shell}); len(l.exits) != 1 || l.exits[0] != want {
		t.Fatalf("exits %+v, want one normal exit %+v", l.exits, want)
	}
	if got := countStarts(t, dir); got != 2 {
		t.Fatalf("%d shells started, want 2", got)
	}
	if l.term.Down() {
		t.Fatal("the terminal reports its shell down while one runs")
	}
	// The new shell takes keys.
	if err := l.term.terminal.GetEmulator().SendKey("\r"); err != nil {
		t.Fatal(err)
	}
	l.until(10*time.Second, "a third shell", func() bool { return strings.Contains(l.screen(), "kc-shell-3") })
}

// A shell that exits at once does not spin: the terminal waits longer
// before each new one and stops after shellMaxQuickExits, and the shell
// line says why. StartNow gives the shell one more try.
func TestShellExitingAtOnceDoesNotSpin(t *testing.T) {
	shell, dir := shellScript(t, `echo x >> "$dir/starts"
exit 3
`)
	t.Setenv("SHELL", shell)
	status := func(e *Exit) string {
		if e == nil {
			return "starting"
		}
		return fmt.Sprintf("The shell %s exited at once (%s), %d times in a row; no new shell until a key starts one.", e.Command, e.Status, e.QuickExits)
	}
	l := newTermLoop(t, Config{Status: status})
	l.term.shell.backoff = 100 * time.Millisecond
	start := time.Now()
	l.run(l.term.Init())
	l.until(10*time.Second, "the terminal stops starting the shell", func() bool { return l.term.shell.stopped })
	took := time.Since(start)
	// 0 + 0 + 100ms + 200ms + 400ms of delays before the fifth exit.
	if took < 700*time.Millisecond {
		t.Fatalf("the terminal started %d shells in %s; it did not wait between them", countStarts(t, dir), took)
	}
	l.during(time.Second)
	if got := countStarts(t, dir); got != shellMaxQuickExits {
		t.Fatalf("%d shells started, want %d and then none", got, shellMaxQuickExits)
	}
	if !l.term.Down() {
		t.Fatal("the terminal does not report its shell down")
	}
	var delays []time.Duration
	for i, e := range l.exits {
		if !e.Quick || e.QuickExits != i+1 || e.Status != "exit status 3" || e.Command != shell || e.Err != nil {
			t.Fatalf("exit %d: %+v, want quick exit %d with exit status 3", i, e, i+1)
		}
		delays = append(delays, e.Delay)
	}
	if want := []time.Duration{0, 100 * time.Millisecond, 200 * time.Millisecond, 400 * time.Millisecond, 0}; fmt.Sprint(delays) != fmt.Sprint(want) {
		t.Fatalf("delays %v, want %v", delays, want)
	}
	if last := l.exits[len(l.exits)-1]; !last.Stopped || l.exits[len(l.exits)-2].Stopped {
		t.Fatalf("exits %+v, want only the last one stopped", l.exits)
	}
	// The shell line shows the program's status, cut to the terminal's
	// width.
	l.term.Update(tea.WindowSizeMsg{Width: 60, Height: 10})
	line := l.term.View().Content
	want := status(&l.exits[len(l.exits)-1])
	if strings.Contains(line, "\n") || lipgloss.Width(line) != 60 || !strings.HasPrefix(want, strings.TrimSuffix(line, "…")) || !strings.HasSuffix(line, "…") {
		t.Fatalf("shell line %q, want %q cut to 60 columns", line, want)
	}

	// StartNow starts it again, for one try: one more quick exit stops it.
	l.run(l.term.StartNow())
	if l.term.Down() {
		t.Fatal("StartNow did not start a shell")
	}
	l.until(10*time.Second, "the shell stops again", func() bool { return len(l.exits) == shellMaxQuickExits+1 })
	if last := l.exits[len(l.exits)-1]; !last.Stopped || last.QuickExits != shellMaxQuickExits {
		t.Fatalf("exit %+v after StartNow, want stopped again", last)
	}
}

// drain runs cmd and the commands of its batches, and returns their
// messages.
func drain(cmd tea.Cmd) []tea.Msg {
	if cmd == nil {
		return nil
	}
	switch msg := cmd().(type) {
	case nil:
		return nil
	case tea.BatchMsg:
		var out []tea.Msg
		for _, c := range msg {
			out = append(out, drain(c)...)
		}
		return out
	default:
		return []tea.Msg{msg}
	}
}

// The end of a shell reports how it ended and starts the next one; a
// message about an earlier shell changes nothing.
func TestShellExitReport(t *testing.T) {
	shell, _ := shellScript(t, "read line\n")
	t.Setenv("SHELL", shell)
	term := New(t.Context(), Config{})
	t.Cleanup(func() { _ = term.Close() })
	term.Init()
	gen := term.shell.gen
	term.shell.started = time.Now().Add(-time.Minute)

	if cmd, ev, ok := term.Lifecycle(shellExitedMsg{gen: gen - 1}); !ok || cmd != nil || ev.Exit != nil {
		t.Fatalf("a message about an earlier shell: ok %v, cmd %v, event %+v", ok, cmd != nil, ev)
	}
	cmd, ev, ok := term.Lifecycle(shellExitedMsg{gen: gen, status: "exit status 1"})
	if want := (Exit{Command: shell, Status: "exit status 1"}); !ok || ev.Exit == nil || *ev.Exit != want {
		t.Fatalf("event %+v, want %+v", ev, want)
	}
	if term.shell.gen != gen+1 || term.Down() {
		t.Fatalf("no new shell: start %d, down %v", term.shell.gen, term.Down())
	}
	// Closed, the new shell's commands return at once instead of waiting
	// for its output and its end, and report nothing about the shell.
	_ = term.Close()
	for _, msg := range drain(cmd) {
		switch msg.(type) {
		case shellExitedMsg, shellJobMsg:
			t.Fatalf("a closed terminal reported %T %+v", msg, msg)
		}
	}
}

// A new terminal shows the panels, has no typed text and no shell down,
// and takes its size from a resize.
func TestNewTerminal(t *testing.T) {
	term := New(t.Context(), Config{})
	if !term.showPanels || term.HasInput() || term.Down() {
		t.Fatalf("new terminal: panels %v, input %v, down %v", term.showPanels, term.HasInput(), term.Down())
	}
	if _, ok := term.Running(); ok {
		t.Fatal("a new terminal runs a command")
	}
	term.Update(tea.WindowSizeMsg{Width: 100, Height: 50})
	if term.width != 100 || term.height != 50 {
		t.Fatalf("size %dx%d after a resize to 100x50", term.width, term.height)
	}
	if got := term.View().Content; got != "" {
		t.Fatalf("shell line %q without a status text, want none", got)
	}
}
