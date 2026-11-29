package shell

import (
	"fmt"
	"os"
	"os/exec"
	"syscall"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/creack/pty"
	"github.com/go-logr/logr"
	bubbleterm "github.com/taigrr/bubbleterm"
	"github.com/taigrr/bubbleterm/emulator"

	"github.com/stokaro/kc/tui/shell/hook"
)

// The embedded shell does not end the program. When it exits, with exit
// or C-d on an empty line, the terminal starts a new one and reports it
// (Exit). A shell that exits at once (a SHELL that does not run, an rc
// file that exits) starts again after a delay that doubles, and after
// shellMaxQuickExits such exits in a row the terminal stops starting
// shells until StartNow. The stop also bounds a leak: bubbleterm v0.3.5
// leaves the goroutine that drains terminal responses blocked on its
// emulator after Close, so each new shell keeps the old emulator in
// memory, and a SHELL that cannot start would grow the program for hours.

const (
	// shellQuickExit: a shell that ran less than this exited at once.
	shellQuickExit = 2 * time.Second
	// shellBackoff is the delay after the second quick exit in a row; it
	// doubles with each further one. The first restarts at once.
	shellBackoff = time.Second
	// shellMaxQuickExits is how many shells in a row may exit at once
	// before the terminal stops starting them.
	shellMaxQuickExits = 5
)

// Exit is how a shell ended and what the terminal does next.
type Exit struct {
	// Command is the shell, as the terminal started it.
	Command string
	// Err says why the shell or its terminal did not start.
	Err error
	// Status is how a failed shell ended, as "exit status 127"; "" when
	// it exited with status 0.
	Status string
	// Quick is true for a shell that did not start or ran less than two
	// seconds.
	Quick bool
	// QuickExits counts the shells in a row that exited at once, this one
	// included.
	QuickExits int
	// Delay is how long the terminal waits before it starts the next
	// shell; 0 when it started one at once.
	Delay time.Duration
	// Stopped is true when the terminal stopped starting shells after
	// too many quick exits in a row. StartNow starts one again.
	Stopped bool
}

// Done is a command of the shell that ended.
type Done struct {
	// Command is the command line, "" when the terminal does not know it.
	Command string
	// Status is the exit status when HaveStatus is true: the shell
	// reported it with an OSC 133 D mark (package hook).
	Status     int
	HaveStatus bool
	// LastLine is the last line the command printed that is not blank,
	// without escape sequences.
	LastLine string
}

// Event is what Lifecycle reports for the program to tell the user.
type Event struct {
	// Exit is set when a shell ended.
	Exit *Exit
	// Done is set when a command of the shell ended that was not
	// reported before.
	Done *Done
}

// shellExitedMsg reports that the shell started as number gen ended, or
// did not start.
type shellExitedMsg struct {
	gen int
	// err says why the shell or its terminal did not start.
	err error
	// status is how a failed shell ended, as "exit status 127"; empty
	// when it exited with status 0.
	status string
}

// shellRestartMsg starts the next shell when the delay after shell gen is
// over.
type shellRestartMsg struct{ gen int }

// Background makes the lifecycle messages reach the terminal whatever
// covers the screen (app.Background): a shell that ended is replaced
// while a dialog is open.
func (shellExitedMsg) Background()  {}
func (shellRestartMsg) Background() {}
func (shellJobMsg) Background()     {}

// shellLife is the lifecycle of the embedded shell. The update loop owns
// it.
type shellLife struct {
	// gen counts shell starts; a message about an earlier shell is stale.
	gen     int
	name    string // the command of the last shell, for the reports
	started time.Time
	running bool // the shell gen runs: its exit is still to come
	waiting bool // a delay runs; shellRestartMsg{gen} starts the next shell
	stopped bool // too many quick exits: no shell until StartNow
	// quickExits counts the shells in a row that exited at once.
	quickExits int
	// exit is how the last shell ended while no shell runs (waiting or
	// stopped), for the text in place of the shell line; nil otherwise.
	exit *Exit

	now       func() time.Time
	quickExit time.Duration
	backoff   time.Duration
}

func (s *shellLife) clock() time.Time {
	if s.now == nil {
		return time.Now()
	}
	return s.now()
}

// statusText is what the shell line shows while no shell runs.
func (t *Terminal) statusText() string {
	if t.cfg.Status == nil {
		return ""
	}
	return t.cfg.Status(t.shell.exit)
}

// shellRestartDelay is how long the terminal waits before it starts the
// next shell after quickExits shells in a row exited at once, and false
// when it stops starting them: 0, 0, base, 2*base, 4*base, stop.
func shellRestartDelay(quickExits int, base time.Duration) (time.Duration, bool) {
	switch {
	case quickExits >= shellMaxQuickExits:
		return 0, false
	case quickExits <= 1:
		return 0, true
	default:
		return base << (quickExits - 2), true
	}
}

