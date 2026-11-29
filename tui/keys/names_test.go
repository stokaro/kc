package keys_test

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/stokaro/kc/tui/keys"
)

func TestName(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		key  tea.Key
		want string
	}{
		{name: "alt digit", key: tea.Key{Code: '1', Mod: tea.ModAlt}, want: "M-1"},
		{name: "alt shift letter", key: tea.Key{Code: 'h', Mod: tea.ModAlt | tea.ModShift}, want: "M-H"},
		{name: "alt upper letter", key: tea.Key{Code: 'H', Mod: tea.ModAlt}, want: "M-H"},
		{name: "alt shifted code", key: tea.Key{Code: '1', ShiftedCode: '!', Mod: tea.ModAlt | tea.ModShift}, want: "M-!"},
		{name: "ctrl x", key: tea.Key{Code: 'x', Mod: tea.ModCtrl}, want: "C-x"},
		{name: "ctrl upper letter", key: tea.Key{Code: 'X', Mod: tea.ModCtrl}, want: "C-x"},
		{name: "ctrl alt", key: tea.Key{Code: 'x', Mod: tea.ModCtrl | tea.ModAlt}, want: "C-M-x"},
		{name: "plain", key: tea.Key{Code: 'a', Text: "a"}, want: "a"},
		{name: "shift letter", key: tea.Key{Code: 'h', Mod: tea.ModShift, Text: "H"}, want: "H"},
		{name: "f1", key: tea.Key{Code: tea.KeyF1}, want: "F1"},
		{name: "f11", key: tea.Key{Code: tea.KeyF11}, want: "F11"},
		{name: "f24", key: tea.Key{Code: tea.KeyF24}, want: "F24"},
		{name: "f25", key: tea.Key{Code: tea.KeyF25}, want: ""},
		{name: "shift f11", key: tea.Key{Code: tea.KeyF11, Mod: tea.ModShift}, want: ""},
		{name: "enter", key: tea.Key{Code: tea.KeyEnter}, want: ""},
		{name: "esc", key: tea.Key{Code: tea.KeyEscape}, want: ""},
		{name: "space", key: tea.Key{Code: ' ', Mod: tea.ModAlt}, want: ""},
		{name: "ctrl digit", key: tea.Key{Code: '1', Mod: tea.ModCtrl}, want: ""},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			if got := keys.Name(tea.KeyPressMsg(tc.key)); got != tc.want {
				t.Fatalf("Name(%+v) = %q, want %q", tc.key, got, tc.want)
			}
		})
	}
}

func TestParse(t *testing.T) {
	t.Parallel()
	tests := []struct {
		in, want, wantErr string
	}{
		{in: "a", want: "a"},
		{in: "H", want: "H"},
		{in: "M-x", want: "M-x"},
		{in: "M-X", want: "M-X"},
		{in: "M-1", want: "M-1"},
		{in: "M-!", want: "M-!"},
		{in: "C-X", want: "C-x"},
		{in: "C-M-x", want: "C-M-x"},
		{in: "M-C-X", want: "C-M-x"},
		{in: "f3", want: "F3"},
		{in: "F24", want: "F24"},
		{in: " C-x  d ", want: "C-x d"},
		{in: "C-x C-D", want: "C-x C-d"},
		{in: "C-x M-x", want: "C-x M-x"},
		{in: "C-x", want: "C-x"},
		{in: "", wantErr: "empty key"},
		{in: "F25", wantErr: "want one character"},
		{in: "M-F3", wantErr: "modifiers on function keys"},
		{in: "C-1", wantErr: "C- takes a letter"},
		{in: "C-ä", wantErr: "C- takes a letter"},
		{in: "ab", wantErr: "want one character"},
		{in: "M-", wantErr: "want one character"},
		{in: "M-x d", wantErr: "starts with C-x, not M-x"},
		{in: "C-x d e", wantErr: "more than two keys"},
		{in: "C-x M-", wantErr: "want one character"},
	}
	for _, tc := range tests {
		got, err := keys.Parse(tc.in)
		switch {
		case tc.wantErr != "":
			if err == nil || !strings.Contains(err.Error(), tc.wantErr) {
				t.Errorf("Parse(%q) = %q, %v; want an error with %q", tc.in, got, err, tc.wantErr)
			}
		case err != nil || got != tc.want:
			t.Errorf("Parse(%q) = %q, %v; want %q", tc.in, got, err, tc.want)
		}
	}
}

// Every name Name gives is one Parse keeps as it is, so a binding made
// from a name matches the key press.
func TestParseKeepsNames(t *testing.T) {
	t.Parallel()
	for _, k := range []tea.Key{
		{Code: 'a', Text: "a"},
		{Code: 'h', Mod: tea.ModShift, Text: "H"},
		{Code: '1', Mod: tea.ModAlt},
		{Code: 'h', Mod: tea.ModAlt | tea.ModShift},
		{Code: '1', ShiftedCode: '!', Mod: tea.ModAlt | tea.ModShift},
		{Code: 'x', Mod: tea.ModCtrl},
		{Code: 'x', Mod: tea.ModCtrl | tea.ModAlt},
		{Code: tea.KeyF5},
		{Code: tea.KeyF12},
	} {
		name := keys.Name(tea.KeyPressMsg(k))
		if got, err := keys.Parse(name); err != nil || got != name {
			t.Errorf("Parse(%q) = %q, %v", name, got, err)
		}
	}
}

func TestDigitFunctionKey(t *testing.T) {
	t.Parallel()
	for d, want := range map[string]rune{"1": tea.KeyF1, "5": tea.KeyF5, "9": tea.KeyF9, "0": tea.KeyF10} {
		if got, ok := keys.DigitFunctionKey(d); !ok || got != want {
			t.Errorf("DigitFunctionKey(%q) = %v, %t; want %v", d, got, ok, want)
		}
	}
	for _, d := range []string{"", "a", "10", "-1", "f1"} {
		if got, ok := keys.DigitFunctionKey(d); ok {
			t.Errorf("DigitFunctionKey(%q) = %v, want none", d, got)
		}
	}
}

func TestMetaDigit(t *testing.T) {
	t.Parallel()
	tests := []struct {
		key  tea.Key
		want string
	}{
		{key: tea.Key{Code: '3', Mod: tea.ModAlt}, want: "3"},
		{key: tea.Key{Code: '0', Mod: tea.ModAlt}, want: "0"},
		{key: tea.Key{Code: '3', Text: "3"}},
		{key: tea.Key{Code: '3', Mod: tea.ModAlt | tea.ModCtrl}},
		{key: tea.Key{Code: '3', Mod: tea.ModAlt | tea.ModShift}},
		{key: tea.Key{Code: 'a', Mod: tea.ModAlt}},
	}
	for _, tc := range tests {
		got, ok := keys.MetaDigit(tea.KeyPressMsg(tc.key))
		if got != tc.want || ok != (tc.want != "") {
			t.Errorf("MetaDigit(%+v) = %q, %t; want %q", tc.key, got, ok, tc.want)
		}
	}
}
