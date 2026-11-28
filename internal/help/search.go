package help

import (
	"cmp"
	"fmt"
	"slices"
	"strings"
	"unicode/utf8"
)

// SearchID names the page SearchPage builds. No file has it, so Lookup
// does not find it.
const SearchID ID = "search"

// excerptRunes bounds the line a search result quotes.
const excerptRunes = 64

// Match is a page that holds the searched text.
type Match struct {
	Topic Topic
	Count int    // how often the text occurs, link targets not counted
	Line  string // the first line that holds it, without markup
}

// Search returns the pages whose text holds query, ignoring case: the
// pages whose title holds it first, then those with the most matches,
// then by title. Link targets do not count, only the link text.
func Search(query string) []Match {
	q := strings.ToLower(strings.TrimSpace(query))
	if q == "" {
		return nil
	}
	var out []Match
	for _, t := range Topics() {
		body := strings.TrimPrefix(plainText(t.Markdown), t.Title)
		n := strings.Count(strings.ToLower(t.Title), q) + strings.Count(strings.ToLower(body), q)
		if n == 0 {
			continue
		}
		out = append(out, Match{Topic: t, Count: n, Line: matchLine(body, q)})
	}
	slices.SortFunc(out, func(a, b Match) int {
		at := strings.Contains(strings.ToLower(a.Topic.Title), q)
		bt := strings.Contains(strings.ToLower(b.Topic.Title), q)
		if at != bt {
			if at {
				return -1
			}
			return 1
		}
		if c := cmp.Compare(b.Count, a.Count); c != 0 {
			return c
		}
		return strings.Compare(a.Topic.Title, b.Topic.Title)
	})
	return out
}

// SearchPage returns the page of the matches of query: a link to each
// page with the number of matches and the first line that holds it.
func SearchPage(query string) string {
	query = strings.Join(strings.Fields(query), " ")
	shown := strings.ReplaceAll(query, "`", "'")
	matches := Search(query)
	var b strings.Builder
	fmt.Fprintf(&b, "# Search: `%s`\n\n", shown)
	switch len(matches) {
	case 0:
		fmt.Fprintf(&b, "No page holds `%s`. The [index](index.md) lists every page.\n", shown)
		return b.String()
	case 1:
		fmt.Fprintf(&b, "One page holds `%s`.\n\n", shown)
	default:
		fmt.Fprintf(&b, "%d pages hold `%s`, the best match first.\n\n", len(matches), shown)
	}
	// The line under each link is a hard line break (a trailing
	// backslash), so it stays in the list item.
	for _, m := range matches {
		fmt.Fprintf(&b, "- [%s](%s.md), %s\\\n  %s\n", m.Topic.Title, m.Topic.ID, matchCount(m.Count), escapeMarkdown(m.Line))
	}
	return b.String()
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
