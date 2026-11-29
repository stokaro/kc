package ui

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/stokaro/kc/tui/shell"
)

// appLoop runs an app the way Bubble Tea does: each command in its own
// goroutine, each message back through Update on the test goroutine. It
// keeps the quits and toasts it saw.
type appLoop struct {
	t      *testing.T
	app    *App
	msgs   chan tea.Msg
	done   chan struct{}
	quits  int
	toasts []showToastMsg
}

func newAppLoop(t *testing.T, app *App) *appLoop {
	t.Helper()
	l := &appLoop{t: t, app: app, msgs: make(chan tea.Msg), done: make(chan struct{})}
	t.Cleanup(func() {
		close(l.done)
		_ = app.screen.Shell().Close()
	})
	return l
}

func (l *appLoop) run(cmd tea.Cmd) {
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
func (l *appLoop) until(timeout time.Duration, what string, cond func() bool) {
	l.t.Helper()
	deadline := time.After(timeout)
	for !cond() {
		select {
		case msg := <-l.msgs:
			l.handle(msg)
		case <-deadline:
			l.t.Fatalf("after %s: %s did not happen (toasts %q, shell line %q)", timeout, what, l.toastTexts(), l.screen())
		}
	}
}

func (l *appLoop) handle(msg tea.Msg) {
	switch msg := msg.(type) {
	case nil:
	case tea.BatchMsg:
		for _, c := range msg {
			l.run(c)
		}
	case tea.QuitMsg:
		l.quits++
	case showToastMsg:
		l.toasts = append(l.toasts, msg)
	default:
		_, cmd := l.app.Update(msg)
		l.run(cmd)
	}
}

// screen is the shell line under the panels: the line with the cursor.
func (l *appLoop) screen() string { return ansi.Strip(l.app.screen.Shell().View().Content) }

// typeLine types s at the panels and presses Enter.
func (l *appLoop) typeLine(s string) {
	l.t.Helper()
	for _, r := range s {
		l.handle(tea.KeyPressMsg{Code: r, Text: string(r)})
	}
	l.handle(tea.KeyPressMsg{Code: tea.KeyEnter})
}

func (l *appLoop) commandLine() string { return ansi.Strip(l.app.renderCommandLine()) }

func (l *appLoop) lastToast() (showToastMsg, bool) {
	if len(l.toasts) == 0 {
		return showToastMsg{}, false
	}
	return l.toasts[len(l.toasts)-1], true
}

// toastTexts lists the toasts shown so far, for a failure message.
func (l *appLoop) toastTexts() []string {
	texts := make([]string, 0, len(l.toasts))
	for _, m := range l.toasts {
		texts = append(texts, m.Text)
	}
	return texts
}

func (l *appLoop) toastSaid(text string) func() bool {
	return func() bool {
		m, ok := l.lastToast()
		return ok && m.Text == text
	}
}

// shellScript writes an executable shell for kc to start and returns its
// path; body runs in /bin/sh with $dir set to the script's directory.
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

func TestShellDoneText(t *testing.T) {
	for _, tc := range []struct {
		name   string
		done   shell.Done
		width  int
		want   string
		failed bool
	}{
		{"status", shell.Done{Status: 1, HaveStatus: true, LastLine: "error: boom"}, 80, "exit 1 · error: boom · C-o shows all", true},
		{"zero", shell.Done{HaveStatus: true, LastLine: "configmap/demo created"}, 80, "exit 0 · configmap/demo created · C-o shows all", false},
		{"no status", shell.Done{LastLine: "web-1   0/1"}, 80, "done · web-1   0/1 · C-o shows all", false},
		{"no output", shell.Done{}, 80, "done · C-o shows all", false},
		{"cut", shell.Done{LastLine: strings.Repeat("x", 100)}, 40, "done · " + strings.Repeat("x", 15) + "… · C-o shows all", false},
		{"narrow", shell.Done{Status: 2, HaveStatus: true, LastLine: "error"}, 20, "exit 2 · C-o shows all", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, failed := shellDoneText(tc.done, tc.width)
			if got != tc.want || failed != tc.failed {
				t.Fatalf("got %q failed=%v, want %q failed=%v", got, failed, tc.want, tc.failed)
			}
		})
	}
}

