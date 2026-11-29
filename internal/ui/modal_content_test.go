package ui

import (
	"testing"

	tea "charm.land/bubbletea/v2"

	tuimodal "github.com/stokaro/kc/tui/modal"
)

// capturingModel records the last message a dialog passed to it.
type capturingModel struct {
	last tea.Msg
}

func (m *capturingModel) Init() tea.Cmd { return nil }

func (m *capturingModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	m.last = msg
	return m, nil
}

func (m *capturingModel) View() tea.View { return tea.NewView("") }

func (m *capturingModel) SetDimensions(width, height int) {}

// keyRecorder records the keys a dialog passed to it.
type keyRecorder struct{ keys []string }

func (r *keyRecorder) Init() tea.Cmd { return nil }
func (r *keyRecorder) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	if k, ok := msg.(tea.KeyMsg); ok {
		r.keys = append(r.keys, k.String())
	}
	return r, nil
}
func (r *keyRecorder) View() tea.View { return tea.NewView("") }

func TestModalEscDelegatedToContent(t *testing.T) {
	viewer := NewTextViewer("title", "body", "yaml", "application/yaml", "title", "dracula", nil, nil, nil)
	modal := NewModal("Viewer", viewer)
	modal.SetMode(ModalModeFullscreen)
	modal.SetEsc(tuimodal.EscTwice)
	modal.Show()

	modal.Update(tea.KeyPressMsg(tea.Key{Code: tea.KeyF7}))
	if !viewer.inner.SearchMode() {
		t.Fatalf("viewer should enter search mode after F7")
	}

	modal.Update(tea.KeyPressMsg(tea.Key{Code: tea.KeyEsc}))
	if !modal.IsVisible() {
		t.Fatalf("modal should remain visible when content handles ESC")
	}
	if viewer.inner.SearchMode() {
		t.Fatalf("viewer search mode should be cleared after ESC")
	}
}

// The real viewer answers Esc a with a copy of its output.
func TestTextViewerEscACopies(t *testing.T) {
	v := NewTextViewer("t", "hello", "", "", "", "", nil, nil, nil)
	v.SetCommand("kubectl get x")
	m := NewModal("viewer", v)
	m.SetEsc(tuimodal.EscTimeout)
	m.SetDimensions(80, 24)
	m.Show()
	m.Update(tea.KeyPressMsg{Code: tea.KeyEsc})
	_, cmd := m.Update(tea.KeyPressMsg{Code: 'a', Text: "a"})
	if cmd == nil {
		t.Fatalf("Esc a must start a copy")
	}
	m.Update(EscTimeoutMsg{})
	if !m.IsVisible() {
		t.Fatalf("Esc a must not close the viewer")
	}
}
