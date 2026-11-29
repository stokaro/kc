package ui

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/stokaro/kc/internal/models"
	navui "github.com/stokaro/kc/internal/navigation"
)

// cdApp builds an App whose left panel shows root, without a cluster,
// and whose shell line runs on pipes instead of a shell.
func cdApp(t *testing.T, root models.Folder) *App {
	t.Helper()
	a := NewApp()
	t.Cleanup(a.cancel)
	attachShell(t, a)
	ctx := t.Context()
	a.leftNav = navui.NewNavigator(root)
	a.rightNav = navui.NewNavigator(newLateFolder())
	a.leftPanel.UseFolder(ctx, true)
	a.leftPanel.SetFolder(ctx, root, false)
	a.leftPanel.SetCurrentPath(a.navigatorPath(a.leftNav))
	return a
}

// typeOnShellLine puts s on an empty shell line, as a paste at the panels
// does. A terminal without a shell gets an emulator first, whose keys go
// nowhere; a test that attached its own reads C-u and s.
func typeOnShellLine(a *App, s string) {
	// Attach fails when there is an emulator already.
	_, _ = a.screen.Shell().Attach(strings.NewReader(""), discardCloser{})
	a.screen.Shell().DiscardLine()
	a.screen.Shell().Update(tea.PasteMsg{Content: s})
}

// discardCloser is an emulator's input that goes nowhere.
type discardCloser struct{}

func (discardCloser) Write(p []byte) (int, error) { return len(p), nil }
func (discardCloser) Close() error                { return nil }

func TestShellCdMovesActivePanel(t *testing.T) {
	root := newLateFolder()
	web := newLateFolder("web")
	web.add(plainRow("logs", "logs"))
	a := cdApp(t, root)
	enter := tea.KeyPressMsg{Code: tea.KeyEnter}

	typeOnShellLine(a, "cd web")
	cmd := a.screen.Update(enter)
	if cmd == nil {
		t.Fatalf("cd returned no command; want a wait tick")
	}
	if a.screen.Shell().HasInput() {
		t.Fatalf("shell line still marked as typed after cd")
	}
	if got := a.leftPanel.GetCurrentPath(); got != "/" {
		t.Fatalf("panel moved before the row existed: %s", got)
	}
	// The row arrives; the next tick finishes the walk.
	root.add(enterRow("web", "web", web))
	if cmd := a.continuePanelNavigation(0, a.panelNavGen); cmd != nil {
		t.Fatalf("walk still waiting after the row appeared")
	}
	if got := a.leftPanel.GetCurrentPath(); got != "/web" {
		t.Fatalf("panel path = %s, want /web", got)
	}

	typeOnShellLine(a, "cd -")
	a.screen.Update(enter)
	if got := a.leftPanel.GetCurrentPath(); got != "/" {
		t.Fatalf("cd - went to %s, want /", got)
	}
	typeOnShellLine(a, "cd -")
	a.screen.Update(enter)
	if got := a.leftPanel.GetCurrentPath(); got != "/web" {
		t.Fatalf("second cd - went to %s, want /web", got)
	}
}

// A cd lands in the panel history, so M-, after it returns to where the
// panel was and the history window lists it.
func TestShellCdIsRecordedInHistory(t *testing.T) {
	root := newLateFolder()
	web := newLateFolder("web")
	web.add(plainRow("logs", "logs"))
	root.add(enterRow("web", "web", web))
	a := cdApp(t, root)
	a.recordHistory(0)

	typeOnShellLine(a, "cd web")
	a.screen.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	if got := a.leftPanel.GetCurrentPath(); got != "/web" {
		t.Fatalf("panel path = %s, want /web", got)
	}
	entries, cur := a.panelHistory(0).Entries()
	if len(entries) != 2 || cur != 1 {
		t.Fatalf("history has %d entries at %d after cd, want 2 at 1: %v", len(entries), cur, entries)
	}
	if got := entries[1].Path; got != "/web" {
		t.Errorf("history entry after cd = %q, want /web", got)
	}
}

func TestShellLineOtherCommandsReachTheShell(t *testing.T) {
	a := cdApp(t, newLateFolder())
	typeOnShellLine(a, "ls -l")
	if _, ok := a.interceptShellCd(); ok {
		t.Fatalf("ls was intercepted")
	}
	// After Tab the shell's line editor has changed the line.
	a.screen.Shell().Update(tea.KeyPressMsg{Code: tea.KeyTab})
	if _, ok := a.interceptShellCd(); ok {
		t.Fatalf("an unknown line was intercepted")
	}
}

func TestNavigatePanelNewWalkReplacesOld(t *testing.T) {
	root := newLateFolder()
	a := cdApp(t, root)
	var results []error
	record := func(err error) tea.Cmd { results = append(results, err); return nil }
	if cmd := a.NavigatePanel(0, PanelPath{Elems: names("late")}, record); cmd == nil {
		t.Fatalf("first walk did not wait")
	}
	first := a.panelNavGen
	b := newLateFolder("b")
	root.add(enterRow("b", "b", b))
	a.NavigatePanel(0, PanelPath{Elems: names("b")}, record)
	// A tick of the old walk is ignored.
	if cmd := a.continuePanelNavigation(0, first); cmd != nil {
		t.Fatalf("stale tick advanced a walk")
	}
	if len(results) != 1 || results[0] != nil {
		t.Fatalf("results = %v, want one success", results)
	}
	if got := a.leftPanel.GetCurrentPath(); got != "/b" {
		t.Fatalf("panel path = %s, want /b", got)
	}
}
