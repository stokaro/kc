package ui

import (
	"bytes"
	"fmt"
	"io"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

// The shell line reports the commands the embedded shell runs (#383,
// docs/adr/0383-shell-line-command-status.md). kc owns the shell's pty, so
// it can ask the pty which process group holds the terminal: while that is
// not the shell, a command runs. The shell itself knows how a command
// ended; kc learns the exit status only from OSC 133 marks, which fish 4
// sends by itself and other shells send when their startup files load an
// integration script.

const (
	// shellRunningDelay: a command shows as running once it has run this
	// long, so a quick one does not flash on the command line.
	shellRunningDelay = 500 * time.Millisecond
	// shellEndDelay: without marks a command has ended once the shell has
	// held the terminal this long. A shell loop gives the terminal to each
	// command in turn and takes it back in between for a moment.
	shellEndDelay = 200 * time.Millisecond
	// shellMarkTimeout: a shell that sends D marks still has not sent one
	// this long after it took the terminal back; kc ends the command
	// without a status.
	shellMarkTimeout = 2 * time.Second
	// shellEnterWindow: a command that starts this soon after Enter on the
	// shell line is the text typed there.
	shellEnterWindow = 5 * time.Second
	// shellPollBusy and shellPollIdle are how often kc asks the pty for its
	// foreground process group: while a command runs or for
	// shellPollAfterEnter after Enter, and otherwise.
	shellPollBusy       = 100 * time.Millisecond
	shellPollIdle       = 500 * time.Millisecond
	shellPollAfterEnter = 2 * time.Second
	// shellOutputLimit is how much of a command's output kc keeps for its
	// last line.
	shellOutputLimit = 8 << 10
)

// shellDone is the end of a command.
type shellDone struct {
	// seq counts the commands that ended; 0 means none yet.
	seq        int
	command    string
	status     int
	haveStatus bool // an OSC 133 D mark said status
	lastLine   string
}

// shellJobView is what the shell line shows about commands.
type shellJobView struct {
	// running: a command has run for shellRunningDelay and still does.
	running bool
	command string
	done    shellDone
}

// shellJobMsg reports a change of the commands of shell gen.
type shellJobMsg struct {
	gen  int
	view shellJobView
}

// shellJob is a command that runs.
type shellJob struct {
	// pgrp is the foreground process group, 0 while none was seen (a
	// builtin that an OSC 133 C mark started).
	pgrp    int
	command string
	looked  bool // kc asked the system for the command line of pgrp
	start   time.Time
	sawC    bool // an OSC 133 C mark started it: its output follows the mark
	shown   bool
	out     tailBuffer
	typed   string // the line typed on the shell line, when kc knew it
	// untilD is all the shell printed since Enter after the echo of the
	// typed line, for a shell that sends D marks; nil for others, and for
	// a command that started without Enter.
	untilD *tailBuffer
}

// shellWatch follows the commands of one shell. The pty reader calls
// output, the poller goroutine calls poll, and the update loop calls
// enter and receives shellJobMsg from wait.
type shellWatch struct {
	gen int
	// fg returns the foreground process group of the pty, or -1.
	fg func() int
	// commandOf returns the command line of process pid, or "".
	commandOf func(pid int) string
	now       func() time.Time

	notify   chan struct{}
	wake     chan struct{}
	stopc    chan struct{}
	stopOnce sync.Once

	mu    sync.Mutex
	pid   int // the shell; 0 until it started
	marks oscMarks
	// sawD: the shell sends OSC 133 D marks, so a D ends each command.
	sawD bool
	// entered: Enter ran a line on the shell; enteredText is the line
	// when kc knew it. enterOut is what followed after the echo, for a
	// shell that sends D but not C marks; inEcho is true until the echo
	// ended.
	entered     bool
	enteredText string
	enteredAt   time.Time
	enterOut    tailBuffer
	inEcho      bool
	job         *shellJob
	// shellSince is when the shell took the terminal back from the job.
	shellSince time.Time
	done       shellDone
}

func newShellWatch(gen int, fg func() int, commandOf func(int) string) *shellWatch {
	return &shellWatch{
		gen:       gen,
		fg:        fg,
		commandOf: commandOf,
		now:       time.Now,
		notify:    make(chan struct{}, 1),
		wake:      make(chan struct{}, 1),
		stopc:     make(chan struct{}),
		enterOut:  tailBuffer{limit: shellOutputLimit},
	}
}

// start records the shell's process and starts the poller. The poller
// ends with stop.
func (w *shellWatch) start(pid int) {
	w.mu.Lock()
	w.pid = pid
	w.mu.Unlock()
	go w.pollLoop()
}

// stop ends the poller and the wait for changes.
func (w *shellWatch) stop() { w.stopOnce.Do(func() { close(w.stopc) }) }

func (w *shellWatch) pollLoop() {
	timer := time.NewTimer(shellPollBusy)
	defer timer.Stop()
	for {
		select {
		case <-w.stopc:
			return
		case <-timer.C:
		case <-w.wake:
			if !timer.Stop() {
				select {
				case <-timer.C:
				default:
				}
			}
		}
		w.poll()
		timer.Reset(w.pollInterval())
	}
}

func (w *shellWatch) pollInterval() time.Duration {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.job != nil || w.entered && w.now().Sub(w.enteredAt) < shellPollAfterEnter {
		return shellPollBusy
	}
	return shellPollIdle
}

// wait returns the next change of the view, or nil when the shell ended.
func (w *shellWatch) wait() tea.Cmd {
	return func() tea.Msg {
		select {
		case <-w.notify:
		case <-w.stopc:
			return nil
		}
		return shellJobMsg{gen: w.gen, view: w.view()}
	}
}

func (w *shellWatch) changed() {
	select {
	case w.notify <- struct{}{}:
	default:
	}
}

func (w *shellWatch) view() shellJobView {
	w.mu.Lock()
	defer w.mu.Unlock()
	v := shellJobView{done: w.done}
	if w.job != nil && w.job.shown {
		v.running = true
		v.command = w.job.command
	}
	return v
}

// enter records Enter on the shell line. text is the line when kc
// knows it. Enter while a command runs goes to that command.
func (w *shellWatch) enter(text string) {
	w.mu.Lock()
	if w.job == nil {
		w.entered = true
		w.enteredText = strings.TrimSpace(text)
		w.enteredAt = w.now()
		w.enterOut.reset()
		w.inEcho = true
	}
	w.mu.Unlock()
	select {
	case w.wake <- struct{}{}:
	default:
	}
}

// poll asks the pty which process group holds the terminal.
func (w *shellWatch) poll() {
	g := w.fg()
	w.mu.Lock()
	notify := w.foreground(g)
	if w.job != nil && !w.job.shown && w.now().Sub(w.job.start) >= shellRunningDelay {
		w.job.shown = true
		notify = true
	}
	lookup := 0
	if j := w.job; j != nil && j.command == "" && j.pgrp > 0 && !j.looked {
		j.looked = true
		lookup = j.pgrp
	}
	w.mu.Unlock()
	if lookup > 0 && w.commandOf != nil {
		if command := w.commandOf(lookup); command != "" {
			w.mu.Lock()
			if w.job != nil && w.job.pgrp == lookup && w.job.command == "" {
				w.job.command = command
				notify = notify || w.job.shown
			}
			w.mu.Unlock()
		}
	}
	if notify {
		w.changed()
	}
}

// foreground applies the foreground process group g; it reports whether
// the view changed. w.mu is held.
func (w *shellWatch) foreground(g int) bool {
	if w.pid == 0 || g <= 0 {
		return false
	}
	now := w.now()
	if g != w.pid {
		w.shellSince = time.Time{}
		if w.job == nil {
			w.startJob(g)
		} else if w.job.pgrp != g {
			// The next command of a loop or a list, or the job of a
			// C mark: the same command line goes on.
			w.job.pgrp = g
		}
		return false
	}
	if w.job == nil {
		return false
	}
	if w.shellSince.IsZero() {
		w.shellSince = now
		return false
	}
	held := now.Sub(w.shellSince)
	switch {
	case !w.sawD && !w.job.sawC && held >= shellEndDelay:
		w.endJob(0, false, false)
		return true
	case w.job.pgrp > 0 && held >= shellMarkTimeout:
		// The shell sent D marks before but not for this command.
		w.endJob(0, false, false)
		return true
	}
	return false
}

// startJob starts a command whose process group is pgrp (0 for a C mark).
// w.mu is held.
func (w *shellWatch) startJob(pgrp int) {
	j := &shellJob{pgrp: pgrp, start: w.now(), out: tailBuffer{limit: shellOutputLimit}}
	if w.entered && j.start.Sub(w.enteredAt) < shellEnterWindow {
		j.command = w.enteredText
		j.typed = w.enteredText
	}
	if w.sawD && w.entered {
		j.untilD = &tailBuffer{limit: shellOutputLimit}
		_, _ = j.untilD.Write([]byte(w.enterOut.String()))
	}
	w.entered = false
	w.shellSince = time.Time{}
	w.job = j
}

// endJob ends the command that runs; byMark is true for a D mark. w.mu is
// held.
func (w *shellWatch) endJob(status int, haveStatus, byMark bool) {
	j := w.job
	w.job = nil
	w.shellSince = time.Time{}
	out := skipTypedEcho(j.out.String(), j.typed)
	if byMark && !j.sawC && j.untilD != nil {
		out = trimPromptSP(j.untilD.String())
	}
	w.done = shellDone{
		seq:        w.done.seq + 1,
		command:    j.command,
		status:     status,
		haveStatus: haveStatus,
		lastLine:   lastOutputLine(out),
	}
}

// skipTypedEcho drops the terminal's echo of the typed line from the start
// of a command's output. The echo is written before the command starts,
// but kc may read it only after the command took the terminal, and then
// it was kept as output. The first line counts as the echo when it ends
// with the whole typed line; a line editor may redraw the prompt in front
// of it.
func skipTypedEcho(out, typed string) string {
	if typed == "" {
		return out
	}
	first, rest, ok := strings.Cut(out, "\n")
	if ok && strings.HasSuffix(strings.TrimSpace(ansi.Strip(first)), typed) {
		return rest
	}
	return out
}

// pastEcho returns p without the echo of the typed line. kc records Enter
// before the shell reads it, so all the shell prints after Enter up to its
// first newline is the echo: the part of the typed line kc had not read
// yet, and the newline. Unlike skipTypedEcho, this also drops an echo
// that kc read in parts. w.mu is held.
func (w *shellWatch) pastEcho(p []byte) []byte {
	if !w.inEcho {
		return p
	}
	_, rest, ok := bytes.Cut(p, []byte{'\n'})
	if !ok {
		return nil
	}
	w.inEcho = false
	return rest
}

// trimPromptSP drops a last line that ends with a carriage return instead
// of a newline, escape sequences aside. Between a command and the D mark
// of its precmd hook, zsh prints its PROMPT_SP mark: `%`, spaces and
// carriage returns that leave the line blank, which are no output of the
// command. Output that ends that way without a newline is lost with it.
func trimPromptSP(out string) string {
	i := strings.LastIndexByte(out, '\n') + 1
	if strings.HasSuffix(ansi.Strip(out[i:]), "\r") {
		return out[:i]
	}
	return out
}

// output takes what the shell printed, before the emulator draws it: the
// output of a command and the OSC 133 marks.
func (w *shellWatch) output(p []byte) {
	g := w.fg()
	w.mu.Lock()
	defer w.mu.Unlock()
	notify := w.foreground(g)
	held := g > 0 && w.pid > 0 && g != w.pid
	from := 0
	w.marks.scan(p, func(end int, mark string) {
		w.capture(p[from:end], held)
		from = end
		if w.mark(mark) {
			notify = true
		}
	})
	w.capture(p[from:], held)
	if notify {
		w.changed()
	}
}

// capture keeps output of the command that runs: what follows its C mark,
// or what was read while its process group held the terminal (the shell
// prints its prompt only after it took the terminal back). For a shell
// that sends D marks it also keeps all that follows Enter, which is the
// command's output when a D mark ends it: kc may read the last line only
// after the shell took the terminal back. Without a command, it keeps what
// follows Enter for such a shell. w.mu is held.
func (w *shellWatch) capture(p []byte, held bool) {
	if len(p) == 0 {
		return
	}
	switch {
	case w.job != nil:
		if w.job.sawC || held {
			_, _ = w.job.out.Write(p)
		}
		if w.job.untilD != nil {
			_, _ = w.job.untilD.Write(w.pastEcho(p))
		}
	case w.entered && w.sawD:
		_, _ = w.enterOut.Write(w.pastEcho(p))
	}
}

// mark applies an OSC 133 mark; it reports whether the view changed.
// w.mu is held.
func (w *shellWatch) mark(body string) bool {
	kind, params, _ := strings.Cut(body, ";")
	switch kind {
	case "C":
		if w.job == nil {
			w.startJob(0)
		}
		w.job.sawC = true
		w.job.out.reset()
		if command := markCommand(params); command != "" {
			w.job.command = command
		}
		return w.job.shown
	case "D":
		w.sawD = true
		status, haveStatus := markStatus(params)
		switch {
		case w.job != nil:
			w.endJob(status, haveStatus, true)
			return true
		case w.entered:
			// A shell that sends D but not C marks ran a builtin.
			w.entered = false
			w.done = shellDone{
				seq:        w.done.seq + 1,
				command:    w.enteredText,
				status:     status,
				haveStatus: haveStatus,
				lastLine:   lastOutputLine(trimPromptSP(w.enterOut.String())),
			}
			return true
		}
	}
	return false
}

// markCommand is the command line a C mark carries: fish sends
// cmdline_url=<percent-encoded>, others cmdline=<text>.
func markCommand(params string) string {
	for p := range strings.SplitSeq(params, ";") {
		if v, ok := strings.CutPrefix(p, "cmdline_url="); ok {
			if s, err := url.PathUnescape(v); err == nil {
				return strings.TrimSpace(s)
			}
			return strings.TrimSpace(v)
		}
		if v, ok := strings.CutPrefix(p, "cmdline="); ok {
			return strings.TrimSpace(v)
		}
	}
	return ""
}

// markStatus is the exit status a D mark carries in its first parameter.
func markStatus(params string) (int, bool) {
	first, _, _ := strings.Cut(params, ";")
	n, err := strconv.Atoi(strings.TrimSpace(first))
	if err != nil {
		return 0, false
	}
	return n, true
}

// clipCommandLine trims a command line read from the system and cuts it
// to 200 characters.
func clipCommandLine(s string) string {
	s = strings.TrimSpace(s)
	if r := []rune(s); len(r) > 200 {
		s = string(r[:200])
	}
	return s
}

// lastOutputLine is the last line a command printed that is not blank,
// without escape sequences. Output of a full-screen program counts from
// where it left the alternate screen. The terminal's echo of C-c or C-\
// that stopped the command is not output.
func lastOutputLine(out string) string {
	for _, line := range slices.Backward(editOutputLines(out)) {
		for _, echo := range []string{"^C", `^\`} {
			line = strings.TrimSpace(strings.TrimSuffix(line, echo))
		}
		if line != "" {
			return line
		}
	}
	return ""
}

// oscMarks finds OSC 133 marks in a byte stream that may split them
// across reads.
type oscMarks struct {
	state int
	body  []byte
	long  bool // the sequence outgrew oscMaxBody; it is skipped
}

const (
	oscNormal = iota
	oscEsc
	oscBody
	oscBodyEsc
)

// oscMaxBody bounds an OSC sequence kc reads. OSC 52 and OSC 8 can be
// long; they are not marks.
const oscMaxBody = 1024

// scan calls fn for each complete OSC 133 mark in p, with the index just
// after the mark and its body after "133;".
func (s *oscMarks) scan(p []byte, fn func(end int, body string)) {
	for i, b := range p {
		switch s.state {
		case oscNormal:
			if b == 0x1b {
				s.state = oscEsc
			}
		case oscEsc:
			switch b {
			case ']':
				s.state, s.body, s.long = oscBody, s.body[:0], false
			case 0x1b:
			default:
				s.state = oscNormal
			}
		case oscBody:
			switch b {
			case 0x07:
				s.finish(i+1, fn)
			case 0x1b:
				s.state = oscBodyEsc
			default:
				if len(s.body) < oscMaxBody {
					s.body = append(s.body, b)
				} else {
					s.long = true
				}
			}
		case oscBodyEsc:
			switch b {
			case '\\':
				s.finish(i+1, fn)
			case ']':
				// ESC ] ends the sequence without ST and starts another.
				s.state, s.body, s.long = oscBody, s.body[:0], false
			default:
				s.state = oscNormal
			}
		}
	}
}

func (s *oscMarks) finish(end int, fn func(int, string)) {
	s.state = oscNormal
	if s.long {
		return
	}
	if body, ok := strings.CutPrefix(string(s.body), "133;"); ok {
		fn(end, body)
	}
}

// shellReader passes the pty's output to the emulator and shows it to the
// watch first.
type shellReader struct {
	r     io.Reader
	watch *shellWatch
}

func (s shellReader) Read(p []byte) (int, error) {
	n, err := s.r.Read(p)
	if n > 0 {
		s.watch.output(p[:n])
	}
	return n, err
}

// shellDoneText is the notice for a command that ended, cut to width:
// "exit 1 · error: … · C-o shows all", or "done · …" without a status.
// failed is true for a status other than 0.
func shellDoneText(d shellDone, width int) (text string, failed bool) {
	head := "done"
	if d.haveStatus {
		head = fmt.Sprintf("exit %d", d.status)
		failed = d.status != 0
	}
	const sep, tail = " · ", "C-o shows all"
	if d.lastLine == "" {
		return head + sep + tail, failed
	}
	room := width - ansi.StringWidth(head+sep+sep+tail) - 1
	line := d.lastLine
	if room < 8 {
		return head + sep + tail, failed
	}
	if ansi.StringWidth(line) > room {
		line = ansi.Truncate(line, room, "…")
	}
	return head + sep + line + sep + tail, failed
}
