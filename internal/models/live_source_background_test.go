package models

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"k8s.io/apimachinery/pkg/runtime/schema"

	table "github.com/stokaro/kc/internal/table"
)

func backgroundSource(t *testing.T, populate func(context.Context) ([]table.Row, error), onDirty func()) *liveObjectRowSource {
	t.Helper()
	src := newLiveObjectRowSourceWithHooks(populate, onDirty, nil)
	src.useBackground(Deps{Ctx: t.Context()})
	return src
}

func oneRow(id string) []table.Row {
	return []table.Row{NewSimpleItem(id, []string{id}, []string{id}, WhiteStyle())}
}

// A slow list must not hold the UI past its deadline; the rows appear once
// the load finishes and the folder is told to repaint.
func TestLiveSourceSlowLoadDoesNotBlock(t *testing.T) {
	release := make(chan struct{})
	notified := make(chan struct{}, 4)
	src := backgroundSource(t, func(context.Context) ([]table.Row, error) {
		<-release
		return oneRow("a"), nil
	}, func() { notified <- struct{}{} })

	ui, cancel := context.WithTimeout(t.Context(), 20*time.Millisecond)
	defer cancel()
	start := time.Now()
	if n := src.Len(ui); n != 0 {
		t.Fatalf("Len = %d before the load finished", n)
	}
	if d := time.Since(start); d > 200*time.Millisecond {
		t.Fatalf("Len blocked for %v", d)
	}
	close(release)
	select {
	case <-notified:
	case <-time.After(5 * time.Second):
		t.Fatalf("the folder was never told the rows arrived")
	}
	if n := src.Len(t.Context()); n != 1 {
		t.Fatalf("Len = %d after the load", n)
	}
}

// A burst of events reloads the list at most once per interval.
func TestLiveSourceCoalescesEvents(t *testing.T) {
	old := listRefreshInterval
	listRefreshInterval = 200 * time.Millisecond
	t.Cleanup(func() { listRefreshInterval = old })

	var loads atomic.Int32
	var mu sync.Mutex
	dirty := 0
	src := backgroundSource(t, func(context.Context) ([]table.Row, error) {
		loads.Add(1)
		return oneRow("a"), nil
	}, func() { mu.Lock(); dirty++; mu.Unlock() })

	src.Len(t.Context())
	for range 50 {
		src.MarkDirty()
		src.Len(t.Context())
	}
	if n := loads.Load(); n != 1 {
		t.Fatalf("%d loads inside one interval, want 1", n)
	}
	// After the interval the pending change is loaded once.
	deadline := time.Now().Add(5 * time.Second)
	for loads.Load() < 2 && time.Now().Before(deadline) {
		time.Sleep(20 * time.Millisecond)
		src.Len(t.Context())
	}
	if n := loads.Load(); n != 2 {
		t.Fatalf("%d loads after the interval, want 2", n)
	}
}

// An event that arrives while a load runs is not lost: the load that ends
// after it must not clear the mark, so the list loads once more after the
// interval (#441).
func TestLiveSourceKeepsAnEventDuringALoad(t *testing.T) {
	old := listRefreshInterval
	listRefreshInterval = 50 * time.Millisecond
	t.Cleanup(func() { listRefreshInterval = old })

	var loads atomic.Int32
	started := make(chan struct{}, 4)
	release := make(chan struct{})
	src := backgroundSource(t, func(context.Context) ([]table.Row, error) {
		n := loads.Add(1)
		if n == 1 {
			started <- struct{}{}
			<-release
		}
		return oneRow("a"), nil
	}, func() {})

	ui, cancel := context.WithTimeout(t.Context(), 10*time.Millisecond)
	src.Len(ui) // starts the first load and gives up waiting
	cancel()
	select {
	case <-started:
	case <-time.After(5 * time.Second):
		t.Fatal("the first load did not start")
	}
	src.MarkDirty() // the event arrives while the first load runs
	close(release)

	deadline := time.Now().Add(5 * time.Second)
	for loads.Load() < 2 && time.Now().Before(deadline) {
		time.Sleep(20 * time.Millisecond)
		src.Len(t.Context())
	}
	if n := loads.Load(); n != 2 {
		t.Fatalf("%d loads, want 2: the event during the first load was lost", n)
	}
}

func TestLiveSourcePausedWhileDialogOpen(t *testing.T) {
	var loads atomic.Int32
	act := &Activity{}
	src := newLiveObjectRowSourceWithHooks(func(context.Context) ([]table.Row, error) {
		loads.Add(1)
		return oneRow("a"), nil
	}, nil, nil)
	src.useBackground(Deps{Ctx: t.Context(), Activity: act})
	src.Len(t.Context())

	act.Pause()
	src.lastLoad = time.Time{}
	src.MarkDirty()
	src.Len(t.Context())
	if n := loads.Load(); n != 1 {
		t.Fatalf("loaded %d times while paused, want 1", n)
	}
	act.Resume()
	src.Len(t.Context())
	if n := loads.Load(); n != 2 {
		t.Fatalf("loaded %d times after resume, want 2", n)
	}
}

func TestLiveSourceCloseStopsWatch(t *testing.T) {
	stopped := false
	src := newLiveObjectRowSourceWithHooks(func(context.Context) ([]table.Row, error) { return nil, nil }, nil,
		func(func(), func()) (func(), error) { return func() { stopped = true }, nil })
	src.Len(t.Context())
	src.Close()
	if !stopped {
		t.Fatalf("Close must cancel the watch")
	}
}

// Until its first load ends a list says that it reads, instead of looking
// empty: a list of 2000 pods showed only /.. for seconds (#387). A later
// reload keeps the rows and says nothing.
func TestLiveSourceSaysItReadsUntilTheFirstLoadEnds(t *testing.T) {
	release := make(chan struct{})
	notified := make(chan struct{}, 4)
	src := backgroundSource(t, func(context.Context) ([]table.Row, error) {
		<-release
		return oneRow("a"), nil
	}, func() { notified <- struct{}{} })
	src.setTarget(liveSourceTarget{gvr: schema.GroupVersionResource{Version: "v1", Resource: "pods"}, namespace: "shop"})

	ui, cancel := context.WithTimeout(t.Context(), 20*time.Millisecond)
	defer cancel()
	src.Len(ui)
	var loading *ListLoading
	if err := src.listProblem(); !errors.As(err, &loading) || loading.Error() != "reading pods" {
		t.Fatalf("listProblem during the first load = %v, want reading pods", err)
	}
	close(release)
	select {
	case <-notified:
	case <-time.After(5 * time.Second):
		t.Fatal("the folder was never told the rows arrived")
	}
	if err := src.listProblem(); err != nil {
		t.Fatalf("listProblem after the load = %v", err)
	}
}
