package ui

import (
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/stokaro/kc/tui/dialog"
	"github.com/stokaro/kc/tui/styles"
)

// scopeChoice is one entry of a scope picker.
type scopeChoice struct {
	Label string // shown
	Value string // returned on select
	Note  string // dim text after the label, e.g. "current"
	// Detail is a second column after the label, such as the API group of
	// a resource type. It shows when the picker has room for both.
	Detail string
	// Search is more text the filter matches, not shown, such as the
	// kind and short names of a resource type.
	Search string
}

// detailLabelWidth caps the label column of a picker with details, so one
// long label does not push every detail out of a narrow dialog; a longer
// label pushes only its own detail.
const detailLabelWidth = 26

// minDetailWidth is the least room worth showing a detail in; a narrower
// picker shows the labels alone rather than a letter or two of each detail.
const minDetailWidth = 12

// ScopePickerModel is a list to pick a namespace (or a context) from. Typing
// filters the list by substring, like mc's quick search narrows a panel.
type ScopePickerModel struct {
	choices  []scopeChoice
	filter   string
	visible  []int
	selected int
	scroll   int
	width    int
	height   int
	onSelect func(scopeChoice) tea.Cmd
	onCancel func() tea.Cmd
	// typed offers the filter text itself as the last entry when it is a
	// valid name that no entry has (see AllowTypedEntry).
	typed bool
	// onKey, when set, sees each key before the picker does, with the
	// highlighted choice (nil when the list is empty). It reports whether
	// it used the key.
	onKey func(key string, current *scopeChoice) (bool, tea.Cmd)
	// emptyText, when set, stands in a picker without any choices, such
	// as how to add the first one, in place of "(no match)".
	emptyText string
}

// typedEntry marks the typed name in visible.
const typedEntry = -1

func NewScopePickerModel(choices []scopeChoice, current string, onSelect func(scopeChoice) tea.Cmd, onCancel func() tea.Cmd) *ScopePickerModel {
	m := &ScopePickerModel{choices: choices, onSelect: onSelect, onCancel: onCancel}
	m.refilter()
	for i, idx := range m.visible {
		if choices[idx].Value == current {
			m.selected = i
		}
	}
	return m
}

func (m *ScopePickerModel) Init() tea.Cmd { return nil }

// SetChoices replaces the entries and keeps the highlight in range.
func (m *ScopePickerModel) SetChoices(choices []scopeChoice) {
	m.choices = choices
	m.refilter()
}

// selectValue moves the highlight to the visible entry with value v, if
// there is one.
func (m *ScopePickerModel) selectValue(v string) {
	for i, idx := range m.visible {
		if idx >= 0 && m.choices[idx].Value == v {
			m.selected = i
			m.ensureVisible()
			return
		}
	}
}

// HandleModalEscape makes one Esc clear the filter, or close the picker
// when there is none, instead of the modal's Esc Esc sequence.
func (m *ScopePickerModel) HandleModalEscape(tea.KeyMsg) (bool, tea.Cmd) {
	if m.filter != "" {
		m.filter = ""
		m.refilter()
		return true, nil
	}
	if m.onCancel != nil {
		return true, m.onCancel()
	}
	return false, nil
}

func (m *ScopePickerModel) SetDimensions(w, h int) {
	m.width, m.height = w, h
	m.ensureVisible()
}

func (m *ScopePickerModel) refilter() {
	q := strings.ToLower(m.filter)
	m.visible = m.visible[:0]
	for i, c := range m.choices {
		if q == "" || strings.Contains(strings.ToLower(c.Label+"\x00"+c.Detail+"\x00"+c.Search), q) {
			m.visible = append(m.visible, i)
		}
	}
	if m.typedAvailable() {
		// Last, so Enter still picks a known name the filter matches.
		m.visible = append(m.visible, typedEntry)
	}
	m.selected = min(m.selected, max(0, len(m.visible)-1))
	m.ensureVisible()
}

// ensureVisible scrolls the list so the selected entry shows. It keeps
// the scroll otherwise, but leaves no empty rows under the last entry
// while entries above are hidden, as after the window grew.
func (m *ScopePickerModel) ensureVisible() {
	rows := m.listRows()
	m.scroll = max(0, min(m.scroll, len(m.visible)-rows))
	m.scroll = min(m.scroll, m.selected)
	if rows > 0 && m.selected >= m.scroll+rows {
		m.scroll = m.selected - rows + 1
	}
}

// listRows is the room for entries: the last row shows the filter.
func (m *ScopePickerModel) listRows() int { return max(1, m.height-1) }

func (m *ScopePickerModel) move(d int) {
	if len(m.visible) == 0 {
		return
	}
	m.selected = max(0, min(len(m.visible)-1, m.selected+d))
	m.ensureVisible()
}

