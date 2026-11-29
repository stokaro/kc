package nav_test

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"charm.land/lipgloss/v2"

	"github.com/stokaro/kc/tui/nav"
	"github.com/stokaro/kc/tui/panel"
	"github.com/stokaro/kc/tui/table"
)

// files is a tree in memory: each directory path and its entries, where a
// name ending in "/" is a directory.
var files = map[string][]string{
	"":           {"docs/", "README.md"},
	"docs":       {"guide/", "api.md"},
	"docs/guide": {"intro.md"},
}

// entry is a row of a directory. Enter opens it when it is a directory.
type entry struct{ parent, name string }

func (e entry) id() string { return strings.TrimSuffix(e.name, "/") }

// Columns shows a directory as mc does, "/docs"; the breadcrumb takes the
// first cell without the slash.
func (e entry) Columns() (string, []string, []*lipgloss.Style, bool) {
	cell := e.name
	if strings.HasSuffix(e.name, "/") {
		cell = "/" + e.id()
	}
	return e.id(), []string{cell}, nil, true
}
func (e entry) Details() string { return e.name }
func (e entry) Path() []string  { return strings.Split(strings.Trim(e.parent+"/"+e.id(), "/"), "/") }

func (e entry) Enter() (panel.Folder, error) {
	if !strings.HasSuffix(e.name, "/") {
		return nil, fmt.Errorf("%s is a file", e.name)
	}
	return openDir(strings.Join(e.Path(), "/")), nil
}

// memDir is the folder of a directory in files.
type memDir struct {
	*table.SliceList
	path string
}

func openDir(path string) *memDir {
	var rows []table.Row
	for _, name := range files[path] {
		rows = append(rows, entry{parent: path, name: name})
	}
	return &memDir{SliceList: table.NewSliceList(rows), path: path}
}

func (d *memDir) Columns() []table.Column { return []table.Column{{Title: "Name", Width: 20}} }

func (d *memDir) Path() []string {
	if d.path == "" {
		return nil
	}
	return strings.Split(d.path, "/")
}

func (d *memDir) ItemByID(ctx context.Context, id string) (panel.Item, bool) {
	_, r, ok := d.Find(ctx, id)
	if !ok {
		return nil, false
	}
	item, ok := r.(panel.Item)
	return item, ok
}

// location is a place a panel can return to: the row IDs entered from the
// root, and the breadcrumb, which is a label only.
type location struct {
	steps []string
	path  string
}

func (l location) Equal(o location) bool { return slices.Equal(l.steps, o.steps) }

// A panel records its place after each move. Back in the history returns
// a place, and GoTo walks a fresh navigator there along its steps.
func Example() {
	ctx := context.Background()
	n := nav.NewNavigator(openDir(""))
	var history nav.History[location]
	record := func() {
		history.Record(location{steps: n.Steps(), path: n.Path(ctx)})
	}

	record()
	if _, err := nav.GoTo(ctx, n, []nav.GoToStep{{SelectionID: "docs", Enter: true}, {SelectionID: "guide", Enter: true}}); err != nil {
		fmt.Println(err)
		return
	}
	record()
	n.Back()
	record()

	entries, _ := history.Entries()
	for _, e := range entries {
		fmt.Println("visited", e.path)
	}

	prev, _ := history.Back()
	fresh := nav.NewNavigator(openDir(""))
	walk := make([]nav.GoToStep, 0, len(prev.steps))
	for _, id := range prev.steps {
		walk = append(walk, nav.GoToStep{SelectionID: id, Enter: true})
	}
	if _, err := nav.GoTo(ctx, fresh, walk); err != nil {
		fmt.Println(err)
		return
	}
	fmt.Println("back to", fresh.Path(ctx))

	_, err := nav.GoTo(ctx, fresh, []nav.GoToStep{{SelectionID: "intro.md", Enter: true}})
	fmt.Println(err)
	// Output:
	// visited /
	// visited /docs/guide
	// visited /docs
	// back to /docs/guide
	// navigation: entering "intro.md": intro.md is a file
}
