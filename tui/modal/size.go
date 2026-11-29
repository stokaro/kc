package modal

// Sizer allows window content to provide a preferred content size so the
// surrounding frame can shrink to fit.
type Sizer interface {
	// PreferredSize returns the desired content width/height given the maximum
	// allowed content dimensions (exclusive of the window frame). Returned
	// values should already be clamped to the provided maxima.
	PreferredSize(maxContentWidth, maxContentHeight int) (width, height int)
}

// Refitter is content whose preferred size can change while it is open,
// such as an input dialog whose wrapped hint follows the typed value.
// After each message the open dialog takes, the program calls
// Manager.RefitActive, which asks it and, on a change, sizes and places
// the window again.
type Refitter interface {
	NeedsRefit() bool
}

// RefitActive sizes the window of the open dialog again when its content
// asks for it (Refitter).
func (mm *Manager) RefitActive() {
	m := mm.Active()
	if m == nil || m.refit == nil {
		return
	}
	if r, ok := m.content.(Refitter); ok && r.NeedsRefit() {
		m.refit()
	}
}

// Resize fits every open dialog to a new screen size, bottom first.
// Each window gets the size and the place a dialog opened at this size
// gets; its content keeps what was typed, the focus, the scroll and the
// selection. Dialogs under the top one are fitted too: one is drawn again
// when the dialog over it closes, and a viewer is the backdrop of the
// dialog over it.
func (mm *Manager) Resize(width, height int) {
	for _, m := range mm.Shown() {
		m.SetDimensions(width, height)
		if m.refit != nil {
			m.refit()
		}
	}
}

// Area is the part of the screen a window belongs to, for Fit.
type Area struct {
	// Width and Height are the size of the screen.
	Width, Height int
	// PanelX and PanelWidth are the first column and the width of the
	// panel the window opens over.
	PanelX, PanelWidth int
	// PanelHeight is the height of the panels.
	PanelHeight int
	// Top is the first row a window may take: the row under the menu bar
	// and the panel's top border.
	Top int
	// Centered centers the window on the screen instead of over the
	// panel, for a dialog that belongs to the screen.
	Centered bool
}

// Fit sizes and places the window for its content in area, as a dialog
// opened at that size gets it. The content's Sizer gives the size, within
// the screen less two columns on each side; content without one gets
// fallbackW x fallbackH, frame included, where zero or less takes the
// whole room. A window as wide as the screen is allowed: cut to its
// panel, a dialog lost the end of a long line. A window that fits its
// panel stays centered over it; a wider one is centered on the screen,
// as mc centers its dialogs. Fit makes the window windowed when SetWindowed
// has not.
func (m *Window) Fit(area Area, fallbackW, fallbackH int) {
	panelWidth, panelOffset, centered := area.PanelWidth, area.PanelX, area.Centered
	panelHeight := area.PanelHeight
	headerOffset := area.Top
	maxFrameWidth := max(area.Width-4, 6)
	maxFrameHeight := max(min(panelHeight-2, area.Height-4), 6)
	maxContentWidth := max(1, maxFrameWidth-2)
	maxContentHeight := max(1, maxFrameHeight-2)

	innerW := max(1, fallbackW-2)
	innerH := max(1, fallbackH-2)
	if fallbackW <= 0 || innerW <= 0 {
		innerW = maxContentWidth
	}
	if fallbackH <= 0 || innerH <= 0 {
		innerH = maxContentHeight
	}
	if sizer, ok := m.content.(Sizer); ok {
		if prefW, prefH := sizer.PreferredSize(maxContentWidth, maxContentHeight); prefW > 0 || prefH > 0 {
			if prefW > 0 {
				innerW = min(prefW, maxContentWidth)
			}
			if prefH > 0 {
				innerH = min(prefH, maxContentHeight)
			}
		}
	}
	if innerW > maxContentWidth {
		innerW = maxContentWidth
	}
	if innerH > maxContentHeight {
		innerH = maxContentHeight
	}
	winW := innerW + 2
	winH := innerH + 2
	if winW > maxFrameWidth {
		winW = maxFrameWidth
		innerW = max(1, winW-2)
	}
	if winH > maxFrameHeight {
		winH = maxFrameHeight
		innerH = max(1, winH-2)
	}
	if setter, ok := m.content.(interface{ SetDimensions(int, int) }); ok {
		setter.SetDimensions(innerW, innerH)
	}
	m.SetDimensions(area.Width, area.Height)
	m.windowed = true
	m.winWidth, m.winHeight = winW, winH

	offsetX := panelOffset + max(0, (panelWidth-winW)/2)
	if winW > panelWidth-2 {
		centered = true
	}
	panelUsable := max(0, panelHeight-headerOffset-1)
	offsetY := headerOffset
	if panelUsable > winH {
		offsetY += (panelUsable - winH) / 2
	}
	if offsetY < headerOffset {
		offsetY = headerOffset
	}
	maxOffsetY := max(0, (area.Height-1)-winH)
	if offsetY > maxOffsetY {
		offsetY = maxOffsetY
	}
	if centered {
		offsetX = max(0, (area.Width-winW)/2)
		offsetY = min(headerOffset+max(0, (panelHeight-winH)/2), maxOffsetY)
	}
	m.SetWindowOffset(offsetX, offsetY)
}
