//go:build unix

package shell

import (
	"fmt"
	"io"
	"os"
	"os/exec"
	"os/signal"
	"sync/atomic"
	"syscall"
	"time"

	uv "github.com/charmbracelet/ultraviolet"
	"github.com/creack/pty"
	"golang.org/x/term"
)

// ptyOutputGrace bounds how long RunOnTerminal reads the pty after the
// program exited. The program's output arrives in that time; a process it left
// behind may keep the pty open longer.
const ptyOutputGrace = time.Second

// ptyKeysGrace bounds the wait for the key reader to stop after it was
// canceled.
const ptyKeysGrace = 500 * time.Millisecond

// RunOnTerminal runs cmd on a pseudo-terminal it owns, as script(1) does,
// and copies everything cmd prints to stdout and to record. cmd and the
// programs it starts, such as an editor, see a terminal of the size of
// stdout; keys typed on stdin reach them as they arrive. The terminal is
// in raw mode for the run, so the pty's own line discipline handles C-c
// and sends SIGINT to cmd, not to the calling program. A Bubble Tea
// program calls it from the Run method of a tea.ExecCommand, where the
// terminal is released; it returns cmd's error once cmd ended and the
// rest of its output arrived.
func RunOnTerminal(cmd *exec.Cmd, stdin io.Reader, stdout, record io.Writer) error {
	keys, err := uv.NewCancelReader(stdin)
	if err != nil {
		return fmt.Errorf("reading keys: %w", err)
	}
	if in := terminalFile(stdin); in != nil {
		state, err := term.MakeRaw(int(in.Fd()))
		if err != nil {
			_ = keys.Close()
			return fmt.Errorf("terminal raw mode: %w", err)
		}
		defer func() { _ = term.Restore(int(in.Fd()), state) }()
	}
	size := terminalFile(stdout, stdin)
	var ws *pty.Winsize
	if size != nil {
		if got, err := pty.GetsizeFull(size); err == nil {
			ws = got
		}
	}
	ptmx, err := pty.StartWithSize(cmd, ws)
	if err != nil {
		_ = keys.Close()
		return err
	}
	defer func() { _ = ptmx.Close() }()
	stopResize := followResize(ptmx, size)
	defer stopResize()

	keysDone := make(chan struct{})
	go func() {
		defer close(keysDone)
		_, _ = io.Copy(ptmx, keys)
	}()
	out := copyPTYOutput(ptmx, io.MultiWriter(stdout, record))

	waitErr := cmd.Wait()
	out.finish(ptmx, ptyOutputGrace)
	// Bubble Tea reads stdin again once Run returns; a read left blocked
	// here would take its first key.
	keys.Cancel()
	select {
	case <-keysDone:
	case <-time.After(ptyKeysGrace):
	}
	_ = keys.Close()
	return waitErr
}

// terminalFile returns the first of rs that is a terminal file, or nil.
func terminalFile(rs ...any) *os.File {
	for _, r := range rs {
		if f, ok := r.(*os.File); ok && term.IsTerminal(int(f.Fd())) {
			return f
		}
	}
	return nil
}

// followResize gives the pty the size of src whenever the terminal is
// resized. The returned function stops it.
func followResize(ptmx, src *os.File) func() {
	if src == nil {
		return func() {}
	}
	ch := make(chan os.Signal, 1)
	signal.Notify(ch, syscall.SIGWINCH)
	done := make(chan struct{})
	go func() {
		defer close(done)
		for range ch {
			if ws, err := pty.GetsizeFull(src); err == nil {
				_ = pty.Setsize(ptmx, ws)
			}
		}
	}()
	return func() {
		signal.Stop(ch)
		close(ch)
		<-done
	}
}

// ptyOutput copies the output of a pty until the pty ends or finish
// stops it.
type ptyOutput struct {
	done    chan struct{}
	stopped atomic.Bool
}

func copyPTYOutput(ptmx io.Reader, w io.Writer) *ptyOutput {
	o := &ptyOutput{done: make(chan struct{})}
	go func() {
		defer close(o.done)
		buf := make([]byte, 32<<10)
		for {
			n, err := ptmx.Read(buf)
			if n > 0 && !o.stopped.Load() {
				_, _ = w.Write(buf[:n])
			}
			if err != nil || o.stopped.Load() {
				return
			}
		}
	}()
	return o
}

// finish waits up to grace for the rest of the output, then stops the
// copy and closes the pty. A read that closing cannot end writes nothing
// more, so nothing reaches the screen after the program takes it back.
func (o *ptyOutput) finish(ptmx io.Closer, grace time.Duration) {
	select {
	case <-o.done:
		return
	case <-time.After(grace):
	}
	o.stopped.Store(true)
	_ = ptmx.Close()
	select {
	case <-o.done:
	case <-time.After(grace):
	}
}
