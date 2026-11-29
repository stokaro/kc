package toast_test

import (
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/stokaro/kc/tui/toast"
)

// A toast stays while its time lasts, the tick keeps checking, and the
// first tick after its time hides it.
func TestToastStaysUntilItsTimeIsUp(t *testing.T) {
	t.Parallel()
	var ts toast.Toast
	cmd, changed := ts.Update(toast.ShowMsg{Text: "Cannot switch", TTL: time.Hour})
	if !changed || cmd == nil || !ts.Visible() || ts.Text() != "Cannot switch" || ts.Info() {
		t.Fatalf("after ShowMsg: changed %v, cmd %v, visible %v, text %q, info %v", changed, cmd != nil, ts.Visible(), ts.Text(), ts.Info())
	}
	cmd, changed = ts.Update(toast.TickMsg{})
	if changed || cmd == nil || !ts.Visible() {
		t.Fatalf("a tick within the time: changed %v, cmd %v, visible %v; want the toast kept and the next tick", changed, cmd != nil, ts.Visible())
	}

	// A newer toast replaces it; this one's time is up already.
	if _, changed = ts.Update(toast.ShowMsg{Text: "Saved", TTL: -time.Second, Info: true}); !changed || !ts.Info() {
		t.Fatalf("the second toast: changed %v, info %v", changed, ts.Info())
	}
	cmd, changed = ts.Update(toast.TickMsg{})
	if !changed || cmd != nil || ts.Visible() {
		t.Fatalf("a tick after the time: changed %v, cmd %v, visible %v; want the toast gone and no tick", changed, cmd != nil, ts.Visible())
	}
	if ts.Text() != "Saved" || ts.View(20) != "" {
		t.Errorf("after the toast went: text %q, view %q", ts.Text(), ts.View(20))
	}
	if cmd, changed = ts.Update(toast.TickMsg{}); changed || cmd != nil {
		t.Errorf("a tick without a toast: changed %v, cmd %v", changed, cmd != nil)
	}
	if cmd, changed = ts.Update(tea.KeyPressMsg{Code: 'x'}); changed || cmd != nil {
		t.Errorf("another message: changed %v, cmd %v", changed, cmd != nil)
	}
}

// The tick that the toast returns is a TickMsg.
func TestToastTicks(t *testing.T) {
	t.Parallel()
	var ts toast.Toast
	cmd, _ := ts.Update(toast.ShowMsg{Text: "x", TTL: time.Hour})
	if msg := cmd(); msg != (toast.TickMsg{}) {
		t.Fatalf("the toast's command returned %#v, want a TickMsg", msg)
	}
}

// Every toast shown goes into the log.
func TestToastKeepsEveryToastInTheLog(t *testing.T) {
	t.Parallel()
	var ts toast.Toast
	ts.Update(toast.ShowMsg{Text: "first", TTL: time.Second})
	ts.Update(toast.ShowMsg{Text: "second", TTL: time.Second, Info: true})
	got := ts.Log().Entries()
	if len(got) != 2 || got[0].Text != "first" || got[0].Info || got[1].Text != "second" || !got[1].Info {
		t.Fatalf("log = %+v, want first, then the confirmation second", got)
	}
}

func TestShowCommands(t *testing.T) {
	t.Parallel()
	if got, want := toast.Show("Failed", time.Second)(), (toast.ShowMsg{Text: "Failed", TTL: time.Second}); got != want {
		t.Errorf("Show = %#v, want %#v", got, want)
	}
	if got, want := toast.ShowInfo("Saved", time.Second)(), (toast.ShowMsg{Text: "Saved", TTL: time.Second, Info: true}); got != want {
		t.Errorf("ShowInfo = %#v, want %#v", got, want)
	}
}

func TestRender(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name  string
		text  string
		width int
		want  string
	}{
		{name: "fits", text: "Saved", width: 10, want: "Saved     "},
		{name: "exactly", text: "Saved", width: 5, want: "Saved"},
		{name: "cut", text: "Cannot reach the cluster", width: 10, want: "Cannot re…"},
		{name: "one column", text: "Saved", width: 1, want: "S"},
		{name: "no room", text: "Saved", width: 0, want: ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			for _, info := range []bool{false, true} {
				line := toast.Render(tt.text, info, tt.width)
				if got := ansi.Strip(line); got != tt.want {
					t.Errorf("info %v: Render = %q, want %q", info, got, tt.want)
				}
				if w := lipgloss.Width(line); w != tt.width {
					t.Errorf("info %v: width %d, want %d", info, w, tt.width)
				}
			}
		})
	}
}

// An error and a confirmation differ only in their colors.
func TestRenderColors(t *testing.T) {
	t.Parallel()
	errLine, infoLine := toast.Render("Saved", false, 10), toast.Render("Saved", true, 10)
	if errLine == infoLine {
		t.Fatalf("an error and a confirmation look the same: %q", errLine)
	}
	if !strings.Contains(errLine, "196") {
		t.Errorf("the error line %q is not on red (196)", errLine)
	}
	var ts toast.Toast
	ts.Update(toast.ShowMsg{Text: "Saved", TTL: time.Hour, Info: true})
	if got := ts.View(10); got != infoLine {
		t.Errorf("View = %q, want Render's %q", got, infoLine)
	}
}
