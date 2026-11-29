package ui

import (
	"fmt"
	"os"
	"path/filepath"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	bubbleterm "github.com/taigrr/bubbleterm"
	ctrllog "sigs.k8s.io/controller-runtime/pkg/log"

	"github.com/stokaro/kc/tui/shell"
)

// The embedded shell behind C-o is tui/shell's Terminal. kc gives it the
// active panel's KUBECONFIG (exec_context.go), the root of the status hook
// (~/.kc/shell), and its texts: what the shell line says while no shell
// runs, and the notices when a shell or a command ends (#375, #383).

// Terminal is the embedded shell.
type Terminal = shell.Terminal

// interruptGate is held while kubectl owns the terminal, so the SIGINT of
// its C-c does not quit kc.
type interruptGate = shell.InterruptGate

// inlineTerminalLines is the height of the shell line under the panels.
const inlineTerminalLines = shell.InlineLines

// emulatorCursor is the cursor of a terminal emulator, nil when hidden.
func emulatorCursor(term *bubbleterm.Model) *tea.Cursor { return shell.EmulatorCursor(term) }

// forwardQuitSignals quits kc on the first SIGINT or SIGTERM from sigs,
// except a SIGINT meant for kubectl while it holds gate.
func forwardQuitSignals(sigs <-chan os.Signal, gate *interruptGate, quit func()) {
	shell.ForwardQuitSignals(sigs, gate, quit)
}

// newTerminal returns the embedded shell of a. It logs as "terminal" and
// starts each shell with a.termEnv, the environment ensureTermContext
// sets.
func newTerminal(a *App) *Terminal {
	ctx := ctrllog.IntoContext(a.ctx, ctrllog.FromContext(a.ctx).WithName("terminal"))
	return shell.New(ctx, shell.Config{
		Env:    func() []string { return a.termEnv },
		Status: shellStatusText,
	})
}

// terminalHookRoot is where kc's status hook goes: ~/.kc/shell with
// terminal.shellIntegration on (docs/adr/0383-shell-integration-hook.md),
// and "" with it off or without a home directory.
func (a *App) terminalHookRoot() string {
	if !a.cfg.Terminal.ShellIntegration {
		return ""
	}
	root, err := shellHookRoot()
	if err != nil {
		ctrllog.FromContext(a.ctx).WithName("terminal").Error(err, "shell integration failed; starting the shell without it")
		return ""
	}
	return root
}

// shellHookRoot is where kc keeps the hook's startup files: ~/.kc/shell.
func shellHookRoot() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, ".kc", "shell"), nil
}

// updateShell handles the messages of the shell's lifecycle. They pass
// every dialog: a shell that ended is replaced whatever is open.
func (a *App) updateShell(msg tea.Msg) (tea.Cmd, bool) {
	if a.screen.Shell() == nil {
		return nil, false
	}
	cmd, ev, ok := a.screen.Shell().Lifecycle(msg)
	if !ok {
		return nil, false
	}
	cmds := []tea.Cmd{cmd, a.shellEvent(ev)}
	a.invalidateView("shell")
	a.invalidateTerminalArea("shell")
	return tea.Batch(cmds...), true
}

// shellEvent tells the user how a shell or a command ended.
func (a *App) shellEvent(ev shell.Event) tea.Cmd {
	var cmds []tea.Cmd
	if e := ev.Exit; e != nil {
		if a.screen.ShellFull() {
			// exit in the full-screen shell returns to the panels, where
			// the notice shows on the key bar line.
			cmds = append(cmds, a.toggleTerminal())
		}
		if text := shellExitText(*e); e.Quick {
			cmds = append(cmds, a.ShowToast(text, 8*time.Second))
		} else {
			cmds = append(cmds, a.ShowInfo(text, 5*time.Second))
		}
	}
	// In the full-screen terminal the output is in view; under the panels
	// a notice says how the command ended.
	if d := ev.Done; d != nil && !a.screen.ShellFull() {
		text, failed := shellDoneText(*d, a.screenWidth())
		if failed {
			cmds = append(cmds, a.ShowToast(text, 8*time.Second))
		} else {
			cmds = append(cmds, a.ShowInfo(text, 5*time.Second))
		}
	}
	return tea.Batch(cmds...)
}

// shellStatusText is what the shell line says while no shell runs: one
// starts, or kc waits before it starts the next one, or stopped starting
// them.
func shellStatusText(e *shell.Exit) string {
	if e == nil {
		return "Starting the shell..."
	}
	return shellExitText(*e)
}

// shellExitText is the notice for a shell that ended, and what kc does
// about it (#375, docs/adr/0375-quit-shell-exit-attach.md).
func shellExitText(e shell.Exit) string {
	what := shellEndText(e)
	switch {
	case e.Stopped:
		return fmt.Sprintf("%s, %d times in a row; kc stopped starting it. C-o starts it again.", what, e.QuickExits)
	case e.Delay > 0:
		return fmt.Sprintf("%s; kc starts a new one in %s.", what, e.Delay)
	default:
		return what + "; kc started a new one."
	}
}

// shellEndText says how the shell ended, without the end of the sentence.
func shellEndText(e shell.Exit) string {
	switch {
	case e.Err != nil:
		return fmt.Sprintf("The shell did not start (%v)", e.Err)
	case e.Quick && e.Status != "":
		return fmt.Sprintf("The shell %s exited at once (%s)", e.Command, e.Status)
	case e.Quick:
		return fmt.Sprintf("The shell %s exited at once", e.Command)
	case e.Status != "":
		return fmt.Sprintf("The shell exited (%s)", e.Status)
	default:
		return "The shell exited"
	}
}

// shellDoneText is the notice for a command that ended, cut to width:
// "exit 1 · error: … · C-o shows all", or "done · …" without a status.
// failed is true for a status other than 0.
func shellDoneText(d shell.Done, width int) (text string, failed bool) {
	head := "done"
	if d.HaveStatus {
		head = fmt.Sprintf("exit %d", d.Status)
		failed = d.Status != 0
	}
	const sep, tail = " · ", "C-o shows all"
	if d.LastLine == "" {
		return head + sep + tail, failed
	}
	room := width - ansi.StringWidth(head+sep+sep+tail) - 1
	line := d.LastLine
	if room < 8 {
		return head + sep + tail, failed
	}
	if ansi.StringWidth(line) > room {
		line = ansi.Truncate(line, room, "…")
	}
	return head + sep + line + sep + tail, failed
}
