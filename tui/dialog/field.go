package dialog

import (
	"charm.land/bubbles/v2/key"
	textinput "charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

// Field is an input line. A value the program puts in it starts selected,
// as in mc: the first printable key replaces the value, a delete key or a
// paste clears it first, and a cursor key (Left, Right, Home, End and the
// word moves) keeps it for editing. Keys the input does not use leave the
// selection alone.
//
// Field embeds the bubbles text input, so its methods and fields stay in
// reach; SetValue, Update and View add the selection.
type Field struct {
	textinput.Model
	selected bool
	mark     lipgloss.Style
}

// NewInput returns an input line in skin s that uses the real cursor. A
// non-empty value starts selected.
func NewInput(s Skin, value string) Field {
	ti := textinput.New()
	ti.Prompt = ""
	ti.CharLimit = 0
	ti.SetVirtualCursor(false)
	ti.SetStyles(InputStyles(s))
	f := Field{Model: ti, mark: s.Mark}
	f.SetValue(value)
	return f
}

// SetValue replaces the value, puts the cursor after it and selects it.
func (f *Field) SetValue(value string) {
	f.Model.SetValue(value)
	f.Model.CursorEnd()
	f.selected = value != ""
}

// Selected reports whether the value is selected, so that the next
// printable key replaces it.
func (f Field) Selected() bool { return f.selected && f.Value() != "" }

// Deselect keeps the value for editing.
func (f *Field) Deselect() { f.selected = false }

// Update handles a key or a paste. The input ignores both while it is
// blurred, and so does the selection.
func (f Field) Update(msg tea.Msg) (Field, tea.Cmd) {
	if f.Selected() && f.Focused() {
		switch msg := msg.(type) {
		case tea.KeyPressMsg:
			switch f.selectionKey(msg) {
			case selectionReplace:
				f.Model.SetValue("")
				f.selected = false
			case selectionKeep:
				f.selected = false
			}
		case tea.PasteMsg:
			f.Model.SetValue("")
			f.selected = false
		}
	}
	var cmd tea.Cmd
	f.Model, cmd = f.Model.Update(msg)
	return f, cmd
}

type selectionEffect int

const (
	selectionStays   selectionEffect = iota // the key does not edit
	selectionKeep                           // the key moves the cursor
	selectionReplace                        // the key types, deletes or pastes
)

// selectionKey tells what msg does to a selected value.
func (f Field) selectionKey(msg tea.KeyPressMsg) selectionEffect {
	km := f.KeyMap
	switch {
	case key.Matches(msg, km.CharacterForward, km.CharacterBackward, km.WordForward, km.WordBackward, km.LineStart, km.LineEnd):
		return selectionKeep
	case key.Matches(msg, km.DeleteCharacterBackward, km.DeleteCharacterForward, km.DeleteWordBackward, km.DeleteWordForward,
		km.DeleteBeforeCursor, km.DeleteAfterCursor, km.Paste):
		return selectionReplace
	case key.Matches(msg, km.AcceptSuggestion, km.NextSuggestion, km.PrevSuggestion):
		return selectionStays
	case msg.Text != "":
		// The input inserts the text of any other key.
		return selectionReplace
	}
	return selectionStays
}

// View draws the input line. A selected value is drawn in the mark color
// while the line has the focus; the cursor and the rest of the line keep
// the input colors.
func (f Field) View() string {
	view := f.Model.View()
	if !f.Selected() || !f.Focused() {
		return view
	}
	// The cursor sits after the selected value. Ask the input where, with
	// the real cursor, so a value that scrolls is measured as it is drawn.
	probe := f.Model
	probe.SetVirtualCursor(false)
	cur := probe.Cursor()
	if cur == nil {
		return view
	}
	from := lipgloss.Width(f.Prompt)
	to := cur.Position.X
	if to <= from {
		return view
	}
	plain := ansi.Strip(view)
	return ansi.Cut(view, 0, from) + f.mark.Render(ansi.Cut(plain, from, to)) + ansi.Cut(view, to, ansi.StringWidth(view))
}
