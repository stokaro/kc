package app_test

import (
	"context"
	"slices"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/stokaro/kc/tui/app"
	"github.com/stokaro/kc/tui/keys"
	"github.com/stokaro/kc/tui/modal"
	"github.com/stokaro/kc/tui/panel"
)

// note is a widget that shows its text and records the keys it gets.
type note struct {
	text string
	keys []string
}

func (n *note) Init(context.Context) tea.Cmd { return nil }

func (n *note) Update(_ context.Context, msg tea.Msg) (tea.Cmd, bool) {
	if k, ok := msg.(tea.KeyPressMsg); ok {
		n.keys = append(n.keys, k.String())
		return nil, true
	}
	return nil, false
}

func (n *note) View(context.Context, panel.Frame) tea.View { return tea.NewView(n.text) }
func (n *note) SetFocus(context.Context, bool)             {}
func (n *note) Teardown(context.Context)                   {}

func newPanel(t *testing.T, text string) (*panel.Panel, *note) {
	t.Helper()
	w := &note{text: text}
	p := panel.New(panel.Hooks{})
	p.RegisterMode(panel.ModeList, "List", func() panel.Widget { return w })
	p.SetPath("/" + text)
	return p, w
}

// recorder is a dialog's content that records the messages it gets.
type recorder struct{ msgs []tea.Msg }

func (r *recorder) Init() tea.Cmd { return nil }
func (r *recorder) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	r.msgs = append(r.msgs, msg)
	return r, nil
}
func (r *recorder) View() tea.View { return tea.NewView("dialog") }

type testScreen struct {
	*app.Screen
	left, right *note
	ran         []string
}

func newScreen(t *testing.T) *testScreen {
	t.Helper()
	lp, lw := newPanel(t, "left")
	rp, rw := newPanel(t, "right")
	ts := &testScreen{left: lw, right: rw}
	var m keys.Map
	bind := func(name string) {
		if err := m.Bind(name, func() tea.Cmd { ts.ran = append(ts.ran, name); return nil }); err != nil {
			t.Fatal(err)
		}
	}
	bind("F3")
	bind("C-x d")
	bind("M-x")
	ts.Screen = app.New(t.Context(), lp, rp, app.Options{
		FunctionKeys: func(f app.Focus) keys.Bar {
			return keys.Bar{Slots: []keys.Slot{{Key: " 3", Label: "View", Enabled: true}, {Key: "10", Label: "Quit", Enabled: true}}}
		},
		Menus:   testMenus,
		MenuBar: true,
		Keys:    &m,
	})
	ts.Update(tea.WindowSizeMsg{Width: 40, Height: 10})
	return ts
}

func (ts *testScreen) press(code rune, text string, mod tea.KeyMod) {
	ts.Update(tea.KeyPressMsg{Code: code, Text: text, Mod: mod})
}

func (ts *testScreen) view() string { return ansi.Strip(ts.View().Content) }

func TestScreenDraws(t *testing.T) {
	ts := newScreen(t)
	lines := strings.Split(ts.view(), "\n")
	if len(lines) != 10 {
		t.Fatalf("the screen has %d rows, want 10:\n%s", len(lines), ts.view())
	}
	if !strings.Contains(lines[0], "Left") || !strings.Contains(lines[0], "File") {
		t.Errorf("no menu bar titles on the top row: %q", lines[0])
	}
	if !strings.Contains(lines[1], "/left") || !strings.Contains(lines[1], "/right") {
		t.Errorf("the panels are not side by side: %q", lines[1])
	}
	if !strings.Contains(lines[9], "View") || !strings.Contains(lines[9], "Quit") {
		t.Errorf("no function key bar on the last row: %q", lines[9])
	}
}

