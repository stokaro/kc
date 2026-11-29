package toast_test

import (
	"fmt"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/stokaro/kc/tui/toast"
)

// This example shows an error that is wider than a 30-column line and
// then a confirmation, prints both lines without their colors, and lists
// the message log. In a Bubble Tea program, Update hands ShowMsg and
// TickMsg to the Toast, and View draws t.View(width) in place of the line
// the toast covers.
func ExampleToast() {
	var t toast.Toast
	t.Update(toast.ShowMsg{Text: "Cannot reach the cluster: connection refused", TTL: 5 * time.Second})
	fmt.Printf("|%s|\n", ansi.Strip(t.View(30)))
	t.Update(toast.ShowMsg{Text: "Saved", TTL: time.Second, Info: true})
	fmt.Printf("|%s|\n", ansi.Strip(t.View(30)))
	for _, e := range t.Log().Entries() {
		fmt.Println(e.Info, e.Text)
	}
	// Output:
	// |Cannot reach the cluster: con…|
	// |Saved                         |
	// false Cannot reach the cluster: connection refused
	// true Saved
}

// This example runs work through the busy marker and hands the marker its
// messages by hand, as a program's Update would: the marker shows when the
// delay is over, and the end of the work hides it and returns the work's
// result as a BusyResultMsg.
func ExampleBusy() {
	var b toast.Busy
	cmd := b.Run("Copy", 0, func() tea.Msg { return "copied" })
	batch := cmd().(tea.BatchMsg)
	show, done := batch[0](), batch[1]()

	b.Update(show)
	for line := range strings.SplitSeq(ansi.Strip(b.View()), "\n") {
		fmt.Printf("|%s|\n", line)
	}
	result, _ := b.Update(done)
	fmt.Println("shown:", b.Active())
	fmt.Println("result:", result().(toast.BusyResultMsg).Msg)
	// Output:
	// | \/ |
	// | /\ |
	// shown: false
	// result: copied
}
