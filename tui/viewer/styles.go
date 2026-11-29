package viewer

import (
	"bytes"
	"fmt"
	"strings"

	"github.com/alecthomas/chroma/v2"
	"github.com/alecthomas/chroma/v2/styles"
)

// init registers kc's own chroma styles while the program starts.
// chroma's style registry is a plain map that viewers read without a lock
// (styles.Get); a registration on first use wrote to it while another
// viewer, or the help renderer, read it.
func init() { //nolint:gochecknoinits // chroma's style registry must be complete before goroutines read it, see above
	// A Turbo Pascal inspired style (foreground-only colors).
	styles.Register(chroma.MustNewStyle("turbo-pascal", chroma.StyleEntries{
		chroma.Background:       "",
		chroma.Text:             "#d7d7d7",
		chroma.Comment:          "#00afff",
		chroma.Keyword:          "bold #00afff",
		chroma.Name:             "#d7d7d7",
		chroma.NameAttribute:    "#d7d7d7",
		chroma.NameTag:          "#d7d7d7",
		chroma.LiteralString:    "#ffd75f",
		chroma.LiteralStringDoc: "#ffd75f",
		chroma.LiteralNumber:    "#5fff5f",
		chroma.Operator:         "#ffffff",
		chroma.Punctuation:      "#ffffff",
		chroma.Error:            "#ff5555",
	}))
}

func highlightFallback(it chroma.Iterator) string {
	var buf bytes.Buffer
	buf.WriteString("\033[44m")
	prevWasColon := false
	atLineStart := true
	for token := it(); token != chroma.EOF; token = it() {
		t := token.Type
		val := token.Value
		hasNL := strings.Contains(val, "\n")

		if t == chroma.Punctuation && strings.Contains(val, ":") {
			buf.WriteString("\033[1m\033[35m")
			buf.WriteString(val)
			buf.WriteString("\033[39m\033[22m")
			prevWasColon = true
			if hasNL {
				prevWasColon, atLineStart = false, true
			} else {
				atLineStart = false
			}
			continue
		}

		// A forced token is the value after a key's colon, or the first
		// token of a line.
		forced := false
		switch {
		case prevWasColon && strings.TrimSpace(val) != "" && t != chroma.Punctuation:
			prevWasColon = false
			forced = true
		case atLineStart && !prevWasColon && strings.TrimSpace(val) != "" &&
			(t != chroma.Punctuation || strings.TrimSpace(val) == "-"):
			forced = true
		}
		ansi, bold := fallbackColor(t, forced)

		if bold {
			buf.WriteString("\033[1m")
		}
		buf.WriteString("\033[" + ansi + "m")
		buf.WriteString(val)
		buf.WriteString("\033[39m\033[22m")
		if hasNL {
			prevWasColon = false
			atLineStart = true
		} else {
			atLineStart = false
		}
	}
	buf.WriteString("\033[0m")
	return buf.String()
}

// fallbackColor picks the ANSI color of a token and whether it is bold. A
// forced token is bold and keeps the default color unless it is a name.
func fallbackColor(t chroma.TokenType, forced bool) (ansi string, bold bool) {
	switch {
	case t == chroma.NameTag || t.Category() == chroma.Name:
		return "36", true
	case forced:
		return "37", true
	case t == chroma.LiteralString || t.Category() == chroma.LiteralString:
		return "33", true
	case t == chroma.LiteralNumber || t.Category() == chroma.LiteralNumber:
		return "32", true
	case t == chroma.Punctuation || t == chroma.Operator:
		return "35", true
	case t == chroma.Comment || t.Category() == chroma.Comment:
		return "34", false
	default:
		return "37", false
	}
}

func renderTokensWithStyle(style *chroma.Style, it chroma.Iterator) string {
	var buf bytes.Buffer
	buf.WriteString("\033[44m")
	for token := it(); token != chroma.EOF; token = it() {
		entry := style.Get(token.Type)
		if entry.Bold == chroma.Yes {
			buf.WriteString("\033[1m")
		}
		if entry.Underline == chroma.Yes {
			buf.WriteString("\033[4m")
		}
		if entry.Italic == chroma.Yes {
			buf.WriteString("\033[3m")
		}
		if entry.Colour.IsSet() {
			fmt.Fprintf(&buf, "\033[38;2;%d;%d;%dm", entry.Colour.Red(), entry.Colour.Green(), entry.Colour.Blue())
		}
		buf.WriteString(token.Value)
		buf.WriteString("\033[39m\033[22m\033[24m\033[23m")
	}
	buf.WriteString("\033[0m")
	return buf.String()
}
