// Package skin reads panel skins and label color rules.
//
// A skin is a small YAML file that sets the colors of the panel area, the
// fields of styles.Palette:
//
//	panel:
//	  background: black
//	  frame: gray
//	  cursor:
//	    foreground: black
//	    background: cyan
//
// Every color is optional; a missing one keeps the value of the default
// skin, mc, which is styles.DefaultPalette. Parse reads a skin from bytes.
// Load finds a skin by name: a file <name>.yaml in the program's skin
// directory wins over a built-in skin of the same name. The built-in skins
// are mc (Midnight Commander's blue panels) and dark (black panels);
// Builtins lists them. Unknown keys and bad colors are errors, and every
// one of them is reported, not only the first. On an error the default
// palette comes back with it, so a program can show the error and go on.
// A program applies the palette with styles.Apply.
//
// ParseColor reads one color: an ANSI name such as "red" or
// "bright-cyan", an ANSI 256 index such as "196", or a hex value such as
// "#ff8800" or "#f80".
//
// Rules map labels to colors, for example the name of the cluster or host
// a panel shows to the color of its frame. A Rule matches a label with a
// glob or a regular expression; Rules.For returns the color of the first
// rule that matches. The program decides what the labels are and where
// the color goes.
package skin
