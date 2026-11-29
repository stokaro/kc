package nav_test

import (
	"strings"
	"testing"

	"github.com/stokaro/kc/tui/nav"
)

// place is a location: id says where, label is what a menu shows and
// takes no part in Equal.
type place struct{ id, label string }

func (p place) Equal(o place) bool { return p.id == o.id }

func at(id string) place { return place{id: id, label: "/" + id} }

func ids(h *nav.History[place]) string {
	entries, idx := h.Entries()
	var b strings.Builder
	for i, e := range entries {
		if i > 0 {
			b.WriteByte(' ')
		}
		if i == idx {
			b.WriteByte('*')
		}
		b.WriteString(e.id)
	}
	return b.String()
}

func TestHistoryMoves(t *testing.T) {
	t.Parallel()
	h := nav.NewHistory[place](0)
	if _, ok := h.Current(); ok {
		t.Fatal("an empty history has a current place")
	}
	if _, ok := h.Back(); ok {
		t.Fatal("Back in an empty history")
	}
	for _, id := range []string{"a", "b", "c"} {
		h.Record(at(id))
	}
	if got := ids(h); got != "a b *c" {
		t.Fatalf("after recording a, b, c: %s", got)
	}
	if p, ok := h.Back(); !ok || p.id != "b" {
		t.Fatalf("Back = %v, %v", p, ok)
	}
	if p, ok := h.Forward(); !ok || p.id != "c" {
		t.Fatalf("Forward = %v, %v", p, ok)
	}
	if _, ok := h.Forward(); ok {
		t.Fatal("Forward past the end")
	}
	if p, ok := h.Go(0); !ok || p.id != "a" {
		t.Fatalf("Go(0) = %v, %v", p, ok)
	}
	if _, ok := h.Back(); ok {
		t.Fatal("Back past the start")
	}
	if _, ok := h.Go(3); ok {
		t.Fatal("Go past the end")
	}
	if _, ok := h.Go(-1); ok {
		t.Fatal("Go(-1)")
	}
	// Recording after Back drops the places ahead of the cursor.
	h.Record(at("d"))
	if got := ids(h); got != "a *d" {
		t.Fatalf("Record after Go(0): %s, want the places after a dropped", got)
	}
}

// A place is kept once: recording it again moves it to the end, and
// recording the current place again only updates its label.
func TestHistoryKeepsAPlaceOnce(t *testing.T) {
	t.Parallel()
	var h nav.History[place]
	for _, id := range []string{"a", "b", "c", "a"} {
		h.Record(at(id))
	}
	if got := ids(&h); got != "b c *a" {
		t.Fatalf("recording a again: %s, want it moved to the end", got)
	}
	h.Record(place{id: "a", label: "renamed"})
	if got := ids(&h); got != "b c *a" {
		t.Fatalf("recording the current place again moved something: %s", got)
	}
	if cur, _ := h.Current(); cur.label != "renamed" {
		t.Fatalf("label %q, want the newer one", cur.label)
	}
}

func TestHistoryLimit(t *testing.T) {
	t.Parallel()
	h := nav.NewHistory[place](3)
	for _, id := range []string{"a", "b", "c", "d", "e"} {
		h.Record(at(id))
	}
	if got := ids(h); got != "c d *e" {
		t.Fatalf("limit 3: %s, want the oldest dropped", got)
	}
	var zero nav.History[place]
	for i := range nav.DefaultHistoryLimit + 5 {
		zero.Record(at(string(rune('A' + i))))
	}
	if entries, idx := zero.Entries(); len(entries) != nav.DefaultHistoryLimit || idx != len(entries)-1 {
		t.Fatalf("zero value: %d entries, cursor %d; want %d with the cursor on the last", len(entries), idx, nav.DefaultHistoryLimit)
	}
}

func TestHistoryEntriesIsACopy(t *testing.T) {
	t.Parallel()
	h := nav.NewHistory[place](0)
	h.Record(at("a"))
	entries, _ := h.Entries()
	entries[0] = at("changed")
	if cur, _ := h.Current(); cur.id != "a" {
		t.Fatalf("Entries shares the history's slice: current %q", cur.id)
	}
}
