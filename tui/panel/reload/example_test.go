package reload_test

import (
	"fmt"

	"github.com/stokaro/kc/tui/panel/reload"
)

// fetchFile stands in for a slow read, such as a file over the network. It
// runs in a tea.Cmd, off the update loop.
func fetchFile(name string) reload.Fetch {
	return func(known string) reload.Result {
		return reload.Result{Value: "contents of " + name, Version: "v1"}
	}
}

// This example loads the target a widget shows. A program returns the
// command of Show from its Update, and Bubble Tea runs it; here the
// example runs it in place and hands the message back as Bubble Tea would.
func ExampleLoader() {
	var l reload.Loader
	l.SetActive(true)

	cmd := l.Show("notes.txt", fetchFile("notes.txt"))
	fmt.Println("loading:", l.Loading())

	res, apply, _, handled := l.Update(cmd())
	fmt.Printf("handled: %v, apply: %v, value: %v\n", handled, apply, res.Value)
	fmt.Println("loading:", l.Loading())
	// Output:
	// loading: true
	// handled: true, apply: true, value: contents of notes.txt
	// loading: false
}

// This example moves to another target while a load runs. The loader
// starts the second load when the first one ends and drops the first
// result, which is for a target the widget no longer shows.
func ExampleLoader_Show() {
	var l reload.Loader
	l.SetActive(true)

	first := l.Show("a.txt", fetchFile("a.txt"))
	second := l.Show("b.txt", fetchFile("b.txt"))
	fmt.Println("second load waits:", second == nil)

	_, apply, next, _ := l.Update(first())
	fmt.Println("first result applied:", apply)

	res, apply, _, _ := l.Update(next())
	fmt.Printf("apply: %v, value: %v\n", apply, res.Value)
	// Output:
	// second load waits: true
	// first result applied: false
	// apply: true, value: contents of b.txt
}
