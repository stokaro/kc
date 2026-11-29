package keys

import (
	"time"

	tea "charm.land/bubbletea/v2"
)

// Prefix is a prefix key that waits for the key after it.
type Prefix int

const (
	// NoPrefix means that no prefix waits.
	NoPrefix Prefix = iota
	// Esc is mc's Esc prefix: the key after Esc counts as its Meta form,
	// and a digit as the function key (see DigitFunctionKey). It ends
	// with the next key or when the Esc timeout passes, so that a lone
	// Esc can still close a viewer or step back.
	Esc
	// CtrlX is the prefix of mc's two-key sequences, such as "C-x d". It
	// waits for the next key without a timeout.
	CtrlX
)

// Marker is what a key bar shows while p waits, as Emacs echoes a
// prefix: "Esc-", "C-x-", or "" for NoPrefix. Without it, a forgotten
// prefix would take the next key unseen.
func (p Prefix) Marker() string {
	switch p {
	case Esc:
		return "Esc-"
	case CtrlX:
		return "C-x-"
	}
	return ""
}

// Prefixes holds the prefix that waits for its key, for one owner of the
// keys, such as the screen with the panels. At most one prefix waits: the
// key after a prefix ends it, also when that key starts a prefix again.
// The zero value has no prefix waiting.
//
// Each Esc has a number. The message that ends it on its timeout carries
// that number and the Prefixes that armed it, so the timeout of an
// earlier Esc, or of another Prefixes, leaves a newer prefix alone. A
// Prefixes must therefore not be copied once it is in use; keep it in a
// model that is used by pointer.
//
// The methods run on the UI goroutine, from the program's Update.
type Prefixes struct {
	pending Prefix
	seq     uint64
}

// EscTimeoutMsg ends the Esc prefix that armed it when no key came within
// the timeout. The program hands it to Prefixes.Expire.
type EscTimeoutMsg struct {
	owner *Prefixes
	seq   uint64
}

// Background makes the Esc prefix end behind a dialog too
// (app.Background), so that it cannot take the first key after the
// dialog closes.
func (EscTimeoutMsg) Background() {}

// ArmEsc starts the Esc prefix and returns the command that ends it after
// timeout, unless a key ends it first.
func (p *Prefixes) ArmEsc(timeout time.Duration) tea.Cmd {
	p.pending = Esc
	p.seq++
	msg := EscTimeoutMsg{owner: p, seq: p.seq}
	return tea.Tick(timeout, func(time.Time) tea.Msg { return msg })
}

// ArmCtrlX starts the C-x prefix.
func (p *Prefixes) ArmCtrlX() {
	p.pending = CtrlX
}

// Pending returns the prefix that waits.
func (p *Prefixes) Pending() Prefix {
	return p.pending
}

// Next ends the pending prefix for the key that follows it, and returns
// that prefix. Every key ends a prefix, also a key the program does
// nothing with after the prefix: otherwise Esc, then a key handled first
// (Tab), then x would read x as M-x.
func (p *Prefixes) Next() Prefix {
	prefix := p.pending
	p.pending = NoPrefix
	return prefix
}

// DropEsc ends a pending Esc prefix without a key, as a click or a change
// of screen does. A pending C-x stays.
func (p *Prefixes) DropEsc() {
	if p.pending == Esc {
		p.pending = NoPrefix
	}
}

// Expire ends the Esc prefix that msg was armed for, and reports whether
// it still waited. The timeout of an earlier Esc, or of an Esc of another
// Prefixes, changes nothing.
func (p *Prefixes) Expire(msg EscTimeoutMsg) bool {
	if p.pending != Esc || msg.owner != p || msg.seq != p.seq {
		return false
	}
	p.pending = NoPrefix
	return true
}

// EscTimeout returns the message that the timer of the pending Esc
// delivers, and false when no Esc waits. A program that keeps its own
// clock, or a test, sends it itself.
func (p *Prefixes) EscTimeout() (EscTimeoutMsg, bool) {
	if p.pending != Esc {
		return EscTimeoutMsg{}, false
	}
	return EscTimeoutMsg{owner: p, seq: p.seq}, true
}

// Marker returns the marker of the pending prefix (see Prefix.Marker), for
// Bar.Prefix.
func (p *Prefixes) Marker() string {
	return p.pending.Marker()
}
