package ui

import (
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/stokaro/kc/pkg/appconfig"
	tuiapp "github.com/stokaro/kc/tui/app"
	tuipanel "github.com/stokaro/kc/tui/panel"
)

// setScreenSize gives a's screen the size width x height, as a resize of
// the terminal does: the panels and the dialogs fit to it.
func setScreenSize(a *App, width, height int) {
	a.screen.Update(tea.WindowSizeMsg{Width: width, Height: height})
}

// withScreen gives a, an App a test builds as a literal, the screen NewApp
// gives an app, at width x height (zero keeps the screen's default size).
// A side the test leaves without a panel gets a blank tui panel.
func withScreen(t *testing.T, a *App, width, height int) *App {
	t.Helper()
	if a.ctx == nil {
		a.ctx = t.Context()
	}
	left, right := tuipanel.New(tuipanel.Hooks{}), tuipanel.New(tuipanel.Hooks{})
	if a.leftPanel != nil {
		left = a.leftPanel.Panel
	}
	if a.rightPanel != nil {
		right = a.rightPanel.Panel
	}
	opts := a.screenOptions(nil)
	opts.EscTimeout = appconfig.Default().Input.EscTimeout.Duration
	a.screen = tuiapp.New(a.ctx, left, right, opts)
	if width > 0 && height > 0 {
		setScreenSize(a, width, height)
	}
	return a
}

// withShell gives a's screen the shell NewApp gives an app, not started
// yet, and keeps the screen's size.
func withShell(t *testing.T, a *App) *App {
	t.Helper()
	width, height := a.screen.Size()
	opts := a.screenOptions(newTerminal(a))
	opts.EscTimeout = appconfig.Default().Input.EscTimeout.Duration
	a.screen = tuiapp.New(a.ctx, a.screen.Panel(0), a.screen.Panel(1), opts)
	setScreenSize(a, width, height)
	return a
}
