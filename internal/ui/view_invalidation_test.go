package ui

import (
	"errors"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
)

// A message that changes state must not leave the cached frame on screen.
// Update drops the cache for every message except the timers that keep it
// on purpose, so a handler that returns early cannot forget the redraw.
func TestResultMessagesDropTheCachedFrame(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		msg  tea.Msg
	}{
		// The panel rereads its folder after a delete; before the fix the
		// frame kept the deleted row until another event came.
		{"delete result", resourceDeletedMsg{target: deleteTarget{panelIdx: 0}}},
		{"delete failure", resourceDeletedMsg{target: deleteTarget{panelIdx: 1}, err: errors.New("forbidden")}},
		{"kubectl edit finished", kubectlEditFinishedMsg{panelIndex: 0}},
		{"namespace created", namespaceCreatedMsg{name: "team-a"}},
		{"discovery refreshed", DiscoveryRefreshedMsg{}},
		{"escape timeout", EscTimeoutMsg{}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			a := NewApp()
			t.Cleanup(a.cancel)
			a.Update(tea.WindowSizeMsg{Width: 100, Height: 30})
			a.mainViewCache.set("stale", nil)
			a.Update(tt.msg)
			if _, _, ok := a.mainViewCache.get(); ok {
				t.Fatalf("%T kept the cached frame", tt.msg)
			}
		})
	}
}

// The busy and toast timers fire several times a second and change the
// screen only when they say so; between those ticks the frame stays cached.
func TestIdleTimersKeepTheCachedFrame(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		// msg sets the App up and returns the message.
		msg func(t *testing.T, a *App) tea.Msg
	}{
		{"busy tick while idle", func(t *testing.T, a *App) tea.Msg {
			show, done := busyMsgs(t, a.withBusy("work", 0, func() tea.Msg { return nil }))
			tick, _ := a.busy.Update(show)
			a.busy.Update(done)
			return tick()
		}},
		{"busy show for an old token", func(t *testing.T, a *App) tea.Msg {
			old, _ := busyMsgs(t, a.withBusy("old", 0, func() tea.Msg { return nil }))
			a.withBusy("new", time.Hour, func() tea.Msg { return nil })
			return old
		}},
		{"toast tick before the toast ends", func(_ *testing.T, a *App) tea.Msg {
			a.toast.Update(showToastMsg{Text: "Saved", TTL: time.Hour})
			return toastTickMsg{}
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			a := NewApp()
			t.Cleanup(a.cancel)
			a.Update(tea.WindowSizeMsg{Width: 100, Height: 30})
			msg := tt.msg(t, a)
			a.mainViewCache.set("cached", nil)
			a.Update(msg)
			if view, _, ok := a.mainViewCache.get(); !ok || view != "cached" {
				t.Fatalf("%T dropped the cached frame", msg)
			}
		})
	}
}

// busyMsgs runs the command of withBusy work and returns the message that
// shows the busy marker and the one that ends the work.
func busyMsgs(t *testing.T, cmd tea.Cmd) (show, done tea.Msg) {
	t.Helper()
	batch, ok := cmd().(tea.BatchMsg)
	if !ok || len(batch) != 2 {
		t.Fatalf("withBusy returned %#v, want a batch of two commands", batch)
	}
	return batch[0](), batch[1]()
}
