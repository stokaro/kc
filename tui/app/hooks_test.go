package app_test

import (
	"io"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/stokaro/kc/tui/app"
	"github.com/stokaro/kc/tui/keys"
	"github.com/stokaro/kc/tui/modal"
	"github.com/stokaro/kc/tui/shell"
)

// tickMsg is a message the screen does not know; it goes to the panels.
type tickMsg struct{}

// program is what a program with rules of its own sees of the screen.
type program struct {
	*app.Screen
	extra   int
	got     []string
	updates []int
}

func newProgram(t *testing.T) *program {
	t.Helper()
	lp, _ := newPanel(t, "left")
	rp, _ := newPanel(t, "right")
	pr := &program{extra: 1}
	pr.Screen = app.New(t.Context(), lp, rp, app.Options{
		Layout: func(l app.Layout) app.Layout {
			l.Extra = pr.extra
			return l
		},
		Frame: func(l app.Layout) app.Frame {
			left, right := pr.Panel(0), pr.Panel(1)
			return app.Frame{
				Left:  left.Render(t.Context(), l.Width/2, l.DrawHeight(), true),
				Right: right.Render(t.Context(), l.Width-l.Width/2, l.DrawHeight(), false),
				Extra: slices.Repeat([]string{"command line"}, l.Extra),
				Keys:  "program keys",
			}
		},
		Route: func(r app.Route) app.Route {
			return app.Route{
				Prefixes: r.Prefixes,
				Panel: func(press tea.KeyPressMsg) (tea.Cmd, bool) {
					pr.got = append(pr.got, "key "+press.String())
					return nil, true
				},
			}
		},
		Mouse: func(tea.MouseMsg) (tea.Cmd, bool) {
			pr.got = append(pr.got, "mouse")
			return nil, true
		},
		Paste: func(msg tea.PasteMsg) (tea.Cmd, bool) {
			pr.got = append(pr.got, "paste "+msg.Content)
			return nil, true
		},
		UpdatePanel: func(i int, msg tea.Msg) tea.Cmd {
			pr.updates = append(pr.updates, i)
			return nil
		},
	})
	pr.Update(tea.WindowSizeMsg{Width: 40, Height: 10})
	return pr
}

// The program's options replace the screen's layout, frame and routing,
// and the screen keeps sizing the panels to the program's layout.
func TestScreenProgramOptions(t *testing.T) {
	pr := newProgram(t)
	if _, h := pr.Panel(0).FrameSize(); h != 8 {
		t.Errorf("the panels are %d rows high, want 8 with the program's row", h)
	}
	lines := strings.Split(ansi.Strip(pr.View().Content), "\n")
	if len(lines) != 10 || strings.TrimSpace(lines[8]) != "command line" || strings.TrimSpace(lines[9]) != "program keys" {
		t.Fatalf("the frame is not the program's:\n%s", strings.Join(lines, "\n"))
	}

	pr.Update(tea.KeyPressMsg{Code: tea.KeyDown})
	pr.Update(tea.MouseClickMsg{X: 3, Y: 3, Button: tea.MouseLeft})
	pr.Update(tea.PasteMsg{Content: "text"})
	if want := []string{"key down", "mouse", "paste text"}; !slices.Equal(pr.got, want) {
		t.Errorf("the program's steps got %v, want %v", pr.got, want)
	}
	pr.Update(tickMsg{})
	if !slices.Equal(pr.updates, []int{0, 1}) {
		t.Errorf("UpdatePanel got panels %v, want [0 1]", pr.updates)
	}

	// The program drops its row; Relayout gives the panels the room.
	pr.extra = 0
	pr.Relayout()
	if _, h := pr.Panel(0).FrameSize(); h != 9 {
		t.Errorf("after Relayout the panels are %d rows high, want 9", h)
	}
	if got := pr.Layout().Extra; got != 0 {
		t.Errorf("Layout().Extra = %d, want 0", got)
	}
}

// The Esc timeout ends the prefix the program's steps armed.
func TestScreenProgramPrefixes(t *testing.T) {
	pr := newProgram(t)
	pr.Prefixes().ArmEsc(time.Hour)
	timeout, ok := pr.Prefixes().EscTimeout()
	if !ok {
		t.Fatal("the Esc prefix does not wait")
	}
	pr.Update(timeout)
	if pr.Prefixes().Pending() != keys.NoPrefix {
		t.Error("the Esc timeout did not end the prefix the program armed")
	}
	if pr.Menu().IsOpen() {
		t.Error("the menu bar is open")
	}
	if pr.Split() != 50 {
		t.Errorf("Split() = %d, want 50", pr.Split())
	}
}

// A shell the program made is the screen's; SetShellFull covers the screen
// with it and returns to the panels without starting a shell.
func TestScreenProgramShell(t *testing.T) {
	lp, _ := newPanel(t, "left")
	rp, _ := newPanel(t, "right")
	term := shell.New(t.Context(), shell.Config{})
	s := app.New(t.Context(), lp, rp, app.Options{Terminal: term})
	t.Cleanup(func() { _ = s.Close() })
	s.Update(tea.WindowSizeMsg{Width: 40, Height: 10})
	if s.Shell() != term {
		t.Fatal("the screen did not take the program's shell")
	}
	s.SetShellFull(true)
	if !s.ShellFull() {
		t.Fatal("SetShellFull(true) left the panels on screen")
	}
	lines := strings.Split(ansi.Strip(s.View().Content), "\n")
	if !strings.Contains(lines[len(lines)-1], "Return to panels") {
		t.Errorf("no shell key bar on the last row: %q", lines[len(lines)-1])
	}
	s.SetShellFull(false)
	if s.ShellFull() || !strings.Contains(ansi.Strip(s.View().Content), "/left") {
		t.Error("SetShellFull(false) did not show the panels again")
	}
}

// shellInput records what the shell would read.
type shellInput struct {
	mu  sync.Mutex
	buf strings.Builder
}

func (s *shellInput) Write(p []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.buf.Write(p)
}

func (s *shellInput) Close() error { return nil }

func (s *shellInput) String() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.buf.String()
}

// Text pasted while a dialog is open is the dialog's. It used to reach the
// shell too, where a shell without bracketed paste runs each pasted line.
// A mouse event under a dialog is not the shell's either.
func TestScreenDialogKeepsInputFromTheShell(t *testing.T) {
	lp, _ := newPanel(t, "left")
	rp, _ := newPanel(t, "right")
	term := shell.New(t.Context(), shell.Config{})
	in := &shellInput{}
	out, outW := io.Pipe()
	if _, err := term.Attach(out, in); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = outW.Close() })
	s := app.New(t.Context(), lp, rp, app.Options{Terminal: term})
	t.Cleanup(func() { _ = s.Close() })
	s.Update(tea.WindowSizeMsg{Width: 40, Height: 10})
	rec := &recorder{}
	s.ShowWindow("ask", modal.NewWindow("Ask", rec, modal.EscOnce), 20, 5)

	s.Update(tea.PasteMsg{Content: "rm -rf x\n"})
	s.Update(tea.MouseClickMsg{Button: tea.MouseLeft, X: 2, Y: 2})
	if got := in.String(); got != "" {
		t.Errorf("the shell read %q while a dialog was open", got)
	}
	pasted := false
	for _, msg := range rec.msgs {
		if p, ok := msg.(tea.PasteMsg); ok && p.Content == "rm -rf x\n" {
			pasted = true
		}
	}
	if !pasted {
		t.Error("the dialog did not get the pasted text")
	}
}
