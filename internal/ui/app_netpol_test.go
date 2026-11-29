package ui

import (
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/stokaro/kc/internal/help"
	models "github.com/stokaro/kc/internal/models"
)

// pairFolder is a result read without a cluster: every source is
// unreadable, which is enough for the navigation tests.
func pairFolder(t *testing.T) *models.NetworkPolicyPairFolder {
	t.Helper()
	f := models.LoadNetworkPolicyPair(t.Context(), models.Deps{Ctx: t.Context()},
		models.PodRef{Namespace: "default", Name: "a", UID: "a"}, models.PodRef{Namespace: "default", Name: "b", UID: "b"})
	t.Cleanup(f.Close)
	return f
}

// C-x n on something other than two pods says so instead of reading.
func TestNetpolKeyNeedsTwoPods(t *testing.T) {
	a, _ := explainApp(t)
	var cmd tea.Cmd
	for _, k := range []tea.KeyPressMsg{{Code: 'x', Mod: tea.ModCtrl}, {Code: 'n', Text: "n"}} {
		_, cmd = a.Update(k)
	}
	if cmd == nil {
		t.Fatal("C-x n not handled")
	}
	// Commands queued by the panels before the key run with it too.
	toasts := collectMsgs[showToastMsg](cmd)
	if len(toasts) != 1 || toasts[0].Text != models.ErrNotPodPair.Error() {
		t.Errorf("toasts = %#v, want the not-a-pod-pair toast", toasts)
	}
}

func TestNetpolLoadedAfterThePanelMoved(t *testing.T) {
	a, _ := explainApp(t)
	folder := pairFolder(t)
	cmd := a.handleNetpolLoaded(netpolLoadedMsg{panel: 0, origin: mkFolder("elsewhere"), folder: folder})
	if a.leftPanel.Folder() == models.Folder(folder) {
		t.Fatal("pushed onto a folder the request did not come from")
	}
	if cmd == nil {
		t.Fatal("no message for the dropped result")
	}
	if msg, ok := cmd().(showToastMsg); !ok || !msg.Info {
		t.Errorf("msg = %#v, want an info toast", msg)
	}
}

func TestNetpolLoadedPushesAndBackRestores(t *testing.T) {
	a, origin := explainApp(t)
	folder := pairFolder(t)
	a.handleNetpolLoaded(netpolLoadedMsg{panel: 0, origin: origin, selID: "default/web", folder: folder})
	if a.leftPanel.Folder() != models.Folder(folder) {
		t.Fatal("result not opened in the active panel")
	}
	if page := folderHelpPage(folder); page != help.NetworkPolicy {
		t.Errorf("F1 page = %q", page)
	}
	a.handleFolderNav(true, "", nil)
	if a.leftPanel.Folder() != origin {
		t.Fatal("back did not return to the list")
	}
	if id := a.leftPanel.currentSelectionID(t.Context()); id != "default/web" {
		t.Errorf("selection after back = %q", id)
	}
}

// The screen gives no focus to a hidden panel. A result for the left panel
// that arrives while the right one fills the screen must not land on the
// right panel, which reads another folder, maybe of another connection.
func TestNetpolLoadedWhileItsPanelIsHidden(t *testing.T) {
	a, origin := explainApp(t)
	a.Update(tea.WindowSizeMsg{Width: 120, Height: 40})
	right := a.rightPanel.Folder()
	a.setActivePanel(1, "test")
	_ = a.setPanelWidthPercent(1, 100)
	if a.screen.SetFocus(0); a.activeIndex() != 1 {
		t.Fatal("the hidden left panel took the focus")
	}
	folder := pairFolder(t)
	cmd := a.handleNetpolLoaded(netpolLoadedMsg{panel: 0, origin: origin, selID: "default/web", folder: folder})
	if a.rightPanel.Folder() != right || a.leftPanel.Folder() != origin {
		t.Fatal("the result moved a panel")
	}
	if cmd == nil {
		t.Fatal("no message for the dropped result")
	}
	if msg, ok := cmd().(showToastMsg); !ok || !msg.Info {
		t.Errorf("msg = %#v, want an info toast", msg)
	}
}
