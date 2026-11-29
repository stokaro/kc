package modal

import (
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

// escPress is a lone Esc.
var escPress = tea.KeyPressMsg{Code: tea.KeyEsc}

// openWindow returns a shown window with policy esc over a 60x10 screen.
func openWindow(esc EscPolicy) (*Window, *keyRecorder) {
	rec := &keyRecorder{}
	w := NewWindow("dialog", rec, esc)
	w.SetDimensions(60, 10)
	w.SetEscTimeout(time.Millisecond)
	w.Show()
	return w, rec
}

func TestEscPolicies(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name         string
		esc          EscPolicy
		openAfterEsc bool // a lone Esc leaves the window open
		openAfterOut bool // ... and so does its timeout
		escClose     bool // the key bar shows "Esc Close"
		marker       bool // the key bar shows "Esc-" while the Esc waits
	}{
		{name: "once", esc: EscOnce, escClose: true},
		{name: "twice", esc: EscTwice, openAfterEsc: true, openAfterOut: true},
		{name: "timeout", esc: EscTimeout, openAfterEsc: true, marker: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			w, _ := openWindow(tc.esc)
			if got := strings.Contains(ansi.Strip(w.buildFooter(true)), "EscClose"); got != tc.escClose {
				t.Errorf("Esc Close in the key bar: %t, want %t", got, tc.escClose)
			}
			_, cmd := w.Update(escPress)
			if w.IsVisible() != tc.openAfterEsc {
				t.Fatalf("open after a lone Esc: %t, want %t", w.IsVisible(), tc.openAfterEsc)
			}
			if !tc.openAfterEsc {
				return
			}
			if got := strings.HasPrefix(ansi.Strip(w.buildFooter(true)), " Esc- "); got != tc.marker {
				t.Errorf("marker while the Esc waits: %t, want %t", got, tc.marker)
			}
			w.Update(cmd())
			if w.IsVisible() != tc.openAfterOut {
				t.Fatalf("open after the Esc timeout: %t, want %t", w.IsVisible(), tc.openAfterOut)
			}
			if !tc.openAfterOut {
				return
			}
			w.Update(escPress)
			w.Update(escPress)
			if w.IsVisible() {
				t.Fatal("Esc Esc did not close the window")
			}
		})
	}
}

// Esc then a digit is the function key and Esc then a letter its Meta key
// in the policies that wait for the key after Esc; the timeout of that Esc
// then closes nothing.
func TestEscPrefixKeys(t *testing.T) {
	t.Parallel()
	for _, esc := range []EscPolicy{EscTwice, EscTimeout} {
		w, rec := openWindow(esc)
		_, first := w.Update(escPress)
		w.Update(tea.KeyPressMsg{Code: '0', Text: "0"})
		_, second := w.Update(escPress)
		w.Update(tea.KeyPressMsg{Code: 'x', Text: "x"})
		w.Update(first())
		w.Update(second())
		if got := strings.Join(rec.keys, " "); got != "f10 alt+x" || !w.IsVisible() {
			t.Errorf("policy %d: content got %q, open %t; want \"f10 alt+x\" and open", esc, got, w.IsVisible())
		}
	}
}

// Each window counts its own Esc presses. The first Esc of two windows
// has the same number, and the timeout of one must not close the other.
func TestEscTimeoutOfAnotherWindow(t *testing.T) {
	t.Parallel()
	a, _ := openWindow(EscTimeout)
	b, _ := openWindow(EscTimeout)
	_, aTimeout := a.Update(escPress)
	_, bTimeout := b.Update(escPress)
	b.Update(aTimeout())
	if !b.IsVisible() || !b.escPending() {
		t.Fatal("the timeout of another window's Esc ended this window's Esc")
	}
	b.Update(bTimeout())
	if b.IsVisible() {
		t.Fatal("the window's own Esc timeout did not close it")
	}
	if !a.IsVisible() {
		t.Fatal("a window closed without its timeout")
	}
}

// F1 calls the help with the name of the dialog when the help has it, and
// the key bar says so; a dialog without help gets F1 itself.
func TestHelp(t *testing.T) {
	t.Parallel()
	mm := NewManager(0)
	var opened []string
	mm.SetHelp(
		func(name string) bool { return name != "help" },
		func(name string) tea.Cmd { opened = append(opened, name); return nil },
	)
	filter, help := &keyRecorder{}, &keyRecorder{}
	mm.Register("filter", NewWindow("Filter", filter, EscTwice))
	mm.Register("help", NewWindow("Help", help, EscOnce))
	mm.Window("filter").SetDimensions(60, 10)
	mm.Window("help").SetDimensions(60, 10)

	mm.Show("filter")
	if bar := ansi.Strip(mm.Active().buildFooter(true)); !strings.HasPrefix(bar, " F1Help") {
		t.Errorf("the key bar of a dialog with help is %q", bar)
	}
	mm.Update(tea.KeyPressMsg{Code: tea.KeyF1})
	// Esc 1 is F1 too.
	mm.Update(escPress)
	mm.Update(tea.KeyPressMsg{Code: '1', Text: "1"})
	if strings.Join(opened, " ") != "filter filter" || len(filter.keys) != 0 {
		t.Fatalf("help opened for %q, content got %q", opened, filter.keys)
	}

	mm.Show("help")
	if bar := ansi.Strip(mm.Active().buildFooter(true)); strings.Contains(bar, "Help") {
		t.Errorf("the key bar of a dialog without help is %q", bar)
	}
	mm.Update(tea.KeyPressMsg{Code: tea.KeyF1})
	if len(opened) != 2 || strings.Join(help.keys, " ") != "f1" {
		t.Fatalf("F1 in the help: help opened for %q, content got %q", opened, help.keys)
	}
}

