//go:build unix

package main

import (
	"bufio"
	"bytes"
	"context"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

const (
	cols = 80
	rows = 24
)

// TestHeadless builds the program and the headless terminal of
// cmd/bubbleheadless, runs the program in a temporary tree with an empty
// home and /bin/sh as the shell, and walks through its keys: both panels
// and the function key bar, F9, F7, F3, C-o and back, F8 and F10.
func TestHeadless(t *testing.T) {
	if testing.Short() {
		t.Skip("builds two programs and runs them in a terminal")
	}
	goTool, err := exec.LookPath("go")
	if err != nil {
		t.Skip("no go command to build the programs with")
	}
	ctx, cancel := context.WithTimeout(t.Context(), 2*time.Minute)
	defer cancel()
	bin := t.TempDir()
	files := build(ctx, t, goTool, ".", filepath.Join(bin, "files"))
	driver := build(ctx, t, goTool, "../../cmd/bubbleheadless", filepath.Join(bin, "bubbleheadless"))

	tree, home := t.TempDir(), t.TempDir()
	if err := os.Mkdir(filepath.Join(tree, "src"), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(tree, "notes.txt"), []byte("first line\nsecond line\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	s := start(ctx, t, driver, files, tree, home)

	twice := func(name string) func(string) bool {
		return func(screen string) bool {
			for line := range strings.SplitSeq(screen, "\n") {
				if strings.Count(line, name) == 2 {
					return true
				}
			}
			return false
		}
	}
	// The program may draw the panels before the key bar: wait for both.
	keyBar := func(screen string) bool {
		for _, label := range []string{"View", "Mkdir", "Delete", "PullDn", "Quit"} {
			if !strings.Contains(lastRow(screen), label) {
				return false
			}
		}
		return true
	}
	screen := s.until("both panels and the function key bar", func(screen string) bool {
		return twice("notes.txt")(screen) && keyBar(screen)
	})
	if !twice("/src")(screen) || !twice("/..")(screen) {
		t.Fatalf("the panels do not list the tree:\n%s", screen)
	}

	s.send("key f9")
	s.until("the menu bar", func(screen string) bool {
		top := firstRow(screen)
		return strings.Contains(top, "Left") && strings.Contains(top, "File") && strings.Contains(top, "Right")
	})
	s.send("key right")
	s.send("key down")
	s.until("the File menu", func(screen string) bool {
		return strings.Contains(screen, "Mkdir") && strings.Contains(screen, "F7")
	})
	s.send("key esc")
	s.until("the menu bar closed", func(screen string) bool { return !strings.Contains(firstRow(screen), "File") })

	s.send("key f7")
	s.until("the mkdir dialog", contains("Enter directory name"))
	s.send("text made")
	s.send("enter")
	s.until("the new directory in both panels", twice("/made"))
	if info, err := os.Stat(filepath.Join(tree, "made")); err != nil || !info.IsDir() {
		t.Fatalf("F7 made no directory: %v", err)
	}

	s.send("key end")
	s.send("key f3")
	s.until("the viewer", func(screen string) bool {
		return strings.Contains(screen, "first line") && strings.Contains(screen, "second line")
	})
	s.send("key q")
	s.until("the panels after the viewer", func(screen string) bool {
		return twice("notes.txt")(screen) && !strings.Contains(screen, "first line")
	})

	s.send("key ctrl+o")
	s.until("the full-screen shell", func(screen string) bool {
		return strings.Contains(lastRow(screen), "Return to panels") && !strings.Contains(screen, "notes.txt")
	})
	s.send("text echo shell-says-$((6*7))")
	s.send("enter")
	s.until("the shell's output", contains("shell-says-42"))
	s.send("key ctrl+o")
	s.until("the panels after the shell", twice("notes.txt"))

	s.send("key f8")
	s.until("the delete question", func(screen string) bool {
		return strings.Contains(screen, "Delete notes.txt?") && strings.Contains(screen, "Yes") && strings.Contains(screen, "No")
	})
	s.send("key tab")
	s.send("enter")
	s.until("the file deleted", func(screen string) bool {
		return !strings.Contains(screen, "notes.txt") && twice("/made")(screen)
	})
	if _, err := os.Stat(filepath.Join(tree, "notes.txt")); !os.IsNotExist(err) {
		t.Fatalf("F8 left the file: %v", err)
	}

	s.quit()
}

// build builds the package in dir into out.
func build(ctx context.Context, t *testing.T, goTool, dir, out string) string {
	t.Helper()
	cmd := exec.CommandContext(ctx, goTool, "build", "-o", out, dir) // #nosec G204 -- fixed arguments of this test.
	if output, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("go build %s: %v\n%s", dir, err, output)
	}
	return out
}

func contains(text string) func(string) bool {
	return func(screen string) bool { return strings.Contains(screen, text) }
}

func firstRow(screen string) string {
	row, _, _ := strings.Cut(screen, "\n")
	return row
}

func lastRow(screen string) string {
	return screen[strings.LastIndex(screen, "\n")+1:]
}

// session is the headless terminal with the program in it.
type session struct {
	t   *testing.T
	ctx context.Context
	in  io.WriteCloser
	out *bufio.Reader
	cmd *exec.Cmd
}

// start runs files in the driver at cols x rows, in tree, with home as its
// home directory and /bin/sh as its shell.
func start(ctx context.Context, t *testing.T, driver, files, tree, home string) *session {
	t.Helper()
	cmd := exec.CommandContext(ctx, driver, "-cols", fmt.Sprint(cols), "-rows", fmt.Sprint(rows), "--", files) // #nosec G204 -- the test built both programs.
	cmd.Dir = tree
	cmd.Env = []string{
		"PATH=" + os.Getenv("PATH"), "HOME=" + home, "SHELL=/bin/sh",
		"XDG_CONFIG_HOME=" + home, "XDG_CACHE_HOME=" + home, "ENV=",
	}
	stderr := &bytes.Buffer{}
	cmd.Stderr = stderr
	in, err := cmd.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	out, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	s := &session{t: t, ctx: ctx, in: in, out: bufio.NewReader(out), cmd: cmd}
	t.Cleanup(func() {
		_ = in.Close() // The driver may have closed its input already.
		_ = cmd.Wait() // The context ends a driver that is stuck.
		if t.Failed() {
			t.Logf("driver stderr: %s", stderr.String())
		}
	})
	for range 3 { // The driver's welcome: ready, the command and its commands.
		s.line()
	}
	return s
}

func (s *session) send(command string) {
	s.t.Helper()
	if _, err := fmt.Fprintln(s.in, command); err != nil {
		s.t.Fatalf("send %q: %v", command, err)
	}
}

// line reads a line of the driver's output without its prompts.
func (s *session) line() string {
	s.t.Helper()
	line, err := s.out.ReadString('\n')
	if err != nil {
		s.t.Fatalf("read the driver's output: %v (%q)", err, line)
	}
	for strings.HasPrefix(line, "> ") {
		line = strings.TrimPrefix(line, "> ")
	}
	return strings.TrimSuffix(line, "\n")
}

// until reads the screen until it matches and returns it.
func (s *session) until(what string, matches func(string) bool) string {
	s.t.Helper()
	tick := time.NewTicker(50 * time.Millisecond)
	defer tick.Stop()
	for {
		s.send("screen plain")
		lines := make([]string, rows)
		for i := range lines {
			lines[i] = s.line()
		}
		screen := strings.Join(lines, "\n")
		if matches(screen) {
			return screen
		}
		select {
		case <-s.ctx.Done():
			s.t.Fatalf("waiting for %s: %v\nlast screen:\n%s", what, s.ctx.Err(), screen)
		case <-tick.C:
		}
	}
}

// quit presses F10 and waits for the program to exit.
func (s *session) quit() {
	s.t.Helper()
	s.send("key f10")
	s.send("wait")
	if got := s.line(); got != "waiting for process to exit..." {
		s.t.Fatalf("wait: %q", got)
	}
	if got := s.line(); got != "process exited" {
		s.t.Fatalf("F10 did not end the program: %q", got)
	}
	s.send("exit")
}
