package skin

import (
	"errors"
	"fmt"
	"image/color"
	"regexp"
	"strings"
)

// Rule gives a color to the labels it matches. Set exactly one of Match
// and Regex.
type Rule struct {
	// Match is a label or a glob: "*" matches any run of characters,
	// "/" included, and "?" one character. Every other character, such as
	// "." or "[", stands for itself, and the glob must match the whole
	// label: "*prod*".
	Match string
	// Regex is a Go regular expression that must match somewhere in the
	// label, unless it is anchored: "^gke_.*_europe-".
	Regex string
	// Color is an ANSI name, an ANSI 256 index or a hex value, as
	// ParseColor reads it.
	Color string
}

// Rules is an ordered list of compiled rules. The zero value matches
// nothing.
type Rules struct {
	rules []compiledRule
}

type compiledRule struct {
	re    *regexp.Regexp
	color color.Color
}

// Add checks r and appends it to the rules. A rule with an error is not
// added, so the rules added before and after it still work. The error
// names the problem; the caller adds where the rule came from, such as
// its index in the configuration.
func (rs *Rules) Add(r Rule) error {
	match, rx := strings.TrimSpace(r.Match), strings.TrimSpace(r.Regex)
	var re *regexp.Regexp
	switch {
	case match != "" && rx != "":
		return errors.New("set match or regex, not both")
	case match != "":
		re = globRegexp(match)
	case rx != "":
		var err error
		if re, err = regexp.Compile(rx); err != nil {
			return fmt.Errorf("regex: %w", err)
		}
	default:
		return errors.New("set match or regex")
	}
	col, err := ParseColor(r.Color)
	if err != nil {
		return err
	}
	rs.rules = append(rs.rules, compiledRule{re: re, color: col})
	return nil
}

// Len returns the number of rules.
func (rs Rules) Len() int { return len(rs.rules) }

// For returns the color of the first rule that matches label. An empty
// label matches no rule.
func (rs Rules) For(label string) (color.Color, bool) {
	if label == "" {
		return nil, false
	}
	for _, r := range rs.rules {
		if r.re.MatchString(label) {
			return r.color, true
		}
	}
	return nil, false
}

// globRegexp turns a glob into an anchored regexp. Labels such as cluster
// names often hold "/" (cloud resource names), so "*" crosses it, unlike
// path.Match.
func globRegexp(glob string) *regexp.Regexp {
	var b strings.Builder
	b.WriteString("^")
	for _, r := range glob {
		switch r {
		case '*':
			b.WriteString(".*")
		case '?':
			b.WriteString(".")
		default:
			b.WriteString(regexp.QuoteMeta(string(r)))
		}
	}
	b.WriteString("$")
	return regexp.MustCompile(b.String())
}
