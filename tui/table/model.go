package table

import (
	"context"
	"slices"

	"charm.land/lipgloss/v2"
)

// Column describes a visible column with a title and desired width hint.
type Column struct {
	Title string
	Width int
	// MinWidth lets the column give up width in ModeScroll: when the
	// columns are wider than the viewport, it shrinks, down to MinWidth,
	// before the line needs horizontal panning, so the columns after it
	// stay visible. A cell cut this way ends in "…". Zero never shrinks.
	MinWidth int
	// Fill marks a free-text column, such as a message or a description.
	// In ModeScroll it takes the spare width of the line, and when the
	// line is too wide it gives up width before the other columns, down
	// to MinWidth or, without one, the width of its title. The columns
	// that name things then keep their natural width.
	Fill bool
	// Keep is the width a Fill column keeps in ModeScroll before the
	// columns with a Drop give way: while it would get fewer cells than
	// Keep (or than its text needs, when that is less), the next column
	// with a Drop is left out. Zero never drops a column for it.
	Keep int
	// CutMiddle makes a cell that is longer than its column keep its
	// start and its end, with "…" between them, as mc cuts a long file
	// name. Generated names, such as pod names, differ at the end. A cell
	// cut by horizontal panning still ends in "…".
	CutMiddle bool
	// StopAtShare stops a column with a MinWidth from giving up width
	// once it is two fifths of the viewport wide (or MinWidth, when that
	// is more). A name column then gives way in a narrow panel, where the
	// columns after it would be cut, but keeps its whole text in a wide
	// one, where the line pans instead.
	StopAtShare bool
	// Yield makes a column with a MinWidth give up width in ModeScroll
	// only for the last Whole column after it: while that column ends
	// past the viewport, the Yield column narrows, down to MinWidth, and
	// its cells end in "…". Otherwise it keeps its width, also when the
	// line pans. Without a Whole column after it, it never narrows.
	Yield bool
	// Whole marks a column that the Yield columns before it give up
	// width for, so that it is shown whole when they can make room.
	Whole bool
	// Drop lets the column be left out in ModeScroll so that a Fill
	// column keeps its Keep width. The lowest Drop goes first. A dropped
	// column is not drawn, its title neither. Zero never drops. ModeFit
	// shows every column.
	Drop int
}

// Row represents a single logical row in the table.
// It must return a stable ID, ASCII cell strings, and a style for each cell.
type Row interface {
	Columns() (id string, cells []string, styles []*lipgloss.Style, exists bool)
}

// List provides windowed access to rows. Implementations should be efficient
// for large datasets (10s of thousands), serving only the requested slices.
type List interface {
	Lines(ctx context.Context, top, num int) []Row
	Above(ctx context.Context, rowID string, num int) []Row
	Below(ctx context.Context, rowID string, num int) []Row
	Len(ctx context.Context) int
	// Find returns the absolute index and row for a given ID if present.
	Find(ctx context.Context, rowID string) (int, Row, bool)
}

// SimpleRow is a reusable row type with a stable ID and per-cell styles.
// It implements Row and can be used by any List implementation.
type SimpleRow struct {
	ID     string
	Cells  []string
	Styles []*lipgloss.Style
}

// Columns returns the ID, the cells and the styles of r; a SimpleRow
// always exists.
//
//revive:disable-next-line:function-result-limit the signature is the Row interface
func (r SimpleRow) Columns() (string, []string, []*lipgloss.Style, bool) {
	return r.ID, r.Cells, r.Styles, true
}

// SetColumn sets the text and optional style at the given column index.
// If style is nil, the previous style is kept; if it doesn't exist, a neutral style is used.
func (r *SimpleRow) SetColumn(col int, text string, style *lipgloss.Style) {
	if col < 0 {
		return
	}
	// grow cells slice as needed
	if col >= len(r.Cells) {
		grow := make([]string, col+1)
		copy(grow, r.Cells)
		r.Cells = grow
	}
	r.Cells[col] = text
	// ensure Styles slice length matches
	if col >= len(r.Styles) {
		grow := make([]*lipgloss.Style, col+1)
		copy(grow, r.Styles)
		r.Styles = grow
	}
	if style != nil {
		r.Styles[col] = style
	} else if r.Styles[col] == nil {
		s := lipgloss.NewStyle()
		r.Styles[col] = &s
	}
}

// SliceList is a default slice-backed data source with copy-on-insert/remove.
type SliceList struct {
	rows  []Row
	index map[string]int // id -> position
}

