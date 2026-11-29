package ui

import (
	tea "charm.land/bubbletea/v2"
)

// switchPanels is Tab: it makes the other panel active. When one panel
// fills the screen, Tab brings the hidden one back at half the screen
// and goes there; M-w at 100% goes back to that split too (ADR 0384).
func (a *App) switchPanels() tea.Cmd {
	leftWidth, rightWidth := a.panelWidths()
	switch {
	case leftWidth <= 0 && rightWidth <= 0:
		return nil
	case leftWidth <= 0 || rightWidth <= 0:
		hidden := 0
		if rightWidth <= 0 {
			hidden = 1
		}
		cmds := a.setPanelWidthPercent(1-hidden, panelWidthEven)
		a.setActivePanel(hidden, "tab shows the hidden panel")
		return tea.Batch(cmds...)
	}
	a.setActivePanel((a.activeIndex()+1)%2, "tab key toggle")
	return nil
}

// showFullWidth tells each panel whether it is alone on screen, from the
// panel widths of this frame.
func (a *App) showFullWidth(leftWidth, rightWidth int) {
	alone := leftWidth <= 0 || rightWidth <= 0
	a.leftPanel.SetFullWidth(alone)
	a.rightPanel.SetFullWidth(alone)
}

// fullWidthHints are the forms of the note on the top border of a panel
// that fills the screen, longest first: the other panel is hidden, and
// nothing else says how to bring it back.
var fullWidthHints = []string{"M-w or Tab: both panels", "M-w: both panels"}

// SetFullWidth says whether the panel fills the screen while the other
// one is hidden; its top border then says how to show both.
func (p *Panel) SetFullWidth(on bool) {
	if p.fullWidth == on {
		return
	}
	p.fullWidth = on
	if on {
		p.SetHint(fullWidthHints...)
	} else {
		p.SetHint()
	}
	p.invalidateRenderCache()
}
