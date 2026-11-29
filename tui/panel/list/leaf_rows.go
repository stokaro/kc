package list

import (
	"context"
	"image/color"

	"charm.land/lipgloss/v2"

	"github.com/stokaro/kc/tui/panel"
	uistyles "github.com/stokaro/kc/tui/styles"
	table "github.com/stokaro/kc/tui/table"
)

// displayList decorates folder rows for display. Rows that cannot be entered
// are drawn like regular files in Midnight Commander: indented by one space so
// their names line up with "/dir" entries, and in a dimmer color than folders
// so it is clear there is nothing below them.
type displayList struct {
	table.List
	// link is Hooks.Link: rows it accepts are no leaves.
	link func(table.Row) bool
}

func newDisplayList(l table.List, link func(table.Row) bool) table.List {
	if l == nil {
		return nil
	}
	return displayList{List: l, link: link}
}

// displayList is the shown folder decorated for display.
func (w *Widget) displayList() table.List {
	return newDisplayList(w.folder, w.hooks.Link)
}

func (l displayList) Lines(ctx context.Context, top, num int) []table.Row {
	return l.decorate(l.List.Lines(ctx, top, num))
}

func (l displayList) Above(ctx context.Context, rowID string, num int) []table.Row {
	return l.decorate(l.List.Above(ctx, rowID, num))
}

func (l displayList) Below(ctx context.Context, rowID string, num int) []table.Row {
	return l.decorate(l.List.Below(ctx, rowID, num))
}

func (l displayList) Find(ctx context.Context, rowID string) (int, table.Row, bool) {
	idx, row, ok := l.List.Find(ctx, rowID)
	if ok {
		row = l.decorate([]table.Row{row})[0]
	}
	return idx, row, ok
}

// decorate is decorateRows, and marks the rows stale while the folder
// keeps them across loads that could not reach the API server.
func (l displayList) decorate(rows []table.Row) []table.Row {
	rows = decorateRows(rows, l.link)
	if since, _ := staleOf(l.List); !since.IsZero() {
		rows = markStale(rows)
	}
	return rows
}

// decorateRows returns decorated copies. Folders may hand out their internal
// slice, so it must not be modified in place.
func decorateRows(rows []table.Row, link func(table.Row) bool) []table.Row {
	out := make([]table.Row, len(rows))
	for i := range rows {
		out[i] = decorateRow(rows[i], link)
	}
	return out
}

func decorateRow(row table.Row, link func(table.Row) bool) table.Row {
	if row == nil || !isLeafRow(row, link) {
		return row
	}
	return leafRow{Row: row}
}

func isLeafRow(row table.Row, link func(table.Row) bool) bool {
	if _, ok := row.(panel.Enterable); ok {
		return false
	}
	// A link carries its own marker, like a symlink in mc; kc's links to
	// live objects show "@".
	if link != nil && link(row) {
		return false
	}
	if back, ok := row.(panel.Back); ok && back.IsBack() {
		return false
	}
	return true
}

type leafRow struct {
	table.Row
}

var leafStyle = lipgloss.NewStyle().Foreground(lipgloss.Color(uistyles.ColorGrey))

//revive:disable-next-line:function-result-limit the signature is the table.Row interface
func (r leafRow) Columns() (string, []string, []*lipgloss.Style, bool) {
	id, cells, styles, ok := r.Row.Columns()
	if len(cells) == 0 {
		return id, cells, styles, ok
	}
	cells = append([]string(nil), cells...)
	cells[0] = " " + cells[0]
	styles = append([]*lipgloss.Style(nil), styles...)
	for len(styles) < len(cells) {
		styles = append(styles, nil)
	}
	for i, st := range styles {
		if isDefaultRowStyle(st) {
			styles[i] = &leafStyle
		}
	}
	return id, cells, styles, ok
}

// defaultRowForeground is the white of a plain row.
var defaultRowForeground = lipgloss.Color("#FFFFFF")

// isDefaultRowStyle reports whether a cell uses the plain row style: no
// color or plain white. Cells with a status color (not ready, deleting,
// ...) keep their own color.
func isDefaultRowStyle(st *lipgloss.Style) bool {
	if st == nil {
		return true
	}
	fg := st.GetForeground()
	if _, unset := fg.(lipgloss.NoColor); unset {
		return true
	}
	return sameColor(fg, defaultRowForeground)
}

func sameColor(a, b color.Color) bool {
	ar, ag, ab, aa := a.RGBA()
	br, bg, bb, ba := b.RGBA()
	return ar == br && ag == bg && ab == bb && aa == ba
}
