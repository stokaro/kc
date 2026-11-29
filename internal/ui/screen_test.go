package ui

import (
	"testing"

	tea "charm.land/bubbletea/v2"
)

// The screen draws and routes to the tui panels it holds, so they must be
// the ones in kc's panels on their sides, before and after C-u swaps them.
func TestScreenHoldsTheTuiPanelsOfKcPanels(t *testing.T) {
	t.Parallel()
	a := NewApp()
	t.Cleanup(a.cancel)
	setScreenSize(a, 120, 40)
	left, right := a.leftPanel, a.rightPanel
	check := func(when string) {
		t.Helper()
		if a.screen.Panel(0) != a.leftPanel.Panel || a.screen.Panel(1) != a.rightPanel.Panel {
			t.Fatalf("%s: the screen holds other panels than kc's left and right panels", when)
		}
	}
	check("at start")
	if a.activeIndex() != 0 {
		t.Fatalf("active panel = %d, want 0", a.activeIndex())
	}

	a.Update(tea.KeyPressMsg{Code: 'u', Mod: tea.ModCtrl})
	if a.leftPanel != right || a.rightPanel != left {
		t.Fatal("C-u did not swap kc's panels")
	}
	check("after C-u")
	if a.activeIndex() != 1 {
		t.Fatalf("after C-u, active panel = %d, want 1: the focus stays with the content", a.activeIndex())
	}

	a.swapPanels()
	check("after the Command menu's Swap panels")
	if a.leftPanel != left || a.activeIndex() != 0 {
		t.Fatalf("a second swap must restore the panels and the focus, active = %d", a.activeIndex())
	}
}
