package dialog_test

import (
	"fmt"
	"strings"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/stokaro/kc/tui/dialog"
)

// This example builds a rename dialog, draws it 30 columns wide without its
// colors, and runs the keys a user would press: a new name that replaces
// the selected one, M-k for the check box, and Enter for the default
// button. The bars mark the edges of the form.
func ExampleForm() {
	name := dialog.NewInput(dialog.Normal(), "notes.txt")
	keep := false
	form := &dialog.Form{
		Skin: dialog.Normal(),
		Items: []dialog.Item{
			dialog.Text{Text: "Rename to:"},
			dialog.Input{Model: &name},
			dialog.Check{ID: "keep", Label: "&Keep a copy", On: &keep},
			dialog.Rule{},
			dialog.Buttons{
				{ID: "ok", Label: "&OK", Default: true},
				{ID: "cancel", Label: "&Cancel"},
			},
		},
	}
	form.FocusFirst()

	view, _, rules := form.View(30)
	for line := range strings.SplitSeq(ansi.Strip(view), "\n") {
		fmt.Printf("|%s|\n", line)
	}
	fmt.Println("rules at rows:", rules)

	for _, r := range "todo.txt" {
		form.Update(tea.KeyPressMsg{Code: r, Text: string(r)})
	}
	ev, _ := form.Update(tea.KeyPressMsg{Code: 'k', Mod: tea.ModAlt})
	fmt.Println("toggled:", ev.Toggled)
	ev, _ = form.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	fmt.Println("pressed:", ev.Pressed)
	fmt.Println("name:", name.Value(), "keep:", keep)
	// Output:
	// | Rename to:                   |
	// | notes.txt                    |
	// | [ ] Keep a copy              |
	// |──────────────────────────────|
	// |     [< OK >] [ Cancel ]      |
	// rules at rows: [3]
	// toggled: keep
	// pressed: ok
	// name: todo.txt keep: true
}

// This example edits an input line outside a Form. The value the program
// puts in starts selected: the first key replaces it, a cursor key keeps it.
func ExampleField() {
	port := dialog.NewInput(dialog.Normal(), "8080")
	port.Focus()
	fmt.Println(port.Value(), port.Selected())

	for _, r := range "90" {
		port, _ = port.Update(tea.KeyPressMsg{Code: r, Text: string(r)})
	}
	fmt.Println(port.Value(), port.Selected())

	port.SetValue("443")
	port, _ = port.Update(tea.KeyPressMsg{Code: tea.KeyEnd})
	port, _ = port.Update(tea.KeyPressMsg{Code: '3', Text: "3"})
	fmt.Println(port.Value())
	// Output:
	// 8080 true
	// 90 false
	// 4433
}

// This example shows how a Label marks its hotkey.
func ExampleLabel() {
	l := dialog.Label("Over&write")
	fmt.Println(l.Text(), string(l.Hotkey()))
	// Output:
	// Overwrite w
}

// This example draws a button row by hand, for a dialog that does not use a
// Form.
func ExampleRenderButtons() {
	line, places := dialog.RenderButtons(dialog.Normal(), 24, []dialog.Button{
		{ID: "yes", Label: "&Yes", Default: true},
		{ID: "no", Label: "&No"},
	}, -1)
	fmt.Printf("|%s|\n", ansi.Strip(line))
	fmt.Println("No is at column", places[1].X)
	// Output:
	// |    [< Yes >] [ No ]    |
	// No is at column 14
}

// This example draws a confirmation 40 columns wide without its colors.
// The command is longer than a line and wraps at spaces, two columns in.
// Cancel has the focus, so Tab moves to the action before Enter confirms.
func ExampleConfirm() {
	c := dialog.NewConfirm(dialog.Confirmation{
		Title:   "Delete the backup?",
		Details: [][2]string{{"Host", "files"}, {"Path", "/srv/backup/2026-11"}},
		Notes:   []string{"The files cannot be restored."},
		Command: "rm -r /srv/backup/2026-11 --one-file-system --preserve-root",
		Action:  "Delete",
		Danger:  true,
	}, func(ok bool) tea.Cmd {
		fmt.Println("answer:", ok)
		return nil
	})
	w, h := c.PreferredSize(40, 20)
	c.SetDimensions(w, h)
	for line := range strings.SplitSeq(ansi.Strip(c.View().Content), "\n") {
		fmt.Printf("|%s|\n", line)
	}
	c.Update(tea.KeyPressMsg{Code: tea.KeyTab})
	c.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	// Output:
	// | Delete the backup?                     |
	// |                                        |
	// | Host:  files                           |
	// | Path:  /srv/backup/2026-11             |
	// |                                        |
	// | The files cannot be restored.          |
	// |                                        |
	// | Same as:                               |
	// | rm -r /srv/backup/2026-11              |
	// |   --one-file-system --preserve-root    |
	// |                                        |
	// |        [ Delete ] [< Cancel >]         |
	// answer: true
}
