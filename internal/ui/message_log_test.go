package ui

import (
	"fmt"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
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
	a.Update(showToastMsg{text: "Could not read pods in shop: cannot reach 10.0.0.1:6443: no answer in time. Try again.", ttl: time.Second})
	a.Update(showToastMsg{text: "Copied kubectl get pods", ttl: time.Second, info: true})
	a.Update(showToastMsg{text: long, ttl: time.Second})

	commandMenuEntry(t, a, "Messa&ge log")()
	if _, ok := a.modalManager.modals["yaml_viewer"].content.(*TextViewer); !ok || !a.modalManager.IsModalVisible() {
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

func TestMessageLogText(t *testing.T) {
	at := func(s int) time.Time { return time.Date(2026, 11, 28, 14, 0, s, 0, time.Local) }
	tests := []struct {
		name string
		log  func(a *App)
		want string
	}{
		{name: "empty", log: func(*App) {}, want: "No messages yet. The messages kc shows on the bottom line are kept here.\n"},
		{
			name: "newest first",
			log: func(a *App) {
				a.logMessage("first", false, at(1))
				a.logMessage("second", true, at(2))
			},
			want: "14:00:02  second\n14:00:01  first\n",
		},
		{
			name: "a repeat in a row is counted",
			log: func(a *App) {
				a.logMessage("Could not read pods", false, at(1))
				a.logMessage("Could not read pods", false, at(31))
				a.logMessage("Could not read pods", false, at(59))
			},
			want: "14:00:59  Could not read pods (3 times since 14:00:01)\n",
		},
		{
			name: "a repeat after another message is not",
			log: func(a *App) {
				a.logMessage("a", false, at(1))
				a.logMessage("b", false, at(2))
				a.logMessage("a", false, at(3))
			},
			want: "14:00:03  a\n14:00:02  b\n14:00:01  a\n",
		},
		{name: "blank text is not kept", log: func(a *App) { a.logMessage("  ", false, at(1)) }, want: "No messages yet. The messages kc shows on the bottom line are kept here.\n"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			a := &App{}
			tt.log(a)
			if got := messageLogText(a.messages); got != tt.want {
				t.Errorf("messageLogText =\n%s\nwant\n%s", got, tt.want)
			}
		})
	}
}

// The log keeps the newest messageLogSize messages.
func TestMessageLogDropsTheOldest(t *testing.T) {
	a := &App{}
	for i := range messageLogSize + 5 {
		a.logMessage(fmt.Sprintf("message %d", i), false, time.Now())
	}
	if len(a.messages) != messageLogSize {
		t.Fatalf("kept %d messages, want %d", len(a.messages), messageLogSize)
	}
	if got, want := a.messages[0].text, "message 5"; got != want {
		t.Errorf("oldest kept = %q, want %q", got, want)
	}
	if got, want := a.messages[messageLogSize-1].text, fmt.Sprintf("message %d", messageLogSize+4); got != want {
		t.Errorf("newest kept = %q, want %q", got, want)
	}
}
