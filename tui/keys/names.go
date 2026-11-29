package keys

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	tea "charm.land/bubbletea/v2"
)

// ctrlX is the name of the prefix key of two-key sequences.
const ctrlX = "C-x"

// Name returns the name of press in mc notation, as Parse writes it:
//
//   - a character, such as "a", or "H" and "!" with Shift;
//   - "M-" and a character for Meta (Alt or Option): "M-x", "M-H";
//   - "C-" and a letter, in lower case: "C-x", "C-M-x";
//   - "F1" to "F24".
//
// It returns "" for a key the notation has no name for: Space, Enter,
// Tab, Esc and the other named keys, a function key with a modifier, and
// C- with something other than a letter. Super and Hyper are not part of
// the name.
func Name(press tea.KeyPressMsg) string {
	k := press.Key()
	if k.Code >= tea.KeyF1 && k.Code <= tea.KeyF24 {
		if k.Mod != 0 {
			return ""
		}
		return fmt.Sprintf("F%d", k.Code-tea.KeyF1+1)
	}
	ctrl := k.Mod.Contains(tea.ModCtrl)
	alt := k.Mod.Contains(tea.ModAlt)
	r := k.Code
	if k.Mod.Contains(tea.ModShift) {
		switch {
		case k.ShiftedCode != 0:
			r = k.ShiftedCode
		case unicode.IsLetter(r):
			r = unicode.ToUpper(r)
		}
	}
	if r > unicode.MaxRune || !unicode.IsPrint(r) || unicode.IsSpace(r) {
		return ""
	}
	var b strings.Builder
	if ctrl {
		if !unicode.IsLetter(r) {
			return ""
		}
		r = unicode.ToLower(r)
		b.WriteString("C-")
	}
	if alt {
		b.WriteString("M-")
	}
	b.WriteRune(r)
	return b.String()
}

// Parse checks key, one key or a two-key sequence, in mc notation and
// returns it normalized, the way Name writes a key press:
//
//   - a character, such as "a" or "H"; characters are case-sensitive;
//   - "M-" and a character, for Meta;
//   - "C-" and an ASCII letter, which becomes lower case; "C-M-" and a
//     letter;
//   - "F1" to "F24", without modifiers;
//   - "C-x" and one of the above, separated by a space, such as "C-x d"
//     or "C-x C-d".
//
// Modifiers may come in either order, and the F of a function key in
// either case: "M-C-X" becomes "C-M-x", and "f3" becomes "F3".
func Parse(key string) (string, error) {
	fields := strings.Fields(key)
	switch len(fields) {
	case 0:
		return "", errors.New("empty key")
	case 1:
		st, err := parseStroke(fields[0])
		if err != nil {
			return "", err
		}
		return st.String(), nil
	case 2:
		first, err := parseStroke(fields[0])
		if err != nil {
			return "", err
		}
		if first.String() != ctrlX {
			return "", fmt.Errorf("a two-key sequence starts with %s, not %s", ctrlX, first)
		}
		second, err := parseStroke(fields[1])
		if err != nil {
			return "", err
		}
		return first.String() + " " + second.String(), nil
	default:
		return "", fmt.Errorf("key %q has more than two keys", key)
	}
}

// stroke is one key of mc notation.
type stroke struct {
	ctrl, meta bool
	fkey       int
	char       rune
}

func (s stroke) String() string {
	var b strings.Builder
	if s.ctrl {
		b.WriteString("C-")
	}
	if s.meta {
		b.WriteString("M-")
	}
	if s.fkey > 0 {
		b.WriteString("F" + strconv.Itoa(s.fkey))
	} else {
		b.WriteRune(s.char)
	}
	return b.String()
}

func parseStroke(s string) (stroke, error) {
	var st stroke
	rest := s
	for {
		switch {
		case len(rest) > 2 && strings.HasPrefix(rest, "C-") && !st.ctrl:
			st.ctrl = true
			rest = rest[2:]
			continue
		case len(rest) > 2 && strings.HasPrefix(rest, "M-") && !st.meta:
			st.meta = true
			rest = rest[2:]
			continue
		}
		break
	}
	if n, ok := functionKeyNumber(rest); ok {
		if st.ctrl || st.meta {
			return st, fmt.Errorf("key %q: modifiers on function keys are not supported", s)
		}
		st.fkey = n
		return st, nil
	}
	r, size := utf8.DecodeRuneInString(rest)
	if size != len(rest) || r == utf8.RuneError || !unicode.IsPrint(r) || unicode.IsSpace(r) {
		return st, fmt.Errorf("key %q: want one character, F<n>, or C-/M- followed by one", s)
	}
	if st.ctrl {
		if !unicode.IsLetter(r) || r > unicode.MaxASCII {
			return st, fmt.Errorf("key %q: C- takes a letter", s)
		}
		r = unicode.ToLower(r)
	}
	st.char = r
	return st, nil
}

// functionKeyNumber returns n for "F<n>" or "f<n>" with n from 1 to 24.
func functionKeyNumber(s string) (int, bool) {
	if len(s) < 2 || (s[0] != 'F' && s[0] != 'f') {
		return 0, false
	}
	n, err := strconv.Atoi(s[1:])
	if err != nil || n < 1 || n > 24 {
		return 0, false
	}
	return n, true
}

// DigitFunctionKey returns the code of the function key that the digit d
// stands for after Esc or with Meta: tea.KeyF1 to tea.KeyF9 for "1" to
// "9", and tea.KeyF10 for "0".
func DigitFunctionKey(d string) (rune, bool) {
	if len(d) != 1 || d[0] < '0' || d[0] > '9' {
		return 0, false
	}
	if d == "0" {
		return tea.KeyF10, true
	}
	return tea.KeyF1 + rune(d[0]-'1'), true
}

// MetaDigit returns the digit of M-<digit>: a digit with Meta (Alt) and no
// other modifier. mc programs read it as the function key, as Esc and the
// digit, because tmux before 3.5 joins Esc and a key typed within its
// escape-time into one Meta key.
func MetaDigit(press tea.KeyPressMsg) (string, bool) {
	k := press.Key()
	if k.Mod != tea.ModAlt || k.Code < '0' || k.Code > '9' {
		return "", false
	}
	return string(k.Code), true
}
