package app_test

import (
	"fmt"

	tea "charm.land/bubbletea/v2"

	"github.com/stokaro/kc/tui/app"
)

// A program that keeps the state of its screen itself draws a frame with
// Layout: it sizes the panels to PanelsHeight, draws them DrawHeight rows
// high, and Render stacks the rows and places the cursor.
func ExampleLayout_Render() {
	l := app.Layout{Width: 12, Height: 6, MenuBar: true, Shell: 1}
	fmt.Println("panel rows:", l.PanelsHeight())
	view, cursor := l.Render(app.Frame{
		Menu:        " Left   File",
		Left:        "[a   ]\n[b   ]\n[    ]",
		Right:       "[c   ]\n[d   ]\n[    ]",
		Shell:       "$ ls -l home",
		ShellCursor: tea.NewCursor(4, 0),
		Keys:        "1Help 10Quit",
	})
	fmt.Println(view)
	fmt.Println("cursor:", cursor.X, cursor.Y)
	// Output:
	// panel rows: 3
	//  Left   File
	// [a   ][c   ]
	// [b   ][d   ]
	// [    ][    ]
	// $ ls -l home
	// 1Help 10Quit
	// cursor: 4 4
}

// Route walks a key press through mc's order; the first step that takes
// the key ends the walk.
func ExampleRoute() {
	quickSearch := false
	r := app.Route{
		Search: func(tea.KeyPressMsg) (tea.Cmd, bool) { return nil, quickSearch },
		Keys: func(press tea.KeyPressMsg, _ bool) (tea.Cmd, bool) {
			if press.String() == "f10" {
				fmt.Println("quit")
				return tea.Quit, true
			}
			return nil, false
		},
		Panel: func(press tea.KeyPressMsg) (tea.Cmd, bool) {
			fmt.Println("panel:", press.String())
			return nil, true
		},
	}
	r.Key(tea.KeyPressMsg{Code: tea.KeyDown})
	r.Key(tea.KeyPressMsg{Code: tea.KeyF10})
	quickSearch = true
	r.Key(tea.KeyPressMsg{Code: tea.KeyF10})
	// Output:
	// panel: down
	// quit
}
