package shell

import (
	"os"
	"sync"
	"syscall"
	"time"
)

// interruptGrace keeps SIGINT swallowed for a moment after a child that
// owned the terminal ended. The C-c that ended it reaches the program at
// the same time, and the signal goroutine may read it only after the child
// is gone.
const interruptGrace = time.Second

// InterruptGate tells a program's signal handler that SIGINT belongs to a
// child that owns the terminal. While tea.Exec runs a child the terminal
// is in cooked mode, so C-c makes the tty send SIGINT to the whole
// foreground process group, the program included. The zero value is ready
// to use.
type InterruptGate struct {
	mu         sync.Mutex
	held       int
	releasedAt time.Time
	// now is time.Now unless a test replaces it.
	now func() time.Time
}

func (g *InterruptGate) clock() time.Time {
	if g.now != nil {
		return g.now()
	}
	return time.Now()
}

// Hold marks a child as owning the terminal until release is called.
// release may be called more than once.
func (g *InterruptGate) Hold() (release func()) {
	g.mu.Lock()
	g.held++
	g.mu.Unlock()
	var once sync.Once
	return func() {
		once.Do(func() {
			g.mu.Lock()
			defer g.mu.Unlock()
			g.held--
			g.releasedAt = g.clock()
		})
	}
}

// Swallow reports whether a SIGINT received now is meant for a child: one
// holds the gate, or the last one let it go less than a second ago.
func (g *InterruptGate) Swallow() bool {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.held > 0 {
		return true
	}
	return !g.releasedAt.IsZero() && g.clock().Sub(g.releasedAt) < interruptGrace
}

// ForwardQuitSignals calls quit on the first signal from sigs that is not
// a SIGINT meant for a child holding gate. It returns after quit, or when
// sigs is closed; a program runs it in its own goroutine.
func ForwardQuitSignals(sigs <-chan os.Signal, gate *InterruptGate, quit func()) {
	for sig := range sigs {
		if sig == syscall.SIGINT && gate.Swallow() {
			continue
		}
		quit()
		return
	}
}
