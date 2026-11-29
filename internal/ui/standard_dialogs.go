package ui

import (
	tea "charm.land/bubbletea/v2"

	"github.com/stokaro/kc/tui/dialog"
)

// The question and the text input dialog are tui/dialog's; kc keeps its
// names for them.
type (
	// questionModel is the red Yes/No dialog that asks before kc ends or
	// starts something that cannot be taken back: quitting while port
	// forwards run, attaching to a container's main process (#375). It
	// keeps the red-dialog rule of ADR 0373.
	questionModel = dialog.Question

	// TextInputModal is mc's input dialog.
	TextInputModal = dialog.TextInput
	// TextInputModalConfig sets the text and the limits of a
	// TextInputModal.
	TextInputModalConfig = dialog.TextInputConfig
	// TextInputModalResult is the answer of a TextInputModal.
	TextInputModalResult = dialog.TextInputResult
	// TextInputModalResultMsg is the answer of a TextInputModal without a
	// ResultMsg builder.
	TextInputModalResultMsg = dialog.TextInputResultMsg
)

// newQuestionModel returns a question with the title; onAnswer gets the
// answer once, hides the dialog and runs the step.
func newQuestionModel(title string, onAnswer func(yes bool) tea.Cmd) *questionModel {
	return dialog.NewQuestion(title, onAnswer)
}

// NewTextInputModal returns an input dialog with the configuration cfg.
func NewTextInputModal(cfg TextInputModalConfig) *TextInputModal {
	return dialog.NewTextInput(cfg)
}

// newQuestionModal frames m as a red dialog. The caller registers it under
// a constant name, which help_context_test.go maps to a help page.
func newQuestionModal(frameTitle string, m *questionModel) *Modal {
	modal := NewModal(frameTitle, m)
	modal.SetDanger(true)
	return modal
}

// showQuestion opens the registered question name over the panel
// panelIdx, or over the middle of the screen when panelIdx is negative.
func (a *App) showQuestion(name string, modal *Modal, panelIdx int) {
	a.configureModalWindow(modal, panelIdx, "", 0, 0)
	a.showModal(name)
}
