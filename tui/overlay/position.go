package overlay

// Position represents a relative offset in the TUI. There are five possible values; Top, Right,
// Bottom, Left, and Center.
type Position int

// The positions. Left and Right apply to the horizontal axis, Top and
// Bottom to the vertical one, and Center to both. Left and Top put the
// foreground at the start of the axis.
const (
	Top Position = iota + 1
	Right
	Bottom
	Left
	Center
)
