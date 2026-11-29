package toast_test

import (
	"fmt"
	"testing"
	"time"

	"github.com/stokaro/kc/tui/toast"
)

func TestLogText(t *testing.T) {
	t.Parallel()
	at := func(s int) time.Time { return time.Date(2026, 11, 28, 14, 0, s, 0, time.Local) }
	tests := []struct {
		name string
		add  func(l *toast.Log)
		want string
	}{
		{name: "empty", add: func(*toast.Log) {}, want: ""},
		{
			name: "newest first",
			add: func(l *toast.Log) {
				l.Add("first", false, at(1))
				l.Add("second", true, at(2))
			},
			want: "14:00:02  second\n14:00:01  first\n",
		},
		{
			name: "a repeat in a row is counted",
			add: func(l *toast.Log) {
				l.Add("Could not read pods", false, at(1))
				l.Add("Could not read pods", false, at(31))
				l.Add("Could not read pods", false, at(59))
			},
			want: "14:00:59  Could not read pods (3 times since 14:00:01)\n",
		},
		{
			name: "a repeat after another message is not",
			add: func(l *toast.Log) {
				l.Add("a", false, at(1))
				l.Add("b", false, at(2))
				l.Add("a", false, at(3))
			},
			want: "14:00:03  a\n14:00:02  b\n14:00:01  a\n",
		},
		{
			name: "the same text as an error and as a confirmation is two entries",
			add: func(l *toast.Log) {
				l.Add("a", false, at(1))
				l.Add("a", true, at(2))
			},
			want: "14:00:02  a\n14:00:01  a\n",
		},
		{name: "blank text is not kept", add: func(l *toast.Log) { l.Add("  ", false, at(1)) }, want: ""},
		{name: "text is trimmed", add: func(l *toast.Log) { l.Add(" a\n", false, at(1)) }, want: "14:00:01  a\n"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			var l toast.Log
			tt.add(&l)
			if got := l.Text(); got != tt.want {
				t.Errorf("Text =\n%s\nwant\n%s", got, tt.want)
			}
		})
	}
}

// The log keeps the newest LogSize messages.
func TestLogDropsTheOldest(t *testing.T) {
	t.Parallel()
	var l toast.Log
	for i := range toast.LogSize + 5 {
		l.Add(fmt.Sprintf("message %d", i), false, time.Now())
	}
	got := l.Entries()
	if len(got) != toast.LogSize {
		t.Fatalf("kept %d messages, want %d", len(got), toast.LogSize)
	}
	if got, want := got[0].Text, "message 5"; got != want {
		t.Errorf("oldest kept = %q, want %q", got, want)
	}
	if got, want := got[toast.LogSize-1].Text, fmt.Sprintf("message %d", toast.LogSize+4); got != want {
		t.Errorf("newest kept = %q, want %q", got, want)
	}
}

// Entries returns a copy: changing it leaves the log alone.
func TestLogEntriesIsACopy(t *testing.T) {
	t.Parallel()
	var l toast.Log
	l.Add("a", false, time.Now())
	l.Entries()[0].Text = "changed"
	if got := l.Entries()[0].Text; got != "a" {
		t.Errorf("the log has %q after a change to its copy", got)
	}
}
