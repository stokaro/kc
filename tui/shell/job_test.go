package shell

import (
	"slices"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	bubbleterm "github.com/taigrr/bubbleterm"
)

func TestOSCMarksAcrossReads(t *testing.T) {
	stream := "a\x1b]133;A\x07$ \x1b]0;title\x07\x1b[1mx\x1b[0m\x1b]133;C;cmdline_url=ls%20-l\x1b\\out\x1b]133;D;2\x07" +
		"\x1b]8;;" + strings.Repeat("u", 2*oscMaxBody) + "\x07\x1b]133;D;3\x1b]133;D;4\x07"
	want := []string{"A", "C;cmdline_url=ls%20-l", "D;2", "D;4"}
	// Every split of the stream into two reads finds the same marks.
	for cut := range len(stream) + 1 {
		var s oscMarks
		var got []string
		for _, part := range []string{stream[:cut], stream[cut:]} {
			s.scan([]byte(part), func(_ int, body string) { got = append(got, body) })
		}
		if !slices.Equal(got, want) {
			t.Fatalf("split at %d: marks %q, want %q", cut, got, want)
		}
	}
	// The end index is just past the terminator.
	var s oscMarks
	p := []byte("x\x1b]133;D;0\x07y")
	s.scan(p, func(end int, _ string) {
		if string(p[end:]) != "y" {
			t.Fatalf("end %d leaves %q", end, p[end:])
		}
	})
}

// fakePTYShell drives a shellWatch with a fake pty: fg is the foreground
// process group, now the clock.
type fakePTYShell struct {
	w   *shellWatch
	fg  int
	now time.Time
}

func newFakePTYShell() *fakePTYShell {
	f := &fakePTYShell{fg: 100, now: time.Unix(1000, 0)}
	f.w = newShellWatch(1, func() int { return f.fg }, func(pid int) string {
		if pid == 300 {
			return "sleep 30"
		}
		return ""
	})
	f.w.now = func() time.Time { return f.now }
	f.w.pid = 100
	return f
}

func (f *fakePTYShell) out(s string) { f.w.output([]byte(s)) }

// at polls after d.
func (f *fakePTYShell) at(d time.Duration) {
	f.now = f.now.Add(d)
	f.w.poll()
}

func TestShellWatchWithoutMarks(t *testing.T) {
	f := newFakePTYShell()
	f.w.enter("kubectl get pods -w")
	f.out("\r\n")
	f.fg = 200
	f.at(50 * time.Millisecond)
	if v := f.w.view(); v.running {
		t.Fatalf("running after 50 ms: %+v", v)
	}
	f.out("NAME    READY\r\nweb-0   1/1\r\n")
	f.at(shellRunningDelay)
	if v := f.w.view(); !v.running || v.command != "kubectl get pods -w" {
		t.Fatalf("view %+v, want kubectl get pods -w running", v)
	}
	// A loop gives the terminal back to the shell for a moment between
	// its commands: the command goes on.
	f.fg = 100
	f.at(shellPollBusy)
	f.fg = 201
	f.at(shellPollBusy)
	f.out("web-1   0/1\r\n")
	if v := f.w.view(); !v.running || v.done.seq != 0 {
		t.Fatalf("view %+v after the shell held the terminal for a moment", v)
	}
	// The shell takes the terminal back and prints its prompt.
	f.fg = 100
	f.out("$ ")
	f.at(shellPollBusy)
	f.at(shellEndDelay)
	v := f.w.view()
	if v.running || v.done.seq != 1 || v.done.haveStatus {
		t.Fatalf("view %+v, want the command ended without a status", v)
	}
	if v.done.lastLine != "web-1   0/1" || v.done.command != "kubectl get pods -w" {
		t.Fatalf("done %+v, want the last line web-1 and the command", v.done)
	}
}

