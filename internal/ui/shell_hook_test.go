package ui

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

// hookShell is a shell kc adds its status hook to, with fake startup files
// for a temporary HOME. The files set their own prompt hooks, which reset
// the status as user hooks may, and show in the prompt the status those
// hooks saw.
type hookShell struct {
	name string
	// path finds the shell, or "" with the reason it is missing.
	path  func(t *testing.T, home string) (string, string)
	files map[string]string
	env   func(home string) []string
	// userSaw is the prompt after a command that exited with 3, when the
	// user's hooks show the status they saw.
	userSaw string
	// envCheck prints what the user's startup files and environment look
	// like after the hook; envWant is its line in the notice.
	envCheck, envWant string
}

func lookPath(name string) func(*testing.T, string) (string, string) {
	return func(*testing.T, string) (string, string) {
		p, err := exec.LookPath(name)
		if err != nil {
			return "", name + " is not installed"
		}
		return p, ""
	}
}

// busyboxAsh runs busybox as ash: busybox picks the applet by the name
// it is started with.
func busyboxAsh(t *testing.T, home string) (path, missing string) {
	bb, err := exec.LookPath("busybox")
	if err != nil {
		return "", "busybox is not installed"
	}
	ash := filepath.Join(home, "bin", "ash")
	if err := os.MkdirAll(filepath.Dir(ash), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(bb, ash); err != nil {
		t.Fatal(err)
	}
	return ash, ""
}

// shellRC is the user's ENV file of the POSIX shells.
const shellRC = "set -u\nPS1='[shrc $?] $ '\n"

func posixShell(name string, path func(*testing.T, string) (string, string)) hookShell {
	return hookShell{
		name:  name,
		path:  path,
		files: map[string]string{".shrc": shellRC},
		env:   func(home string) []string { return []string{"ENV=" + home + "/.shrc"} },
		// The user's PS1 expands $? after kc's mark did.
		userSaw:  "[shrc 3] $",
		envCheck: `test "$ENV" = "$HOME/.shrc" && echo "env:${KC_ORIG_ENV-}:shrc"`,
		envWant:  "env::shrc",
	}
}

func hookShells() []hookShell {
	const bashrc = "set -u\nPS1='[$__user_status] $ '\nalias printf='echo ALIASED'\n"
	const zshrc = "setopt nounset prompt_subst\nPS1='[$__user_status] $ '\n" +
		"__user_precmd() { __user_status=$?; false }\nprecmd() { return 4 }\n" +
		"precmd_functions+=(__user_precmd)\nalias printf='echo ALIASED' builtin='echo ALIASED'\n"
	// Ubuntu's /etc/zsh/zshrc runs compinit, which asks whether to go on
	// when a function directory is writable by others, as on GitHub's
	// runners; the user's .zshenv turns that off, as Ubuntu suggests.
	const zshenv = "skip_global_compinit=1\n"
	const plainEnv = `echo "env:${KC_ORIG_ENV-}${KC_ORIG_ZDOTDIR-}:${ZDOTDIR-unset}:${ENV-unset}"`
	return []hookShell{
		{
			name:     "bash",
			path:     lookPath("bash"),
			files:    map[string]string{".bashrc": bashrc + "PROMPT_COMMAND='__user_status=$?; false'\n"},
			userSaw:  "[3] $",
			envCheck: plainEnv, envWant: "env::unset:unset",
		},
		{
			// bash 5.1 runs each element of an array; bash 3.2 runs the
			// first.
			name:     "bash with an array PROMPT_COMMAND",
			path:     lookPath("bash"),
			files:    map[string]string{".bashrc": bashrc + "PROMPT_COMMAND=('__user_status=$?' 'false')\n"},
			userSaw:  "[3] $",
			envCheck: plainEnv, envWant: "env::unset:unset",
		},
		{
			name:     "zsh",
			path:     lookPath("zsh"),
			files:    map[string]string{".zshenv": zshenv, ".zshrc": zshrc},
			userSaw:  "[3] $",
			envCheck: plainEnv, envWant: "env::unset:unset",
		},
		{
			name: "zsh with ZDOTDIR",
			path: lookPath("zsh"),
			files: map[string]string{
				"zdot/.zshenv": zshenv + "export FROM_ZSHENV=yes\n",
				"zdot/.zshrc":  strings.Replace(zshrc, "PS1='[", "PS1='[$FROM_ZSHENV ", 1),
			},
			env:      func(home string) []string { return []string{"ZDOTDIR=" + home + "/zdot"} },
			userSaw:  "[yes 3] $",
			envCheck: `test "$ZDOTDIR" = "$HOME/zdot" && echo "env:${KC_ORIG_ZDOTDIR-}:zdot"`,
			envWant:  "env::zdot",
		},
		posixShell("sh", func(*testing.T, string) (string, string) { return "/bin/sh", "" }),
		posixShell("dash", lookPath("dash")),
		posixShell("ash", busyboxAsh),
		{
			name: "fish",
			path: lookPath("fish"),
			files: map[string]string{".config/fish/config.fish": "function fish_greeting; end\n" +
				"function fish_prompt; echo -n '$ '; end\n" +
				"function __user_postexec --on-event fish_postexec; false; end\n"},
		},
	}
}

// hookEnv is the environment of a shell in home: no startup file or
// setting of the user who runs the test reaches it.
func hookEnv(home string, extra ...string) []string {
	return append([]string{
		"HOME=" + home,
		"PATH=" + os.Getenv("PATH"),
		"XDG_CONFIG_HOME=" + filepath.Join(home, ".config"),
		"XDG_DATA_HOME=" + filepath.Join(home, ".local", "share"),
		"XDG_CACHE_HOME=" + filepath.Join(home, ".cache"),
		"BASH_SILENCE_DEPRECATION_WARNING=1",
	}, extra...)
}

// startHookShell starts sh through kc's start path with HOME at a new
// directory that holds its files, and waits for its prompt. It skips the
// test when the shell is not installed.
func startHookShell(t *testing.T, sh hookShell, integration bool) *appLoop {
	t.Helper()
	home := t.TempDir()
	path, missing := sh.path(t, home)
	if path == "" {
		t.Skip(missing)
	}
	for name, body := range sh.files {
		p := filepath.Join(home, name)
		if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	// kc writes the hook under its own HOME.
	t.Setenv("HOME", home)
	t.Setenv("SHELL", path)
	app := execTestApp(t)
	var extra []string
	if sh.env != nil {
		extra = sh.env(home)
	}
	app.terminal.SetEnv(hookEnv(home, extra...))
	app.terminal.SetShellIntegration(integration)
	// Wide enough that no typed line wraps.
	app.terminal.width = 200
	// Cleanups run last first: the loop closes the terminal, then this
	// ends the shell before home goes.
	var watch *shellWatch
	t.Cleanup(func() { killShell(t, watch) })
	l := newAppLoop(t, app)
	l.run(app.terminal.Init())
	watch = app.terminal.watch
	l.untilShown(10*time.Second, "the prompt", func() bool { return l.showsLine("$") })
	return l
}

// untilShown is until with the terminal's screen in the failure.
func (l *appLoop) untilShown(timeout time.Duration, what string, cond func() bool) {
	l.t.Helper()
	deadline := time.After(timeout)
	for !cond() {
		select {
		case msg := <-l.msgs:
			l.handle(msg)
		case <-deadline:
			var screen []string
			for line := range strings.SplitSeq(ansi.Strip(l.screen()), "\n") {
				if line = strings.TrimRight(line, " "); line != "" {
					screen = append(screen, line)
				}
			}
			l.t.Fatalf("after %s: %s did not happen (toasts %q); screen:\n%s", timeout, what, l.toastTexts(), strings.Join(screen, "\n"))
		}
	}
}

// killShell kills the shell of watch and waits until it is reaped. Closing
// the terminal does not end it in a test: the emulator's read keeps the
// pty open until kc exits, and a shell that ends later could still write
// its history into a HOME the test removes.
func killShell(t *testing.T, watch *shellWatch) {
	t.Helper()
	if watch == nil {
		return
	}
	watch.mu.Lock()
	pid := watch.pid
	watch.mu.Unlock()
	if pid <= 0 {
		return
	}
	// The shell leads its own process group.
	_ = syscall.Kill(-pid, syscall.SIGKILL) // Its children; they may be gone.
	if err := syscall.Kill(pid, syscall.SIGKILL); err != nil {
		if !errors.Is(err, syscall.ESRCH) {
			// Some containers do not let a process send signals.
			t.Logf("could not end shell %d: %v", pid, err)
		}
		return
	}
	deadline := time.Now().Add(10 * time.Second)
	for syscall.Kill(pid, 0) == nil {
		if time.Now().After(deadline) {
			t.Errorf("shell %d still runs after SIGKILL", pid)
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
}

// showsLine reports whether a line of the terminal ends with s.
func (l *appLoop) showsLine(s string) bool {
	return slices.ContainsFunc(strings.Split(ansi.Strip(l.screen()), "\n"), func(line string) bool {
		return strings.HasSuffix(strings.TrimRight(line, " "), s)
	})
}

// enterLine types s on the shell line, waits until the terminal shows it
// and presses Enter. Once the echo is drawn, kc has read it, so it does
// not count as output of the command.
func (l *appLoop) enterLine(s string) {
	l.t.Helper()
	for _, r := range s {
		l.handle(tea.KeyPressMsg{Code: r, Text: string(r)})
	}
	l.untilShown(10*time.Second, "the echo of "+s, func() bool { return l.showsLine(s) })
	l.handle(tea.KeyPressMsg{Code: tea.KeyEnter})
}

// expectNotice waits for the notice text and checks its color.
func (l *appLoop) expectNotice(text string, red bool) {
	l.t.Helper()
	l.untilShown(10*time.Second, "the notice "+text, l.toastSaid(text))
	if m, _ := l.lastToast(); m.Info == red {
		l.t.Fatalf("notice %q: info %v, want red %v", text, m.Info, red)
	}
}

// With kc's status hook, bash, zsh, sh, dash, ash and fish 3 report the
// exit status of each command, also when the user's own prompt hooks reset
// it; those hooks still see the status, and the environment the user's
// startup files see is theirs (#383). fish 4 sends its own marks, and the
// hook leaves it alone. On main the shell line said nothing after false
// and true, and "done" after sh -c 'exit 3'.
func TestShellHookReportsExitStatus(t *testing.T) {
	for _, sh := range hookShells() {
		t.Run(sh.name, func(t *testing.T) {
			l := startHookShell(t, sh, true)

			l.enterLine("false")
			l.expectNotice("exit 1 · C-o shows all", true)
			l.enterLine("true")
			l.expectNotice("exit 0 · C-o shows all", false)
			l.enterLine(`sh -c 'echo "error: boom"; exit 3'`)
			l.expectNotice("exit 3 · error: boom · C-o shows all", true)
			if sh.userSaw != "" {
				l.untilShown(10*time.Second, "the user's prompt "+sh.userSaw, func() bool { return l.showsLine(sh.userSaw) })
			}
			if sh.envCheck != "" {
				l.enterLine(sh.envCheck)
				l.expectNotice("exit 0 · "+sh.envWant+" · C-o shows all", false)
			}
		})
	}
}

// With terminal.shellIntegration off, the shell starts as before: its
// command line is the shell alone, kc sets none of the variables the hook
// uses, and a notice has no status.
func TestShellHookOffStartsTheShellUnchanged(t *testing.T) {
	for _, sh := range hookShells() {
		switch sh.name {
		case "bash", "zsh", "sh":
		default:
			continue
		}
		t.Run(sh.name, func(t *testing.T) {
			l := startHookShell(t, sh, false)
			shell := os.Getenv("SHELL")

			// Without marks kc keeps only what it reads while a process of
			// the command holds the terminal, so each one waits after its
			// output.
			l.enterLine("(ps -o args= -p $$; sleep 1)")
			l.expectNotice("done · "+shell+" · C-o shows all", false)
			l.enterLine(`(env | grep -c -e '^KC_ORIG_' -e "^ENV=$HOME/.kc" -e "^ZDOTDIR=$HOME/.kc"; sleep 1)`)
			l.expectNotice("done · 0 · C-o shows all", false)
		})
	}
}

// bash reads the system bashrc (/etc/bash.bashrc on Debian, Ubuntu and
// Arch, where bash is built with SYS_BASHRC) by itself before the --rcfile
// file, so kc.bash must not read it again. Such a file sets PS1; the
// user's .bashrc records the PS1 it found, which must be the same with
// and without the hook. Where bash reads no system file, both are bash's
// default.
func TestShellHookKeepsTheSystemBashrc(t *testing.T) {
	sh := hookShell{
		name:  "bash",
		path:  lookPath("bash"),
		files: map[string]string{".bashrc": "__sys_ps1=${PS1-unset}\nPS1='$ '\n"},
	}
	saw := make(map[bool]string)
	for _, integration := range []bool{false, true} {
		t.Run(fmt.Sprintf("integration %v", integration), func(t *testing.T) {
			l := startHookShell(t, sh, integration)
			out := filepath.Join(os.Getenv("HOME"), "sys-ps1")
			l.enterLine(`printf '%s\n' "$__sys_ps1" > "$HOME/sys-ps1"`)
			l.untilShown(10*time.Second, "the PS1 the user's .bashrc found", func() bool {
				// #nosec G703 -- out is in the temporary HOME of this test.
				data, err := os.ReadFile(out)
				saw[integration] = string(data)
				return err == nil && strings.HasSuffix(saw[integration], "\n")
			})
		})
	}
	if t.Failed() {
		return
	}
	t.Logf("PS1 before ~/.bashrc: %q", saw[false])
	if saw[true] != saw[false] {
		t.Fatalf("with the hook ~/.bashrc found PS1 %q, without it %q", saw[true], saw[false])
	}
}
