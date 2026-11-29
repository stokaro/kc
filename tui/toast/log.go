package toast

import (
	"slices"
	"strconv"
	"strings"
	"time"
)

// LogSize is how many messages a Log keeps; older ones are dropped.
const LogSize = 200

// Entry is a message as the log keeps it. The same text shown again in a
// row is one entry with a count.
type Entry struct {
	// First and Last are when the text was shown first and last.
	First, Last time.Time
	Text        string
	Info        bool
	// Count is how many times in a row the text was shown.
	Count int
}

// Log keeps the latest LogSize messages of the toast, so a message that
// went away, or that the line cut, can be read again whole. The zero
// value is an empty log. Its methods run on the UI goroutine.
type Log struct {
	entries []Entry
}

// Add keeps a message shown at the given time. Blank text is not kept.
func (l *Log) Add(text string, info bool, at time.Time) {
	text = strings.TrimSpace(text)
	if text == "" {
		return
	}
	if n := len(l.entries); n > 0 && l.entries[n-1].Text == text && l.entries[n-1].Info == info {
		l.entries[n-1].Last = at
		l.entries[n-1].Count++
		return
	}
	if len(l.entries) == LogSize {
		copy(l.entries, l.entries[1:])
		l.entries = l.entries[:LogSize-1]
	}
	l.entries = append(l.entries, Entry{First: at, Last: at, Text: text, Info: info, Count: 1})
}

// Entries returns a copy of the kept messages, oldest first.
func (l *Log) Entries() []Entry {
	return slices.Clone(l.entries)
}

// Text is the log as text, newest first, one message a line: the local
// time it was last shown, then the text, whole, and for a repeat how
// often since when. An empty log is "".
func (l *Log) Text() string {
	var b strings.Builder
	for _, m := range slices.Backward(l.entries) {
		b.WriteString(m.Last.Local().Format(time.TimeOnly))
		b.WriteString("  ")
		b.WriteString(m.Text)
		if m.Count > 1 {
			b.WriteString(" (" + strconv.Itoa(m.Count) + " times since " + m.First.Local().Format(time.TimeOnly) + ")")
		}
		b.WriteByte('\n')
	}
	return b.String()
}
