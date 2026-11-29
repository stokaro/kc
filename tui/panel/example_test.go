package panel_test

import (
	"context"
	"fmt"
	"strings"

	"charm.land/lipgloss/v2"

	"github.com/stokaro/kc/tui/panel"
	"github.com/stokaro/kc/tui/table"
)

// node is a directory or a file of a small tree in memory.
type node struct {
	name     string
	children []*node
}

// row is a node listed in its parent's folder.
type row struct {
	n    *node
	path []string
}

func (r row) Columns() (string, []string, []*lipgloss.Style, bool) {
	name := r.n.name
	if r.n.children != nil {
		name = "/" + name
	}
	return r.n.name, []string{name}, nil, true
}

func (r row) Details() string { return strings.Join(r.path, "/") }
func (r row) Path() []string  { return r.path }

// Enter opens a directory. Files share the row type here, so Enter on a
// file returns an error; a program with a separate file type would leave
// Enter off it.
func (r row) Enter() (panel.Folder, error) {
	if r.n.children == nil {
		return nil, fmt.Errorf("%s is a file", r.n.name)
	}
	return newDir(r.n, r.path), nil
}

// back is the ".." row.
type back struct{}

func (back) Columns() (string, []string, []*lipgloss.Style, bool) {
	return panel.BackID, []string{"/.."}, nil, true
}
func (back) Details() string { return "Back" }
func (back) Path() []string  { return nil }
func (back) IsBack() bool    { return true }

// dir is the folder of a directory: a table.SliceList of its rows, with
// the ".." row first below the root.
type dir struct {
	*table.SliceList
	path []string
}

func newDir(n *node, path []string) *dir {
	var rows []table.Row
	if len(path) > 0 {
		rows = append(rows, back{})
	}
	for _, c := range n.children {
		rows = append(rows, row{n: c, path: append(append([]string(nil), path...), c.name)})
	}
	return &dir{SliceList: table.NewSliceList(rows), path: path}
}

func (d *dir) Columns() []table.Column { return []table.Column{{Title: "Name", Width: 20}} }
func (d *dir) Path() []string          { return d.path }

func (d *dir) ItemByID(ctx context.Context, id string) (panel.Item, bool) {
	_, r, ok := d.Find(ctx, id)
	if !ok {
		return nil, false
	}
	item, ok := r.(panel.Item)
	return item, ok
}

var (
	_ panel.Folder    = (*dir)(nil)
	_ panel.Enterable = row{}
	_ panel.Back      = back{}
)

// A program implements Folder for its data and Enterable for the rows
// that open another folder. Here a folder lists a small tree in memory.
func Example() {
	ctx := context.Background()
	root := &node{children: []*node{
		{name: "docs", children: []*node{{name: "guide.md"}, {name: "api.md"}}},
		{name: "README.md"},
	}}

	var f panel.Folder = newDir(root, nil)
	show := func(f panel.Folder) {
		fmt.Printf("/%s:", strings.Join(f.Path(), "/"))
		for _, r := range f.Lines(ctx, 0, f.Len(ctx)) {
			_, cells, _, _ := r.Columns()
			fmt.Printf(" %s", cells[0])
		}
		fmt.Println()
	}
	show(f)

	item, _ := f.ItemByID(ctx, "docs")
	if e, ok := item.(panel.Enterable); ok {
		docs, err := e.Enter()
		if err != nil {
			fmt.Println(err)
			return
		}
		show(docs)
		up, _ := docs.ItemByID(ctx, panel.BackID)
		_, isBack := up.(panel.Back)
		fmt.Println("first row goes back:", isBack)
		guide, _ := docs.ItemByID(ctx, "guide.md")
		fmt.Println("details:", guide.Details())
	}
	// Output:
	// /: /docs README.md
	// /docs: /.. guide.md api.md
	// first row goes back: true
	// details: docs/guide.md
}