// kc's notices for a shell that ended, and the shell line while none runs
// (#375).
func TestShellExitText(t *testing.T) {
	const sh = "/bin/zsh"
	for _, tc := range []struct {
		name string
		exit *shell.Exit
		want string
	}{
		{"starting", nil, "Starting the shell..."},
		{"exit", &shell.Exit{Command: sh}, "The shell exited; kc started a new one."},
		{"failed", &shell.Exit{Command: sh, Status: "exit status 1"}, "The shell exited (exit status 1); kc started a new one."},
		{"at once", &shell.Exit{Command: sh, Quick: true, QuickExits: 1}, "The shell /bin/zsh exited at once; kc started a new one."},
		{
			"delay", &shell.Exit{Command: sh, Status: "exit status 3", Quick: true, QuickExits: 3, Delay: 2 * time.Second},
			"The shell /bin/zsh exited at once (exit status 3); kc starts a new one in 2s.",
		},
		{
			"stopped", &shell.Exit{Command: sh, Status: "exit status 3", Quick: true, QuickExits: 5, Stopped: true},
			"The shell /bin/zsh exited at once (exit status 3), 5 times in a row; kc stopped starting it. C-o starts it again.",
		},
		{
			"no terminal", &shell.Exit{Command: sh, Err: errors.New("open a terminal: no pty"), Quick: true, QuickExits: 1},
			"The shell did not start (open a terminal: no pty); kc started a new one.",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := shellStatusText(tc.exit); got != tc.want {
				t.Fatalf("got %q, want %q", got, tc.want)
			}
		})
	}
}

// A shell that ended is a notice, red when it exited at once, and exit in
// the full-screen shell returns to the panels. The end of a command is a
// notice under the panels only.
func TestShellEventNotices(t *testing.T) {
	app := execTestApp(t)
	t.Cleanup(app.cancel)
	toasts := func(ev shell.Event) []showToastMsg {
		t.Helper()
		return collectMsgs[showToastMsg](app.shellEvent(ev))
	}

	got := toasts(shell.Event{Exit: &shell.Exit{Command: "/bin/sh"}})
	if len(got) != 1 || !got[0].Info || got[0].Text != "The shell exited; kc started a new one." {
		t.Fatalf("toasts %+v, want the restart as information", got)
	}

	app.toggleTerminal()
	got = toasts(shell.Event{Exit: &shell.Exit{Command: "/bin/sh", Status: "exit status 1", Quick: true, QuickExits: 1}})
	if app.screen.ShellFull() {
		t.Fatal("kc stayed in the full-screen terminal after its shell exited")
	}
	if len(got) != 1 || got[0].Info || got[0].Text != "The shell /bin/sh exited at once (exit status 1); kc started a new one." {
		t.Fatalf("toasts %+v, want the red notice of a quick exit", got)
	}

	done := &shell.Done{Status: 1, HaveStatus: true, LastLine: "error: boom"}
	app.screen.SetShellFull(true)
	if got := toasts(shell.Event{Done: done}); len(got) != 0 {
		t.Fatalf("the full-screen terminal showed %+v", got)
	}
	app.screen.SetShellFull(false)
	got = toasts(shell.Event{Done: done})
	if len(got) != 1 || got[0].Info || got[0].Text != "exit 1 · error: boom · C-o shows all" {
		t.Fatalf("toasts %+v, want the red exit notice", got)
	}
	got = toasts(shell.Event{Done: &shell.Done{HaveStatus: true, LastLine: "ok"}})
	if len(got) != 1 || !got[0].Info || got[0].Text != "exit 0 · ok · C-o shows all" {
		t.Fatalf("toasts %+v, want exit 0 as information", got)
	}
	if got := toasts(shell.Event{}); len(got) != 0 {
		t.Fatalf("an empty event showed %+v", got)
	}
}

// A shell that exits at once in the full-screen terminal returns kc to the
// panels with a red notice, and kc starts a new one (#375). On main, the
// exit quit kc.
func TestShellExitAtOnceReturnsToPanels(t *testing.T) {
	sh, _ := shellScript(t, "exit 1\n")
	t.Setenv("SHELL", sh)
	app := execTestApp(t)
	t.Cleanup(app.cancel)
	l := newAppLoop(t, app)
	app.toggleTerminal()
	l.run(app.screen.Shell().Init())
	l.until(10*time.Second, "the return to the panels", func() bool { return !app.screen.ShellFull() && len(l.toasts) > 0 })
	want := "The shell " + sh + " exited at once (exit status 1); kc started a new one."
	if l.toasts[0].Text != want || l.toasts[0].Info {
		t.Fatalf("toasts %+v, want the red notice %q first", l.toasts, want)
	}
	if l.quits != 0 {
		t.Fatalf("kc quit %d times", l.quits)
	}
}