// Tab moves the focus, the program's keys run their bindings, C-x and Esc
// prefixes reach the bindings, and other keys go to the focused panel.
func TestScreenKeys(t *testing.T) {
	ts := newScreen(t)
	ts.press(tea.KeyDown, "", 0)
	ts.press(tea.KeyTab, "", 0)
	if ts.Focus().Panel != 1 {
		t.Fatalf("Tab left the focus on panel %d", ts.Focus().Panel)
	}
	ts.press(tea.KeyUp, "", 0)
	if !slices.Equal(ts.left.keys, []string{"down"}) || !slices.Equal(ts.right.keys, []string{"up"}) {
		t.Errorf("panel keys: left %v, right %v", ts.left.keys, ts.right.keys)
	}

	ts.press(tea.KeyF3, "", 0)
	ts.press('x', "", tea.ModCtrl)
	ts.press('d', "d", 0)
	ts.press(tea.KeyEscape, "", 0)
	ts.press('x', "x", 0)
	if want := []string{"F3", "C-x d", "M-x"}; !slices.Equal(ts.ran, want) {
		t.Errorf("bindings ran %v, want %v", ts.ran, want)
	}

	ts.press('u', "", tea.ModCtrl)
	if ts.Focus().Panel != 0 {
		t.Errorf("C-u did not keep the focus on the panel it was on")
	}
	if line := strings.Split(ts.view(), "\n")[1]; strings.Index(line, "/right") > strings.Index(line, "/left") {
		t.Errorf("C-u did not swap the panels: %q", line)
	}
}

// F9 opens the menu bar, which then takes every key; Esc closes it.
func TestScreenMenu(t *testing.T) {
	ts := newScreen(t)
	ts.press(tea.KeyF9, "", 0)
	ts.press(tea.KeyF3, "", 0)
	if len(ts.ran) != 0 {
		t.Errorf("a key reached the program behind the open menu: %v", ts.ran)
	}
	ts.press(tea.KeyDown, "", 0)
	if !strings.Contains(ts.view(), "Listing") {
		t.Fatalf("F9 and Down did not drop the menu down:\n%s", ts.view())
	}
	if len(ts.left.keys) != 0 {
		t.Errorf("a key reached the panel behind the open menu: %v", ts.left.keys)
	}
	ts.press(tea.KeyEscape, "", 0)
	ts.press(tea.KeyEscape, "", 0)
	if strings.Contains(ts.view(), "Listing") {
		t.Errorf("Esc did not close the menu:\n%s", ts.view())
	}
}

// An open dialog takes the keys; a background message reaches the program
// past it and goes to each open dialog too.
func TestScreenDialog(t *testing.T) {
	ts := newScreen(t)
	rec := &recorder{}
	w := modal.NewWindow("Ask", rec, modal.EscOnce)
	ts.ShowWindow("ask", w, 20, 5)
	if !strings.Contains(ts.view(), "dialog") || !strings.Contains(ts.view(), "/left") {
		t.Fatalf("the window is not drawn over the panels:\n%s", ts.view())
	}
	ts.press(tea.KeyF3, "", 0)
	ts.press('q', "q", 0)
	if len(ts.ran) != 0 || len(ts.left.keys) != 0 {
		t.Errorf("keys passed the dialog: ran %v, panel %v", ts.ran, ts.left.keys)
	}
	ts.Update(answerMsg{})
	var got []tea.Msg
	for _, msg := range rec.msgs {
		if _, ok := msg.(answerMsg); ok {
			got = append(got, msg)
		}
	}
	if len(got) != 1 {
		t.Errorf("the dialog got the background message %d times, want 1", len(got))
	}
	ts.Hide("ask")
	if strings.Contains(ts.view(), "dialog") {
		t.Errorf("Hide left the window on screen")
	}
}

// A click on a function key presses it; a click on a menu title opens that
// menu.
func TestScreenMouse(t *testing.T) {
	ts := newScreen(t)
	bar := strings.Split(ts.view(), "\n")[9]
	x := strings.Index(bar, "View")
	ts.Update(tea.MouseReleaseMsg{X: x, Y: 9, Button: tea.MouseLeft})
	if !slices.Equal(ts.ran, []string{"F3"}) {
		t.Errorf("a click on F3 ran %v", ts.ran)
	}
	x = strings.Index(strings.Split(ts.view(), "\n")[0], "File")
	ts.Update(tea.MouseClickMsg{X: x, Y: 0, Button: tea.MouseLeft})
	if !strings.Contains(ts.view(), "F3") || !strings.Contains(ts.view(), "View") {
		t.Errorf("a click on File did not open its menu:\n%s", ts.view())
	}
}

func TestScreenSplit(t *testing.T) {
	ts := newScreen(t)
	ts.press(tea.KeyTab, "", 0)
	ts.SetSplit(100)
	if ts.Focus().Panel != 0 {
		t.Errorf("the focus stayed on the hidden panel")
	}
	if strings.Contains(ts.view(), "/right") {
		t.Errorf("the hidden panel is drawn")
	}
	ts.press(tea.KeyTab, "", 0)
	if ts.Focus().Panel != 0 {
		t.Errorf("Tab moved the focus to the hidden panel")
	}
}
