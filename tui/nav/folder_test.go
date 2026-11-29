package nav_test

import (
	"context"
	"errors"
	"slices"
	"strings"

	"charm.land/lipgloss/v2"

	"github.com/stokaro/kc/tui/panel"
	"github.com/stokaro/kc/tui/table"
)

// node is a directory or a file of a tree in memory.
type node struct {
	name     string
	children []*node
	// hidden children are known to the folder but not listed.
	hidden []*node
	// enterErr makes Enter on the node's row fail.
	enterErr error
	// nilFolder makes Enter on the node's row return no folder.
	nilFolder bool
}

func dirNode(name string, children ...*node) *node {
	return &node{name: name, children: append(make([]*node, 0, len(children)), children...)} // non-nil: a directory
}

func fileNode(name string) *node { return &node{name: name} }

// row is a node listed in its parent's folder. A directory row is
// Enterable; a file row is not.
type row struct {
	n    *node
	path []string
}

func (r row) Columns() (string, []string, []*lipgloss.Style, bool) {
	cell := r.n.name
	if r.n.children != nil {
		cell = "/" + cell
	}
	return r.n.name, []string{cell}, nil, true
}

func (r row) Details() string { return strings.Join(r.path, "/") }
func (r row) Path() []string  { return r.path }

type dirRow struct{ row }

func (r dirRow) Enter() (panel.Folder, error) {
	if r.n.enterErr != nil {
		return nil, r.n.enterErr
	}
	if r.n.nilFolder {
		return nil, nil
	}
	return newDir(r.n, r.path), nil
}

type back struct{}

func (back) Columns() (string, []string, []*lipgloss.Style, bool) {
	return panel.BackID, []string{"/.."}, nil, true
}
func (back) Details() string { return "Back" }
func (back) Path() []string  { return nil }
func (back) IsBack() bool    { return true }

func itemOf(n *node, parent []string) panel.Item {
	r := row{n: n, path: append(slices.Clone(parent), n.name)}
	if n.children != nil || n.enterErr != nil || n.nilFolder {
		return dirRow{r}
	}
	return r
}

// dir is the folder of a directory. It counts Close calls, and lists its
// rows only after Len, as a folder that loads lazily does.
type dir struct {
	*table.SliceList
	n      *node
	path   []string
	loaded bool
	closed *int
}

func newDir(n *node, path []string) *dir {
	return &dir{SliceList: table.NewSliceList(nil), n: n, path: path, closed: new(int)}
}

func (d *dir) load() {
	if d.loaded {
		return
	}
	d.loaded = true
	var rows []table.Row
	if len(d.path) > 0 {
		rows = append(rows, back{})
	}
	for _, c := range d.n.children {
		rows = append(rows, itemOf(c, d.path))
	}
	d.Append(rows...)
}

func (d *dir) Len(ctx context.Context) int {
	d.load()
	return d.SliceList.Len(ctx)
}

func (d *dir) Columns() []table.Column { return []table.Column{{Title: "Name", Width: 20}} }
func (d *dir) Path() []string          { return d.path }
func (d *dir) Close()                  { *d.closed++ }

func (d *dir) ItemByID(ctx context.Context, id string) (panel.Item, bool) {
	_, r, ok := d.Find(ctx, id)
	if !ok {
		return nil, false
	}
	item, ok := r.(panel.Item)
	return item, ok
}

// explicitDir also finds its hidden rows by exact ID.
type explicitDir struct{ *dir }

func (d explicitDir) ExplicitItemByID(_ context.Context, id string) (panel.Item, bool) {
	for _, h := range d.n.hidden {
		if h.name == id {
			return itemOf(h, d.path), true
		}
	}
	return nil, false
}

// standalone is a folder that names its whole path itself.
type standalone struct{ *dir }

func (standalone) StandalonePath() bool { return true }

var errLocked = errors.New("locked")

// testTree is
//
//	/
//	├── docs/
//	│   ├── guide/
//	│   │   └── intro.md
//	│   └── api.md
//	├── locked/      (Enter fails)
//	├── broken/      (Enter returns no folder)
//	└── README.md
func testTree() *node {
	return dirNode("",
		dirNode("docs", dirNode("guide", fileNode("intro.md")), fileNode("api.md")),
		&node{name: "locked", enterErr: errLocked},
		&node{name: "broken", nilFolder: true},
		fileNode("README.md"),
	)
}
