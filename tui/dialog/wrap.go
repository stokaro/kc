package dialog

import (
	"slices"
	"strings"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

// Wrap breaks a line of plain text wider than width terminal cells at
// spaces; the lines after the first start with indent spaces. A word
// longer than a line is cut. A width too narrow to wrap into (less than
// 20 cells beside the indent) leaves the line whole, for the dialog to
// cut.
func Wrap(line string, width, indent int) []string {
	if width <= 0 || ansi.StringWidth(line) <= width || width-indent < 20 {
		return []string{line}
	}
	r := []rune(line)
	var out []string
	pad, room := "", width
	for ansi.StringWidth(string(r)) > room {
		n := fitCells(r, room)
		cut := n
		if i := lastSpace(r[:min(n+1, len(r))]); i > n/2 {
			cut = i
		}
		out = append(out, pad+strings.TrimRight(string(r[:cut]), " "))
		r = []rune(strings.TrimLeft(string(r[cut:]), " "))
		pad, room = strings.Repeat(" ", indent), width-indent
	}
	return append(out, pad+string(r))
}

// fitCells is how many of the runes of r, at least one, fit in cells
// terminal cells; r is wider than cells.
func fitCells(r []rune, cells int) int {
	used := 0
	for i, c := range r {
		used += ansi.StringWidth(string(c))
		if used > cells {
			return max(i, 1)
		}
	}
	return len(r)
}

func lastSpace(r []rune) int {
	for i, c := range slices.Backward(r) {
		if c == ' ' {
			return i
		}
	}
	return -1
}

// truncate cuts plain text s to at most maxWidth terminal cells.
func truncate(s string, maxWidth int) string {
	if maxWidth <= 0 {
		return ""
	}
	if lipgloss.Width(s) <= maxWidth {
		return s
	}
	var b strings.Builder
	width := 0
	for _, r := range s {
		w := lipgloss.Width(string(r))
		if width+w > maxWidth {
			break
		}
		width += w
		b.WriteRune(r)
	}
	return b.String()
}
