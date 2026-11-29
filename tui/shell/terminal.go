package shell

import (
	"context"
	"errors"
	"io"
	"os"
	"os/exec"
	"slices"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/creack/pty"
	"github.com/go-logr/logr"
	bubbleterm "github.com/taigrr/bubbleterm"
)

// Config is what a program gives its Terminal.
type Config struct {
	// Env returns the environment of the next shell. The terminal calls
	// it on the update loop at each start, so a new shell gets what the
	// program wants at that time. nil, or an empty result, starts the
	// shell with os.Environ(). TERM is xterm-256color either way: the
	// emulator understands what it describes.
	Env func() []string
	// HookRoot is the directory for the startup files of the status hook
	// (package hook), which makes bash, zsh, sh and fish 3 report the
	// exit status of each command. "" starts shells without the hook.
	HookRoot string
	// Status returns what the shell line shows while no shell runs. exit
	// is nil while a shell starts; otherwise it says how the last shell
	// ended and when the next one starts. nil shows nothing.
	Status func(exit *Exit) string
}

// Terminal is the embedded shell: the user's $SHELL on a pty the terminal
// owns, drawn by a terminal emulator full screen or as the one shell line
// under the panels. The update loop owns it: call every method there.
type Terminal struct {
	cfg Config
	// Bubbleterm terminal emulator
	terminal *bubbleterm.Model
	// pty is the master side of the shell's pty, which the emulator
	// reads and writes; watch follows the commands the shell runs and
	// job is what it last reported (job.go).
	pty   *os.File
	watch *shellWatch
	job   shellJobView
	// Terminal state
	width  int
	height int
	// Display state
	showPanels bool // Whether panels are visible
	// Input tracking
	hasTyped bool // Whether user has typed since last command
	line     shellLine
	// The shell's lifecycle (restart.go): the terminal starts a new shell
	// when one ends, and backs off when shells exit at once.
	shell shellLife
	// blurred keeps Blur over a restart: a new emulator starts focused.
	blurred bool
	// hookRoot is where the status hook goes, "" for none (Config.HookRoot).
	hookRoot string
	log      logr.Logger
	// cursor is the emulator cursor captured when the last frame arrived.
	// The emulator cursor is live while the text is the last frame, so a
	// live cursor can run ahead of the text (a blank cell shows first).
	cursor     *tea.Cursor
	haveCursor bool
}

// New returns a terminal that shows the shell line under the panels. Init
// starts its first shell. The terminal logs to the logger of ctx
// (logr.FromContextOrDiscard) and keeps no other use of it.
func New(ctx context.Context, cfg Config) *Terminal {
	return &Terminal{
		cfg:        cfg,
		width:      80,
		height:     24,
		showPanels: true, // Start with panels visible
		hasTyped:   false,
		hookRoot:   cfg.HookRoot,
		log:        logr.FromContextOrDiscard(ctx),
		shell:      shellLife{now: time.Now, quickExit: shellQuickExit, backoff: shellBackoff},
	}
}

// Init starts the shell.
func (t *Terminal) Init() tea.Cmd { return t.startShell() }

// shellCommand is the user's shell with the environment of Config.Env. It
// is built for each start, so a new shell gets the environment the program
// wants at that time.
func (t *Terminal) shellCommand() (*exec.Cmd, string) {
	shell := os.Getenv("SHELL")
	if shell == "" {
		shell = "/bin/bash" // fallback
	}
	// #nosec G204 G702 -- the embedded terminal runs the user's own $SHELL.
	cmd := exec.Command(shell)
	var env []string
	if t.cfg.Env != nil {
		env = t.cfg.Env()
	}
	if len(env) == 0 {
		env = os.Environ()
	}
	// The emulator understands what xterm-256color describes.
	env = append(slices.DeleteFunc(slices.Clone(env), func(e string) bool { return strings.HasPrefix(e, "TERM=") }), "TERM=xterm-256color")
	cmd.Env = env
	return cmd, shell
}

// SetHookRoot sets where the status hook goes for the shells started from
// now on; "" starts them without it (Config.HookRoot).
func (t *Terminal) SetHookRoot(root string) { t.hookRoot = root }

