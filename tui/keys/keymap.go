package keys

import (
	"errors"
	"maps"
	"slices"
	"strconv"

	tea "charm.land/bubbletea/v2"
)

// Map binds keys in mc notation (see Parse) to what they run. The zero
// value is an empty map, ready to use. Like the rest of a model, it is
// used from the program's Update.
//
// A binding also covers the forms of its key that terminals without Meta
// or without function keys send:
//
//   - "M-x" also binds Esc x, for terminals whose Alt or Option key sends
//     no Meta. M- and a digit has no Esc form: Esc and a digit is always
//     the function key.
//   - "F1" to "F10" also bind Esc and the digit, and M- and the digit, 1
//     to 9 for F1 to F9 and 0 for F10, for keyboards without function
//     keys, and for tmux before 3.5, which joins Esc and a fast key into
//     one Meta key.
//
// An explicit binding wins over a derived one: "M-3" bound next to "F3"
// takes M-3, while Esc 3 stays F3.
type Map struct {
	bound map[string]func() tea.Cmd
}

// Bind binds key, in mc notation, to run, in place of an earlier binding
// of the same key; a nil run removes the binding. It refuses a key that
// Parse refuses, and "C-x" alone, which is the prefix of the two-key
// sequences.
func (m *Map) Bind(key string, run func() tea.Cmd) error {
	name, err := Parse(key)
	if err != nil {
		return err
	}
	if name == ctrlX {
		return errors.New("C-x is the prefix of two-key sequences; bind C-x and a key")
	}
	if run == nil {
		delete(m.bound, name)
		return nil
	}
	if m.bound == nil {
		m.bound = make(map[string]func() tea.Cmd)
	}
	m.bound[name] = run
	return nil
}

// Lookup returns what press runs when it follows the prefix after (see
// Prefixes.Next), and whether the map binds it, explicitly or through a
// derived form. After Esc only the M- form of the key and, for a digit,
// the function key count; a program that lets any other key do its usual
// job looks it up again with NoPrefix.
func (m *Map) Lookup(press tea.KeyPressMsg, after Prefix) (func() tea.Cmd, bool) {
	switch after {
	case Esc:
		return m.afterEsc(press)
	case CtrlX:
		name := Name(press)
		if name == "" {
			return nil, false
		}
		return m.find(ctrlX + " " + name)
	}
	if name := Name(press); name != "" {
		if run, ok := m.find(name); ok {
			return run, true
		}
	}
	if d, ok := MetaDigit(press); ok {
		return m.functionKey(d)
	}
	return nil, false
}

// afterEsc looks up press after Esc: a digit is the function key, and
// another key, with no modifier but Shift, its M- form.
func (m *Map) afterEsc(press tea.KeyPressMsg) (func() tea.Cmd, bool) {
	k := press.Key()
	if k.Mod == 0 && k.Code >= '0' && k.Code <= '9' {
		return m.functionKey(string(k.Code))
	}
	if k.Mod != 0 && k.Mod != tea.ModShift {
		return nil, false
	}
	name := Name(press)
	if name == "" {
		return nil, false
	}
	return m.find("M-" + name)
}

// functionKey looks up the function key that digit d stands for.
func (m *Map) functionKey(d string) (func() tea.Cmd, bool) {
	code, ok := DigitFunctionKey(d)
	if !ok {
		return nil, false
	}
	return m.find("F" + strconv.Itoa(int(code-tea.KeyF1)+1))
}

func (m *Map) find(name string) (func() tea.Cmd, bool) {
	run, ok := m.bound[name]
	return run, ok
}

// Keys returns the keys bound explicitly, normalized and sorted.
func (m *Map) Keys() []string {
	return slices.Sorted(maps.Keys(m.bound))
}
