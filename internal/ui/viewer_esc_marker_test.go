package ui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

// A lone Esc closes a viewer only when the Esc timeout passes. While it
// waits, the viewer's key bar starts with "Esc-", as the panels' bar does
// (#387); the viewer used to sit still for a second with no sign. The next
// key clears the marker, and the slots after it still take clicks.
func TestViewerKeyBarShowsThePendingEsc(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "notes.txt"), []byte("hello local\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	a := newLocalPanelApp(t, dir, "notes.txt")
	a.Update(tea.KeyPressMsg{Code: tea.KeyF3})
	if !a.modalManager.IsModalVisible() {
		t.Fatal("F3 opened no viewer")
	}
	if line := bottomLine(a); strings.Contains(line, "Esc-") {
		t.Fatalf("a marker without Esc: %q", line)
	}

	a.Update(tea.KeyPressMsg{Code: tea.KeyEscape})
	if line := bottomLine(a); !strings.HasPrefix(line, " Esc- ") || !strings.Contains(line, "10Close") {
		t.Fatalf("after Esc the viewer's bar is %q", line)
	}
	a.Update(tea.KeyPressMsg{Code: tea.KeyDown})
	if line := bottomLine(a); strings.Contains(line, "Esc-") {
		t.Fatalf("the key after Esc left the marker: %q", line)
	}

	// With the marker shown, a click on F10 hits F10.
	a.Update(tea.KeyPressMsg{Code: tea.KeyEscape})
	x := strings.Index(bottomLine(a), "10Close") + 2
	a.Update(tea.MouseClickMsg{X: x, Y: a.height - 1, Button: tea.MouseLeft})
	a.Update(tea.MouseReleaseMsg{X: x, Y: a.height - 1, Button: tea.MouseLeft})
	if a.modalManager.IsModalVisible() {
		t.Fatalf("a click on F10 at column %d with the marker shown did not close the viewer", x)
	}
}

// Only a window that closes on the Esc timeout shows the marker. A dialog
// whose Esc waits for a second Esc keeps its bar.
func TestEscMarkerOnlyInViewers(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name   string
		viewer bool
	}{{"viewer", true}, {"dialog", false}} {
		m := NewModal(tc.name, &hintedModel{hints: viewerHints()})
		m.SetDimensions(100, 20)
		m.SetCloseOnSingleEsc(false)
		m.SetCloseOnEscTimeout(tc.viewer)
		m.Show()
		m.Update(tea.KeyPressMsg{Code: tea.KeyEscape})
		line := ansi.Strip(m.buildFooter(true))
		if got := strings.HasPrefix(line, " Esc- "); got != tc.viewer {
			t.Errorf("%s: marker shown %t, want %t: %q", tc.name, got, tc.viewer, line)
		}
		if w := ansi.StringWidth(m.buildFooter(true)); w != 100 {
			t.Errorf("%s: the bar is %d cells wide, want 100", tc.name, w)
		}
	}
}

// q closes the dashboard at once, from any level, as F10 does; a lone Esc
// waits for the Esc timeout and steps back one level (#387).
func TestDashboardQCloses(t *testing.T) {
	app := newDashboardTestApp(t, 100, 30)
	// Closing stops the engine; the fake sources have none.
	app.dash.engine = &gatedInfo{cancel: func() {}}
	app = feedMenu(app, tea.KeyPressMsg{Code: tea.KeyF4}, tea.KeyPressMsg{Code: 'q', Text: "q"})
	if app.dashboardOpen() {
		t.Fatal("q did not close the dashboard")
	}
}
