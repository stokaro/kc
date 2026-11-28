package models

import (
	"time"

	"github.com/stokaro/kc/internal/kubeerr"
)

// StaleFolder is a folder that can say that the rows it shows are left
// from an earlier load: the loads since then failed because kc could not
// reach the API server. The UI keeps the rows, marks them stale and names
// the outage in the frame, instead of an empty or blank list.
//
// Stale reads memory only; the UI calls it while drawing.
type StaleFolder interface {
	// Stale returns when the loads began to fail and the last error, or
	// the zero time while the rows are current.
	Stale() (since time.Time, err error)
}

// staleSource is a row source that keeps rows across failed loads.
type staleSource interface {
	stale() (time.Time, error)
}

// Stale is the outage of the folder's row source, if it keeps one.
func (b *BaseFolder) Stale() (time.Time, error) {
	if ss, ok := b.rowSource().(staleSource); ok {
		return ss.stale()
	}
	return time.Time{}, nil
}

// stale is when the loads of the source began to fail to reach the API
// server, and the last error, while it still holds rows from before. A
// list that is empty says why through listProblem instead, and a refusal
// (forbidden) is no outage.
func (s *liveObjectRowSource) stale() (time.Time, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(s.all) == 0 || s.loadErr == nil || !kubeerr.KindOf(s.loadErr).Connection() {
		return time.Time{}, nil
	}
	return s.failingSince, s.loadErr
}
