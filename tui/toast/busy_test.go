package toast_test

import (
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/stokaro/kc/tui/toast"
)

// runBusy runs b.Run and returns the message that shows the marker and
// the one that ends the work.
func runBusy(t *testing.T, b *toast.Busy, label string, result tea.Msg) (show, done tea.Msg) {
	t.Helper()
	batch, ok := b.Run(label, 0, func() tea.Msg { return result })().(tea.BatchMsg)
	if !ok || len(batch) != 2 {
		t.Fatalf("Run returned %#v, want a batch of two commands", batch)
	}
	return batch[0](), batch[1]()
}

// The marker shows after the delay, turns while the work runs, and goes
// away when the work ends; the work's result comes back as a
// BusyResultMsg.
func TestBusyShowsWhileTheWorkRuns(t *testing.T) {
	t.Parallel()
	var b toast.Busy
	if b.Active() || b.View() != "" {
		t.Fatal("the zero Busy shows a marker")
	}
	show, done := runBusy(t, &b, "Copy", "copied")
	if b.Label() != "Copy" {
		t.Errorf("Label = %q, want Copy", b.Label())
	}
	if b.Active() {
		t.Fatal("the marker shows before its delay")
	}

	tick, changed := b.Update(show)
	if !changed || tick == nil || !b.Active() {
		t.Fatalf("after the show message: changed %v, tick %v, shown %v", changed, tick != nil, b.Active())
	}
	first := ansi.Strip(b.View())
	if first != " \\/ \n /\\ " {
		t.Errorf("first frame = %q", first)
	}
	next, changed := b.Update(tick())
	if !changed || next == nil || ansi.Strip(b.View()) == first {
		t.Errorf("a tick: changed %v, next tick %v, frame %q; want the next frame", changed, next != nil, ansi.Strip(b.View()))
	}

	cmd, changed := b.Update(done)
	if !changed || b.Active() || b.View() != "" {
		t.Fatalf("after the work: changed %v, shown %v", changed, b.Active())
	}
	if got, ok := cmd().(toast.BusyResultMsg); !ok || got.Msg != "copied" {
		t.Fatalf("the result = %#v, want a BusyResultMsg with copied", got)
	}
	// The tick of the marker that went away stops.
	if cmd, changed := b.Update(next()); changed || cmd != nil {
		t.Errorf("a tick after the work: changed %v, cmd %v", changed, cmd != nil)
	}
}

// Newer work takes the marker over: the show message and the end of
// earlier work leave it alone, and the earlier result still arrives.
func TestBusyFollowsTheNewestWork(t *testing.T) {
	t.Parallel()
	var b toast.Busy
	oldShow, oldDone := runBusy(t, &b, "old", "old result")
	newShow, newDone := runBusy(t, &b, "new", "new result")
	if b.Label() != "new" {
		t.Errorf("Label = %q, want new", b.Label())
	}
	if cmd, changed := b.Update(oldShow); changed || cmd != nil || b.Active() {
		t.Fatalf("the old show message: changed %v, cmd %v, shown %v", changed, cmd != nil, b.Active())
	}
	b.Update(newShow)
	cmd, changed := b.Update(oldDone)
	if changed || !b.Active() {
		t.Fatalf("the end of the old work: changed %v, shown %v; want the marker of the new work", changed, b.Active())
	}
	if got, ok := cmd().(toast.BusyResultMsg); !ok || got.Msg != "old result" {
		t.Fatalf("the old result = %#v, want it passed on", got)
	}
	if _, changed := b.Update(newDone); !changed || b.Active() {
		t.Fatalf("the end of the new work: changed %v, shown %v", changed, b.Active())
	}
}

// Work that returns nil ends without a result message, also when it ends
// before its delay.
func TestBusyWorkWithoutResult(t *testing.T) {
	t.Parallel()
	var b toast.Busy
	show, done := runBusy(t, &b, "Delete", nil)
	if cmd, changed := b.Update(done); !changed || cmd != nil {
		t.Fatalf("the end of the work: changed %v, cmd %v; want no result", changed, cmd != nil)
	}
	if _, changed := b.Update(show); changed || b.Active() {
		t.Fatalf("the show message after the work ended: changed %v, shown %v", changed, b.Active())
	}
}

// Messages of another Busy change nothing.
func TestBusyIgnoresAnotherBusy(t *testing.T) {
	t.Parallel()
	var mine, other toast.Busy
	runBusy(t, &mine, "mine", nil)
	show, done := runBusy(t, &other, "other", "other result")
	for _, msg := range []tea.Msg{show, done, toast.BusyTickMsg{}, tea.KeyPressMsg{Code: 'x'}} {
		if cmd, changed := mine.Update(msg); changed || cmd != nil || mine.Active() {
			t.Errorf("%T of another Busy: changed %v, cmd %v, shown %v", msg, changed, cmd != nil, mine.Active())
		}
	}
}

// The show message waits for the delay.
func TestBusyWaitsForTheDelay(t *testing.T) {
	t.Parallel()
	var b toast.Busy
	const delay = 50 * time.Millisecond
	batch := b.Run("Load", delay, func() tea.Msg { return nil })().(tea.BatchMsg)
	start := time.Now()
	show := batch[0]()
	if waited := time.Since(start); waited < delay {
		t.Errorf("the show message came after %s, want at least %s", waited, delay)
	}
	if _, changed := b.Update(show); !changed || !b.Active() {
		t.Errorf("the show message after the delay: changed %v, shown %v", changed, b.Active())
	}
}
