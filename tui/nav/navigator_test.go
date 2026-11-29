package nav_test

import (
	"slices"
	"testing"

	"github.com/stokaro/kc/tui/nav"
	"github.com/stokaro/kc/tui/panel"
)

// enter selects id in the current folder and pushes the folder its row
// opens, as a panel does on Enter.
func enter(t *testing.T, n *nav.Navigator, id string) *dir {
	t.Helper()
	cur := n.Current()
	cur.Len(t.Context())
	item, ok := cur.ItemByID(t.Context(), id)
	if !ok {
		t.Fatalf("no row %q in /%v", id, cur.Path())
	}
	next, err := item.(panel.Enterable).Enter()
	if err != nil {
		t.Fatal(err)
	}
	n.SetSelectionID(id)
	n.Push(next)
	next.Len(t.Context())
	return next.(*dir)
}

func newRoot() *dir {
	d := newDir(testTree(), nil)
	d.load()
	return d
}

func TestNavigatorEmpty(t *testing.T) {
	t.Parallel()
	n := nav.NewNavigator(nil)
	if n.Current() != nil || n.Back() != nil || n.HasBack() || n.Steps() != nil {
		t.Fatal("an empty navigator has a folder")
	}
	if got := n.Path(t.Context()); got != "/" {
		t.Fatalf("Path = %q, want /", got)
	}
	if n.CurrentSelectionID() != "" {
		t.Fatal("an empty navigator has a selection")
	}
	n.SetSelectionID("x") // nothing to set; must not panic
	n.Close()
	var nilNav *nav.Navigator
	nilNav.Close()
}

func TestNavigatorPushBackAndClose(t *testing.T) {
	t.Parallel()
	root := newRoot()
	n := nav.NewNavigator(root)
	if n.Current() != root || n.HasBack() {
		t.Fatal("a new navigator shows its root without a way back")
	}
	if n.Push(nil) != root {
		t.Fatal("Push(nil) changed the current folder")
	}
	docs := enter(t, n, "docs")
	guide := enter(t, n, "guide")
	if n.Current() != guide || !n.HasBack() {
		t.Fatal("Push did not make the folder current")
	}
	if got := n.Steps(); !slices.Equal(got, []string{"docs", "guide"}) {
		t.Fatalf("Steps = %v", got)
	}
	if n.Back() != docs || *guide.closed != 1 {
		t.Fatalf("Back: current %v, the left folder closed %d times", n.Current().Path(), *guide.closed)
	}
	if n.CurrentSelectionID() != "guide" {
		t.Fatalf("the folder Back returned to remembers %q, want the row it was left by", n.CurrentSelectionID())
	}
	if n.Back() != root {
		t.Fatal("Back did not return to the root")
	}
	if n.Back() != root || *root.closed != 0 {
		t.Fatal("Back at the root must stay there and keep the root open")
	}

	enter(t, n, "docs")
	var paths [][]string
	n.ForEach(func(f panel.Folder) { paths = append(paths, f.Path()) })
	if len(paths) != 2 || len(paths[0]) != 0 || !slices.Equal(paths[1], []string{"docs"}) {
		t.Fatalf("ForEach visited %v, want the root then docs", paths)
	}
	top := n.Current().(*dir)
	n.Close()
	n.Close()
	if *root.closed != 1 || *top.closed != 1 || n.Current() != nil {
		t.Fatalf("Close: root closed %d times, docs %d; want each once", *root.closed, *top.closed)
	}
}

func TestNavigatorBackTo(t *testing.T) {
	t.Parallel()
	n := nav.NewNavigator(newRoot())
	enter(t, n, "docs")
	enter(t, n, "guide")
	n.BackTo(1)
	if got := n.Steps(); !slices.Equal(got, []string{"docs"}) {
		t.Fatalf("BackTo(1): steps %v", got)
	}
	n.BackTo(-1)
	if n.HasBack() {
		t.Fatal("BackTo below zero must stop at the root")
	}
}