// Update handles a message for the shell: a resize, a key, a paste, a
// mouse event or the emulator's output. Keys and pastes reach the shell
// before Update returns. Update handles the terminal's lifecycle messages
// as Lifecycle does, without the event.
func (t *Terminal) Update(msg tea.Msg) tea.Cmd {
	if cmd, _, ok := t.Lifecycle(msg); ok {
		return cmd
	}
	// Handle window resize events
	if msg, ok := msg.(tea.WindowSizeMsg); ok {
		msg.Width = max(1, msg.Width)
		msg.Height = max(1, msg.Height)

		t.width = msg.Width
		t.height = msg.Height
		if t.terminal != nil {
			model, cmd := t.terminal.Update(msg)
			t.terminal = updatedModel(t.terminal, model)
			return tea.Batch(cmd, resizePTY(t.pty, msg.Width, msg.Height))
		}
		return nil
	}

	// Always update bubbleterm first to check process status
	//nolint:nestif // paste, mouse and key input to the PTY differ only in small steps
	if t.terminal != nil {
		if paste, ok := msg.(tea.PasteMsg); ok {
			if t.showPanels || t.hasTyped {
				t.hasTyped = true
				t.line.paste(paste.Content)
			} else {
				t.line.invalidate()
			}
			return WriteNow(t.terminal.SendInput(PasteInput(paste.Content)))
		}
		// Swallow mouse events while panels are visible to avoid sending
		// mouse escape sequences into the PTY (which shows up as garbage
		// in the 2-line terminal view). In fullscreen terminal mode, let
		// mouse events pass through to bubbleterm only if the app requested it.
		// In fullscreen mode bubbleterm and the app in the terminal decide
		// whether to act on mouse events.
		if _, ok := msg.(tea.MouseMsg); ok && t.showPanels {
			// Panels visible → ignore mouse for PTY; panels handle mouse themselves
			return nil
		}
		model, cmd := t.terminal.Update(translateKeyForTerminal(msg))
		t.terminal = updatedModel(t.terminal, model)
		if _, isKey := msg.(tea.KeyMsg); isKey {
			t.trackTyped(msg)
			return WriteNow(cmd)
		}
		if _, isMouse := msg.(tea.MouseMsg); !isMouse {
			// A poll result (or other emulator message): take the cursor
			// that belongs to this frame.
			t.snapshotCursor()
		}

		return cmd
	}

	return nil
}

// updatedModel returns the model that bubbleterm's Update returned, or the
// current one when it returned another type.
func updatedModel(current *bubbleterm.Model, next tea.Model) *bubbleterm.Model {
	if m, ok := next.(*bubbleterm.Model); ok {
		return m
	}
	return current
}

// View renders the terminal
func (t *Terminal) View() tea.View {
	if t.terminal == nil {
		// No shell runs: the status says why, on the one shell line under
		// the panels or wrapped across the full-screen terminal.
		if t.showPanels {
			view, cur := t.renderInlineViewWithCursor()
			return viewWithCursor(view, cur)
		}
		return viewWithCursor(ansi.Wrap(t.statusText(), max(1, t.width), ""), nil)
	}

	if t.showPanels {
		view, cur := t.renderInlineViewWithCursor()
		return viewWithCursor(view, cur)
	}

	terminalView, cursor := t.terminalView()
	return viewWithCursor(terminalView, cursor)
}

func viewWithCursor(content string, cursor *tea.Cursor) tea.View {
	view := tea.NewView(content)
	view.Cursor = cursor
	return view
}

// InlineLines is the height of the shell area shown under the panels.
// Like the Midnight Commander command line it is a single line: the line
// with the shell cursor.
const InlineLines = 1

// renderInlineViewWithCursor renders the inline shell area and returns its cursor.
func (t *Terminal) renderInlineViewWithCursor() (string, *tea.Cursor) {
	if t.terminal == nil {
		// No shell runs: say why, and when the next one starts, on one
		// line cut to the terminal's width. It is not padded: before the
		// first resize the width is a guess, and the program pads the line.
		return ansi.Truncate(t.statusText(), max(1, t.width), "…"), nil
	}

	terminalView, termCur := t.terminalView()
	return renderInlineFrom(terminalView, termCur, t.width, InlineLines)
}

func (t *Terminal) terminalView() (string, *tea.Cursor) {
	if t.terminal == nil {
		return "", nil
	}
	view := t.terminal.View()
	if t.haveCursor {
		return view.Content, cloneCursor(t.cursor)
	}
	return view.Content, EmulatorCursor(t.terminal)
}

