package toast

import (
	"fmt"
	"strings"
	"sync"
	"time"

	tea "charm.land/bubbletea/v2"
)

const (
	// limiterTTL is how long a toast of Limiter.Errorf stays.
	limiterTTL = 5 * time.Second
	// limiterRepeat is how long Limiter.Errorf holds back a repeat of the
	// text it showed last.
	limiterRepeat = 30 * time.Second
)

// Limiter shows error toasts at a limited rate, so a burst of failures,
// such as a refresh that fails every second, does not flood the line and
// the message log. It is safe for use by several goroutines.
type Limiter struct {
	mu          sync.Mutex
	lastToast   time.Time
	minInterval time.Duration
	lastText    string
}

// NewLimiter returns a Limiter that shows at most one toast per
// minInterval.
func NewLimiter(minInterval time.Duration) *Limiter {
	return &Limiter{minInterval: minInterval}
}

// Errorf returns a command that shows the formatted message as an error
// for five seconds, or nil when the limiter holds it back: less than the
// minimum interval passed since the last toast it allowed, or the message
// repeats that toast's text within 30 seconds.
func (l *Limiter) Errorf(format string, args ...any) tea.Cmd {
	msg := fmt.Sprintf(format, args...)
	msg = strings.TrimSpace(msg)
	l.mu.Lock()
	now := time.Now()
	suppressDup := (msg == l.lastText) && now.Sub(l.lastToast) < limiterRepeat
	allow := now.Sub(l.lastToast) >= l.minInterval && !suppressDup
	if allow {
		l.lastToast = now
		l.lastText = msg
	}
	l.mu.Unlock()
	if !allow {
		return nil
	}
	return Show(msg, limiterTTL)
}
