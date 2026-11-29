package ui

import (
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	tuitoast "github.com/stokaro/kc/tui/toast"
)

func messageLogApp(t *testing.T) *App {
	t.Helper()
	app := NewApp()
	model, _ := app.Update(tea.WindowSizeMsg{Width: 80, Height: 24})
	return model.(*App)
}

func commandMenuEntry(t *testing.T, a *App, label string) func() tea.Cmd {
	t.Helper()
	for _, item := range a.commandMenuItems() {
		if item.Label == label {
			if item.Disabled || item.Run == nil {
				t.Fatalf("Command > %s is disabled", label)
			}
			return item.Run
		}
	}
	t.Fatalf("the Command menu has no entry %q", label)
	return nil
}

// The message log keeps the messages of the bottom line after they are
// gone, newest first and whole, also the part the bottom line cut.
func TestMessageLogListsTheRecentMessages(t *testing.T) {
	a := messageLogApp(t)
	long := "Cannot switch to refused: Cannot reach 127.0.0.1:53707: connection refused, and this message is longer than the screen is wide"
	a.Update(showToastMsg{Text: "Could not read pods in shop: cannot reach 10.0.0.1:6443: no answer in time. Try again.", TTL: time.Second})
	a.Update(showToastMsg{Text: "Copied kubectl get pods", TTL: time.Second, Info: true})
	a.Update(showToastMsg{Text: long, TTL: time.Second})

	commandMenuEntry(t, a, "Messa&ge log")()
	if _, ok := a.screen.Modals().Window("yaml_viewer").Content().(*TextViewer); !ok || !a.screen.Modals().IsVisible() {
		t.Fatal("Command > Message log opened no viewer")
	}
	screen := ansi.Strip(a.View().Content)
	var order []int
	for _, want := range []string{"Cannot switch to refused", "Copied kubectl get pods", "Could not read pods in shop"} {
		i := strings.Index(screen, want)
		if i < 0 {
			t.Fatalf("the message log does not show %q:\n%s", want, screen)
		}
		order = append(order, i)
	}
	if order[0] > order[1] || order[1] > order[2] {
		t.Errorf("the messages are not newest first:\n%s", screen)
	}
	// Wrapped at 80 columns, the end of the long message is there too.
	if !strings.Contains(strings.Join(strings.Fields(screen), " "), "longer than the screen is wide") {
		t.Errorf("the long message is cut:\n%s", screen)
	}
}

// Before the first message, the message log says what it is for.
func TestMessageLogText(t *testing.T) {
	t.Parallel()
	var log tuitoast.Log
	if got := messageLogText(&log); got != messageLogEmpty {
		t.Errorf("empty log = %q, want %q", got, messageLogEmpty)
	}
	at := time.Date(2026, 11, 28, 14, 0, 1, 0, time.Local)
	log.Add("Could not read pods", false, at)
	if got, want := messageLogText(&log), "14:00:01  Could not read pods\n"; got != want {
		t.Errorf("log = %q, want %q", got, want)
	}
}