// renderInlineFrom cuts height lines out of a full terminal view. With a
// cursor it shows the cursor line and the lines above it, and moves the cursor
// to the last line; without one it shows the last lines of the view. The
// result always has exactly height lines rendered to width.
func renderInlineFrom(terminalView string, termCur *tea.Cursor, width, height int) (string, *tea.Cursor) {
	if height < 1 {
		height = 1
	}
	terminalLines := strings.Split(terminalView, "\n")
	render := func(lines []string) string {
		return lipgloss.NewStyle().
			Width(width).
			Height(height).
			Render(strings.Join(lines, "\n"))
	}

	if termCur == nil {
		start := max(0, len(terminalLines)-height)
		lines := append([]string(nil), terminalLines[start:]...)
		for len(lines) < height {
			lines = append(lines, "")
		}
		return render(lines), nil
	}

	y := clampInt(termCur.Y, 0, len(terminalLines)-1)
	start := max(0, y+1-height)
	lines := append([]string(nil), terminalLines[start:y+1]...)
	for len(lines) < height {
		lines = append([]string{""}, lines...)
	}
	cur := *termCur
	cur.Y = height - 1
	cur.Blink = true
	return render(lines), &cur
}

// snapshotCursor stores the emulator cursor for the frame just applied.
func (t *Terminal) snapshotCursor() {
	if t.terminal == nil {
		return
	}
	t.cursor = EmulatorCursor(t.terminal)
	t.haveCursor = true
}

// WriteNow runs a bubbleterm input command at once. bubbleterm returns
// writes to its terminal as tea.Cmds, and Bubble Tea runs commands
// concurrently, so fast typing could reach the shell out of order ("echo"
// became "ehco"). The write is a short pty write; an error message is
// still delivered.
func WriteNow(cmd tea.Cmd) tea.Cmd {
	if cmd == nil {
		return nil
	}
	msg := cmd()
	if msg == nil {
		return nil
	}
	return func() tea.Msg { return msg }
}

// EmulatorCursor reads the cursor of a bubbleterm model, nil when hidden.
func EmulatorCursor(term *bubbleterm.Model) *tea.Cursor {
	if term == nil || term.GetEmulator() == nil {
		return nil
	}
	pos, show := term.GetEmulator().Cursor()
	if !show {
		return nil
	}
	return tea.NewCursor(pos.X, pos.Y)
}

func cloneCursor(c *tea.Cursor) *tea.Cursor {
	if c == nil {
		return nil
	}
	cp := *c
	return &cp
}

// trackTyped records whether the user typed into the inline shell line.
func (t *Terminal) trackTyped(msg tea.Msg) {
	if press, ok := msg.(tea.KeyPressMsg); ok {
		switch {
		case press.String() == "enter", press.String() == "ctrl+c":
			// Both end the shell line, in the full-screen terminal too.
			if press.String() == "enter" {
				t.lineEntered()
			}
			t.line.reset()
			t.hasTyped = false
			return
		case t.showPanels || t.hasTyped:
			// Text typed under the panels is still on the shell line in
			// the full-screen terminal until Enter or C-c.
			t.line.key(press)
		default:
			// Otherwise a key in the full-screen terminal may go to
			// another program (after Enter, say); the terminal stops
			// following.
			t.line.invalidate()
		}
	}
	if !t.showPanels {
		return
	}
	if key, ok := msg.(tea.KeyMsg); ok {
		// Enter runs the command and gives the keys back to the panels.
		t.hasTyped = key.String() != "enter"
	}
}

// PasteInput prepares pasted text for a terminal. Multi-line text is
// wrapped in bracketed paste markers so a shell does not run each line as
// it arrives; shells with line editing (zsh, bash 5.1+, fish) enable
// bracketed paste. Single-line text is sent as is, which is safe either
// way.
func PasteInput(content string) string {
	if !strings.ContainsAny(content, "\r\n") {
		return content
	}
	content = strings.ReplaceAll(content, "\r\n", "\r")
	content = strings.ReplaceAll(content, "\n", "\r")
	return "\x1b[200~" + content + "\x1b[201~"
}

// translateKeyForTerminal returns the message unchanged: Bubble Tea v2 key
// messages reach the terminal as they are.
func translateKeyForTerminal(msg tea.Msg) tea.Msg {
	return msg
}

// SetShowPanels sets whether panels are visible: false draws the terminal
// full screen.
func (t *Terminal) SetShowPanels(show bool) {
	t.showPanels = show
	// Ensure proper focus when switching modes
	if !show {
		// When going to fullscreen mode, focus the terminal
		t.Focus()
	}
	// Terminal dimensions are managed by the program through WindowSizeMsg forwarding
}

// Focus sets focus on the terminal
func (t *Terminal) Focus() {
	t.blurred = false
	if t.terminal != nil {
		t.terminal.Focus()
		// Also ensure the terminal is focused by calling it again
		// This helps with some focus issues
		t.terminal.Focus()
	}
}