// The manager gives every window its Esc timeout, also one registered
// after the timeout changed.
func TestManagerEscTimeout(t *testing.T) {
	t.Parallel()
	mm := NewManager(0)
	early := NewWindow("early", &mockModel{}, EscTimeout)
	mm.Register("early", early)
	if early.escTimeout != DefaultEscTimeout {
		t.Fatalf("the timeout of NewManager(0) is %v, want %v", early.escTimeout, DefaultEscTimeout)
	}
	mm.SetEscTimeout(250 * time.Millisecond)
	late := NewWindow("late", &mockModel{}, EscTimeout)
	mm.Register("late", late)
	if early.escTimeout != 250*time.Millisecond || late.escTimeout != 250*time.Millisecond {
		t.Fatalf("timeouts %v and %v, want 250ms", early.escTimeout, late.escTimeout)
	}
	mm.SetEscTimeout(-1)
	if early.escTimeout != DefaultEscTimeout {
		t.Fatalf("a timeout below zero gave %v, want %v", early.escTimeout, DefaultEscTimeout)
	}
}

// A window that closed itself leaves the stack before the next message,
// and the one under it gets the keys again.
func TestClosedWindowLeavesTheStack(t *testing.T) {
	t.Parallel()
	mm := NewManager(0)
	under, top := &keyRecorder{}, &keyRecorder{}
	mm.Register("under", NewWindow("Under", under, EscTwice))
	mm.Register("top", NewWindow("Top", top, EscOnce))
	mm.Show("under")
	mm.Show("top")
	mm.Update(escPress)
	if mm.TopName() != "under" || len(mm.Shown()) != 1 {
		t.Fatalf("top %q, %d shown after the top dialog closed", mm.TopName(), len(mm.Shown()))
	}
	mm.Update(tea.KeyPressMsg{Code: 'a', Text: "a"})
	if strings.Join(under.keys, " ") != "a" {
		t.Fatalf("the dialog under got %q", under.keys)
	}
}

type sized struct {
	mockModel
	w, h  int
	refit bool
}

func (s *sized) PreferredSize(maxW, maxH int) (width, height int) {
	return min(s.w, maxW), min(s.h, maxH)
}
func (s *sized) NeedsRefit() bool { return s.refit }

func TestFit(t *testing.T) {
	t.Parallel()
	// Two panels of 40 columns on an 80x24 screen, under a menu bar.
	right := Area{Width: 80, Height: 24, PanelX: 40, PanelWidth: 40, PanelHeight: 21, Top: 2}
	for _, tc := range []struct {
		name    string
		content tea.Model
		area    Area
		w, h    int
		want    Rect
	}{
		{name: "over its panel", content: &mockModel{}, area: right, w: 30, h: 6, want: Rect{X: 45, Y: 8, Width: 30, Height: 6}},
		{name: "wider than its panel", content: &mockModel{}, area: right, w: 60, h: 6, want: Rect{X: 10, Y: 9, Width: 60, Height: 6}},
		{name: "centered", content: &mockModel{}, area: Area{Width: 80, Height: 24, PanelWidth: 80, PanelHeight: 21, Top: 2, Centered: true}, w: 30, h: 6, want: Rect{X: 25, Y: 9, Width: 30, Height: 6}},
		{name: "preferred size", content: &sized{w: 20, h: 3}, area: right, w: 30, h: 6, want: Rect{X: 49, Y: 8, Width: 22, Height: 5}},
		{name: "no wider than the screen", content: &sized{w: 200, h: 3}, area: right, w: 30, h: 6, want: Rect{X: 2, Y: 10, Width: 76, Height: 5}},
		{name: "fallback takes the room", content: &mockModel{}, area: right, want: Rect{X: 2, Y: 3, Width: 76, Height: 19}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			w := NewWindow("dialog", tc.content, EscOnce)
			w.Fit(tc.area, tc.w, tc.h)
			got, windowed := w.WindowPosition()
			if !windowed || got != tc.want {
				t.Fatalf("window %+v (windowed %t), want %+v", got, windowed, tc.want)
			}
		})
	}
}

// Resize fits every shown window to the new screen, and RefitActive the
// window on top when its content asks.
func TestResizeAndRefit(t *testing.T) {
	t.Parallel()
	mm := NewManager(0)
	content := &sized{w: 20, h: 3}
	w := NewWindow("dialog", content, EscOnce)
	mm.Register("dialog", w)
	area := Area{Width: 80, Height: 24, PanelWidth: 80, PanelHeight: 21, Top: 2, Centered: true}
	w.SetRefit(func() { w.Fit(area, 0, 0) })
	w.Refit()
	mm.Show("dialog")

	area.Width, area.Height, area.PanelWidth, area.PanelHeight = 40, 12, 40, 9
	mm.Resize(40, 12)
	if got, _ := w.WindowPosition(); got != (Rect{X: 9, Y: 4, Width: 22, Height: 5}) {
		t.Fatalf("after the resize the window is %+v", got)
	}
	content.h = 5
	mm.RefitActive()
	if got, _ := w.WindowPosition(); got.Height != 5 {
		t.Fatalf("a refit without NeedsRefit gave height %d", got.Height)
	}
	content.refit = true
	mm.RefitActive()
	if got, _ := w.WindowPosition(); got.Height != 7 {
		t.Fatalf("a refit gave height %d, want 7", got.Height)
	}
}
