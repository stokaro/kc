package ui

import (
	"time"

	tea "charm.land/bubbletea/v2"

	tuitoast "github.com/stokaro/kc/tui/toast"
)

// The toast, the busy marker and the message log are tui/toast's. kc
// keeps its texts, the line a toast takes (toastOnCommandLine) and the
// viewer of the message log (message_log.go).
type (
	showToastMsg = tuitoast.ShowMsg
	toastTickMsg = tuitoast.TickMsg
	busyDoneMsg  = tuitoast.BusyDoneMsg
)

// ShowToast returns a Cmd to display a transient notification.
func (a *App) ShowToast(text string, ttl time.Duration) tea.Cmd {
	return tuitoast.Show(text, ttl)
}

// ShowInfo returns a Cmd to display a transient confirmation.
func (a *App) ShowInfo(text string, ttl time.Duration) tea.Cmd {
	return tuitoast.ShowInfo(text, ttl)
}

// withBusy runs work in a background command and shows the busy marker if
// it takes longer than delay. Its result comes back as a
// tuitoast.BusyResultMsg, which Update handles past any open dialog.
func (a *App) withBusy(label string, delay time.Duration, work func() tea.Msg) tea.Cmd {
	return a.busy.Run(label, delay, work)
}

// updateBusy hands a message of the busy marker to it and redraws when
// the marker changed.
func (a *App) updateBusy(msg tea.Msg, reason string) tea.Cmd {
	cmd, changed := a.busy.Update(msg)
	if changed {
		a.invalidateView(reason)
	}
	return cmd
}
