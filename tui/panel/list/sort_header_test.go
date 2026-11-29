package list

import (
	"fmt"
	"testing"

	"github.com/stokaro/kc/tui/panel"
	table "github.com/stokaro/kc/tui/table"
)

type sortableFolder struct {
	emptyFolder
	cols []table.Column
	mark panel.SortMark
	ok   bool
}

func (f *sortableFolder) Columns() []table.Column          { return f.cols }
func (f *sortableFolder) SortMark() (panel.SortMark, bool) { return f.mark, f.ok }

func TestHeaderColumnsMarksSortedColumn(t *testing.T) {
	t.Parallel()
	cols := []table.Column{{Title: " Name"}, {Title: "Age"}}
	cases := []struct {
		name string
		f    panel.Folder
		want []string
	}{
		{"descending", &sortableFolder{cols: cols, mark: panel.SortMark{Column: 1, Desc: true}, ok: true}, []string{" Name", "Age↓"}},
		{"ascending", &sortableFolder{cols: cols, mark: panel.SortMark{Column: 0}, ok: true}, []string{" Name↑", "Age"}},
		{"no shown column", &sortableFolder{cols: cols}, []string{" Name", "Age"}},
		{"out of range", &sortableFolder{cols: cols, mark: panel.SortMark{Column: 5}, ok: true}, []string{" Name", "Age"}},
		{"not sortable", emptyFolder{}, []string{" Name", "Age"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			got := columnsToTitles(headerColumns(tc.f, cols))
			if fmt.Sprint(got) != fmt.Sprint(tc.want) {
				t.Errorf("titles = %q, want %q", got, tc.want)
			}
			if cols[1].Title != "Age" || cols[0].Title != " Name" {
				t.Fatalf("headerColumns changed the folder's columns: %q", columnsToTitles(cols))
			}
		})
	}
}
