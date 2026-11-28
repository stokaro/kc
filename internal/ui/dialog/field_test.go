package dialog_test

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/stokaro/kc/internal/ui/dialog"
)

func focusedField(t *testing.T, value string) dialog.Field {
	t.Helper()
	f := dialog.NewInput(dialog.Normal(), value)
	f.Focus()
	return f
}

func send(f dialog.Field, msgs ...tea.Msg) dialog.Field {
	for _, m := range msgs {
		f, _ = f.Update(m)
	}
	return f
}

// Issue #382: Scale showed "2", typing 3 gave "23"; Select group showed
// "*", typing web-* gave "*web-*". A prefilled value is selected as in
// mc: printable keys replace it, cursor keys keep it for editing.
func TestFieldPrefilledValueIsSelected(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name    string
		initial string
		keys    []tea.Msg
		want    string
	}{
		{name: "typing replaces", initial: "2", keys: []tea.Msg{typed('3')}, want: "3"},
		{name: "a pattern replaces the default", initial: "*", keys: []tea.Msg{typed('w'), typed('e'), typed('b'), typed('-'), typed('*')}, want: "web-*"},
		{name: "right keeps the value", initial: "2", keys: []tea.Msg{press(tea.KeyRight, 0), typed('3')}, want: "23"},
		{name: "left keeps the value", initial: "2", keys: []tea.Msg{press(tea.KeyLeft, 0), typed('3')}, want: "32"},
		{name: "home keeps the value", initial: "20", keys: []tea.Msg{press(tea.KeyHome, 0), typed('1')}, want: "120"},
		{name: "end keeps the value", initial: "20", keys: []tea.Msg{press(tea.KeyEnd, 0), typed('1')}, want: "201"},
		{name: "backspace clears", initial: "20", keys: []tea.Msg{press(tea.KeyBackspace, 0)}, want: ""},
		{name: "delete clears", initial: "20", keys: []tea.Msg{press(tea.KeyDelete, 0)}, want: ""},
		{name: "ctrl+w clears", initial: "app web", keys: []tea.Msg{press('w', tea.ModCtrl)}, want: ""},
		{name: "a paste replaces", initial: "8080:80", keys: []tea.Msg{tea.PasteMsg{Content: "9090:90"}}, want: "9090:90"},
		{name: "a key the input ignores keeps the selection", initial: "2", keys: []tea.Msg{press(tea.KeyF5, 0), typed('4')}, want: "4"},
		{name: "only the first key replaces", initial: "2", keys: []tea.Msg{typed('1'), typed('0')}, want: "10"},
		{name: "an empty input appends", initial: "", keys: []tea.Msg{typed('1'), typed('0')}, want: "10"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			f := send(focusedField(t, tc.initial), tc.keys...)
			if got := f.Value(); got != tc.want {
				t.Fatalf("value = %q, want %q", got, tc.want)
			}
			if f.Selected() {
				t.Fatalf("the value %q is still selected after an edit", f.Value())
			}
		})
	}
}

func TestFieldSelectionState(t *testing.T) {
	t.Parallel()
	f := dialog.NewInput(dialog.Normal(), "2")
	if !f.Selected() {
		t.Fatal("a prefilled input does not start selected")
	}
	// A blurred input takes no keys, and keeps its selection.
	f = send(f, typed('3'))
	if f.Value() != "2" || !f.Selected() {
		t.Fatalf("blurred input: value %q selected %v, want \"2\" selected", f.Value(), f.Selected())
	}
	f.Focus()
	f = send(f, press(tea.KeyRight, 0))
	if f.Selected() {
		t.Fatal("Right left the value selected")
	}
	f.SetValue("5")
	if !f.Selected() {
		t.Fatal("SetValue did not select the new value")
	}
	if f.Position() != 1 {
		t.Fatalf("cursor at %d after SetValue, want after the value", f.Position())
	}
	f.Deselect()
	if f = send(f, typed('0')); f.Value() != "50" {
		t.Fatalf("after Deselect, typing gave %q, want 50", f.Value())
	}
	if empty := dialog.NewInput(dialog.Normal(), ""); empty.Selected() {
		t.Fatal("an empty input reports a selection")
	}
}

// The selected value is drawn in the mark color while the input has the
// focus; the line keeps its width and the cursor stays after the value.
func TestFieldViewMarksTheSelection(t *testing.T) {
	t.Parallel()
	s := dialog.Normal()
	f := focusedField(t, "web")
	f.SetWidth(10)
	view := f.View()
	if !strings.Contains(view, s.Mark.Render("web")) {
		t.Fatalf("the selected value is not drawn in the mark color: %q", view)
	}
	if got := ansi.Strip(view); got != "web        " {
		t.Fatalf("plain view = %q, want the value and the padding", got)
	}
	if c := f.Cursor(); c == nil || c.Position.X != 3 {
		t.Fatalf("cursor = %+v, want after the value", c)
	}

	edited := send(f, press(tea.KeyEnd, 0))
	if v := edited.View(); strings.Contains(v, s.Mark.Render("web")) || ansi.StringWidth(v) != ansi.StringWidth(view) {
		t.Fatalf("an edited value is still marked or changed width: %q", v)
	}
	f.Blur()
	if v := f.View(); strings.Contains(v, s.Mark.Render("web")) {
		t.Fatalf("a blurred input draws the selection: %q", v)
	}

	// A value wider than the input scrolls; the mark covers what is shown.
	long := focusedField(t, "abcdefghijklmnop")
	long.SetWidth(6)
	long.SetCursor(long.Position()) // apply the scrolling for the width
	plain := ansi.Strip(long.View())
	shown := strings.TrimRight(plain, " ")
	if !strings.HasSuffix("abcdefghijklmnop", shown) || shown == "" {
		t.Fatalf("plain view %q does not end with the value's tail", plain)
	}
	if !strings.Contains(long.View(), s.Mark.Render(shown)) {
		t.Fatalf("the shown tail %q is not marked: %q", shown, long.View())
	}
}
