package ui

import (
	"testing"

	tuikeys "github.com/stokaro/kc/tui/keys"
)

// armEsc arms the panels' Esc prefix, as a lone Esc there does.
func armEsc(a *App) {
	_ = a.armEscPrefix() // The test sends the timeout itself.
}

// ctrlXPending reports whether C-x waits for its key.
func ctrlXPending(a *App) bool {
	return a.screen.Prefixes().Pending() == tuikeys.CtrlX
}

// escTimeoutOf returns the timeout message of the Esc prefix that waits.
func escTimeoutOf(t *testing.T, a *App) tuikeys.EscTimeoutMsg {
	t.Helper()
	msg, ok := a.screen.Prefixes().EscTimeout()
	if !ok {
		t.Fatal("no Esc prefix waits")
	}
	return msg
}