// The terminal echoes the typed line before the command starts, but kc may
// read that echo, or its end, only after the command took the terminal.
// The echo is not output of the command: sleep 2 ends with no last line,
// not "sleep 2" or "p 2". A busy machine let CI read it late now and then
// (#472).
func TestShellWatchSkipsTheLateEchoOfTheTypedLine(t *testing.T) {
	for _, tc := range []struct {
		name, typed string
		// early is read before Enter, echo after Enter while the shell
		// still holds the terminal, late once the command took it.
		early, echo, late, want string
	}{
		{name: "no output", typed: "sleep 2", late: "sleep 2\r\n", want: ""},
		{name: "the echo and output in one read", typed: "kubectl get ns", late: "kubectl get ns\r\nNAME\r\ndefault\r\n", want: "default"},
		{name: "a redrawn line with its prompt", typed: "sleep 2", late: "\r\x1b[K$ sleep 2\r\n", want: ""},
		{name: "the end of the echo", typed: "sleep 2", early: "slee", late: "p 2\r\n", want: ""},
		{name: "the end of the echo and output", typed: "kubectl get ns", early: "kubectl get", late: " ns\r\nNAME\r\ndefault\r\n", want: "default"},
		{name: "the echo read in time", typed: "echo hello", echo: "echo hello\r\n", late: "hello\r\n", want: "hello"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newFakePTYShell()
			f.out("$ " + tc.early)
			f.w.enter(tc.typed)
			if tc.echo != "" {
				f.out(tc.echo)
			}
			f.fg = 200
			f.at(shellPollBusy)
			f.out(tc.late)
			f.fg = 100
			f.out("$ ")
			f.at(shellPollBusy)
			f.at(shellEndDelay)
			v := f.w.view()
			if v.done.seq != 1 {
				t.Fatalf("view %+v, want the command ended", v)
			}
			if v.done.lastLine != tc.want {
				t.Fatalf("last line %q, want %q", v.done.lastLine, tc.want)
			}
		})
	}
}

func TestShellWatchFishMarks(t *testing.T) {
	f := newFakePTYShell()
	f.out("\x1b]133;A;special_key=1\x07$ ")
	f.w.enter("kubectl get nosuchthing")
	// fish sends C before it runs the line, and D with the status before
	// its next prompt. A builtin keeps the terminal with the shell.
	f.out("\r\n\x1b]133;C;cmdline_url=kubectl%20get%20nosuchthing\x07")
	f.at(shellRunningDelay)
	if v := f.w.view(); !v.running || v.command != "kubectl get nosuchthing" {
		t.Fatalf("view %+v, want the command of the C mark running", v)
	}
	f.out("error: the server doesn't have a resource type \"nosuchthing\"\r\n\x1b]133;D;1\x07\x1b]133;A\x07$ ")
	v := f.w.view()
	if v.running || v.done.seq != 1 || !v.done.haveStatus || v.done.status != 1 {
		t.Fatalf("view %+v, want exit 1", v)
	}
	if v.done.lastLine != `error: the server doesn't have a resource type "nosuchthing"` {
		t.Fatalf("last line %q", v.done.lastLine)
	}
	// A process of the next command holds the terminal; the shell takes it
	// back, and only the D mark ends the command.
	f.out("\x1b]133;C;cmdline_url=sleep%201\x07")
	f.fg = 300
	f.at(shellPollBusy)
	f.fg = 100
	f.at(shellPollBusy)
	f.at(time.Second)
	if v := f.w.view(); v.done.seq != 1 {
		t.Fatalf("the command ended without its D mark: %+v", v)
	}
	f.out("\x1b]133;D;0\x07")
	if v := f.w.view(); v.done.seq != 2 || v.done.status != 0 || v.done.command != "sleep 1" {
		t.Fatalf("view %+v, want sleep 1 ended with 0", v)
	}
}

func TestShellWatchCommandFromProcess(t *testing.T) {
	// A command started in the full-screen terminal after kc stopped
	// following the line: the system names it.
	f := newFakePTYShell()
	f.fg = 300
	f.at(shellPollBusy)
	f.at(shellRunningDelay)
	if v := f.w.view(); !v.running || v.command != "sleep 30" {
		t.Fatalf("view %+v, want sleep 30 running", v)
	}
	// Enter while it runs goes to the command, not to a new one.
	f.w.enter("")
	if f.w.entered {
		t.Fatal("Enter for the running command counted as a new one")
	}
}

