package shell_test

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"sync"

	tea "charm.land/bubbletea/v2"

	"github.com/stokaro/kc/tui/shell"
)

// keys records what reaches the shell.
type keys struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (k *keys) Write(p []byte) (int, error) {
	k.mu.Lock()
	defer k.mu.Unlock()
	return k.buf.Write(p)
}

func (k *keys) Close() error { return nil }

func (k *keys) String() string {
	k.mu.Lock()
	defer k.mu.Unlock()
	return k.buf.String()
}

// This example follows the shell line under the panels. In place of a
// shell, the terminal writes keys to a buffer: a program attaches the
// other side of its own process this way, and a test sees what the shell
// would read. A program starts the user's shell with Init instead.
func ExampleTerminal_Attach() {
	term := shell.New(context.Background(), shell.Config{})
	defer func() { _ = term.Close() }()
	screen, output := io.Pipe()
	defer func() { _ = output.Close() }()
	got := &keys{}
	if _, err := term.Attach(screen, got); err != nil {
		panic(err)
	}

	for _, r := range "ls -l" {
		term.Update(tea.KeyPressMsg{Code: r, Text: string(r)})
	}
	line, known := term.Line()
	fmt.Printf("line %q, known %v, has input %v\n", line, known, term.HasInput())

	// The shell completes the line on Tab; the terminal stops following.
	term.Update(tea.KeyPressMsg{Code: tea.KeyTab})
	_, known = term.Line()
	fmt.Println("after Tab, known:", known, "has input:", term.HasInput())

	// Enter runs the line and gives the keys back to the panels.
	term.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	fmt.Println("after Enter, has input:", term.HasInput())
	fmt.Printf("the shell read %q\n", got.String())
	// Output:
	// line "ls -l", known true, has input true
	// after Tab, known: false has input: true
	// after Enter, has input: false
	// the shell read "ls -l\t\r"
}

// This example reads the last words of a command that opened an editor,
// from what RunOnTerminal recorded: the editor's screen is gone.
func ExampleOutputLines() {
	transcript := "\x1b[?1049h\x1b[H\x1b[2Jname: demo\r\n~\r\n:wq\r\x1b[?1049l" +
		"\x1b[33mWarning:\x1b[0m waiting\r\x1b[Kdemo saved\r\n\r\n"
	for _, line := range shell.OutputLines(transcript) {
		fmt.Println(line)
	}
	// Output:
	// demo saved
}
