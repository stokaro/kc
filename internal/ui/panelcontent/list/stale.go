package list

import (
	"time"

	"charm.land/lipgloss/v2"

	"github.com/stokaro/kc/internal/kubeerr"
	models "github.com/stokaro/kc/internal/models"
	table "github.com/stokaro/kc/internal/table"
	uistyles "github.com/stokaro/kc/internal/ui/styles"
)

// staleOf is when the folder the list shows began to fail to reach its
// API server while it keeps earlier rows, and the last error; the zero
// time while the rows are current.
func staleOf(l table.List) (time.Time, error) {
	sf, ok := l.(models.StaleFolder)
	if !ok {
		return time.Time{}, nil
	}
	return sf.Stale()
}

// staleAlert is the frame's alert for rows left from before since:
// "unreachable since 15:04:05, retrying", or what the server said about
// the credentials or its certificate; then the shorter forms a narrow
// panel draws, without ", retrying" and without the time. The time is
// local, as the clock the user reads.
func staleAlert(since time.Time, err error) []string {
	what := "unreachable"
	switch kubeerr.KindOf(err) {
	case kubeerr.KindCredentials:
		what = "credentials rejected"
	case kubeerr.KindCertificate:
		what = "certificate not trusted"
	}
	at := what + " since " + since.Local().Format(time.TimeOnly)
	return []string{at + ", retrying", at, what}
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
	back, ok := row.(models.Back)
	return ok && back.IsBack()
}
