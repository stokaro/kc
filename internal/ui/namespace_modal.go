package ui

import (
	"fmt"
	"strings"

	tea "charm.land/bubbletea/v2"
	"k8s.io/apimachinery/pkg/util/validation"
)

// NamespaceCreateResultMsg signals the outcome of the namespace creation dialog.
type NamespaceCreateResultMsg struct {
	Name    string
	Confirm bool
	Close   bool
}

// NamespaceCreateModel configures a TextInputModal for namespace creation.
// It is red, as every dialog that changes the cluster, and names the
// context the namespace goes to and its read-only mode (#374). Enter
// creates: a new namespace is easy to delete again.
type NamespaceCreateModel struct {
	modal *TextInputModal
	hint  string
}

// NewNamespaceCreateModel constructs an empty namespace creation dialog model.
func NewNamespaceCreateModel() *NamespaceCreateModel {
	model := &NamespaceCreateModel{
		hint: "Use lowercase letters, digits, or '-' (max 63 chars)",
	}
	cfg := TextInputModalConfig{
		Title:        "Create Namespace",
		Label:        "Namespace",
		Description:  model.hint,
		ConfirmLabel: "Create",
		CancelLabel:  "Cancel",
		MinWidth:     24,
		MaxWidth:     60,
		MinHeight:    5,
		Validate:     model.validateName,
		ResultMsg:    model.resultMsg,
		HideTitle:    true,
		Danger:       true,
	}
	model.modal = NewTextInputModal(cfg)
	return model
}

func (m *NamespaceCreateModel) Init() tea.Cmd          { return m.modal.Init() }
func (m *NamespaceCreateModel) SetDimensions(w, h int) { m.modal.SetDimensions(w, h) }
func (m *NamespaceCreateModel) PreferredSize(maxW, maxH int) (width, height int) {
	return m.modal.PreferredSize(maxW, maxH)
}
func (m *NamespaceCreateModel) NeedsRefit() bool          { return m.modal.NeedsRefit() }
func (m *NamespaceCreateModel) FooterHints() []FooterHint { return m.modal.FooterHints() }

func (m *NamespaceCreateModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	_, cmd := m.modal.Update(msg)
	return m, cmd
}

// RuleRows implements ModalRules.
func (m *NamespaceCreateModel) RuleRows() []int { return m.modal.RuleRows() }

func (m *NamespaceCreateModel) View() tea.View {
	return m.modal.View()
}

// SetTarget names the context the namespace is created in and whether it
// is read-only. kc refuses F7 in a read-only context before the dialog
// opens, so the dialog says "off"; the line is there so the user sees it.
func (m *NamespaceCreateModel) SetTarget(context string, readOnly bool) {
	mode := "off"
	if readOnly {
		mode = "on"
	}
	m.modal.SetDetails([][2]string{{"Context", context}, {"Read-only", mode}})
}

// Reset clears the input state.
func (m *NamespaceCreateModel) Reset() {
	m.modal.SetValue("")
	m.modal.SetDescription(m.hint)
	m.modal.ClearError()
	m.modal.FocusInput()
}

func (m *NamespaceCreateModel) validateName(value string) error {
	name := strings.TrimSpace(value)
	if name == "" {
		return fmt.Errorf("Namespace is required")
	}
	if errs := validation.IsDNS1123Label(name); len(errs) > 0 {
		return fmt.Errorf("Invalid namespace: %s", errs[0])
	}
	return nil
}

func (m *NamespaceCreateModel) resultMsg(res TextInputModalResult) tea.Msg {
	return NamespaceCreateResultMsg{
		Name:    strings.TrimSpace(res.Value),
		Confirm: res.Confirm,
		Close:   res.Close,
	}
}
