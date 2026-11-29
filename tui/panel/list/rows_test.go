package list

import (
	"context"

	"charm.land/lipgloss/v2"

	"github.com/stokaro/kc/tui/panel"
	table "github.com/stokaro/kc/tui/table"
)

// The rows and folders the tests list.

var (
	whiteStyle    = lipgloss.NewStyle().Foreground(lipgloss.Color("#FFFFFF"))
	greenStyle    = lipgloss.NewStyle().Foreground(lipgloss.Color("10"))
	notReadyStyle = lipgloss.NewStyle().Foreground(lipgloss.Color("#FFAA00"))
)

// fileRow is a row with nothing below it, in one style.
type fileRow struct {
	table.SimpleRow
}

func newRow(id string, cells []string, style *lipgloss.Style) *fileRow {
	if style == nil {
		style = &greenStyle
	}
	styles := make([]*lipgloss.Style, len(cells))
	for i := range styles {
		styles[i] = style
	}
	return &fileRow{ID: id, Cells: cells, Styles: styles}
}

func (r *fileRow) Details() string { return "" }
func (r *fileRow) Path() []string  { return nil }

// dirRow is a row the user can enter.
type dirRow struct {
	*fileRow
	enter func() (panel.Folder, error)
}

func newDirRow(id string, enter func() (panel.Folder, error)) *dirRow {
	return &dirRow{fileRow: newRow(id, []string{"/" + id}, &whiteStyle), enter: enter}
}

func (d *dirRow) Enter() (panel.Folder, error) { return d.enter() }

// parentRow is the ".." row.
type parentRow struct{}

func (parentRow) Columns() (string, []string, []*lipgloss.Style, bool) {
	return panel.BackID, []string{"/.."}, []*lipgloss.Style{&greenStyle}, true
}
func (parentRow) Details() string { return "Back" }
func (parentRow) Path() []string  { return nil }
func (parentRow) IsBack() bool    { return true }

// rowsFolder serves fixed rows.
type rowsFolder struct{ rows []table.Row }

func (f *rowsFolder) Columns() []table.Column { return []table.Column{{Title: "Name"}} }
func (f *rowsFolder) Path() []string          { return nil }
func (f *rowsFolder) ItemByID(_ context.Context, id string) (panel.Item, bool) {
	for _, r := range f.rows {
		if rid, _, _, _ := r.Columns(); rid == id {
			it, ok := r.(panel.Item)
			return it, ok
		}
	}
	return nil, false
}
func (f *rowsFolder) Len(context.Context) int { return len(f.rows) }
func (f *rowsFolder) Lines(_ context.Context, top, num int) []table.Row {
	if top >= len(f.rows) {
		return nil
	}
	return f.rows[top:min(len(f.rows), top+num)]
}
func (f *rowsFolder) Above(context.Context, string, int) []table.Row { return nil }
func (f *rowsFolder) Below(context.Context, string, int) []table.Row { return nil }
func (f *rowsFolder) Find(_ context.Context, id string) (int, table.Row, bool) {
	for i, r := range f.rows {
		if rid, _, _, _ := r.Columns(); rid == id {
			return i, r, true
		}
	}
	return -1, nil, false
}

// namesFolder lists rows named names, each its own ID.
func namesFolder(names ...string) *rowsFolder {
	var rows []table.Row
	for _, n := range names {
		rows = append(rows, newRow(n, []string{n}, nil))
	}
	return &rowsFolder{rows: rows}
}

// emptyFolder lists no rows.
type emptyFolder struct{}

func (emptyFolder) Columns() []table.Column                             { return nil }
func (emptyFolder) Path() []string                                      { return nil }
func (emptyFolder) ItemByID(context.Context, string) (panel.Item, bool) { return nil, false }
func (emptyFolder) Lines(_ context.Context, _, _ int) []table.Row       { return nil }
func (emptyFolder) Above(context.Context, string, int) []table.Row      { return nil }
func (emptyFolder) Below(context.Context, string, int) []table.Row      { return nil }
func (emptyFolder) Len(context.Context) int                             { return 0 }
func (emptyFolder) Find(context.Context, string) (int, table.Row, bool) {
	return -1, nil, false
}
