package skin_test

import (
	"image/color"
	"strings"
	"testing"

	"charm.land/lipgloss/v2"

	"github.com/stokaro/kc/tui/skin"
)

func mustRules(t *testing.T, rules ...skin.Rule) skin.Rules {
	t.Helper()
	var rs skin.Rules
	for i, r := range rules {
		if err := rs.Add(r); err != nil {
			t.Fatalf("rule %d: %v", i, err)
		}
	}
	return rs
}

func TestRulesFor(t *testing.T) {
	t.Parallel()
	rs := mustRules(t,
		skin.Rule{Match: "kind-dev", Color: "green"},
		skin.Rule{Match: "*prod*", Color: "red"},
		skin.Rule{Match: "stage-?", Color: "yellow"},
		skin.Rule{Regex: `^gke_[a-z-]+_europe-`, Color: "#ff8800"},
		skin.Rule{Match: "*", Color: "blue"},
	)
	if rs.Len() != 5 {
		t.Fatalf("Len() = %d, want 5", rs.Len())
	}
	tests := []struct {
		label string
		want  color.Color
		ok    bool
	}{
		{label: "kind-dev", want: lipgloss.Green, ok: true},
		{label: "eu-prod-1", want: lipgloss.Red, ok: true},
		{label: "prod", want: lipgloss.Red, ok: true},
		// "*" crosses "/", which cloud resource names contain.
		{label: "arn:aws:eks:eu-west-1:123:cluster/prod", want: lipgloss.Red, ok: true},
		{label: "stage-1", want: lipgloss.Yellow, ok: true},
		{label: "gke_acme-dev_europe-west1_c1", want: lipgloss.Color("#ff8800"), ok: true},
		// Glob metacharacters other than * and ? are literal, and a glob
		// must match the whole label.
		{label: "kind-dev2", want: lipgloss.Blue, ok: true},
		{label: "stage-10", want: lipgloss.Blue, ok: true},
		{label: "", ok: false},
	}
	for _, tc := range tests {
		t.Run(tc.label, func(t *testing.T) {
			t.Parallel()
			got, ok := rs.For(tc.label)
			if ok != tc.ok {
				t.Fatalf("For(%q) ok = %v, want %v", tc.label, ok, tc.ok)
			}
			if ok && !sameColor(got, tc.want) {
				t.Fatalf("For(%q) = %v, want %v", tc.label, got, tc.want)
			}
		})
	}
}

func TestRulesZeroValueMatchesNothing(t *testing.T) {
	t.Parallel()
	var rs skin.Rules
	if _, ok := rs.For("prod"); ok {
		t.Fatal("zero Rules matched")
	}
	if rs.Len() != 0 {
		t.Fatalf("zero Rules has Len %d", rs.Len())
	}
}

func TestRulesLiteralGlob(t *testing.T) {
	t.Parallel()
	rs := mustRules(t, skin.Rule{Match: "a.b[1]", Color: "red"})
	if _, ok := rs.For("a.b[1]"); !ok {
		t.Error("literal label with regexp metacharacters did not match itself")
	}
	if _, ok := rs.For("axb1"); ok {
		t.Error("'.' and '[' must be literal in a glob")
	}
}

func TestRulesRegexIsNotAnchored(t *testing.T) {
	t.Parallel()
	rs := mustRules(t, skin.Rule{Regex: "prod", Color: "red"})
	if _, ok := rs.For("eu-prod-1"); !ok {
		t.Error("a regex matches anywhere in the label")
	}
}

func TestRulesAddRejectsBadRules(t *testing.T) {
	t.Parallel()
	var rs skin.Rules
	for _, tc := range []struct {
		rule skin.Rule
		want string
	}{
		{skin.Rule{Match: "*prod*", Regex: "prod", Color: "red"}, "set match or regex, not both"},
		{skin.Rule{Color: "red"}, "set match or regex"},
		{skin.Rule{Match: "  ", Color: "red"}, "set match or regex"},
		{skin.Rule{Regex: "(", Color: "red"}, "regex: "},
		{skin.Rule{Match: "*dev*", Color: "pink"}, `color "pink"`},
		{skin.Rule{Match: "*dev*"}, "empty color"},
	} {
		err := rs.Add(tc.rule)
		if err == nil || !strings.HasPrefix(err.Error(), tc.want) {
			t.Errorf("Add(%+v) = %v, want an error starting with %q", tc.rule, err, tc.want)
		}
	}
	if rs.Len() != 0 {
		t.Fatalf("bad rules were added: Len %d", rs.Len())
	}
	// A good rule after the bad ones still works, and a bad color left no
	// rule behind.
	if err := rs.Add(skin.Rule{Match: " *stage* ", Color: "yellow"}); err != nil {
		t.Fatal(err)
	}
	if got, ok := rs.For("eu-stage"); !ok || !sameColor(got, lipgloss.Yellow) {
		t.Fatalf("For(eu-stage) = %v, %v; the good rule should work", got, ok)
	}
	if _, ok := rs.For("dev"); ok {
		t.Fatal("a rule with a bad color must not match")
	}
}

// Copies of Rules taken before an Add do not see the new rule.
func TestRulesCopyIsStable(t *testing.T) {
	t.Parallel()
	rs := mustRules(t, skin.Rule{Match: "a", Color: "red"})
	before := rs
	if err := rs.Add(skin.Rule{Match: "b", Color: "blue"}); err != nil {
		t.Fatal(err)
	}
	if _, ok := before.For("b"); ok {
		t.Fatal("a copy taken before Add matched the new rule")
	}
	if _, ok := rs.For("b"); !ok {
		t.Fatal("the new rule does not match")
	}
}