// startShell starts a new shell on a new pty in a new emulator. macOS
// revokes a pty when its session leader exits, so a shell never reuses
// the pty or the emulator of the one before it. The terminal opens the pty
// itself: the emulator reads it through the shell's watch, which follows
// the commands the shell runs.
func (t *Terminal) startShell() tea.Cmd {
	s := &t.shell
	cmd, name := t.shellCommand()
	s.gen++
	gen := s.gen
	s.name = name
	s.started = s.clock()
	s.running, s.waiting, s.stopped = true, false, false
	s.exit = nil
	t.line.reset()
	t.hasTyped = false
	t.cursor, t.haveCursor = nil, false
	t.job = shellJobView{}
	if t.log.GetSink() != nil {
		t.log.Info("starting terminal shell", "command", name, "start", gen)
	}
	ptmx, tty, err := pty.Open()
	if err != nil {
		// No terminal (no pty): it counts as a shell that exited at once.
		t.terminal, t.pty, t.watch = nil, nil, nil
		return func() tea.Msg { return shellExitedMsg{gen: gen, err: fmt.Errorf("open a terminal: %w", err)} }
	}
	_ = pty.Setsize(ptmx, ptySize(t.width, t.height))
	watch := newShellWatch(gen, ptyForeground(ptmx), processCommandLine)
	// The emulator writes keys to ptmx and closes it when the terminal
	// closes the emulator; that ends the read loop and hangs up the shell.
	model, err := bubbleterm.NewWithPipes(t.width, t.height, shellReader{r: ptmx, watch: watch}, ptmx)
	if err != nil {
		_ = ptmx.Close()
		_ = tty.Close()
		t.terminal, t.pty, t.watch = nil, nil, nil
		return func() tea.Msg { return shellExitedMsg{gen: gen, err: fmt.Errorf("open a terminal: %w", err)} }
	}
	// bubbleterm polls by blocking until the emulator reports a change, so
	// output (including the echo of typed keys) shows up without a timer.
	model.SetAutoPoll(true)
	if t.blurred {
		model.Blur()
	}
	t.terminal, t.pty, t.watch = model, ptmx, watch
	start := shellHook{root: t.hookRoot, log: t.log}
	return tea.Batch(model.Init(), runShell(gen, model.GetEmulator(), cmd, tty, watch, start), watch.wait())
}

// shellHook adds the status hook (package hook) to the start of a shell
// when root is set. runShell applies it off the update loop, as it may
// write the hook's startup file.
type shellHook struct {
	root string
	log  logr.Logger
}

// apply changes cmd so that the shell sends OSC 133 marks with the exit
// status of its commands. A shell the hook does not know, and a hook the
// terminal cannot write, leave the start as it was.
func (h shellHook) apply(cmd *exec.Cmd) {
	if h.root == "" {
		return
	}
	shell, err := hook.Prepare(cmd, h.root)
	switch {
	case err != nil:
		h.log.Error(err, "shell integration failed; starting the shell without it", "shell", string(shell))
	case shell == hook.Unknown:
		h.log.Info("shell integration: unknown shell, starting it unchanged", "command", cmd.Path)
	default:
		h.log.Info("shell integration", "shell", string(shell), "args", cmd.Args[1:])
	}
}

// ptySize is the window size the terminal gives the shell's pty, with the
// cell size bubbleterm assumes.
func ptySize(cols, rows int) *pty.Winsize {
	cols, rows = min(max(cols, 1), 0xffff/8), min(max(rows, 1), 0xffff/16)
	// #nosec G115 -- clamped to fit in 16 bits.
	return &pty.Winsize{Cols: uint16(cols), Rows: uint16(rows), X: uint16(cols * 8), Y: uint16(rows * 16)}
}

