package ui

import (
	"slices"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
)

// closeCountingFolder is a lateFolder that counts its closes.
type closeCountingFolder struct {
	*lateFolder
	closed int
}

func (f *closeCountingFolder) Close() { f.closed++ }

// cdWebApp returns an App whose left panel is in /web, a folder of the
// root with rows a, b and c, with a marked and the cursor on b. The root
// lists types, so a name it does not have fails at once, and it has a
// folder db besides web.
func cdWebApp(t *testing.T) (a *App, web, db *closeCountingFolder) {
	t.Helper()
	root := newTypeFolder()
	web = &closeCountingFolder{lateFolder: newLateFolder("web")}
	web.add(plainRow("a", "a"), plainRow("b", "b"), plainRow("c", "c"))
	db = &closeCountingFolder{lateFolder: newLateFolder("db")}
	root.add(enterRow("web", "web", web), enterRow("db", "db", db))
	a = cdApp(t, root)
	cdOnShellLine(t, a, "cd web")
	if got := a.leftPanel.GetCurrentPath(); got != "/web" {
		t.Fatalf("panel path = %s, want /web", got)
	}
	a.leftPanel.SelectByRowID(t.Context(), "a")
	a.handleKeyMsg(tea.KeyPressMsg{Code: tea.KeyInsert}, nil)
	assertPanelAt(t, a, "/web", "b", []string{"a"})
	return a, web, db
}

// cdOnShellLine types line on the shell line and presses Enter.
func cdOnShellLine(t *testing.T, a *App, line string) tea.Cmd {
	t.Helper()
	typeOnShellLine(a, line)
	_, cmd := a.handleKeyMsg(tea.KeyPressMsg{Code: tea.KeyEnter}, nil)
	return cmd
}

// assertPanelAt checks the left panel's path, cursor row and marks.
func assertPanelAt(t *testing.T, a *App, path, cursor string, marked []string) {
	t.Helper()
	if got := a.leftPanel.GetCurrentPath(); got != path {
		t.Fatalf("panel path = %s, want %s", got, path)
	}
	if got := a.leftPanel.currentSelectionID(t.Context()); got != cursor {
		t.Fatalf("cursor on %q, want %q", got, cursor)
	}
	var ids []string
	for _, row := range a.leftPanel.markedRows() {
		id, _, _, _ := row.Columns()
		ids = append(ids, id)
	}
	if !slices.Equal(ids, marked) {
		t.Fatalf("marked rows = %v, want %v", ids, marked)
	}
}

// A cd that fails at once, as cd /port-forwards does with no forward,
// leaves the panel as it was: folder, cursor and marks. cd - still goes
// to where the panel was before its last move.
func TestFailedCdLeavesPanelAsItWas(t *testing.T) {
	a, web, _ := cdWebApp(t)

	cmd := cdOnShellLine(t, a, "cd /port-forwards")
	toast := findToast(cmd)
	if toast == nil || !strings.Contains(toast.Text, `unknown resource type "port-forwards"`) {
		t.Fatalf("toast = %+v, want the unknown type error", toast)
	}
	assertPanelAt(t, a, "/web", "b", []string{"a"})
	if web.closed != 0 {
		t.Fatalf("the folder the panel shows was closed %d times", web.closed)
	}
	if got := strings.Join(a.leftNav.Steps(), ","); got != "web" {
		t.Fatalf("navigator steps = %q, want web", got)
	}

	cdOnShellLine(t, a, "cd -")
	if got := a.leftPanel.GetCurrentPath(); got != "/" {
		t.Fatalf("cd - after the failed cd went to %s, want /", got)
	}
}

// A cd that fails after waiting has shown how far it got; the panel then
// goes back to its folder with the cursor on the same row, and the folder
// the walk entered is closed.
func TestFailedCdAfterWaitGoesBack(t *testing.T) {
	a, web, db := cdWebApp(t)

	if cmd := cdOnShellLine(t, a, "cd /db/ghost"); cmd == nil {
		t.Fatal("cd returned no command; want a wait tick")
	}
	if got := a.leftPanel.GetCurrentPath(); got != "/db" {
		t.Fatalf("waiting walk shows %s, want /db", got)
	}
	pn := a.panelNavs[0]
	pn.walk.timeout = 0
	toast := findToast(a.continuePanelNavigation(0, pn.gen))
	if toast == nil || !strings.Contains(toast.Text, "ghost not found") {
		t.Fatalf("toast = %+v, want the not found error", toast)
	}
	assertPanelAt(t, a, "/web", "b", nil)
	if web.closed != 0 || db.closed != 1 {
		t.Fatalf("closes: web %d, db %d; want 0 and 1", web.closed, db.closed)
	}
	if a.panelNavs[0] != nil {
		t.Fatal("the failed walk is still running")
	}
}

// A newer cd ends a waiting one and keeps where it got: the folders the
// first walk left are closed then, not kept open for a rollback that can
// no longer happen.
func TestNewCdEndsWaitingCd(t *testing.T) {
	a, web, db := cdWebApp(t)
	cdOnShellLine(t, a, "cd /db/ghost")
	if web.closed != 0 {
		t.Fatalf("web closed %d times while the walk can still go back", web.closed)
	}
	cdOnShellLine(t, a, "cd ..")
	if web.closed != 1 || db.closed != 1 {
		t.Fatalf("closes: web %d, db %d; want 1 and 1", web.closed, db.closed)
	}
	if got := a.leftPanel.GetCurrentPath(); got != "/" {
		t.Fatalf("panel path = %s, want /", got)
	}
}