// A checkpoint lets a jump that fails put the panel back where it was:
// Back keeps the folders of the marked stack open until the jump commits
// or rolls back.
func TestNavigatorCheckpoint(t *testing.T) {
	t.Parallel()
	t.Run("rollback", func(t *testing.T) {
		t.Parallel()
		root := newRoot()
		n := nav.NewNavigator(root)
		docs := enter(t, n, "docs")
		n.Checkpoint()
		n.Back()
		if *docs.closed != 0 {
			t.Fatal("Back closed a folder of the checkpoint")
		}
		other := enter(t, n, "docs")
		n.Rollback()
		if n.Current() != docs || *docs.closed != 0 || *other.closed != 1 {
			t.Fatalf("Rollback: current %p (docs %p), docs closed %d, the folder pushed since closed %d",
				n.Current(), docs, *docs.closed, *other.closed)
		}
		n.Back()
		if n.CurrentSelectionID() != "docs" {
			t.Fatalf("Rollback lost the selection: %q", n.CurrentSelectionID())
		}
	})
	t.Run("commit", func(t *testing.T) {
		t.Parallel()
		n := nav.NewNavigator(newRoot())
		docs := enter(t, n, "docs")
		n.Checkpoint()
		n.Back()
		readme := n.Current()
		n.Commit()
		if *docs.closed != 1 || n.Current() != readme {
			t.Fatalf("Commit: the folder Back left closed %d times, want 1", *docs.closed)
		}
		n.Commit()
		n.Rollback()
		if *docs.closed != 1 || n.Current() != readme {
			t.Fatal("Commit or Rollback without a checkpoint changed something")
		}
	})
	t.Run("second checkpoint commits the first", func(t *testing.T) {
		t.Parallel()
		n := nav.NewNavigator(newRoot())
		docs := enter(t, n, "docs")
		n.Checkpoint()
		n.Back()
		n.Checkpoint()
		if *docs.closed != 1 {
			t.Fatalf("the first checkpoint's popped folder closed %d times, want 1", *docs.closed)
		}
		n.Rollback()
		if n.HasBack() {
			t.Fatal("Rollback went past the second checkpoint")
		}
	})
	t.Run("close keeps nothing open", func(t *testing.T) {
		t.Parallel()
		n := nav.NewNavigator(newRoot())
		docs := enter(t, n, "docs")
		n.Checkpoint()
		n.Back()
		n.Close()
		if *docs.closed != 1 {
			t.Fatalf("Close left a folder of the checkpoint open (%d closes)", *docs.closed)
		}
	})
}

func TestNavigatorPath(t *testing.T) {
	t.Parallel()
	n := nav.NewNavigator(newRoot())
	if got := n.Path(t.Context()); got != "/" {
		t.Fatalf("root: %q", got)
	}
	enter(t, n, "docs")
	enter(t, n, "guide")
	if got := n.Path(t.Context()); got != "/docs/guide" {
		t.Fatalf("Path = %q, want /docs/guide", got)
	}

	// The ".." row as the selection of a frame adds nothing.
	n2 := nav.NewNavigator(newRoot())
	enter(t, n2, "docs")
	n2.SetSelectionID(panel.BackID)
	n2.Push(newDir(dirNode("x"), []string{"x"}))
	if got := n2.Path(t.Context()); got != "/docs" {
		t.Fatalf("Path through the .. row = %q, want /docs: the .. row adds no segment", got)
	}

	// A folder whose path does not continue the segments keeps them.
	n3 := nav.NewNavigator(newRoot())
	n3.SetSelectionID("docs")
	n3.Push(newDir(dirNode("elsewhere"), []string{"elsewhere"}))
	if got := n3.Path(t.Context()); got != "/docs" {
		t.Fatalf("Path = %q, want the segments of the rows entered", got)
	}

	// A standalone folder names its whole path.
	n4 := nav.NewNavigator(newRoot())
	enter(t, n4, "docs")
	n4.SetSelectionID("api.md")
	n4.Push(standalone{newDir(dirNode("tree"), []string{"api", "tree"})})
	if got := n4.Path(t.Context()); got != "/api/tree" {
		t.Fatalf("standalone Path = %q, want /api/tree", got)
	}
}
