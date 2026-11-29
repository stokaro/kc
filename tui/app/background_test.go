package app_test

import (
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/stokaro/kc/tui/app"
	"github.com/stokaro/kc/tui/keys"
	"github.com/stokaro/kc/tui/panel"
	"github.com/stokaro/kc/tui/toast"
	"github.com/stokaro/kc/tui/viewer"
)

// answerMsg is a program's dialog result.
type answerMsg struct{}

func (answerMsg) Background() {}

func TestIsBackground(t *testing.T) {
	background := []tea.Msg{
		answerMsg{},
		toast.ShowMsg{},
		toast.TickMsg{},
		toast.BusyShowMsg{},
		toast.BusyTickMsg{},
		toast.BusyDoneMsg{},
		toast.BusyResultMsg{},
		keys.EscTimeoutMsg{},
		viewer.CopyRequestMsg{},
		panel.RereadDoneMsg{},
		panel.TerminalMsg{},
	}
	for _, msg := range background {
		if !app.IsBackground(msg) {
			t.Errorf("%T is not background", msg)
		}
	}
	for _, msg := range []tea.Msg{tea.KeyPressMsg{Code: 'a'}, tea.WindowSizeMsg{}, nil} {
		if app.IsBackground(msg) {
			t.Errorf("%T is background", msg)
		}
	}
}