func TestShellWatchDMarksOnly(t *testing.T) {
	// A shell whose integration sends D but not C marks: a builtin ends
	// with the D mark that follows Enter.
	f := newFakePTYShell()
	f.out("\x1b]133;D;0\x07$ ")
	f.w.enter("false")
	f.out("\r\nfalse: failed\r\n\x1b]133;D;1\x07$ ")
	v := f.w.view()
	if v.done.seq != 1 || v.done.status != 1 || v.done.command != "false" || v.done.lastLine != "false: failed" {
		t.Fatalf("view %+v, want false ended with 1", v)
	}
}

// What kc's hook gives a builtin: the D mark of the next prompt follows
// the late echo of the typed line, and in zsh the PROMPT_SP mark. Neither
// is the builtin's last line.
func TestShellWatchDMarksOnlyLastLine(t *testing.T) {
	const promptSP = "\x1b[1m\x1b[7m%\x1b[27m\x1b[1m\x1b[0m" + "               " + "\r \r"
	for _, tc := range []struct {
		name, typed, read, want string
	}{
		{name: "bash", typed: "false", read: "\r\n", want: ""},
		{name: "a late echo", typed: "false", read: "false\r\n", want: ""},
		{name: "zsh", typed: "false", read: "\x1b[?2004l\r\r\n" + promptSP, want: ""},
		{name: "zsh with output", typed: "echo hello", read: "\x1b[?2004l\r\r\nhello\r\n" + promptSP, want: "hello"},
		{name: "output and a late echo", typed: "echo hello", read: "echo hello\r\nhello\r\n", want: "hello"},
		{name: "the end of a late echo", typed: "false", read: "lse\r\n", want: ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newFakePTYShell()
			f.out("\x1b]133;D;0\x07$ ")
			f.w.enter(tc.typed)
			f.out(tc.read + "\x1b]133;D;1\x07$ ")
			v := f.w.view()
			if v.done.seq != 1 || !v.done.haveStatus || v.done.status != 1 {
				t.Fatalf("view %+v, want the line ended with 1", v)
			}
			if v.done.lastLine != tc.want {
				t.Fatalf("last line %q, want %q", v.done.lastLine, tc.want)
			}
		})
	}
}

// A command of a shell that sends D marks only, as with kc's hook: kc may
// read its last line only after the shell took the terminal back, before
// the D mark. On Linux this lost "error: boom" of sh -c.
func TestShellWatchDMarksOnlyLateOutput(t *testing.T) {
	const promptSP = "\x1b[1m\x1b[7m%\x1b[27m\x1b[1m\x1b[0m" + "               " + "\r \r"
	for _, tc := range []struct{ name, echo, late, want string }{
		{name: "bash", echo: "\r\n", late: "error: boom\r\n", want: "error: boom"},
		{name: "zsh", echo: "\r\n", late: "error: boom\r\n" + promptSP, want: "error: boom"},
		// kc read the start of the echo before Enter, the rest after the
		// command started.
		{name: "the end of a late echo", late: "it 3'\r\nerror: boom\r\n", want: "error: boom"},
		{name: "the end of a late echo without output", late: "it 3'\r\n", want: ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newFakePTYShell()
			f.out("\x1b]133;D;0\x07$ ")
			f.w.enter("sh -c 'exit 3'")
			f.out(tc.echo)
			f.fg = 300
			f.at(shellPollBusy)
			f.fg = 100
			f.at(shellPollBusy)
			f.out(tc.late + "\x1b]133;D;3\x07$ ")
			v := f.w.view()
			if v.done.seq != 1 || !v.done.haveStatus || v.done.status != 3 {
				t.Fatalf("view %+v, want the command ended with 3", v)
			}
			if v.done.lastLine != tc.want {
				t.Fatalf("last line %q, want %q", v.done.lastLine, tc.want)
			}
		})
	}
}

func TestLastOutputLine(t *testing.T) {
	for _, tc := range []struct{ out, want string }{
		{"a\r\nb\r\n", "b"},
		{"pod-1 Running\r\n^C", "pod-1 Running"},
		{"50%^C\r\n", "50%"},
		{"\x1b[?1049hscreen\x1b[?1049l\r\n", ""},
		{"10%\r20%\r\n", "20%"},
	} {
		if got := lastOutputLine(tc.out); got != tc.want {
			t.Errorf("lastOutputLine(%q) = %q, want %q", tc.out, got, tc.want)
		}
	}
}