// A command typed on the shell line shows as running, with its keys, and
// its end shows its last line (#383). On main the line stayed blank.
func TestShellLineReportsCommands(t *testing.T) {
	t.Setenv("SHELL", "/bin/sh")
	t.Setenv("PS1", "$ ")
	t.Setenv("ENV", "")
	app := execTestApp(t)
	t.Cleanup(app.cancel)
	l := newAppLoop(t, app)
	l.run(app.screen.Shell().Init())
	l.until(10*time.Second, "the prompt", func() bool { return strings.Contains(l.screen(), "$") })

	l.typeLine("sleep 2")
	l.until(10*time.Second, "the running line", func() bool {
		return strings.HasPrefix(l.commandLine(), " running: sleep 2 · C-o view · C-c stop")
	})
	if app.commandLineCopyHit(app.screenWidth() - 2) {
		t.Fatal("the copy button answers while the line shows the running command")
	}
	l.until(10*time.Second, "the end of sleep", l.toastSaid("done · C-o shows all"))
	if strings.Contains(l.commandLine(), "running") {
		t.Fatalf("command line %q after sleep ended", l.commandLine())
	}

	l.typeLine(`sh -c 'echo first; echo "error: boom"; sleep 1; exit 3'`)
	l.until(10*time.Second, "the last line", l.toastSaid("done · error: boom · C-o shows all"))

	// C-c at the panels stops the command.
	l.typeLine("sleep 30")
	l.until(10*time.Second, "sleep 30 running", func() bool { return strings.Contains(l.commandLine(), "running: sleep 30") })
	l.handle(tea.KeyPressMsg{Code: 'c', Mod: tea.ModCtrl})
	l.until(10*time.Second, "C-c ended sleep 30", func() bool {
		return !strings.Contains(l.commandLine(), "running") && len(l.toasts) == 3
	})
}

// With OSC 133 marks, as fish 4 sends them, the end shows the exit status
// (#383). The fake shell answers every line like fish answering
// kubectl get nosuchthing, and a line "watch" like a long command.
func TestShellLineShowsExitStatusFromMarks(t *testing.T) {
	sh, _ := shellScript(t, `printf '\033]133;A\007$ '
while read -r line; do
	if [ "$line" = watch ]; then
		printf '\033]133;C;cmdline_url=kubectl%%20get%%20pods%%20-w\007'
		sleep 1
		echo 'web-0   1/1   Running'
		printf '\033]133;D;0\007'
	else
		printf '\033]133;C;cmdline_url=kubectl%%20get%%20nosuchthing\007'
		echo 'error: the server doesn'"'"'t have a resource type "nosuchthing"'
		printf '\033]133;D;1\007'
	fi
	printf '\033]133;A\007$ '
done
`)
	t.Setenv("SHELL", sh)
	app := execTestApp(t)
	t.Cleanup(app.cancel)
	l := newAppLoop(t, app)
	l.run(app.screen.Shell().Init())
	l.until(10*time.Second, "the prompt", func() bool { return strings.Contains(l.screen(), "$") })

	l.typeLine("kubectl get nosuchthing")
	l.until(10*time.Second, "the exit status", l.toastSaid(`exit 1 · error: the server doesn't have a resource type "nosuchthing" · C-o shows all`))
	if m, _ := l.lastToast(); m.Info {
		t.Fatal("exit 1 showed as information, not in red")
	}

	l.typeLine("watch")
	l.until(10*time.Second, "the running line", func() bool {
		return strings.HasPrefix(l.commandLine(), " running: kubectl get pods -w · C-o view · C-c stop")
	})
	l.until(10*time.Second, "exit 0", l.toastSaid("exit 0 · web-0   1/1   Running · C-o shows all"))
	if m, _ := l.lastToast(); !m.Info {
		t.Fatal("exit 0 showed in red")
	}
}

// kc keeps the status hook's files in ~/.kc/shell, and starts shells
// without the hook when terminal.shellIntegration is off.
func TestTerminalHookRoot(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	app := NewApp()
	t.Cleanup(app.cancel)
	app.cfg.Terminal.ShellIntegration = true
	if got, want := app.terminalHookRoot(), filepath.Join(home, ".kc", "shell"); got != want {
		t.Fatalf("hook root %q, want %q", got, want)
	}
	app.cfg.Terminal.ShellIntegration = false
	if got := app.terminalHookRoot(); got != "" {
		t.Fatalf("hook root %q with the integration off, want none", got)
	}
}
