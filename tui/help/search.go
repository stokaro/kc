package help

import (
	"cmp"
	"fmt"
	"slices"
	"strings"
	"unicode/utf8"
)

// excerptRunes bounds the line a search result quotes.
const excerptRunes = 64

// Match is a page that holds the searched text.
type Match struct {
	Page  Page
	Count int    // how often the text occurs, link targets not counted
	Line  string // the first line that holds it, without markup
}

// Search returns the pages whose text holds query, ignoring case: the
// pages whose title holds it first, then those with the most matches,
// then by title. Link targets do not count, only the link text.
func (b *Book) Search(query string) []Match {
	q := strings.ToLower(strings.TrimSpace(query))
	if q == "" {
		return nil
	}
	var out []Match
	for _, p := range b.Pages() {
		body := strings.TrimPrefix(plainText(p.Markdown), p.Title)
		n := strings.Count(strings.ToLower(p.Title), q) + strings.Count(strings.ToLower(body), q)
		if n == 0 {
			continue
		}
		out = append(out, Match{Page: p, Count: n, Line: matchLine(body, q)})
	}
	slices.SortFunc(out, func(a, b Match) int {
		at := strings.Contains(strings.ToLower(a.Page.Title), q)
		bt := strings.Contains(strings.ToLower(b.Page.Title), q)
		if at != bt {
			if at {
				return -1
			}
			return 1
		}
		if c := cmp.Compare(b.Count, a.Count); c != 0 {
			return c
		}
		return strings.Compare(a.Page.Title, b.Page.Title)
	})
	return out
}

// SearchPage returns the Markdown of a page of the matches of query: a
// link to each page with the number of matches and the first line that
// holds it. With no match it links the index.
func (b *Book) SearchPage(query string) string {
	query = strings.Join(strings.Fields(query), " ")
	shown := strings.ReplaceAll(query, "`", "'")
	matches := b.Search(query)
	var sb strings.Builder
	fmt.Fprintf(&sb, "# Search: `%s`\n\n", shown)
	switch len(matches) {
	case 0:
		fmt.Fprintf(&sb, "No page holds `%s`. The [index](%s.md) lists every page.\n", shown, Index)
		return sb.String()
	case 1:
		fmt.Fprintf(&sb, "One page holds `%s`.\n\n", shown)
	default:
		fmt.Fprintf(&sb, "%d pages hold `%s`, the best match first.\n\n", len(matches), shown)
	}
	// The line under each link is a hard line break (a trailing
	// backslash), so it stays in the list item.
	for _, m := range matches {
		fmt.Fprintf(&sb, "- [%s](%s.md), %s\\\n  %s\n", m.Page.Title, m.Page.ID, matchCount(m.Count), escapeMarkdown(m.Line))
	}
	return sb.String()
}

func matchCount(n int) string {
	if n == 1 {
		return "1 match"
	}
	return fmt.Sprintf("%d matches", n)
}

// escapeMarkdown keeps a quoted line from being read as markup.
var escapeMarkdown = strings.NewReplacer("\\", "\\\\", "*", "\\*", "_", "\\_", "<", "\\<", "`", "\\`").Replace

// plainText is md as a reader sees it, one line per paragraph, list item,
// heading or code line: link text without its target, and no heading
// marks, code marks or emphasis. A text the source wraps is one line, so
// a search finds words across the wrap and quotes them in context.
func plainText(md string) string {
	md = ReplaceLinks(md, func(text, _ string) string { return text })
	clean := strings.NewReplacer("`", "", "**", "", "[", "", "]", "").Replace
	var out, para []string
	flush := func() {
		if len(para) > 0 {
			out = append(out, strings.Join(para, " "))
			para = nil
		}
	}
	fenced := false
	for raw := range strings.SplitSeq(md, "\n") {
		line := strings.TrimSpace(raw)
		switch {
		case strings.HasPrefix(line, "```"):
			flush()
			fenced = !fenced
		case fenced:
			out = append(out, line)
		case line == "":
			flush()
		case strings.HasPrefix(line, "#"):
			flush()
			out = append(out, clean(strings.TrimSpace(strings.TrimLeft(line, "#"))))
		case listItem(line):
			flush()
			para = append(para, clean(strings.TrimPrefix(line, "- ")))
		default:
			para = append(para, clean(line))
		}
	}
	flush()
	return strings.Join(out, "\n")
}

// listItem reports whether line starts a list item: "- " or "1. ".
func listItem(line string) bool {
	if strings.HasPrefix(line, "- ") {
		return true
	}
	i := strings.Index(line, ". ")
	return i > 0 && i <= 3 && strings.Trim(line[:i], "0123456789") == ""
}

// matchLine returns the first line of body that holds q, cut to about
// excerptRunes around the match.
func matchLine(body, q string) string {
	for line := range strings.SplitSeq(body, "\n") {
		// strings.ToLower maps each rune to one rune, so the match starts
		// at the same rune in line.
		before, _, found := strings.Cut(strings.ToLower(line), q)
		if !found {
			continue
		}
		if utf8.RuneCountInString(line) <= excerptRunes {
			return line
		}
		runes := []rune(line)
		at := utf8.RuneCountInString(before)
		start := max(0, at-excerptRunes/3)
		end := min(len(runes), start+excerptRunes)
		start = max(0, end-excerptRunes)
		// Cut at spaces, so no word is cut in half, when one is near.
		if start > 0 {
			if sp := slices.Index(runes[start:at], ' '); sp >= 0 && sp < excerptRunes/4 {
				start += sp + 1
			}
		}
		if end < len(runes) {
			if sp := lastSpace(runes[at:end]); sp >= 0 && end-(at+sp) < excerptRunes/4 {
				end = at + sp
			}
		}
		out := string(runes[start:end])
		if start > 0 {
			out = "…" + out
		}
		if end < len(runes) {
			out += "…"
		}
		return out
	}
	return ""
}

func lastSpace(r []rune) int {
	for i, c := range slices.Backward(r) {
		if c == ' ' {
			return i
		}
	}
	return -1
}