// A report on the commands shows the running command; the end of a
// command is an event once, and a report about an earlier shell changes
// nothing.
func TestShellJobReports(t *testing.T) {
	term := New(t.Context(), Config{})
	term.shell.gen = 3
	model, err := bubbleterm.NewWithPipes(20, 2, strings.NewReader(""), discardCloser{})
	if err != nil {
		t.Fatal(err)
	}
	term.terminal = model
	term.watch = newShellWatch(3, func() int { return -1 }, nil)
	// A stopped watch makes the wait for its next report return at once.
	term.watch.stop()
	t.Cleanup(func() { _ = model.Close() })
	report := func(msg shellJobMsg) Event {
		t.Helper()
		cmd, ev, ok := term.Lifecycle(msg)
		if !ok {
			t.Fatalf("Lifecycle did not take %+v", msg)
		}
		if cmd == nil {
			t.Fatal("no wait for the next report")
		}
		return ev
	}

	if ev := report(shellJobMsg{gen: 3, view: shellJobView{running: true, command: "kubectl get pods -w"}}); ev.Done != nil || ev.Exit != nil {
		t.Fatalf("event %+v while the command runs", ev)
	}
	if command, ok := term.Running(); !ok || command != "kubectl get pods -w" {
		t.Fatalf("Running() = %q, %v; want kubectl get pods -w", command, ok)
	}

	if cmd, ev, ok := term.Lifecycle(shellJobMsg{gen: 2, view: shellJobView{done: shellDone{seq: 1, lastLine: "stale"}}}); !ok || cmd != nil || ev.Done != nil {
		t.Fatalf("a report of an earlier shell: ok %v, cmd %v, event %+v", ok, cmd != nil, ev)
	}
	ev := report(shellJobMsg{gen: 3, view: shellJobView{done: shellDone{seq: 1, command: "false", haveStatus: true, status: 1, lastLine: "error: boom"}}})
	want := Done{Command: "false", Status: 1, HaveStatus: true, LastLine: "error: boom"}
	if ev.Done == nil || *ev.Done != want {
		t.Fatalf("event %+v, want the end %+v", ev, want)
	}
	if _, ok := term.Running(); ok {
		t.Fatal("a command still runs after it ended")
	}
	if ev := report(shellJobMsg{gen: 3, view: shellJobView{done: shellDone{seq: 1, haveStatus: true, status: 1}}}); ev.Done != nil {
		t.Fatalf("the same end showed again: %+v", ev.Done)
	}
	// Update takes the report as Lifecycle does.
	if cmd := term.Update(shellJobMsg{gen: 3, view: shellJobView{running: true, command: "sleep 9"}}); cmd == nil {
		t.Fatal("Update did not wait for the next report")
	}
	if command, _ := term.Running(); command != "sleep 9" {
		t.Fatalf("Running() = %q after Update, want sleep 9", command)
	}
}

// discardCloser is an emulator's input that goes nowhere.
type discardCloser struct{}

func (discardCloser) Write(p []byte) (int, error) { return len(p), nil }
func (discardCloser) Close() error                { return nil }

// The shell's pty follows the emulator's size: the terminal owns the pty,
// and the emulator resizes only its screen.
func TestShellPTYFollowsResize(t *testing.T) {
	shell, _ := shellScript(t, `echo ready
read x
stty size
read y
`)
	t.Setenv("SHELL", shell)
	l := newTermLoop(t, Config{})
	l.run(l.term.Init())
	l.until(10*time.Second, "the shell", func() bool { return strings.Contains(l.screen(), "ready") })
	l.run(l.term.Update(tea.WindowSizeMsg{Width: 91, Height: 17}))
	l.during(200 * time.Millisecond)
	if err := l.term.terminal.GetEmulator().SendKey("\r"); err != nil {
		t.Fatal(err)
	}
	l.until(10*time.Second, "stty size 17 91", func() bool { return strings.Contains(l.screen(), "17 91") })
}
