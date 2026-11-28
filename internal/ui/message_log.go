package ui

import (
	"slices"
	"strconv"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
)

// messageLogSize is how many messages the message log keeps; older ones
// are dropped.
const messageLogSize = 200

// loggedMessage is a message of the bottom line as the message log keeps
// it. The same text shown again in a row is one entry with a count.
type loggedMessage struct {
	first, last time.Time
	text        string
	info        bool
	count       int
}

// logMessage keeps a message for the message log. It runs on the UI
// goroutine, as every message does.
func (a *App) logMessage(text string, info bool, at time.Time) {
	text = strings.TrimSpace(text)
	if text == "" {
		return
	}
	if n := len(a.messages); n > 0 && a.messages[n-1].text == text && a.messages[n-1].info == info {
		a.messages[n-1].last = at
		a.messages[n-1].count++
		return
	}
	if len(a.messages) == messageLogSize {
		copy(a.messages, a.messages[1:])
		a.messages = a.messages[:messageLogSize-1]
	}
	a.messages = append(a.messages, loggedMessage{first: at, last: at, text: text, info: info, count: 1})
}

// messageLogText is the body of the message log, newest first: the local
// time, then the text, whole.
func messageLogText(msgs []loggedMessage) string {
	if len(msgs) == 0 {
		return "No messages yet. The messages kc shows on the bottom line are kept here.\n"
	}
	var b strings.Builder
	for _, m := range slices.Backward(msgs) {
		b.WriteString(m.last.Local().Format(time.TimeOnly))
		b.WriteString("  ")
		b.WriteString(m.text)
		if m.count > 1 {
			b.WriteString(" (" + strconv.Itoa(m.count) + " times since " + m.first.Local().Format(time.TimeOnly) + ")")
		}
		b.WriteByte('\n')
	}
	return b.String()
}

// showMessageLog opens the message log in the viewer, wrapped, so a long
// message the bottom line cut is read whole.
func (a *App) showMessageLog() tea.Cmd {
	const title = "Messages"
	view := NewTextViewer(title, messageLogText(a.messages), "", "", "kc-messages.txt", a.viewerTheme(), nil, nil, func() tea.Cmd {
		a.hideModal()
		return nil
	})
	view.SetWrapMode(true)
	a.showViewerModal(title+", newest first", view, nil)
	return nil
}
