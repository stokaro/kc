package app

import (
	tea "charm.land/bubbletea/v2"

	"github.com/stokaro/kc/tui/keys"
)

// Route is the order in which a key press at the panels travels: the
// full-screen shell, the open menu bar, a widget that holds the keys,
// quick search, the second key of C-x, typed text on the shell line, the
// program's keys, the active panel, and last the shell line, where a key
// nobody took starts typing. The top dialog comes before all of them; the
// screen hands it the keys before it walks a Route.
//
// Each step is optional and reports whether it took the key; the first
// that does ends the walk, and its command is the result. The screen walks
// a Route of its own steps (Screen.Update). A program with steps of its
// own gives them to the screen in Options.Route, or walks a Route itself
// when it keeps the state of the screen, and the order stays the same.
type Route struct {
	// Prefixes is the Esc and C-x prefix of the panels. Key ends a
	// waiting prefix before the first step, whatever the key; nil has no
	// prefixes.
	Prefixes *keys.Prefixes
	// Shell takes every key while the shell covers the screen.
	Shell func(tea.KeyPressMsg) (tea.Cmd, bool)
	// Menu takes every key while the menu bar is open.
	Menu func(tea.KeyPressMsg) (tea.Cmd, bool)
	// Held takes every key while a panel's widget holds the keys, as
	// kc's interactive command does.
	Held func(tea.KeyPressMsg) (tea.Cmd, bool)
	// Search takes the keys quick search uses while it runs; a key it
	// does not use ends the search and walks on.
	Search func(tea.KeyPressMsg) (tea.Cmd, bool)
	// CtrlX gets the key after C-x, whatever it is: that key completes
	// or cancels the prefix, and the walk ends.
	CtrlX func(tea.KeyPressMsg) tea.Cmd
	// Line takes the keys the shell's line editor gets while the shell
	// line holds typed text.
	Line func(tea.KeyPressMsg) (tea.Cmd, bool)
	// Keys are the program's key bindings, with their Esc and Meta forms;
	// esc reports that the key follows the Esc prefix.
	Keys func(press tea.KeyPressMsg, esc bool) (tea.Cmd, bool)
	// Panel gives the key to the active panel.
	Panel func(tea.KeyPressMsg) (tea.Cmd, bool)
	// Type gets a key no step took; it starts typing on the shell line.
	Type func(tea.KeyPressMsg) tea.Cmd
}

// Key walks press through the steps and returns the command of the step
// that took it, nil when none did.
func (r Route) Key(press tea.KeyPressMsg) tea.Cmd {
	after := keys.NoPrefix
	if r.Prefixes != nil {
		after = r.Prefixes.Next()
	}
	if cmd, ok := first(press, r.Shell, r.Menu, r.Held, r.Search); ok {
		return cmd
	}
	if after == keys.CtrlX {
		if r.CtrlX == nil {
			return nil
		}
		return r.CtrlX(press)
	}
	if cmd, ok := first(press, r.Line); ok {
		return cmd
	}
	if r.Keys != nil {
		if cmd, ok := r.Keys(press, after == keys.Esc); ok {
			return cmd
		}
	}
	if cmd, ok := first(press, r.Panel); ok {
		return cmd
	}
	if r.Type != nil {
		return r.Type(press)
	}
	return nil
}

// first offers press to steps in order and returns the command of the
// first that takes it.
func first(press tea.KeyPressMsg, steps ...func(tea.KeyPressMsg) (tea.Cmd, bool)) (tea.Cmd, bool) {
	for _, step := range steps {
		if step == nil {
			continue
		}
		if cmd, ok := step(press); ok {
			return cmd, true
		}
	}
	return nil, false
}
