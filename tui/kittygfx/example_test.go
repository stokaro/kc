package kittygfx_test

import (
	"fmt"
	"strings"

	"github.com/stokaro/kc/tui/kittygfx"
)

// env returns a Getenv over a fixed environment, in place of os.Getenv.
func env(vars map[string]string) func(string) string {
	return func(key string) string { return vars[key] }
}

// This example decides whether to draw images in three terminals. Detect
// reads the environment and, under tmux, asks the tmux server through
// Env.Tmux; it sends nothing to the terminal.
func ExampleDetect() {
	kittyInTmux := func() (clientTerm, passthrough string, ok bool) {
		return "xterm-kitty", "on", true
	}
	for _, c := range []struct {
		vars map[string]string
		tmux func() (string, string, bool)
	}{
		{vars: map[string]string{"TERM": "xterm-kitty"}},
		{vars: map[string]string{"TERM": "xterm-256color"}},
		{vars: map[string]string{"TERM": "tmux-256color", "TMUX": "/tmp/tmux-1000/default,1,0"}, tmux: kittyInTmux},
	} {
		s := kittygfx.Detect(kittygfx.ModeAuto, kittygfx.Env{Getenv: env(c.vars), Tmux: c.tmux})
		fmt.Printf("%s: on=%v tmux=%v (%s)\n", c.vars["TERM"], s.On, s.Tmux, s.Reason)
	}
	// Output:
	// xterm-kitty: on=true tmux=false (kitty)
	// xterm-256color: on=false tmux=false (terminal not known to show Kitty Unicode placeholders)
	// tmux-256color: on=true tmux=true (kitty through tmux)
}

// This example builds the placeholder text of an image three cells wide and
// two high. Each cell is the placeholder character and two diacritics, one
// for its row and one for its column; the program draws the rows in the
// image's color (see Color). Blank turns the cells into spaces, for text
// that is redrawn in another color, such as a dialog shadow.
func ExampleRows() {
	rows := kittygfx.Rows(3, 2)
	for _, row := range rows {
		fmt.Println(strings.Count(row, string(kittygfx.Placeholder)), "cells,", len([]rune(row)), "runes")
	}
	fmt.Printf("%q\n", kittygfx.Blank("["+rows[0]+"]"))
	// Output:
	// 3 cells, 9 runes
	// 3 cells, 9 runes
	// "[   ]"
}

// This example shows the raw output of the protocol: the color that names
// image 42 in its placeholder cells, and the command that deletes it, plain
// and wrapped for tmux.
func ExampleEncoder() {
	fmt.Printf("%q\n", kittygfx.Color(42))
	fmt.Printf("%q\n", kittygfx.Encoder{}.Delete(42))
	fmt.Printf("%q\n", kittygfx.Encoder{Tmux: true}.Delete(42))
	// Output:
	// "\x1b[38;5;42m"
	// "\x1b_Ga=d,d=I,q=2,i=42\x1b\\"
	// "\x1bPtmux;\x1b\x1b_Ga=d,d=I,q=2,i=42\x1b\x1b\\\x1b\\"
}
