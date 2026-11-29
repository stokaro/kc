package ui

import (
	tea "charm.land/bubbletea/v2"

	"github.com/stokaro/kc/pkg/appconfig"
	tuimodal "github.com/stokaro/kc/tui/modal"
)

// The dialog window and the stack of open dialogs live in tui/modal; kc
// keeps its old names for them.
type (
	// Modal is a dialog window.
	Modal = tuimodal.Window
	// ModalManager is the stack of open dialogs.
	ModalManager = tuimodal.Manager
	// FooterHint is one key in a dialog's key bar.
	FooterHint = tuimodal.Hint
	// ModalFooterHints is content that puts keys in the key bar.
	ModalFooterHints = tuimodal.FooterHints
	// ModalRules is content with rules that the frame joins with tees.
	ModalRules = tuimodal.Rules
	// ModalSizer is content with a preferred size.
	ModalSizer = tuimodal.Sizer
	// ModalRefitter is content whose preferred size changes while open.
	ModalRefitter = tuimodal.Refitter
	// EscTimeoutMsg ends the Esc sequence of a dialog when its timeout
	// expires. The panels' Esc prefix has its own message,
	// tuikeys.EscTimeoutMsg.
	EscTimeoutMsg = tuimodal.EscTimeoutMsg
)

// ModalModeFullscreen draws the blue frame of the viewer.
const ModalModeFullscreen = tuimodal.Fullscreen

// defaultEscTimeout is the Esc timeout when the configuration has none.
const defaultEscTimeout = tuimodal.DefaultEscTimeout

// NewModal returns a dialog window that a lone Esc closes at once.
func NewModal(title string, content tea.Model) *Modal {
	return tuimodal.NewWindow(title, content, tuimodal.EscOnce)
}

// NewModalManager returns the dialog stack with the Esc timeout of cfg,
// or the default one for a nil cfg. Init sets the timeout again once the
// configuration file is read.
func NewModalManager(cfg *appconfig.Config) *ModalManager {
	if cfg == nil {
		cfg = appconfig.Default()
	}
	return tuimodal.NewManager(cfg.Input.EscTimeout.Duration)
}
