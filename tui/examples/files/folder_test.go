package main

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/stokaro/kc/tui/panel"
)

// A folder lists ".." below the root, then the directories, then the
// files, each by name; Enter on a directory reads it.
func TestReadFolder(t *testing.T) {
	dir := t.TempDir()
	for _, d := range []string{"b-dir", "a-dir"} {
		if err := os.Mkdir(filepath.Join(dir, d), 0o750); err != nil {
			t.Fatal(err)
		}
	}
	for _, f := range []string{"c.txt", "a.txt"} {
		if err := os.WriteFile(filepath.Join(dir, f), []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	f, err := readFolder(dir)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, row := range f.Lines(t.Context(), 0, f.Len(t.Context())) {
		_, cells, _, _ := row.Columns()
		names = append(names, cells[0])
	}
	if want := []string{"/..", "/a-dir", "/b-dir", "a.txt", "c.txt"}; !slices.Equal(names, want) {
		t.Errorf("rows %v, want %v", names, want)
	}
	if !f.hasBack() {
		t.Errorf("a folder below the root has no back row")
	}
	item, ok := f.ItemByID(t.Context(), "a-dir")
	if !ok {
		t.Fatal("no row a-dir")
	}
	next, err := item.(panel.Enterable).Enter()
	if err != nil {
		t.Fatal(err)
	}
	if got := next.(*folder).dir; got != filepath.Join(dir, "a-dir") {
		t.Errorf("Enter read %s", got)
	}
	if _, ok := f.ItemByID(t.Context(), panel.BackID); !ok {
		t.Errorf("ItemByID does not find the back row")
	}

	root, err := readFolder(string(filepath.Separator))
	if err != nil {
		t.Fatal(err)
	}
	if root.hasBack() {
		t.Errorf("the root has a back row")
	}
	if _, err := readFolder(filepath.Join(dir, "missing")); err == nil {
		t.Errorf("a missing directory read without an error")
	}
}

func TestSize(t *testing.T) {
	cases := map[int64]string{0: "0", 102399: "102399", 102400: "100K", 5 << 20: "5M", 3 << 30: "3G"}
	for n, want := range cases {
		if got := size(n); got != want {
			t.Errorf("size(%d) = %q, want %q", n, got, want)
		}
	}
}
