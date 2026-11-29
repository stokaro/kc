package ui

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

func TestPanelWidthsForDistributions(t *testing.T) {
	app := NewApp()
	app.screen.SetSplit(50)

	left, right := app.panelWidthsFor(120)
	if left != 60 || right != 60 {
		t.Fatalf("expected 60/60 for 50%% split, got %d/%d", left, right)
	}

	_ = app.setPanelWidthPercent(0, 66)
	left, right = app.panelWidthsFor(120)
	if left != 79 || right != 41 {
		t.Fatalf("expected 79/41 for 66%% split, got %d/%d", left, right)
	}

	_ = app.setPanelWidthPercent(0, 100)
	left, right = app.panelWidthsFor(80)
	if left != 80 || right != 0 {
		t.Fatalf("expected 80/0 for full-width left, got %d/%d", left, right)
	}

	_ = app.setPanelWidthPercent(1, 100)
	left, right = app.panelWidthsFor(80)
	if left != 0 || right != 80 {
		t.Fatalf("expected 0/80 for full-width right, got %d/%d", left, right)
	}

	_ = app.setPanelWidthPercent(0, 50)
	left, right = app.panelWidthsFor(1)
	if left+right != 1 {
		t.Fatalf("expected widths to sum to total, got %d/%d", left, right)
	}
}

// M-w steps the active panel through 66, 75 and 100% and then back to
// the even split, so a panel at full width is never stuck there.
func TestCyclePanelWidthSequence(t *testing.T) {
	app := NewApp()
	setScreenSize(app, 80, 24)
	metaW := tea.KeyPressMsg{Code: 'w', Mod: tea.ModAlt}

	for _, expected := range []int{66, 75, 100, 50, 66} {
		app.Update(metaW)
		if app.screen.Split() != expected {
			t.Fatalf("left cycle expected %d, got %d", expected, app.screen.Split())
		}
	}

	_ = app.setPanelWidthPercent(0, 50)
	app.setActivePanel(1, "test")
	for _, expected := range []int{66, 75, 100, 50} {
		app.Update(metaW)
		if 100-app.screen.Split() != expected {
			t.Fatalf("right cycle expected %d, got %d", expected, 100-app.screen.Split())
		}
	}
	if app.activeIndex() != 1 {
		t.Fatalf("active panel = %d after the right panel's cycle, want 1", app.activeIndex())
	}

	// From a width below the even split, M-w widens first.
	_ = app.setPanelWidthPercent(1, 25)
	app.Update(metaW)
	if 100-app.screen.Split() != 33 {
		t.Fatalf("M-w from 25%% gave %d, want 33", 100-app.screen.Split())
	}
}

// Tab with one panel at full width brings the hidden one back at half the
// screen and goes there.
func TestTabBringsHiddenPanelBack(t *testing.T) {
	for _, full := range []int{0, 1} {
		app := NewApp()
		setScreenSize(app, 80, 24)
		_ = app.setPanelWidthPercent(full, 100)
		if app.activeIndex() != full {
			t.Fatalf("active panel = %d at full width, want %d", app.activeIndex(), full)
		}
		app.Update(tea.KeyPressMsg{Code: tea.KeyTab})
		left, right := app.panelWidths()
		if left != 40 || right != 40 {
			t.Fatalf("panel %d at full width: Tab gave widths %d/%d, want 40/40", full, left, right)
		}
		if app.activeIndex() != 1-full {
			t.Fatalf("panel %d at full width: Tab made panel %d active, want %d", full, app.activeIndex(), 1-full)
		}
	}
}

// A panel alone on screen says on its top border how to bring the other
// one back; with both panels shown, no border says it. A form that does
// not fit whole is left out.
func TestFullWidthPanelSaysHowToShowBoth(t *testing.T) {
	app := NewApp()
	t.Cleanup(app.cancel)
	setScreenSize(app, 100, 24)
	topBorder := func() string {
		t.Helper()
		app.invalidateView("test")
		view, _ := app.renderMainView()
		for line := range strings.SplitSeq(ansi.Strip(view), "\n") {
			if strings.HasPrefix(line, "┌") {
				return line
			}
		}
		t.Fatalf("no panel top border in:\n%s", ansi.Strip(view))
		return ""
	}
	if top := topBorder(); strings.Contains(top, "both panels") {
		t.Fatalf("both panels shown, top border = %q", top)
	}

	for _, full := range []int{0, 1} {
		_ = app.setPanelWidthPercent(full, 100)
		top := topBorder()
		if !strings.Contains(top, " M-w or Tab: both panels ──┐") {
			t.Fatalf("panel %d at full width, top border = %q", full, top)
		}
	}

	setScreenSize(app, 32, app.screenHeight())
	if top := topBorder(); !strings.Contains(top, " M-w: both panels ──┐") || lipgloss.Width(top) != 32 {
		t.Fatalf("at 32 columns, top border = %q", top)
	}
	setScreenSize(app, 20, app.screenHeight())
	if top := topBorder(); strings.Contains(top, "both") || strings.Contains(top, "M-w") {
		t.Fatalf("at 20 columns, top border = %q", top)
	}

	_ = app.setPanelWidthPercent(0, 50)
	setScreenSize(app, 100, app.screenHeight())
	if top := topBorder(); strings.Contains(top, "both panels") {
		t.Fatalf("back at 50%%, top border = %q", top)
	}
}

func TestAltFDisallowedWhenPanelHidden(t *testing.T) {
	app := NewApp()
	_ = app.setPanelWidthPercent(1, 100) // right full, left hidden
	app.screen.SetFocus(1)
	if app.screen.Modals().IsVisible() {
		t.Fatalf("modal should not be visible before test")
	}
	app.Update(tea.KeyPressMsg{Code: tea.KeyF1, Mod: tea.ModAlt})
	if app.screen.Modals().IsVisible() {
		t.Fatalf("left view options should not open when left panel hidden")
	}

	_ = app.setPanelWidthPercent(0, 100) // left full, right hidden
	app.screen.SetFocus(0)
	app.Update(tea.KeyPressMsg{Code: tea.KeyF2, Mod: tea.ModAlt})
	if app.screen.Modals().IsVisible() {
		t.Fatalf("right view options should not open when right panel hidden")
	}
}
