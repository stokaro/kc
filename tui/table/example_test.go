package table_test

import (
	"context"
	"fmt"
	"strings"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/stokaro/kc/tui/table"
)

// This example builds a table over a slice of rows, moves the cursor and
// marks a row as the keys of the focused panel would, and prints the view
// without its colors. The bars show the edges of the 30 columns.
//
// The quick start in the module's README.md is this example; a test keeps
// the two the same.
func ExampleBigTable() {
	ctx := context.Background()
	rows := []table.Row{
		table.SimpleRow{ID: "bin", Cells: []string{"bin", "<DIR>", "Nov 28"}},
		table.SimpleRow{ID: "docs", Cells: []string{"docs", "<DIR>", "Nov 29"}},
		table.SimpleRow{ID: "go.mod", Cells: []string{"go.mod", "1.2K", "Nov 27"}},
		table.SimpleRow{ID: "main.go", Cells: []string{"main.go", "8.4K", "Nov 29"}},
		table.SimpleRow{ID: "README.md", Cells: []string{"README.md", "3.1K", "Nov 20"}},
	}
	cols := []table.Column{{Title: "Name"}, {Title: "Size"}, {Title: "Modified"}}

	t := table.NewBigTable(cols, table.NewSliceList(rows), 30, 6)
	t.BorderVertical(ctx, true)
	t.Focus(ctx)

	t.UpdateWithContext(ctx, tea.KeyPressMsg{Code: tea.KeyDown})
	t.UpdateWithContext(ctx, tea.KeyPressMsg{Code: tea.KeyInsert})

	for line := range strings.SplitSeq(ansi.Strip(t.View().Content), "\n") {
		fmt.Printf("|%s|\n", line)
	}
	id, _ := t.CurrentID(ctx)
	fmt.Println("cursor:", id)
	fmt.Println("marked:", t.SelectedIDs())
	// Output:
	// |Name           │Size │Modified|
	// |bin            │<DIR>│Nov 28  |
	// |docs           │<DIR>│Nov 29  |
	// |go.mod         │1.2K │Nov 27  |
	// |main.go        │8.4K │Nov 29  |
	// |README.md      │3.1K │Nov 20  |
	// cursor: go.mod
	// marked: [docs]
}

func fileRow(name, size, modified string) table.Row {
	return table.SimpleRow{ID: name, Cells: []string{name, size, modified}}
}

// This example replaces the rows while the cursor is on a row that goes
// away: the cursor moves to the next row that remains.
func ExampleBigTable_SetList() {
	ctx := context.Background()
	list := table.NewSliceList([]table.Row{
		fileRow("a.txt", "1K", "Nov 01"),
		fileRow("b.txt", "2K", "Nov 02"),
		fileRow("c.txt", "3K", "Nov 03"),
	})
	t := table.NewBigTable([]table.Column{{Title: "Name"}}, list, 20, 6)
	t.Select(ctx, "b.txt")

	t.SetList(ctx, table.NewSliceList([]table.Row{
		fileRow("a.txt", "1K", "Nov 01"),
		fileRow("c.txt", "3K", "Nov 03"),
	}))

	id, _ := t.CurrentID(ctx)
	fmt.Println("cursor:", id)
	// Output: cursor: c.txt
}
