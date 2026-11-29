package keys_test

import (
	"slices"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/stokaro/kc/tui/keys"
)

// ran is what the test bindings' commands return: the key they were bound
// to.
type ran string

func bindAll(t *testing.T, names ...string) *keys.Map {
	t.Helper()
	m := &keys.Map{}
	for _, name := range names {
		if err := m.Bind(name, func() tea.Cmd { return func() tea.Msg { return ran(name) } }); err != nil {
			t.Fatalf("Bind(%q): %v", name, err)
		}
	}
	return m
}

// lookup returns the key of the binding that press runs after prefix, or
// "" for none.
func lookup(m *keys.Map, press tea.Key, after keys.Prefix) string {
	run, ok := m.Lookup(tea.KeyPressMsg(press), after)
	if !ok {
		return ""
	}
	return string(run()().(ran))
}

func TestMapLookup(t *testing.T) {
	t.Parallel()
	m := bindAll(t, "M-x", "M-H", "F3", "F10", "F11", "C-x d", "C-x C-d", "C-M-k", "M-7", "F7")
	alt := func(r rune) tea.Key { return tea.Key{Code: r, Mod: tea.ModAlt} }
	text := func(r rune) tea.Key { return tea.Key{Code: r, Text: string(r)} }
	tests := []struct {
		name  string
		press tea.Key
		after keys.Prefix
		want  string
	}{
		{name: "M-x", press: alt('x'), want: "M-x"},
		{name: "Esc x is M-x", press: text('x'), after: keys.Esc, want: "M-x"},
		{name: "x alone", press: text('x')},
		{name: "Esc H is M-H", press: tea.Key{Code: 'h', Mod: tea.ModShift, Text: "H"}, after: keys.Esc, want: "M-H"},
		{name: "Esc C-k has no M- form", press: tea.Key{Code: 'k', Mod: tea.ModCtrl}, after: keys.Esc},
		{name: "C-M-k", press: tea.Key{Code: 'k', Mod: tea.ModCtrl | tea.ModAlt}, want: "C-M-k"},
		{name: "F3", press: tea.Key{Code: tea.KeyF3}, want: "F3"},
		{name: "Esc 3 is F3", press: text('3'), after: keys.Esc, want: "F3"},
		{name: "M-3 is F3", press: alt('3'), want: "F3"},
		{name: "Esc 0 is F10", press: text('0'), after: keys.Esc, want: "F10"},
		{name: "M-0 is F10", press: alt('0'), want: "F10"},
		{name: "Esc 1 without F1", press: text('1'), after: keys.Esc},
		{name: "F11 has no digit", press: tea.Key{Code: tea.KeyF11}, want: "F11"},
		{name: "explicit M-7 wins over F7", press: alt('7'), want: "M-7"},
		{name: "Esc 7 stays F7", press: text('7'), after: keys.Esc, want: "F7"},
		{name: "C-x d", press: text('d'), after: keys.CtrlX, want: "C-x d"},
		{name: "C-x C-d", press: tea.Key{Code: 'd', Mod: tea.ModCtrl}, after: keys.CtrlX, want: "C-x C-d"},
		{name: "d alone", press: text('d')},
		{name: "C-x x", press: text('x'), after: keys.CtrlX},
		{name: "C-x Enter", press: tea.Key{Code: tea.KeyEnter}, after: keys.CtrlX},
		{name: "C-x alone", press: tea.Key{Code: 'x', Mod: tea.ModCtrl}},
		{name: "Esc Esc", press: tea.Key{Code: tea.KeyEscape}, after: keys.Esc},
	}
	for _, tc := range tests {
		if got := lookup(m, tc.press, tc.after); got != tc.want {
			t.Errorf("%s: ran %q, want %q", tc.name, got, tc.want)
		}
	}
}

// Esc and a digit is the function key only, also when M- and the digit has
// a binding of its own.
func TestMapEscDigitIsNoMetaForm(t *testing.T) {
	t.Parallel()
	m := bindAll(t, "M-1")
	if got := lookup(m, tea.Key{Code: '1', Text: "1"}, keys.Esc); got != "" {
		t.Errorf("Esc 1 ran %q", got)
	}
	if got := lookup(m, tea.Key{Code: '1', Mod: tea.ModAlt}, keys.NoPrefix); got != "M-1" {
		t.Errorf("M-1 ran %q", got)
	}
}

func TestMapBind(t *testing.T) {
	t.Parallel()
	m := bindAll(t, "M-C-K", "f3", "C-x  d")
	if got, want := m.Keys(), []string{"C-M-k", "C-x d", "F3"}; !slices.Equal(got, want) {
		t.Fatalf("Keys() = %q, want %q", got, want)
	}
	// A key bound again runs the new binding.
	if err := m.Bind("F3", func() tea.Cmd { return func() tea.Msg { return ran("again") } }); err != nil {
		t.Fatal(err)
	}
	if got := lookup(m, tea.Key{Code: tea.KeyF3}, keys.NoPrefix); got != "again" {
		t.Errorf("F3 ran %q after it was bound again", got)
	}
	// nil removes the binding and its derived forms.
	if err := m.Bind("F3", nil); err != nil {
		t.Fatal(err)
	}
	if got := lookup(m, tea.Key{Code: '3', Mod: tea.ModAlt}, keys.NoPrefix); got != "" {
		t.Errorf("M-3 ran %q after F3 was removed", got)
	}
	for key, wantErr := range map[string]string{
		"":     "empty key",
		"M-F3": "modifiers on function keys",
		"C-x":  "prefix of two-key sequences",
	} {
		if err := m.Bind(key, func() tea.Cmd { return nil }); err == nil || !strings.Contains(err.Error(), wantErr) {
			t.Errorf("Bind(%q) = %v, want an error with %q", key, err, wantErr)
		}
	}
	var empty keys.Map
	if _, ok := empty.Lookup(tea.KeyPressMsg{Code: tea.KeyF3}, keys.NoPrefix); ok || len(empty.Keys()) != 0 {
		t.Error("an empty map binds something")
	}
	if err := empty.Bind("F3", nil); err != nil {
		t.Errorf("removing from an empty map: %v", err)
	}
}
