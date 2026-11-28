package viewer

import (
	"testing"

	tea "charm.land/bubbletea/v2"
)

func TestWidgetF3AndF10Close(t *testing.T) {
	for _, key := range []string{"f3", "f10"} {
		w := New("")
		w.SetContent("foo\nbar", Metadata{})
		closed := false
		w.SetCallbacks(nil, nil, func() tea.Cmd { closed = true; return nil })
		if _, handled := w.handleKey(key); !handled || !closed {
			t.Fatalf("%s: expected viewer to close (handled=%t closed=%t)", key, handled, closed)
		}
	}
}

func TestWidgetShiftF7ContinuesSearch(t *testing.T) {
	w := New("")
	w.SetContent("foo\nbar\nfoo", Metadata{})
	setSearch(t, w, "foo", SearchOptions{})
	if _, handled := w.handleKey("shift+f7"); !handled || w.activeMatch != 1 {
		t.Fatalf("expected shift+f7 to move to the next match, got %d", w.activeMatch)
	}
}

// q closes the viewer and Space and b page it, as in less, mc's viewer
// and the help viewer.
func TestWidgetQClosesSpaceAndBPage(t *testing.T) {
	t.Parallel()
	w := New("")
	w.SetPlainMode(true)
	w.SetContent("", Metadata{})
	lines := make([]string, 50)
	for i := range lines {
		lines[i] = "line"
	}
	w.SetLines(lines)
	w.Resize(40, 10)
	closed := false
	w.SetCallbacks(nil, nil, func() tea.Cmd { closed = true; return nil })

	if _, handled := w.Update(key("space")); !handled || w.Offset() != 10 {
		t.Fatalf("Space: handled %t, offset %d, want one page down (10)", handled, w.Offset())
	}
	if _, handled := w.Update(key("b")); !handled || w.Offset() != 0 {
		t.Fatalf("b: handled %t, offset %d, want back to the top", handled, w.Offset())
	}
	if _, handled := w.Update(key("q")); !handled || !closed {
		t.Fatalf("q: handled %t, closed %t", handled, closed)
	}
}

func TestPagedQClosesAndSpacePages(t *testing.T) {
	t.Parallel()
	w := newTestPaged(t, &pagedSource{data: numberedFile(100)})
	closed := false
	w.SetCallbacks(nil, nil, func() tea.Cmd { closed = true; return nil })
	pressPaged(t, w, "space")
	if got := screen(w); got[0] != "line 10" {
		t.Fatalf("after Space the page starts at %q", got[0])
	}
	pressPaged(t, w, "b")
	if got := screen(w); got[0] != "line 0" {
		t.Fatalf("after b the page starts at %q", got[0])
	}
	pressPaged(t, w, "q")
	if !closed {
		t.Fatal("q did not close the paged viewer")
	}
}