// Blur removes focus from the terminal
func (t *Terminal) Blur() {
	t.blurred = true
	if t.terminal != nil {
		t.terminal.Blur()
	}
}

// Focused returns whether the terminal is focused
func (t *Terminal) Focused() bool {
	if t.terminal != nil {
		return t.terminal.Focused()
	}
	return false
}

// HasInput returns whether the terminal has non-empty input. When the
// terminal knows the shell line, an erased or blank line counts as empty;
// otherwise any key typed since the last Enter or C-c counts.
func (t *Terminal) HasInput() bool {
	if !t.hasTyped {
		return false
	}
	if line, ok := t.line.current(); ok {
		return strings.TrimSpace(line) != ""
	}
	return true
}

// ClearTyped resets the typed flag (used to return focus to panels).
func (t *Terminal) ClearTyped() { t.hasTyped = false }

// Line returns the text typed on the shell line since the last command,
// and false when the terminal cannot know it: after a key such as Tab or
// an arrow, the shell's line editor changed the line in a way the terminal
// does not follow.
func (t *Terminal) Line() (string, bool) { return t.line.current() }

// DiscardLine clears the shell's input line with C-u (kill the line in
// bash, zsh and fish with the cursor at the end) and returns the focus to
// the panels.
func (t *Terminal) DiscardLine() tea.Cmd {
	t.line.reset()
	t.hasTyped = false
	if t.terminal == nil {
		return nil
	}
	return WriteNow(t.terminal.SendInput("\x15"))
}

// Attach shows a terminal emulator that draws what it reads from r and
// writes keys to w, in place of a shell. It is for a program that runs the
// other side itself, and for tests that watch what reaches the shell. Call
// it before Init, while no shell runs; the returned command starts the
// emulator's polling. Close closes the emulator, which closes w.
func (t *Terminal) Attach(r io.Reader, w io.WriteCloser) (tea.Cmd, error) {
	if t.terminal != nil {
		return nil, errors.New("attach a terminal: a shell runs")
	}
	model, err := bubbleterm.NewWithPipes(t.width, t.height, r, w)
	if err != nil {
		return nil, err
	}
	model.SetAutoPoll(true)
	if t.blurred {
		model.Blur()
	}
	t.terminal = model
	return model.Init(), nil
}

// Close shuts down the underlying emulator/PTY: the emulator's read loop
// ends, the shell gets a hangup, the watch of its commands stops, and the
// command that waits for the shell returns no message.
func (t *Terminal) Close() error {
	if t == nil || t.terminal == nil {
		return nil
	}
	if t.watch != nil {
		t.watch.stop()
	}
	return t.terminal.Close()
}

// resizePTY gives the shell's pty the size of the emulator. The emulator
// resizes only its screen when the terminal owns the pty.
func resizePTY(ptmx *os.File, cols, rows int) tea.Cmd {
	if ptmx == nil {
		return nil
	}
	return func() tea.Msg {
		_ = pty.Setsize(ptmx, ptySize(cols, rows)) // The shell may be gone already.
		return nil
	}
}

// lineEntered tells the watch that Enter ran the shell line, with its text
// when the terminal knows it. An empty line runs nothing.
func (t *Terminal) lineEntered() {
	if t.watch == nil {
		return
	}
	text, known := t.line.current()
	if known && strings.TrimSpace(text) == "" {
		return
	}
	t.watch.enter(text)
}

// Running is the command the shell runs, while it shows as running (it
// has run for half a second), and false when none runs. The command is ""
// when the terminal does not know it.
func (t *Terminal) Running() (string, bool) {
	if t == nil || t.terminal == nil {
		return "", false
	}
	return t.job.command, t.job.running
}

// shellJob applies a report of the watch of shell gen. It returns the
// command that waits for the next report, and the end of a command that
// was not reported before (seq 0 when there is none). ok is false for a
// report about an earlier shell.
func (t *Terminal) shellJob(msg shellJobMsg) (next tea.Cmd, done shellDone, ok bool) {
	if t.watch == nil || msg.gen != t.watch.gen || msg.gen != t.shell.gen {
		return nil, shellDone{}, false
	}
	if msg.view.done.seq > t.job.done.seq {
		done = msg.view.done
	}
	t.job = msg.view
	return t.watch.wait(), done, true
}

func clampInt(v, minVal, maxVal int) int {
	if v < minVal {
		return minVal
	}
	if v > maxVal {
		return maxVal
	}
	return v
}
