package ui

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/stokaro/kc/internal/models"
)

// q closes the F3 viewer and Space pages it, as in less, mc's viewer and
// kc's help viewer.
func TestF3ViewerQClosesAndSpacePages(t *testing.T) {
	dir := t.TempDir()
	var body strings.Builder
	for i := range 200 {
		fmt.Fprintf(&body, "line %03d\n", i)
	}
	if err := os.WriteFile(filepath.Join(dir, "notes.txt"), []byte(body.String()), 0o600); err != nil {
		t.Fatal(err)
	}
	a := newLocalPanelApp(t, dir, "notes.txt")
	a.Update(tea.KeyPressMsg{Code: tea.KeyF3})
	if !a.modalManager.IsModalVisible() {
		t.Fatal("F3 opened no viewer")
	}
	if !strings.Contains(a.View().Content, "line 000") {
		t.Fatalf("the viewer does not start at the top:\n%s", a.View().Content)
	}
	a.Update(tea.KeyPressMsg{Code: tea.KeySpace, Text: " "})
	if view := a.View().Content; strings.Contains(view, "line 000") || !strings.Contains(view, "line 040") {
		t.Fatalf("Space did not page down:\n%s", view)
	}
	a.Update(tea.KeyPressMsg{Code: 'q', Text: "q"})
	if a.modalManager.IsModalVisible() {
		t.Fatal("q did not close the viewer")
	}
}

func TestLogsViewerQClosesAndStopsTheStream(t *testing.T) {
	t.Parallel()
	streams := &fakeLogStreams{text: func(_ models.LogsSpec) string { return "" }}
	v := NewLogsViewer("logs:web/p/app", testLogsSpec(), streams.open, "dracula")
	v.SetDimensions(80, 20)
	closed := false
	v.SetOnClose(func() tea.Cmd { closed = true; return nil })
	v.Update(tea.KeyPressMsg{Code: 'q', Text: "q"})
	if !closed || !v.closed {
		t.Fatalf("q: onClose called %t, stream stopped %t", closed, v.closed)
	}
}

func TestDiffViewerQCloses(t *testing.T) {
	t.Parallel()
	v := loadedViewer(t, compareSnap("b", map[int]string{5: "x"}))
	closed := false
	v.onClose = func() tea.Cmd { closed = true; return nil }
	v.inner.SetCallbacks(nil, v.onOptions, v.onClose)
	pressDiffKey(v, "q")
	if !closed {
		t.Fatal("q did not close the diff viewer")
	}
}

// n goes to the next change in the diff viewer, as in mc's; after a
// search it repeats the search, as in the F3 viewer and less, so the
// next match needs no Shift-F7. Space still goes to the next change.
func TestDiffViewerNIsNextMatchWhileSearching(t *testing.T) {
	t.Parallel()
	v := loadedViewer(t, compareSnap("a", map[int]string{2: "x", 20: "y", 38: "z"}))
	if len(v.result.ChangeLines) != 3 {
		t.Fatalf("want 3 changes, got %v", v.result.ChangeLines)
	}
	pressDiffKey(v, "/")
	for _, r := range "value: v1" {
		pressDiffKey(v, string(r))
	}
	v.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	if v.inner.SearchMode() || !v.inner.HasSearchMatches() {
		t.Fatalf("search not applied: dialog open %t, matches %t", v.inner.SearchMode(), v.inner.HasSearchMatches())
	}
	first := v.inner.FooterStatusText(80)
	pressDiffKey(v, "n")
	if v.current != -1 {
		t.Fatalf("n with a search moved to change %d", v.current)
	}
	if second := v.inner.FooterStatusText(80); second == first {
		t.Fatalf("n with a search did not move to the next match: %q", second)
	}
	pressDiffKey(v, "space")
	if v.current < 0 {
		t.Fatal("Space with a search did not go to a change")
	}
	hints := v.FooterHints()
	found := false
	for _, h := range hints {
		if h.Key == "n" {
			found = h.Label == "Next match"
		}
	}
	if !found {
		t.Fatalf("footer does not say n is the next match: %+v", hints)
	}
}

// liveLogsViewer returns a viewer whose stream opened and is waiting for
// lines.
func liveLogsViewer(t *testing.T, height int) *LogsViewer {
	t.Helper()
	streams := &fakeLogStreams{text: func(_ models.LogsSpec) string { return "" }}
	v := NewLogsViewer("logs:web/p/app", testLogsSpec(), streams.open, "dracula")
	v.SetDimensions(80, height)
	open := v.Init()
	v.Update(open())
	return v
}

func feedLogLines(v *LogsViewer, from, n int) {
	lines := make([]string, n)
	for i := range lines {
		lines[i] = fmt.Sprintf("line %d", from+i)
	}
	v.Update(logStreamMsg{viewer: v, gen: v.gen, lines: lines})
}

// The status line says whether the view follows the stream, and after
// PgUp how many lines came in below it.
func TestLogsViewerSaysFollowingOrPaused(t *testing.T) {
	t.Parallel()
	v := liveLogsViewer(t, 10)
	feedLogLines(v, 0, 30)
	if got := v.statusText(); !strings.HasPrefix(got, "following; ") {
		t.Fatalf("status while following = %q", got)
	}
	v.Update(tea.KeyPressMsg{Code: tea.KeyPgUp})
	feedLogLines(v, 30, 2)
	if got := v.statusText(); !strings.HasPrefix(got, "paused, 2 new lines (End follows); ") {
		t.Fatalf("status after PgUp and 2 lines = %q", got)
	}
	feedLogLines(v, 32, 1)
	if got := v.statusText(); !strings.HasPrefix(got, "paused, 3 new lines") {
		t.Fatalf("status after one more line = %q", got)
	}
	v.Update(tea.KeyPressMsg{Code: tea.KeyEnd})
	if got := v.statusText(); !strings.HasPrefix(got, "following; ") {
		t.Fatalf("status after End = %q", got)
	}
	v.Update(tea.KeyPressMsg{Code: tea.KeyPgUp})
	if got := v.statusText(); !strings.HasPrefix(got, "paused (End follows); ") {
		t.Fatalf("status after PgUp with no new line = %q", got)
	}
	// A search hides the status; the alert keeps the new lines.
	v.Update(tea.KeyPressMsg{Code: tea.KeyEnd})
	v.Update(tea.KeyPressMsg{Code: tea.KeyPgUp})
	feedLogLines(v, 33, 4)
	if got := v.alertText(); !strings.Contains(got, "paused, 4 new lines") {
		t.Fatalf("alert = %q, want the new lines", got)
	}
	// An ended stream does not follow anything.
	v.Update(logStreamMsg{viewer: v, gen: v.gen, done: true})
	if got := v.statusText(); strings.Contains(got, "following") || strings.Contains(got, "paused") {
		t.Fatalf("status of an ended stream = %q", got)
	}
}
