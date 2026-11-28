package ui

// ModalSizer allows modal content to provide a preferred content size so the
// surrounding frame can shrink to fit.
type ModalSizer interface {
	// PreferredSize returns the desired content width/height given the maximum
	// allowed content dimensions (exclusive of the modal frame). Returned
	// values should already be clamped to the provided maxima.
	PreferredSize(maxContentWidth, maxContentHeight int) (width, height int)
}

// ModalRefitter is content whose preferred size can change while it is
// open, such as an input dialog whose wrapped hint follows the typed
// value. After each message the open dialog takes, the App asks it and,
// on a change, sizes and places the window again.
type ModalRefitter interface {
	NeedsRefit() bool
}

// refitActiveModal sizes the window of the open dialog again when its
// content asks for it.
func (a *App) refitActiveModal() {
	if a.modalManager == nil {
		return
	}
	m := a.modalManager.GetActiveModal()
	if m == nil || m.refit == nil {
		return
	}
	if r, ok := m.content.(ModalRefitter); ok && r.NeedsRefit() {
		m.refit()
	}
}
