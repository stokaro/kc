package modal

import (
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

type keyRecorder struct{ keys []string }

func (r *keyRecorder) Init() tea.Cmd { return nil }
func (r *keyRecorder) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	if k, ok := msg.(tea.KeyMsg); ok {
		r.keys = append(r.keys, k.String())
	}
	return r, nil
}
func (r *keyRecorder) View() tea.View { return tea.NewView("") }

// Esc <char> in a viewer is the fallback for M-<char>: Esc a copies the
// output, Esc c the command. The viewer must get the Meta key and stay open
// when the Esc timeout fires afterwards.
func TestModalEscCharIsMetaKey(t *testing.T) {
	cases := []struct {
		name string
		key  tea.KeyPressMsg
		want string
	}{
		{"lower", tea.KeyPressMsg{Code: 'a', Text: "a"}, "alt+a"},
		{"command", tea.KeyPressMsg{Code: 'c', Text: "c"}, "alt+c"},
		{"upper", tea.KeyPressMsg{Code: 'A', Text: "A", Mod: tea.ModShift}, "alt+A"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			rec := &keyRecorder{}
			closed := false
			m := NewWindow("viewer", rec, EscOnce)
			m.SetEsc(EscTimeout)
			m.SetOnClose(func() tea.Cmd { closed = true; return nil })
			m.Show()

			m.Update(tea.KeyPressMsg{Code: tea.KeyEsc})
			m.Update(tc.key)
			m.Update(EscTimeoutMsg{})

			if len(rec.keys) != 1 || rec.keys[0] != tc.want {
				t.Fatalf("content got %q, want [%q]", rec.keys, tc.want)
			}
			if !m.IsVisible() || closed {
				t.Fatalf("Esc %s must not close the viewer", tc.key.String())
			}
		})
	}

	t.Run("plain key without Esc", func(t *testing.T) {
		rec := &keyRecorder{}
		m := NewWindow("viewer", rec, EscOnce)
		m.Show()
		m.Update(tea.KeyPressMsg{Code: 'a', Text: "a"})
		if len(rec.keys) != 1 || rec.keys[0] != "a" {
			t.Fatalf("content got %q, want [\"a\"]", rec.keys)
		}
	})

	t.Run("ctrl key after Esc is not rewritten", func(t *testing.T) {
		rec := &keyRecorder{}
		m := NewWindow("viewer", rec, EscOnce)
		m.SetEsc(EscTwice)
		m.Show()
		m.Update(tea.KeyPressMsg{Code: tea.KeyEsc})
		m.Update(tea.KeyPressMsg{Code: 's', Mod: tea.ModCtrl})
		if len(rec.keys) != 1 || rec.keys[0] != "ctrl+s" {
			t.Fatalf("content got %q, want [\"ctrl+s\"]", rec.keys)
		}
	})
}

// Only a window that closes on the Esc timeout shows the marker. A dialog
// whose Esc waits for a second Esc keeps its bar.
func TestEscMarkerOnlyInViewers(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name   string
		viewer bool
	}{{"viewer", true}, {"dialog", false}} {
		m := NewWindow(tc.name, &hintedModel{hints: viewerHints()}, EscOnce)
		m.SetDimensions(100, 20)
		m.SetEsc(EscTwice)
		if tc.viewer {
			m.SetEsc(EscTimeout)
		}
		m.Show()
		m.Update(tea.KeyPressMsg{Code: tea.KeyEscape})
		line := ansi.Strip(m.buildFooter(true))
		if got := strings.HasPrefix(line, " Esc- "); got != tc.viewer {
			t.Errorf("%s: marker shown %t, want %t: %q", tc.name, got, tc.viewer, line)
		}
		if w := ansi.StringWidth(m.buildFooter(true)); w != 100 {
			t.Errorf("%s: the bar is %d cells wide, want 100", tc.name, w)
		}
	}
}

// The timeout of an earlier Esc leaves a newer one alone. After Esc, a
// key and Esc again, the first timeout comes a moment after the second
// Esc; it used to close the viewer then, before the second Esc had its
// time for a digit or a letter (#387).
func TestStaleEscTimeoutLeavesANewerEsc(t *testing.T) {
	t.Parallel()
	closed := false
	m := NewWindow("viewer", &hintedModel{hints: viewerHints()}, EscOnce)
	m.SetDimensions(80, 20)
	m.SetEsc(EscTimeout)
	m.SetEscTimeout(time.Millisecond)
	m.SetOnClose(func() tea.Cmd { closed = true; return nil })
	m.Show()

	_, first := m.Update(tea.KeyPressMsg{Code: tea.KeyEscape})
	m.Update(tea.KeyPressMsg{Code: tea.KeyDown})
	_, second := m.Update(tea.KeyPressMsg{Code: tea.KeyEscape})
	m.Update(first())
	if !m.IsVisible() || closed {
		t.Fatal("the timeout of the first Esc closed the viewer while the second Esc waited")
	}
	if line := ansi.Strip(m.buildFooter(true)); !strings.HasPrefix(line, " Esc- ") {
		t.Errorf("the first timeout ended the second Esc: %q", line)
	}
	m.Update(second())
	if m.IsVisible() || !closed {
		t.Fatal("the timeout of the second Esc did not close the viewer")
	}
}
