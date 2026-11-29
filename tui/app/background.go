package app

import (
	tea "charm.land/bubbletea/v2"

	"github.com/stokaro/kc/tui/panel"
)

// Background is a message that reaches its owner whatever covers the
// screen. An open dialog, the open menu bar and the full-screen shell take
// the keys, but a timer, the result of background work or the answer of a
// dialog must still arrive: a dropped tick stops its timer for good, and a
// dropped result leaves its owner waiting. The screen routes a Background
// message past the menu bar and the dialog stack (see Screen.Update); a
// program that routes messages itself asks IsBackground.
type Background interface{ Background() }

// IsBackground reports whether msg skips the menu bar and the dialog
// stack: a Background message, or the result of a panel widget's
// background work (panel.BackgroundMsg), which the screen hands to the
// widgets of both panels.
func IsBackground(msg tea.Msg) bool {
	switch msg.(type) {
	case Background, panel.BackgroundMsg:
		return true
	}
	return false
}