// runShell starts cmd on the pty whose terminal side is tty, with the
// status hook when start has a root, and reports the shell's end. The
// shell leads a new session with tty as its controlling terminal. The
// terminal keeps no copy of tty, so the emulator's read loop sees the end
// of the pty when the shell and its children are gone.
// The goroutine of the command ends with the shell, or when the terminal
// closes the emulator.
func runShell(gen int, emu *emulator.Emulator, cmd *exec.Cmd, tty *os.File, watch *shellWatch, start shellHook) tea.Cmd {
	return func() tea.Msg {
		start.apply(cmd)
		cmd.Stdin, cmd.Stdout, cmd.Stderr = tty, tty, tty
		if cmd.SysProcAttr == nil {
			cmd.SysProcAttr = &syscall.SysProcAttr{}
		}
		cmd.SysProcAttr.Setsid = true
		cmd.SysProcAttr.Setctty = true
		err := cmd.Start()
		_ = tty.Close()
		if err != nil {
			watch.stop()
			select {
			case <-emu.Done():
				// The program closed the terminal before the shell
				// started; on Linux Start then fails to set the
				// controlling terminal. Nothing to report or replace.
				return nil
			default:
			}
			return shellExitedMsg{gen: gen, err: err}
		}
		watch.start(cmd.Process.Pid)
		exited := make(chan struct{})
		go func() {
			_ = cmd.Wait() // The status is read from ProcessState below.
			close(exited)
		}()
		select {
		case <-exited:
		case <-emu.Done():
		}
		watch.stop()
		select {
		case <-emu.Done():
			// The program closed the terminal, quitting: nothing to
			// replace.
			return nil
		default:
		}
		msg := shellExitedMsg{gen: gen}
		if ps := cmd.ProcessState; ps != nil && !ps.Success() {
			msg.status = ps.String()
		}
		return msg
	}
}

// shellEnded replaces the shell msg reports: at once, after a delay, or
// not until StartNow. It returns the command that starts the next shell,
// now or after the delay, and how the shell ended. ok is false for a
// message about an earlier shell.
func (t *Terminal) shellEnded(msg shellExitedMsg) (next tea.Cmd, exit Exit, ok bool) {
	s := &t.shell
	if msg.gen != s.gen || !s.running {
		return nil, Exit{}, false
	}
	s.running = false
	ran := s.clock().Sub(s.started)
	quick := msg.err != nil || ran < s.quickExit
	if quick {
		s.quickExits++
	} else {
		s.quickExits = 0
	}
	if t.terminal != nil {
		// Its pty is dead; closing it stops the emulator's read loop.
		_ = t.terminal.Close()
		t.terminal = nil
	}
	if t.watch != nil {
		t.watch.stop()
	}
	t.pty, t.watch, t.job = nil, nil, shellJobView{}
	if t.log.GetSink() != nil {
		t.log.Info("terminal shell ended", "command", s.name, "start", s.gen, "ran", ran.Round(time.Millisecond).String(),
			"status", msg.status, "error", fmt.Sprint(msg.err), "quickExits", s.quickExits)
	}
	exit = Exit{Command: s.name, Err: msg.err, Status: msg.status, Quick: quick, QuickExits: s.quickExits}
	delay, again := shellRestartDelay(s.quickExits, s.backoff)
	switch {
	case !again:
		s.stopped = true
		exit.Stopped = true
		s.exit = &exit
		return nil, exit, true
	case delay > 0:
		s.waiting = true
		exit.Delay = delay
		s.exit = &exit
		gen := s.gen
		tick := tea.Tick(delay, func(time.Time) tea.Msg { return shellRestartMsg{gen: gen} })
		return tick, exit, true
	default:
		return t.startShell(), exit, true
	}
}

// shellRestart starts the next shell when its delay is over.
func (t *Terminal) shellRestart(msg shellRestartMsg) tea.Cmd {
	if msg.gen != t.shell.gen || !t.shell.waiting {
		return nil
	}
	return t.startShell()
}

// Down reports whether no shell runs: the terminal waits before it starts
// the next one, or stopped starting them.
func (t *Terminal) Down() bool { return t.shell.waiting || t.shell.stopped }

// StartNow starts a shell while none runs, as C-o does in kc. After the
// terminal stopped starting shells, the new one gets one try: if it exits
// at once too, the terminal stops again.
func (t *Terminal) StartNow() tea.Cmd {
	if !t.Down() {
		return nil
	}
	if t.shell.stopped {
		t.shell.quickExits = shellMaxQuickExits - 1
	}
	return t.startShell()
}

// Lifecycle handles the terminal's own messages: a shell that ended, the
// end of a restart delay and a report on the commands the shell runs. ok
// is false for any other message. A program passes these messages to
// Lifecycle whatever covers the screen, so that a shell that ended is
// replaced; ev says what it may tell the user. A message about an earlier
// shell changes nothing.
func (t *Terminal) Lifecycle(msg tea.Msg) (cmd tea.Cmd, ev Event, ok bool) {
	switch msg := msg.(type) {
	case shellExitedMsg:
		next, exit, ok := t.shellEnded(msg)
		if !ok {
			return nil, Event{}, true
		}
		return next, Event{Exit: &exit}, true
	case shellRestartMsg:
		return t.shellRestart(msg), Event{}, true
	case shellJobMsg:
		next, done, ok := t.shellJob(msg)
		if !ok {
			return nil, Event{}, true
		}
		if done.seq > 0 {
			ev.Done = &Done{Command: done.command, Status: done.status, HaveStatus: done.haveStatus, LastLine: done.lastLine}
		}
		return next, ev, true
	}
	return nil, Event{}, false
}
