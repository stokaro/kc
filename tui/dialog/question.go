package dialog

import (
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

const (
	questionYes = "yes"
	questionNo  = "no"
	// questionMinWidth and questionMaxWidth bound the content width of a
	// question; longer notes wrap.
	questionMinWidth = 40
	questionMaxWidth = 72
)

// Question is the content of a red Yes/No dialog that asks before the
// program ends or starts something that cannot be taken back, such as
// quitting while background work runs. It keeps the rule of mc's red
// dialogs: a letter alone does nothing, M-y and M-n answer, Enter presses
// the focused button, No has the focus when the dialog opens, and Esc,
// C-c, C-g and F10 answer No. The answer callback gets the answer once;
// it closes the dialog and runs the step.
type Question struct {
	// Title is the question, centered and bold on the first line.
	Title string
	// Details are label and value lines under the title, such as the
	// place the step runs in; Items are a list after them, such as the
	// work that stops; Notes are paragraphs at the end, wrapped at the
	// dialog width.
	Details  [][2]string
	Items    []string
	Notes    []string
	onAnswer func(yes bool) tea.Cmd

	form          Form
	width, height int
	rules         []int
	answered      bool
}

// NewQuestion returns a question with the title and the callback that
// gets the answer.
func NewQuestion(title string, onAnswer func(yes bool) tea.Cmd) *Question {
	m := &Question{Title: title, onAnswer: onAnswer, form: Form{Skin: Danger(), AltOnly: true}}
	m.syncItems(questionMaxWidth)
	m.form.FocusButton(questionNo)
	return m
}

// Init implements tea.Model.
func (m *Question) Init() tea.Cmd { return nil }

// SetDimensions sets the content size the dialog window gives it.
func (m *Question) SetDimensions(w, h int) { m.width, m.height = w, h }

// RuleRows returns the rows of the separator rules in the last View, for
// the window frame (modal.Rules).
func (m *Question) RuleRows() []int { return m.rules }

// HandleModalEscape answers No on a single Esc (modal.EscapeHandler).
func (m *Question) HandleModalEscape(tea.KeyMsg) (bool, tea.Cmd) { return true, m.answer(false) }

// Update implements tea.Model.
func (m *Question) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	if key, ok := msg.(tea.KeyPressMsg); ok {
		switch key.String() {
		case "ctrl+c", "ctrl+g", "f10":
			return m, m.answer(false)
		}
	}
	ev, cmd := m.form.Update(msg)
	switch ev.Pressed {
	case questionYes:
		return m, m.answer(true)
	case questionNo:
		return m, m.answer(false)
	}
	return m, cmd
}

// answer reports the answer once: a key that arrives before the dialog
// is gone must not run the step twice.
func (m *Question) answer(yes bool) tea.Cmd {
	if m.answered || m.onAnswer == nil {
		return nil
	}
	m.answered = true
	return m.onAnswer(yes)
}

// syncItems lays the dialog out for a content width of width columns.
func (m *Question) syncItems(width int) {
	inner := max(1, width-2)
	items := []Item{Text{Text: m.Title, Center: true, Bold: true}}
	if len(m.Details) > 0 {
		items = append(items, Text{})
		for _, line := range detailLines(m.Details) {
			items = append(items, Text{Text: line})
		}
	}
	if len(m.Items) > 0 {
		items = append(items, Text{})
		for _, it := range m.Items {
			items = append(items, Text{Text: "  " + it})
		}
	}
	for _, note := range m.Notes {
		items = append(items, Text{})
		for line := range strings.SplitSeq(ansi.Wrap(note, inner, ""), "\n") {
			items = append(items, Text{Text: line})
		}
	}
	items = append(items, Rule{}, Buttons{
		{ID: questionYes, Label: "&Yes"},
		{ID: questionNo, Label: "&No", Default: true},
	})
	m.form.Items = items
}

// PreferredSize returns a size wide enough for the title, the details and
// the list, with the notes wrapped at 72 columns (modal.Sizer).
func (m *Question) PreferredSize(maxContentWidth, _ int) (width, height int) {
	width = lipgloss.Width(m.Title) + 2
	for _, line := range detailLines(m.Details) {
		width = max(width, lipgloss.Width(line)+2)
	}
	for _, it := range m.Items {
		width = max(width, lipgloss.Width(it)+4)
	}
	for _, note := range m.Notes {
		width = max(width, min(lipgloss.Width(note)+2, questionMaxWidth))
	}
	width = max(width, questionMinWidth)
	if maxContentWidth > 0 {
		width = min(width, maxContentWidth)
	}
	m.syncItems(width)
	return width, m.form.Height()
}

// View implements tea.Model.
func (m *Question) View() tea.View {
	width := m.width
	if width <= 0 {
		width, _ = m.PreferredSize(0, 0)
	}
	m.syncItems(width)
	content, cursor, rules := m.form.View(width)
	m.rules = rules
	return viewWithCursor(content, cursor)
}

// detailLines aligns label and value lines: "Context:  kind-dev".
func detailLines(details [][2]string) []string {
	labelW := 0
	for _, d := range details {
		labelW = max(labelW, len(d[0]))
	}
	out := make([]string, 0, len(details))
	for _, d := range details {
		out = append(out, d[0]+":"+strings.Repeat(" ", labelW-len(d[0])+2)+d[1])
	}
	return out
}

func viewWithCursor(content string, cursor *tea.Cursor) tea.View {
	view := tea.NewView(content)
	view.Cursor = cursor
	return view
}
