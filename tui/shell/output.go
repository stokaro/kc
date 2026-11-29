package shell

import (
	"strings"
	"sync"

	"github.com/charmbracelet/x/ansi"
)

// altScreenExits are the sequences a full-screen program, such as an
// editor, sends to leave the alternate screen it drew in.
var altScreenExits = []string{"\x1b[?1049l", "\x1b[?1047l", "\x1b[?47l"}

// OutputLines returns the lines a program printed to a terminal after the
// last full-screen program left the alternate screen, without escape
// sequences or blank lines: what is left on the screen once the screen of
// an editor is gone. Output with no alternate screen counts whole. Use it
// on the record of RunOnTerminal to show what a command printed after its
// editor closed.
func OutputLines(transcript string) []string {
	cut := -1
	for _, seq := range altScreenExits {
		if i := strings.LastIndex(transcript, seq); i >= 0 {
			cut = max(cut, i+len(seq))
		}
	}
	if cut >= 0 {
		transcript = transcript[cut:]
	}
	text := strings.ReplaceAll(ansi.Strip(transcript), "\r\n", "\n")
	var lines []string
	for line := range strings.SplitSeq(text, "\n") {
		// A carriage return starts the line again: the last text written
		// over it is what the terminal shows.
		parts := strings.Split(line, "\r")
		line = ""
		for _, p := range parts {
			if strings.TrimSpace(p) != "" {
				line = p
			}
		}
		line = strings.TrimSpace(strings.Map(dropControl, line))
		if line != "" {
			lines = append(lines, line)
		}
	}
	return lines
}

// dropControl removes control characters other than tab.
func dropControl(r rune) rune {
	if r < 0x20 && r != '\t' || r == 0x7f {
		return -1
	}
	return r
}

// tailBuffer keeps the last bytes written to it: limit bytes, or
// tailBufferSize when limit is 0.
type tailBuffer struct {
	mu    sync.Mutex
	buf   []byte
	limit int
}

const tailBufferSize = 4096

func (b *tailBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	limit := b.limit
	if limit <= 0 {
		limit = tailBufferSize
	}
	b.buf = append(b.buf, p...)
	if over := len(b.buf) - limit; over > 0 {
		b.buf = append([]byte(nil), b.buf[over:]...)
	}
	return len(p), nil
}

func (b *tailBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return string(b.buf)
}

// reset forgets what was written.
func (b *tailBuffer) reset() {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.buf = b.buf[:0]
}