//nolint:gocyclo // one short case per key
func (m *ScopePickerModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch mm := msg.(type) {
	case tea.MouseWheelMsg:
		m.move(wheelStep(mm))
		return m, nil
	case tea.MouseReleaseMsg:
		return m, m.clickRow(mm.Mouse())
	}
	key, ok := msg.(tea.KeyPressMsg)
	if !ok {
		return m, nil
	}
	if m.onKey != nil {
		var current *scopeChoice
		if m.selected < len(m.visible) {
			c := m.choices[m.visible[m.selected]]
			current = &c
		}
		if used, cmd := m.onKey(key.String(), current); used {
			return m, cmd
		}
	}
	switch key.String() {
	case "esc":
		if m.filter != "" {
			m.filter = ""
			m.refilter()
			return m, nil
		}
		if m.onCancel != nil {
			return m, m.onCancel()
		}
	case "up":
		m.move(-1)
	case "down":
		m.move(1)
	case "pgup":
		m.move(-m.listRows())
	case "pgdown":
		m.move(m.listRows())
	case "home":
		m.move(-len(m.visible))
	case "end":
		m.move(len(m.visible))
	case "backspace", "ctrl+h": // terminals send DEL or ^H
		if r := []rune(m.filter); len(r) > 0 {
			m.filter = string(r[:len(r)-1])
			m.refilter()
		}
	case "enter":
		if m.selected < len(m.visible) && m.onSelect != nil {
			return m, m.onSelect(m.choiceAt(m.selected))
		}
	default:
		if key.Text != "" && key.Mod == 0 {
			m.filter += key.Text
			m.selected = 0
			m.refilter()
		}
	}
	return m, nil
}

// labelColumn returns the widths of the label and detail columns when the
// choices have details and the picker has room for them, else zeros.
func (m *ScopePickerModel) labelColumn() (label, detail int) {
	for _, c := range m.choices {
		label = max(label, lipgloss.Width(c.Label))
		detail = max(detail, lipgloss.Width(c.Detail))
	}
	label = min(label, detailLabelWidth)
	if detail == 0 || m.width-1-label-2 < minDetailWidth {
		return 0, 0
	}
	return label, detail
}

// clickRow chooses the entry under a left click (content coordinates).
func (m *ScopePickerModel) clickRow(mouse tea.Mouse) tea.Cmd {
	if mouse.Button != tea.MouseLeft || mouse.Y < 0 || mouse.Y >= m.listRows() || mouse.X < 0 || mouse.X >= m.width {
		return nil
	}
	i := m.scroll + mouse.Y
	if i >= len(m.visible) {
		return nil
	}
	m.selected = i
	if m.onSelect == nil {
		return nil
	}
	return m.onSelect(m.choiceAt(i))
}

func (m *ScopePickerModel) View() tea.View {
	row := lipgloss.NewStyle().Background(lipgloss.Color(styles.ColorModalBg)).Foreground(lipgloss.Color(styles.ColorModalFg))
	sel := row.Background(lipgloss.Color(styles.ColorModalSelBg)).Bold(true)
	note := row.Foreground(lipgloss.Color(styles.ColorDarkGrey))
	var lines []string
	col, detailCol := m.labelColumn()
	end := min(len(m.visible), m.scroll+m.listRows())
	for i := m.scroll; i < end; i++ {
		c := m.choiceAt(i)
		style, noteStyle := row, note
		if i == m.selected {
			style, noteStyle = sel, sel
		}
		text := " " + c.Label
		suffix := ""
		if c.Note != "" {
			suffix = "  " + c.Note
		}
		if col > 0 && c.Detail != "" {
			text += strings.Repeat(" ", max(0, col-lipgloss.Width(c.Label))) + "  "
			// Details share a column too, so the notes after them line up
			// where the row has room.
			if room := min(detailCol, m.width-lipgloss.Width(text)-lipgloss.Width(suffix)); room > 0 {
				detail := ansi.Truncate(c.Detail, room, "…")
				text += detail + strings.Repeat(" ", room-lipgloss.Width(detail))
			}
		}
		text = truncateStringToWidth(text, max(0, m.width-lipgloss.Width(suffix)))
		pad := max(0, m.width-lipgloss.Width(text)-lipgloss.Width(suffix))
		lines = append(lines, style.Render(text)+noteStyle.Render(suffix)+style.Render(strings.Repeat(" ", pad)))
	}
	empty := len(m.choices) == 0 && m.emptyText != ""
	if empty {
		for _, part := range dialog.Wrap(" "+m.emptyText, m.width-1, 1) {
			if len(lines) < m.listRows() {
				lines = append(lines, row.Width(m.width).Render(truncateStringToWidth(part, m.width)))
			}
		}
	}
	for len(lines) < m.listRows() {
		lines = append(lines, row.Width(m.width).Render(""))
	}
	filter := " Filter: " + m.filter
	if m.typed {
		filter = " Name or filter: " + m.filter
	}
	if len(m.visible) == 0 && !empty {
		filter += "  (no match)"
	}
	lines = append(lines, note.Width(m.width).Render(truncateStringToWidth(filter, m.width)))
	return tea.NewView(strings.Join(lines, "\n"))
}
