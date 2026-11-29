package ui

import (
	tea "charm.land/bubbletea/v2"

	tuiapp "github.com/stokaro/kc/tui/app"
	tuikeys "github.com/stokaro/kc/tui/keys"
)

// kc runs its two-panel screen through tui's Screen (ADR 0431). The screen
// holds the size, the focus, the split, the dialogs, the F9 menu bar, the
// embedded shell and the Esc and C-x prefixes; Update handles kc's own
// messages and hands the keys, the mouse, a resize, background messages
// and the rest to it. kc keeps its own rules through the screen's options:
// the rows under the panels (screenLayout), the frame with its caches and
// the busy marker (mainFrame), its key steps (keyRoute), its mouse
// routing (mouse), pasted text (paste) and its panels, which wrap the
// screen's (updatePanel).

// newScreen returns the screen of a's panels with the shell term.
func (a *App) newScreen(term *Terminal) *tuiapp.Screen {
	opts := a.screenOptions(term)
	opts.EscTimeout = a.cfg.Input.EscTimeout.Duration
	return tuiapp.New(a.ctx, a.leftPanel.Panel, a.rightPanel.Panel, opts)
}

// screenOptions are kc's options of the screen with the shell term, but
// the Esc timeout, which comes from the configuration.
func (a *App) screenOptions(term *Terminal) tuiapp.Options {
	return tuiapp.Options{
		Menus:       a.menuBarMenus,
		Terminal:    term,
		ShellBar:    tuikeys.Bar{Slots: compactFunctionKeys(functionBarState{ShowTerminal: true})},
		Layout:      a.screenLayout,
		Frame:       a.mainFrame,
		Route:       a.keyRoute,
		Mouse:       a.mouse,
		Paste:       a.paste,
		UpdatePanel: a.updatePanel,
	}
}

// screenWidth is the width of the screen.
func (a *App) screenWidth() int {
	width, _ := a.screen.Size()
	return width
}

// screenHeight is the height of the screen.
func (a *App) screenHeight() int {
	_, height := a.screen.Size()
	return height
}

// activeIndex is the active panel: 0 for the left one, 1 for the right
// one.
func (a *App) activeIndex() int {
	return a.screen.Focus().Panel
}

// updatePanel hands msg to kc's panel i (tuiapp.Options.UpdatePanel), so
// the panel's own rules apply: a frozen panel takes no keys, and its
// commands carry its origin.
func (a *App) updatePanel(i int, msg tea.Msg) tea.Cmd {
	p := a.panelByIndex(i)
	if p == nil {
		return nil
	}
	_, cmd := p.Update(msg)
	return cmd
}

// paste gives pasted text where typing goes: the focused command widget,
// or the shell (tuiapp.Options.Paste).
func (a *App) paste(msg tea.PasteMsg) (tea.Cmd, bool) {
	if a.interactiveCommandActive() {
		_, cmd := a.activePanelRef().Update(msg)
		return cmd, true
	}
	return a.updateTerminal(msg, "paste"), true
}