// NewSliceList returns a list of a copy of rows, in order. Row IDs must be
// unique.
func NewSliceList(rows []Row) *SliceList {
	l := &SliceList{rows: append([]Row(nil), rows...)}
	l.rebuildIndex()
	return l
}

func (l *SliceList) rebuildIndex() {
	l.index = make(map[string]int, len(l.rows))
	for i, r := range l.rows {
		id, _, _, _ := r.Columns()
		l.index[id] = i
	}
}

// Mutations (not part of List interface) ------------------------------------

// InsertBefore inserts rows before the row with anchorID. Returns the insert index or -1 if anchor not found.
func (l *SliceList) InsertBefore(anchorID string, newRows ...Row) int {
	i, ok := l.index[anchorID]
	if !ok {
		return -1
	}
	l.rows = slices.Concat(l.rows[:i], newRows, l.rows[i:])
	l.rebuildIndex()
	return i
}

// InsertAfter inserts rows after the row with anchorID. Returns the first insert index or -1.
func (l *SliceList) InsertAfter(anchorID string, newRows ...Row) int {
	i, ok := l.index[anchorID]
	if !ok {
		return -1
	}
	i++
	l.rows = slices.Concat(l.rows[:i], newRows, l.rows[i:])
	l.rebuildIndex()
	return i
}

// Append adds rows to the end of the list.
func (l *SliceList) Append(newRows ...Row) { l.rows = append(l.rows, newRows...); l.rebuildIndex() }

// Prepend inserts rows at the beginning of the list.
func (l *SliceList) Prepend(newRows ...Row) {
	l.rows = append(append([]Row(nil), newRows...), l.rows...)
	l.rebuildIndex()
}

// RemoveIDs removes all rows with the provided IDs. Returns count removed.
func (l *SliceList) RemoveIDs(ids ...string) int {
	if len(ids) == 0 {
		return 0
	}
	rm := make(map[string]struct{}, len(ids))
	for _, id := range ids {
		rm[id] = struct{}{}
	}
	kept := make([]Row, 0, len(l.rows))
	removed := 0
	for _, r := range l.rows {
		id, _, _, _ := r.Columns()
		if _, drop := rm[id]; drop {
			removed++
			continue
		}
		kept = append(kept, r)
	}
	if removed > 0 {
		l.rows = kept
		l.rebuildIndex()
	}
	return removed
}

// RemoveAt removes a contiguous range [i, i+count). Returns count actually removed.
func (l *SliceList) RemoveAt(i, count int) int {
	if count <= 0 || i < 0 || i >= len(l.rows) {
		return 0
	}
	end := min(i+count, len(l.rows))
	kept := append([]Row(nil), l.rows[:i]...)
	kept = append(kept, l.rows[end:]...)
	removed := len(l.rows) - len(kept)
	if removed > 0 {
		l.rows = kept
		l.rebuildIndex()
	}
	return removed
}

// List interface implementation ---------------------------------------------

// Len returns the number of rows in the list.
func (l *SliceList) Len(context.Context) int { return len(l.rows) }

// Lines returns up to num rows starting at index top.
func (l *SliceList) Lines(_ context.Context, top, num int) []Row {
	if num <= 0 || top >= len(l.rows) {
		return nil
	}
	if top < 0 {
		top = 0
	}
	end := min(top+num, len(l.rows))
	return l.rows[top:end]
}

// LinesToRows is a helper to copy a slice of Row values.
func LinesToRows(in []Row) []Row {
	out := make([]Row, len(in))
	copy(out, in)
	return out
}

// Above returns up to num rows strictly above the row with rowID, in order.
func (l *SliceList) Above(_ context.Context, rowID string, num int) []Row {
	i, ok := l.index[rowID]
	if !ok {
		return nil
	}
	start := max(i-num, 0)
	out := make([]Row, i-start)
	for j := start; j < i; j++ {
		out[j-start] = l.rows[j]
	}
	return out
}

// Below returns up to num rows strictly below the row with rowID, in order.
func (l *SliceList) Below(_ context.Context, rowID string, num int) []Row {
	i, ok := l.index[rowID]
	if !ok {
		return nil
	}
	end := min(i+1+num, len(l.rows))
	out := make([]Row, end-(i+1))
	k := 0
	for j := i + 1; j < end; j++ {
		out[k] = l.rows[j]
		k++
	}
	return out
}

// Find returns the index and row with the given ID, if present.
func (l *SliceList) Find(_ context.Context, rowID string) (int, Row, bool) {
	i, ok := l.index[rowID]
	if !ok || i < 0 || i >= len(l.rows) {
		return -1, nil, false
	}
	return i, l.rows[i], true
}

var _ List = (*SliceList)(nil)
