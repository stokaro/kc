package list_test

import (
	"context"
	"fmt"
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/stokaro/kc/tui/panel"
	"github.com/stokaro/kc/tui/panel/list"
	"github.com/stokaro/kc/tui/table"
)

// file is a row with nothing below it.
type file struct{ name string }

func (f file) Columns() (string, []string, []*lipgloss.Style, bool) {
	return f.name, []string{f.name}, nil, true
}
func (f file) Details() string { return f.name }
func (f file) Path() []string  { return []string{f.name} }

// files is a folder of files.
type files struct{ *table.SliceList }

func (files) Columns() []table.Column { return []table.Column{{Title: "Name"}} }
func (files) Path() []string          { return nil }
func (f files) ItemByID(ctx context.Context, id string) (panel.Item, bool) {
	_, r, ok := f.Find(ctx, id)
	if !ok {
		return nil, false
	}
	item, ok := r.(panel.Item)
	return item, ok
}

// The list draws a folder through a table, keeps the cursor and the marks
// by row ID, and tells the program which row is under the cursor.
func Example() {
	ctx := context.Background()
	f := files{table.NewSliceList([]table.Row{file{"api.go"}, file{"main.go"}, file{"web.go"}})}
	w := list.New(panel.Deps{
		SelectionChanged: func(_ context.Context, sel panel.Selection) tea.Cmd {
			fmt.Println("cursor on", sel.ID)
			return nil
		},
	}, list.Hooks{})
	w.UseFolder(true)
	w.Update(ctx, tea.WindowSizeMsg{Width: 20, Height: 5})
	w.SetFolder(ctx, f, false)

	w.Update(ctx, tea.KeyPressMsg{Code: tea.KeyInsert}) // marks api.go, moves down
	w.Update(ctx, tea.KeyPressMsg{Code: tea.KeyDown})
	for _, it := range w.SelectedItems(ctx) {
		fmt.Println("marked", it.Name)
	}
	view := w.View(ctx, panel.Frame{Size: panel.Size{Width: 20, Height: 5}})
	for line := range strings.SplitSeq(ansi.Strip(view.Content), "\n") {
		fmt.Println(strings.TrimRight(line, " "))
	}
	// Output:
	// cursor on main.go
	// cursor on web.go
	// marked api.go
	//         Name
	//  api.go
	//  main.go
	//  web.go
}
