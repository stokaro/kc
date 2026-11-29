package keys_test

import (
	"testing"
	"time"

	"github.com/stokaro/kc/tui/keys"
)

func TestPrefixMarkers(t *testing.T) {
	t.Parallel()
	for p, want := range map[keys.Prefix]string{keys.NoPrefix: "", keys.Esc: "Esc-", keys.CtrlX: "C-x-"} {
		if got := p.Marker(); got != want {
			t.Errorf("Prefix(%d).Marker() = %q, want %q", p, got, want)
		}
	}
}

// The key after a prefix ends it, whatever the prefix was.
func TestNextEndsThePrefix(t *testing.T) {
	t.Parallel()
	var p keys.Prefixes
	if got := p.Next(); got != keys.NoPrefix {
		t.Fatalf("a new Prefixes has %d waiting", got)
	}
	p.ArmCtrlX()
	if p.Pending() != keys.CtrlX || p.Marker() != "C-x-" {
		t.Fatalf("after C-x: pending %d, marker %q", p.Pending(), p.Marker())
	}
	if got := p.Next(); got != keys.CtrlX {
		t.Fatalf("Next after C-x = %d", got)
	}
	if p.Pending() != keys.NoPrefix || p.Marker() != "" {
		t.Fatalf("after the key: pending %d, marker %q", p.Pending(), p.Marker())
	}
	p.ArmEsc(time.Second)
	if p.Pending() != keys.Esc || p.Marker() != "Esc-" {
		t.Fatalf("after Esc: pending %d, marker %q", p.Pending(), p.Marker())
	}
	timeout := escTimeout(t, &p, true)
	if got := p.Next(); got != keys.Esc {
		t.Fatalf("Next after Esc = %d", got)
	}
	// The timeout of an Esc that a key ended changes nothing, also when
	// that key started C-x.
	p.ArmCtrlX()
	if p.Expire(timeout) || p.Pending() != keys.CtrlX {
		t.Fatal("the timeout of an ended Esc ended C-x")
	}
}

// Only the timeout of the Esc that waits ends it: after Esc, a key and
// Esc again, the first timeout comes during the second Esc.
func TestEscTimeoutEndsOnlyItsOwnEsc(t *testing.T) {
	t.Parallel()
	var p keys.Prefixes
	p.ArmEsc(time.Second)
	first := escTimeout(t, &p, true)
	p.Next()
	p.ArmEsc(time.Second)
	second := escTimeout(t, &p, true)
	if p.Expire(first) {
		t.Fatal("the timeout of the first Esc ended the second")
	}
	if p.Pending() != keys.Esc {
		t.Fatal("the second Esc stopped waiting")
	}
	if !p.Expire(second) {
		t.Fatal("the timeout of the second Esc did not end it")
	}
	if p.Pending() != keys.NoPrefix || p.Expire(second) {
		t.Fatal("the Esc waits after its timeout")
	}
	escTimeout(t, &p, false)
}

// Two owners of keys, such as the screen and a dialog, count their Escs
// separately; the timeout of one never ends the other's.
func TestEscTimeoutOfAnotherOwner(t *testing.T) {
	t.Parallel()
	var screen, dialog keys.Prefixes
	screen.ArmEsc(time.Second)
	dialog.ArmEsc(time.Second)
	if screen.Expire(escTimeout(t, &dialog, true)) {
		t.Fatal("the dialog's timeout ended the screen's Esc")
	}
	if !screen.Expire(escTimeout(t, &screen, true)) || screen.Pending() != keys.NoPrefix {
		t.Fatal("the screen's own timeout did not end its Esc")
	}
	if dialog.Pending() != keys.Esc {
		t.Fatal("the screen's timeout ended the dialog's Esc")
	}
}

// The command ArmEsc returns delivers the timeout that ends the Esc.
func TestArmEscCommandDeliversTheTimeout(t *testing.T) {
	t.Parallel()
	var p keys.Prefixes
	msg := p.ArmEsc(time.Millisecond)()
	timeout, ok := msg.(keys.EscTimeoutMsg)
	if !ok {
		t.Fatalf("the command returned %T", msg)
	}
	if !p.Expire(timeout) {
		t.Fatal("the delivered timeout did not end the Esc")
	}
}

func TestDropEsc(t *testing.T) {
	t.Parallel()
	var p keys.Prefixes
	p.ArmEsc(time.Second)
	p.DropEsc()
	if p.Pending() != keys.NoPrefix {
		t.Fatal("DropEsc left the Esc waiting")
	}
	p.ArmCtrlX()
	p.DropEsc()
	if p.Pending() != keys.CtrlX {
		t.Fatal("DropEsc ended C-x")
	}
}

// escTimeout returns the timeout of p's pending Esc and checks whether one
// waits.
func escTimeout(t *testing.T, p *keys.Prefixes, waits bool) keys.EscTimeoutMsg {
	t.Helper()
	msg, ok := p.EscTimeout()
	if ok != waits {
		t.Fatalf("EscTimeout reports an Esc waiting: %t, want %t", ok, waits)
	}
	return msg
}
