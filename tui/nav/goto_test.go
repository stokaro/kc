package nav_test

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/stokaro/kc/tui/nav"
)

func steps(ids ...string) []nav.GoToStep {
	out := make([]nav.GoToStep, 0, len(ids))
	for _, id := range ids {
		out = append(out, nav.GoToStep{SelectionID: id, Enter: true})
	}
	return out
}

// GoTo reads each folder before looking up its row: the folders of the
// test tree list nothing until Len, as a folder that loads lazily.
func TestGoToEntersEachStep(t *testing.T) {
	t.Parallel()
	n := nav.NewNavigator(newDir(testTree(), nil))
	res, err := nav.GoTo(t.Context(), n, steps("docs", "guide"))
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Entered) != 2 || res.Entered[1] != n.Current() {
		t.Fatalf("entered %d folders, want docs and guide with guide current", len(res.Entered))
	}
	if got := n.Steps(); !slices.Equal(got, []string{"docs", "guide"}) {
		t.Fatalf("Steps = %v", got)
	}
	if got := n.Path(t.Context()); got != "/docs/guide" {
		t.Fatalf("Path = %q", got)
	}
}

func TestGoToSelectsWithoutEntering(t *testing.T) {
	t.Parallel()
	n := nav.NewNavigator(newDir(testTree(), nil))
	res, err := nav.GoTo(t.Context(), n, []nav.GoToStep{{SelectionID: "docs", Enter: true}, {SelectionID: "api.md"}})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Entered) != 1 || n.CurrentSelectionID() != "api.md" {
		t.Fatalf("entered %d, selection %q; want docs entered and api.md selected", len(res.Entered), n.CurrentSelectionID())
	}
}

// A missing row may still be loading: the error says which row, and the
// folders entered before it stay, so the caller can wait and go on.
func TestGoToMissingRow(t *testing.T) {
	t.Parallel()
	n := nav.NewNavigator(newDir(testTree(), nil))
	res, err := nav.GoTo(t.Context(), n, steps("docs", "nosuch", "x"))
	var notFound *nav.ItemNotFoundError
	if !errors.As(err, &notFound) || notFound.ID != "nosuch" {
		t.Fatalf("error %v, want ItemNotFoundError for nosuch", err)
	}
	if err.Error() != `navigation: item "nosuch" not found` {
		t.Fatalf("error text %q", err.Error())
	}
	if len(res.Entered) != 1 || n.Current() != res.Entered[0] {
		t.Fatal("the folder entered before the missing row is not kept")
	}
}

func TestGoToErrors(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name  string
		nav   func() *nav.Navigator
		steps []nav.GoToStep
		want  string
		is    error
	}{
		{name: "nil navigator", nav: func() *nav.Navigator { return nil }, want: "navigation: nil navigator"},
		{name: "empty stack", nav: func() *nav.Navigator { return nav.NewNavigator(nil) }, steps: steps("docs"), want: "navigation: empty stack"},
		{name: "empty id", steps: []nav.GoToStep{{Enter: true}}, want: "navigation: empty selection id at step 0"},
		{name: "file", steps: steps("README.md"), want: `navigation: item "README.md" cannot be entered`},
		{name: "enter fails", steps: steps("locked"), want: `navigation: entering "locked": locked`, is: errLocked},
		{name: "no folder", steps: steps("broken"), want: `navigation: item "broken" returned nil folder`},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			n := nav.NewNavigator(newDir(testTree(), nil))
			if tc.nav != nil {
				n = tc.nav()
			}
			_, err := nav.GoTo(t.Context(), n, tc.steps)
			if err == nil || err.Error() != tc.want {
				t.Fatalf("error %v, want %q", err, tc.want)
			}
			if tc.is != nil && !errors.Is(err, tc.is) {
				t.Fatalf("error %v does not wrap %v", err, tc.is)
			}
		})
	}
	// No steps on an empty navigator is no error: there is nothing to do.
	if _, err := nav.GoTo(t.Context(), nav.NewNavigator(nil), nil); err != nil {
		t.Fatalf("no steps: %v", err)
	}
}

// A step names its row on purpose, so it may enter a row the folder hides;
// the ID must match exactly.
func TestGoToHiddenRow(t *testing.T) {
	t.Parallel()
	tree := testTree()
	tree.hidden = []*node{dirNode("archive", fileNode("old.md"))}
	n := nav.NewNavigator(explicitDir{newDir(tree, nil)})
	if _, err := nav.GoTo(t.Context(), n, steps("archive")); err != nil {
		t.Fatalf("hidden row: %v", err)
	}
	if got := strings.Join(n.Current().Path(), "/"); got != "archive" {
		t.Fatalf("entered %q, want archive", got)
	}

	n = nav.NewNavigator(explicitDir{newDir(tree, nil)})
	var notFound *nav.ItemNotFoundError
	if _, err := nav.GoTo(t.Context(), n, steps("Archive")); !errors.As(err, &notFound) {
		t.Fatalf("a near match was entered: %v", err)
	}

	// Without ExplicitFinder the hidden row is not there.
	n = nav.NewNavigator(newDir(tree, nil))
	if _, err := nav.GoTo(t.Context(), n, steps("archive")); !errors.As(err, &notFound) {
		t.Fatalf("a folder without ExplicitFinder entered a hidden row: %v", err)
	}
}
