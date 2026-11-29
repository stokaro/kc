package shell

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

// hookShell is a shell the terminal adds the status hook to, with fake startup files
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
	// like after the hook; envWant is its last line.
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
			// first. The last element takes a while, as a slow prompt
			// may: the D mark comes first, the prompt after it. Job
			// control is off for it, so sleep does not take the
			// terminal.
			name:     "bash with an array PROMPT_COMMAND",
			path:     lookPath("bash"),
			files:    map[string]string{".bashrc": bashrc + "PROMPT_COMMAND=('__user_status=$?' 'false' 'set +m; sleep 0.3; set -m')\n"},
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

// startHookShell starts sh through the terminal's start path with HOME at
// a new directory that holds its files, and waits for its prompt. It skips
// the test when the shell is not installed.
func startHookShell(t *testing.T, sh hookShell, integration bool) *termLoop {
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
	// The hook goes under HOME, as kc's does.
	t.Setenv("HOME", home)
	t.Setenv("SHELL", path)
	var extra []string
	if sh.env != nil {
		extra = sh.env(home)
	}
	cfg := Config{Env: func() []string { return hookEnv(home, extra...) }}
	if integration {
		cfg.HookRoot = filepath.Join(home, ".kc", "shell")
	}
	// Cleanups run last first: the loop closes the terminal, then this
	// ends the shell before home goes.
	var watch *shellWatch
	t.Cleanup(func() { killShell(t, watch) })
	l := newTermLoop(t, cfg)
	// Wide enough that no typed line wraps.
	l.term.width = 200
	l.run(l.term.Init())
	watch = l.term.watch
	l.until(10*time.Second, "the prompt", func() bool { return l.showsLine("$") })
	return l
}

// killShell kills the shell of watch and waits until it is reaped. Closing
// the terminal does not end it in a test: the emulator's read keeps the
// pty open until the test exits, and a shell that ends later could still write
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
func (l *termLoop) showsLine(s string) bool {
	return slices.ContainsFunc(strings.Split(ansi.Strip(l.screen()), "\n"), func(line string) bool {
		return strings.HasSuffix(strings.TrimRight(line, " "), s)
	})
}

// atPrompt reports whether the last line the terminal shows ends with
// the prompt, with nothing typed after it.
func (l *termLoop) atPrompt() bool {
	lines := strings.Split(ansi.Strip(l.screen()), "\n")
	for _, line := range slices.Backward(lines) {
		if line = strings.TrimRight(line, " "); line != "" {
			return strings.HasSuffix(line, "$")
		}
	}
	return false
}

// enterLine waits for the prompt, types s on the shell line, waits until
// the terminal shows it and presses Enter. The end of the last command
// comes with its D mark, before the rest of the prompt hooks and the
// prompt; a line typed before the line editor started is echoed by the
// terminal and then again after the prompt, and that second echo counts
// as output (#472). Once the echo is drawn, the watch has read it, so it
// does not count as output of the command.
func (l *termLoop) enterLine(s string) {
	l.t.Helper()
	l.until(10*time.Second, "the prompt before "+s, l.atPrompt)
	for _, r := range s {
		l.handle(tea.KeyPressMsg{Code: r, Text: string(r)})
	}
	l.until(10*time.Second, "the echo of "+s, func() bool { return l.showsLine(s) })
	l.handle(tea.KeyPressMsg{Code: tea.KeyEnter})
}

// expectDone waits until the last command that ended is want, apart from
// the command line.
func (l *termLoop) expectDone(want Done) {
	l.t.Helper()
	l.until(10*time.Second, fmt.Sprintf("the end %+v", want), func() bool {
		if len(l.dones) == 0 {
			return false
		}
		got := l.dones[len(l.dones)-1]
		got.Command = ""
		return got == want
	})
}

// With the status hook, bash, zsh, sh, dash, ash and fish 3 report the
// exit status of each command, also when the user's own prompt hooks reset
// it; those hooks still see the status, and the environment the user's
// startup files see is theirs (kc's #383). fish 4 sends its own marks, and
// the hook leaves it alone. Before the hook, kc's shell line said nothing
// after false and true, and "done" after sh -c 'exit 3'.
func TestShellHookReportsExitStatus(t *testing.T) {
	for _, sh := range hookShells() {
		t.Run(sh.name, func(t *testing.T) {
			l := startHookShell(t, sh, true)

			l.enterLine("false")
			l.expectDone(Done{Status: 1, HaveStatus: true})
			l.enterLine("true")
			l.expectDone(Done{Status: 0, HaveStatus: true})
			l.enterLine(`sh -c 'echo "error: boom"; exit 3'`)
			l.expectDone(Done{Status: 3, HaveStatus: true, LastLine: "error: boom"})
			if sh.userSaw != "" {
				l.until(10*time.Second, "the user's prompt "+sh.userSaw, func() bool { return l.showsLine(sh.userSaw) })
			}
			if sh.envCheck != "" {
				l.enterLine(sh.envCheck)
				l.expectDone(Done{Status: 0, HaveStatus: true, LastLine: sh.envWant})
			}
		})
	}
}

// Without a hook root, the shell starts as before: its command line is
// the shell alone, the terminal sets none of the variables the hook uses,
// and the end of a command has no status.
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

			// Without marks the watch keeps only what it reads while a
			// process of the command holds the terminal, so each one waits
			// after its output.
			l.enterLine("(ps -o args= -p $$; sleep 1)")
			l.expectDone(Done{LastLine: shell})
			l.enterLine(`(env | grep -c -e '^KC_ORIG_' -e "^ENV=$HOME/.kc" -e "^ZDOTDIR=$HOME/.kc"; sleep 1)`)
			l.expectDone(Done{LastLine: "0"})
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
			l.until(10*time.Second, "the PS1 the user's .bashrc found", func() bool {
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
