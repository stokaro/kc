// Package styles holds the colors and lipgloss styles of the Midnight
// Commander look: white on blue panels with a cyan cursor row, black on
// light gray dialogs, and a function key bar of black key numbers and cyan
// labels.
//
// The panel colors come from a Palette. DefaultPalette is the classic mc
// look. A program that offers other skins builds its own Palette and
// passes it to Apply once at startup, before the first frame; Apply
// rebuilds the panel item, cursor, header and footer styles from it, and
// Current returns the palette in use. The other styles and the Color
// constants are fixed.
//
// Small helpers draw on those colors: ContrastText picks black or white
// text for a background, AlignCenter centers text between fillers in a
// given style, and KeepPanelColors restores the panel colors after a
// styled segment inside a line resets them.
//
// The styles are package variables shared by the whole program. Change
// them only before the program starts drawing.
package styles
