package keys_test

import (
	"fmt"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/stokaro/kc/tui/keys"
)

// This example draws a function key bar of five slots on a 40-column
// screen without its colors, once as it is and once while Esc waits for
// its key, and finds the slot under a mouse click in each. The marker
// takes the left of the row and the slots move right.
func ExampleBar() {
	bar := keys.Bar{Slots: []keys.Slot{
		{Key: " 1", Label: "Help", Enabled: true},
		{Key: " 3", Label: "View", Enabled: true},
		{Key: " 6", Label: ""},
		{Key: " 8", Label: "Delete", Enabled: false},
		{Key: "10", Label: "Quit", Enabled: true},
	}}
	fmt.Printf("|%s|\n", ansi.Strip(bar.Render(40)))
	fmt.Println("click at 9:", bar.At(40, 9))

	var p keys.Prefixes
	p.ArmEsc(time.Second)
	bar.Prefix = p.Marker()
	fmt.Printf("|%s|\n", ansi.Strip(bar.Render(40)))
	fmt.Println("click at 9:", bar.At(40, 9))
	fmt.Println("click at 2:", bar.At(40, 2))
	// Output:
	// | 1Help   3View   6       8Delete10Quit  |
	// click at 9: 1
	// | Esc-  1Help 3View  6      8Delet10Quit |
	// click at 9: 0
	// click at 2: -1
}

// This example binds keys in mc notation and looks up key presses after
// the prefix that came before them. F3 is also Esc 3 and M-3, M-x is also
// Esc x, and C-x d needs the C-x prefix.
func ExampleMap() {
	var m keys.Map
	for _, name := range []string{"F3", "M-x", "C-x d"} {
		if err := m.Bind(name, func() tea.Cmd {
			return func() tea.Msg { return name }
		}); err != nil {
			fmt.Println(err)
		}
	}
	if err := m.Bind("C-x", nil); err != nil {
		fmt.Println("C-x:", err)
	}

	presses := []struct {
		label string
		press tea.KeyPressMsg
		after keys.Prefix
	}{
		{"F3", tea.KeyPressMsg{Code: tea.KeyF3}, keys.NoPrefix},
		{"Esc 3", tea.KeyPressMsg{Code: '3', Text: "3"}, keys.Esc},
		{"M-3", tea.KeyPressMsg{Code: '3', Mod: tea.ModAlt}, keys.NoPrefix},
		{"Esc x", tea.KeyPressMsg{Code: 'x', Text: "x"}, keys.Esc},
		{"C-x d", tea.KeyPressMsg{Code: 'd', Text: "d"}, keys.CtrlX},
		{"d", tea.KeyPressMsg{Code: 'd', Text: "d"}, keys.NoPrefix},
	}
	for _, p := range presses {
		run, ok := m.Lookup(p.press, p.after)
		if !ok {
			fmt.Printf("%-6s nothing\n", p.label)
			continue
		}
		fmt.Printf("%-6s runs %v\n", p.label, run()())
	}
	fmt.Println(m.Keys())
	// Output:
	// C-x: C-x is the prefix of two-key sequences; bind C-x and a key
	// F3     runs F3
	// Esc 3  runs F3
	// M-3    runs F3
	// Esc x  runs M-x
	// C-x d  runs C-x d
	// d      nothing
	// [C-x d F3 M-x]
}

// This example follows the Esc prefix through two keys, as a program's
// Update does: Esc arms it, and the next key ends it and is read in its
// light. Esc and 3 is F3. A second Esc times out with no key, and its
// timeout message ends it.
func ExamplePrefixes() {
	var p keys.Prefixes
	update := func(press tea.KeyPressMsg) {
		after := p.Next()
		if press.Code == tea.KeyEscape {
			p.ArmEsc(time.Second) // the program returns this command from Update
			fmt.Println("Esc: the bar shows", p.Marker())
			return
		}
		if code, ok := keys.DigitFunctionKey(press.String()); ok && after == keys.Esc {
			press = tea.KeyPressMsg{Code: code}
		}
		fmt.Println("key:", keys.Name(press))
	}
	update(tea.KeyPressMsg{Code: tea.KeyEscape})
	update(tea.KeyPressMsg{Code: '3', Text: "3"})

	update(tea.KeyPressMsg{Code: tea.KeyEscape})
	timeout, _ := p.EscTimeout() // what the command delivers after a second
	fmt.Println("timeout ends the Esc:", p.Expire(timeout))
	fmt.Printf("pending: %q\n", p.Marker())
	// Output:
	// Esc: the bar shows Esc-
	// key: F3
	// Esc: the bar shows Esc-
	// timeout ends the Esc: true
	// pending: ""
}
