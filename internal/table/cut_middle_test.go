package table

import (
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"
)

// A column that cuts in the middle keeps the start and the end of a long
// cell, so generated names that share a start stay apart; an end cut made
// them all read "web-6989b6…" (#387). A short cell is not touched.
func TestCutMiddleKeepsTheEnd(t *testing.T) {
	t.Parallel()
	rows := []Row{
		SimpleRow{ID: "a", Cells: []string{"/web-6989b69646-lwzxt", "Running"}},
		SimpleRow{ID: "b", Cells: []string{"/web-6989b69646-qtjvj", "ImagePullBackOff"}},
		SimpleRow{ID: "c", Cells: []string{"/api", "Running"}},
	}
	cols := []Column{{Title: "Name", MinWidth: 14, CutMiddle: true}, {Title: "Status"}}
	bt := NewBigTable(cols, NewSliceList(rows), 31, 6)
	bt.BorderVertical(t.Context(), true)
	bt.Refresh(t.Context())
	view := ansi.Strip(bt.View().Content)
	for _, want := range []string{"/web-69…-lwzxt│Running", "/web-69…-qtjvj│ImagePullBackOff", "/api          │Running"} {
		if !strings.Contains(view, want) {
			t.Errorf("view misses %q:\n%s", want, view)
		}
	}
}

// A column that stops at its share narrows to two fifths of the viewport
// and no further, even when the line still pans; a column with only a
// MinWidth goes down to it.
func TestStopAtShare(t *testing.T) {
	t.Parallel()
	rows := []Row{SimpleRow{ID: "a", Cells: []string{"/catalog-69856bb98f-nrznt", "1/1", "ImagePullBackOff", "restarts", "age"}}}
	width := func(stop bool) int {
		cols := []Column{{Title: "Name", MinWidth: 8, StopAtShare: stop}, {Title: "Ready"}, {Title: "Status"}, {Title: "Restarts"}, {Title: "Age"}}
		bt := NewBigTable(cols, NewSliceList(rows), 40, 4)
		bt.Refresh(t.Context())
		return bt.computeScrollBaseWidths()[0]
	}
	if got := width(true); got != 16 {
		t.Errorf("a column that stops at its share is %d wide, want 16 (two fifths of 40)", got)
	}
	if got := width(false); got != 8 {
		t.Errorf("a column with a MinWidth is %d wide, want 8", got)
	}
}
