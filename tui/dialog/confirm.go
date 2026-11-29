package dialog

import (
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
)

// Confirmation is the text of a confirmation dialog: what the change is,
// where it runs, what it leaves behind, and the command that does the
// same.
type Confirmation struct {
	// Title is the question on the first line, in bold.
	Title string
	// Details are label and value lines under the title, with the values
	// aligned: the place the change runs in and the object it changes.
	Details [][2]string
	// Notes are paragraphs after the details: what the change does and
	// what stays behind.
	Notes []string
	// Command is shown after "Same as:" at the end, when it is set.
	Command string
	// Action labels the button that confirms; it is "OK" when empty.
	Action string
	// Danger draws the dialog in the red skin, for a change that cannot
	// be undone.
	Danger bool
}

// Confirm is the content of a dialog that confirms a change before it
// runs. Its buttons are the action and Cancel, and Cancel has the focus,
// so Enter alone never changes anything. Tab, Shift-Tab, Left and Right
// move the focus, Enter or a click presses a button, and a single Esc
// cancels. The callback gets each answer; it closes the dialog and runs
// the change.
//
// A line wider than the dialog wraps at spaces instead of losing its end:
// a detail value continues under the value column, a note or the command
// two columns in. Only spaces break a line, so a wrapped command reads
// the same when it is copied.
type Confirm struct {
	c             Confirmation
	onAnswer      func(ok bool) tea.Cmd
	width, height int
	focus         int // 0 = action, 1 = cancel
	buttons       [2]Rect
}

// NewConfirm returns the dialog for c with the callback that gets the
// answer.
func NewConfirm(c Confirmation, onAnswer func(ok bool) tea.Cmd) *Confirm {
	if c.Action == "" {
		c.Action = "OK"
	}
	return &Confirm{c: c, onAnswer: onAnswer, focus: 1}
}

// Init implements tea.Model.
func (m *Confirm) Init() tea.Cmd { return nil }

// SetDimensions sets the content size the dialog window gives it.
func (m *Confirm) SetDimensions(w, h int) { m.width, m.height = w, h }

// Focus returns the focused button: 0 for the action, 1 for Cancel.
func (m *Confirm) Focus() int { return m.focus }

func (m *Confirm) answer(ok bool) tea.Cmd {
	if m.onAnswer == nil {
		return nil
	}
	return m.onAnswer(ok)
}

// HandleModalEscape cancels on a single Esc (modal.EscapeHandler).
func (m *Confirm) HandleModalEscape(tea.KeyMsg) (bool, tea.Cmd) { return true, m.answer(false) }

// Update implements tea.Model.
func (m *Confirm) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.KeyPressMsg:
		switch msg.String() {
		case "tab", "shift+tab", "left", "right":
			m.focus = 1 - m.focus
		case "enter":
			return m, m.answer(m.focus == 0)
		}
	case tea.MouseReleaseMsg:
		mouse := msg.Mouse()
		for i, r := range m.buttons {
			if mouse.Button == tea.MouseLeft && r.Contains(mouse.X, mouse.Y) {
				return m, m.answer(i == 0)
			}
		}
	}
	return m, nil
}

// lines renders the body without the buttons, wrapped at spaces at width
// columns; width 0 does not wrap.
func (m *Confirm) lines(width int) []string {
	wrap := func(out []string, line string, indent int) []string {
		if width <= 0 {
			return append(out, line)
		}
		return append(out, Wrap(line, width, indent)...)
	}
	note := func(out []string, line string) []string {
		return wrap(out, line, len(line)-len(strings.TrimLeft(line, " "))+2)
	}
	out := note(nil, " "+m.c.Title)
	out = append(out, "")
	labelW := 0
	for _, d := range m.c.Details {
		labelW = max(labelW, len(d[0]))
	}
	for _, d := range m.c.Details {
		prefix := " " + d[0] + ":" + strings.Repeat(" ", labelW-len(d[0])+2)
		indent := lipgloss.Width(prefix)
		if width-indent < 20 {
			// Too little room beside a long label: continue two columns in.
			indent = 3
		}
		out = wrap(out, prefix+d[1], indent)
	}
	if len(m.c.Notes) > 0 {
		out = append(out, "")
		for _, n := range m.c.Notes {
			out = note(out, " "+n)
		}
	}
	if m.c.Command != "" {
		out = append(out, "", " Same as:")
		out = note(out, " "+m.c.Command)
	}
	return append(out, "")
}

// Size returns the content size the dialog needs to show every line
// whole, at least 30 columns wide.
func (m *Confirm) Size() (width, height int) {
	w := 0
	for _, l := range m.lines(0) {
		w = max(w, lipgloss.Width(l)+1)
	}
	return max(w, 30), len(m.lines(0)) + 1
}

// PreferredSize returns a size as wide as the longest line, within maxW,
// and as tall as the lines wrapped at that width plus the buttons
// (modal.Sizer).
func (m *Confirm) PreferredSize(maxW, maxH int) (width, height int) {
	width, _ = m.Size()
	if maxW > 0 {
		width = min(width, maxW)
	}
	height = len(m.lines(width-1)) + 1
	if maxH > 0 {
		height = min(height, maxH)
	}
	return width, height
}

func (m *Confirm) skin() Skin {
	if m.c.Danger {
		return Danger()
	}
	return Normal()
}

// View implements tea.Model.
func (m *Confirm) View() tea.View {
	skin := m.skin()
	row := skin.Normal.Width(m.width)
	var out []string
	// One column stays free on the right, as on the left.
	for i, l := range m.lines(max(1, m.width-1)) {
		style := row
		if i == 0 {
			style = style.Bold(true)
		}
		out = append(out, style.Render(truncate(l, m.width)))
	}
	// Enter on the focused button runs it; the default marker stays on
	// Cancel, which has the focus when the dialog opens.
	buttonRow, rects := RenderButtons(skin, m.width, []Button{
		{Label: Label(m.c.Action)}, {Label: "Cancel", Default: true},
	}, m.focus)
	for i, r := range rects {
		m.buttons[i] = Rect{X: r.X, Y: len(out), W: r.W, H: 1}
	}
	out = append(out, buttonRow)
	return tea.NewView(strings.Join(out, "\n"))
}
