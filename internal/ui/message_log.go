package ui

import (
	tea "charm.land/bubbletea/v2"

	tuitoast "github.com/stokaro/kc/tui/toast"
)

// messageLogEmpty is the body of the message log before the first
// message.
const messageLogEmpty = "No messages yet. The messages kc shows on the bottom line are kept here.\n"

// messageLogText is the body of the message log, newest first: the local
// time, then the text, whole (tuitoast.Log.Text).
func messageLogText(log *tuitoast.Log) string {
	if text := log.Text(); text != "" {
		return text
	}
	return messageLogEmpty
}

// showMessageLog opens the message log in the viewer, wrapped, so a long
// message the bottom line cut is read whole.
func (a *App) showMessageLog() tea.Cmd {
	const title = "Messages"
	view := NewTextViewer(title, messageLogText(a.toast.Log()), "", "", "kc-messages.txt", a.viewerTheme(), nil, nil, func() tea.Cmd {
		a.hideModal()
		return nil
	})
	view.SetWrapMode(true)
	a.showViewerModal(title+", newest first", view, nil)
	return nil
}
