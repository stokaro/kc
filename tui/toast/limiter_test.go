package toast_test

import (
	"sync"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/stokaro/kc/tui/toast"
)

func shown(t *testing.T, cmd tea.Cmd) (toast.ShowMsg, bool) {
	t.Helper()
	if cmd == nil {
		return toast.ShowMsg{}, false
	}
	msg, ok := cmd().(toast.ShowMsg)
	if !ok {
		t.Fatalf("the limiter's command returned %#v, want a ShowMsg", msg)
	}
	return msg, true
}

// The limiter shows the trimmed text as an error for five seconds, and
// holds back what follows within the minimum interval.
func TestLimiterHoldsBackWithinTheInterval(t *testing.T) {
	t.Parallel()
	l := toast.NewLimiter(time.Hour)
	got, ok := shown(t, l.Errorf(" Copy %s failed: %v\n", "pod/x", "forbidden"))
	if want := (toast.ShowMsg{Text: "Copy pod/x failed: forbidden", TTL: 5 * time.Second}); !ok || got != want {
		t.Fatalf("the first error shows %#v (%v), want %#v", got, ok, want)
	}
	if _, ok := shown(t, l.Errorf("another failure")); ok {
		t.Error("an error within the interval shows")
	}
}

// Without a minimum interval, a new text shows at once, and a repeat of
// the last text is held back.
func TestLimiterHoldsBackARepeat(t *testing.T) {
	t.Parallel()
	l := toast.NewLimiter(0)
	if _, ok := shown(t, l.Errorf("Reread failed")); !ok {
		t.Fatal("the first error does not show")
	}
	if _, ok := shown(t, l.Errorf("Reread failed")); ok {
		t.Error("the repeat shows")
	}
	if got, ok := shown(t, l.Errorf("Logs stream failed")); !ok || got.Text != "Logs stream failed" {
		t.Errorf("another text shows %#v (%v)", got, ok)
	}
}

// Of errors that arrive at once from several goroutines, one shows.
func TestLimiterFromSeveralGoroutines(t *testing.T) {
	t.Parallel()
	l := toast.NewLimiter(time.Hour)
	var (
		wg    sync.WaitGroup
		mu    sync.Mutex
		shows int
	)
	for i := range 8 {
		wg.Go(func() {
			if cmd := l.Errorf("failure %d", i); cmd != nil {
				mu.Lock()
				shows++
				mu.Unlock()
			}
		})
	}
	wg.Wait()
	if shows != 1 {
		t.Errorf("%d errors show, want 1", shows)
	}
}
