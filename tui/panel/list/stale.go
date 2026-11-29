package list

import (
	"time"

	"charm.land/lipgloss/v2"

	"github.com/stokaro/kc/tui/panel"
	uistyles "github.com/stokaro/kc/tui/styles"
	table "github.com/stokaro/kc/tui/table"
)

// staleOf is when the folder the list shows began to fail to read while
// it keeps earlier rows, and the last error; the zero time while the rows
// are current.
func staleOf(l table.List) (time.Time, error) {
	sf, ok := l.(panel.StaleFolder)
	if !ok {
		return time.Time{}, nil
	}
	return sf.Stale()
}

// staleStyle draws every cell of a stale row: the values stay readable,
// and a status color (not ready, deleting) no longer claims to be
// current.
var staleStyle = lipgloss.NewStyle().Foreground(lipgloss.Color(uistyles.ColorDarkGrey))

// staleRow is a row left from an earlier load.
type staleRow struct {
	table.Row
}

//revive:disable-next-line:function-result-limit the signature is the table.Row interface
func (r staleRow) Columns() (string, []string, []*lipgloss.Style, bool) {
	id, cells, styles, ok := r.Row.Columns()
	if len(cells) == 0 {
		return id, cells, styles, ok
	}
	styles = make([]*lipgloss.Style, len(cells))
	for i := range styles {
		styles[i] = &staleStyle
	}
	return id, cells, styles, ok
}

// markStale wraps rows as stale copies; rows is not modified.
func markStale(rows []table.Row) []table.Row {
	out := make([]table.Row, len(rows))
	for i, row := range rows {
		if row == nil || isBack(row) {
			out[i] = row
			continue
		}
		out[i] = staleRow{Row: row}
	}
	return out
}

func isBack(row table.Row) bool {
	back, ok := row.(panel.Back)
	return ok && back.IsBack()
}
