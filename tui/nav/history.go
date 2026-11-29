package nav

import "slices"

// DefaultHistoryLimit is how many locations a History keeps when no limit
// is given.
const DefaultHistoryLimit = 50

// Place is a location a History keeps. L is the location type itself.
type Place[L any] interface {
	// Equal reports whether the location and o name the same place. A
	// History keeps each place once; a label such as a breadcrumb should
	// take no part in it.
	Equal(o L) bool
}

// History is a panel's list of visited locations with a cursor, like the
// directory history of mc. Back and Forward move the cursor; Record adds a
// location after the cursor and drops the locations ahead of it. A place
// is kept once: recording it again moves it to the end. The zero value is
// ready to use.
//
// History keeps the locations as they are given. A location that holds a
// slice or a map must not change after Record; copy it first.
type History[L Place[L]] struct {
	entries []L
	index   int
	limit   int
}

// NewHistory returns a History that keeps at most limit locations; a limit
// below 1 means DefaultHistoryLimit.
func NewHistory[L Place[L]](limit int) *History[L] {
	return &History[L]{limit: limit}
}

func (h *History[L]) max() int {
	if h.limit < 1 {
		return DefaultHistoryLimit
	}
	return h.limit
}

// Record adds loc as the current location. Recording the current place
// again replaces its entry with loc, which updates its label, and moves
// nothing.
func (h *History[L]) Record(loc L) {
	if cur, ok := h.Current(); ok && cur.Equal(loc) {
		h.entries[h.index] = loc
		return
	}
	if len(h.entries) > 0 {
		h.entries = h.entries[:h.index+1]
	}
	h.entries = slices.DeleteFunc(h.entries, loc.Equal)
	h.entries = append(h.entries, loc)
	if over := len(h.entries) - h.max(); over > 0 {
		h.entries = slices.Delete(h.entries, 0, over)
	}
	h.index = len(h.entries) - 1
}

// Current returns the location at the cursor.
func (h *History[L]) Current() (L, bool) {
	if h.index < 0 || h.index >= len(h.entries) {
		var zero L
		return zero, false
	}
	return h.entries[h.index], true
}

// Back moves the cursor to the previous location and returns it.
func (h *History[L]) Back() (L, bool) {
	if h.index <= 0 || len(h.entries) == 0 {
		var zero L
		return zero, false
	}
	h.index--
	return h.entries[h.index], true
}

// Forward moves the cursor to the next location and returns it.
func (h *History[L]) Forward() (L, bool) {
	if h.index+1 >= len(h.entries) {
		var zero L
		return zero, false
	}
	h.index++
	return h.entries[h.index], true
}

// Go moves the cursor to entry i of Entries and returns that location.
func (h *History[L]) Go(i int) (L, bool) {
	if i < 0 || i >= len(h.entries) {
		var zero L
		return zero, false
	}
	h.index = i
	return h.entries[i], true
}

// Entries returns the locations, oldest first, and the cursor index.
func (h *History[L]) Entries() ([]L, int) {
	return slices.Clone(h.entries), h.index
}
