package main

import (
	"cmp"
	"context"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"charm.land/lipgloss/v2"

	"github.com/stokaro/kc/tui/panel"
	"github.com/stokaro/kc/tui/table"
)

// folder is a directory of the local file system as a panel.Folder: the
// ".." row below the root, then the directories, then the files, each
// sorted by name.
type folder struct {
	*table.SliceList
	dir string
}

// readFolder reads the directory dir, an absolute path.
func readFolder(dir string) (*folder, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", dir, err)
	}
	files := make([]entry, 0, len(entries))
	for _, de := range entries {
		info, err := de.Info()
		if err != nil {
			// The entry went away after the read.
			continue
		}
		files = append(files, entry{dir: dir, info: info})
	}
	slices.SortFunc(files, func(a, b entry) int {
		if a.info.IsDir() != b.info.IsDir() {
			if a.info.IsDir() {
				return -1
			}
			return 1
		}
		return cmp.Compare(a.info.Name(), b.info.Name())
	})
	rows := make([]table.Row, 0, len(files)+1)
	if filepath.Dir(dir) != dir {
		rows = append(rows, back{})
	}
	for _, e := range files {
		if e.info.IsDir() {
			rows = append(rows, directory{e})
		} else {
			rows = append(rows, e)
		}
	}
	return &folder{SliceList: table.NewSliceList(rows), dir: dir}, nil
}

// Columns are the columns of the panel.
func (*folder) Columns() []table.Column {
	return []table.Column{{Title: "Name"}, {Title: "Size"}, {Title: "Modify time"}}
}

// Path is the path of the directory, one segment per directory.
func (f *folder) Path() []string { return segments(f.dir) }

// ItemByID returns the row with the ID, the ".." row included.
func (f *folder) ItemByID(ctx context.Context, id string) (panel.Item, bool) {
	_, row, ok := f.Find(ctx, id)
	if !ok {
		return nil, false
	}
	item, ok := row.(panel.Item)
	return item, ok
}

// hasBack reports whether the folder has the ".." row.
func (f *folder) hasBack() bool { return filepath.Dir(f.dir) != f.dir }

// entry is a file. Its row ID is its name.
type entry struct {
	dir  string
	info os.FileInfo
}

// Columns draws the name, the size and the modification time.
//
//revive:disable-next-line:function-result-limit the table.Row interface fixes these four results
func (e entry) Columns() (string, []string, []*lipgloss.Style, bool) {
	return e.info.Name(), []string{e.info.Name(), size(e.info.Size()), e.info.ModTime().Format("Jan _2 15:04")}, nil, true
}

// Details is the line under the list.
func (e entry) Details() string { return e.info.Name() }

// Path is the path of the file.
func (e entry) Path() []string { return segments(e.path()) }

func (e entry) path() string { return filepath.Join(e.dir, e.info.Name()) }

// directory is a directory row; Enter opens it.
type directory struct{ entry }

// Columns draws the name with mc's "/" and <DIR> for the size.
//
//revive:disable-next-line:function-result-limit the table.Row interface fixes these four results
func (d directory) Columns() (string, []string, []*lipgloss.Style, bool) {
	return d.info.Name(), []string{"/" + d.info.Name(), "<DIR>", d.info.ModTime().Format("Jan _2 15:04")}, nil, true
}

// Enter reads the directory.
func (d directory) Enter() (panel.Folder, error) { return readFolder(d.path()) }

// back is the ".." row.
type back struct{}

//revive:disable-next-line:function-result-limit the table.Row interface fixes these four results
func (back) Columns() (string, []string, []*lipgloss.Style, bool) {
	return panel.BackID, []string{"/..", "UP--DIR", ""}, nil, true
}
func (back) Details() string { return ".." }
func (back) Path() []string  { return nil }
func (back) IsBack() bool    { return true }

// segments splits an absolute path into its directories.
func segments(path string) []string {
	return strings.FieldsFunc(path, func(r rune) bool { return r == filepath.Separator })
}

// size is a file size as mc writes it in a narrow column.
func size(n int64) string {
	const unit = 1024
	if n < 100*unit {
		return fmt.Sprint(n)
	}
	suffix := "KMGTPE"
	f := float64(n) / unit
	i := 0
	for f >= 1000 && i < len(suffix)-1 {
		f /= unit
		i++
	}
	return fmt.Sprintf("%.0f%c", f, suffix[i])
}
