package skin_test

import (
	"fmt"
	"os"
	"path/filepath"

	"charm.land/lipgloss/v2"

	"github.com/stokaro/kc/tui/skin"
	"github.com/stokaro/kc/tui/styles"
)

// This example reads a skin that sets two colors; the others keep the
// default mc look.
func ExampleParse() {
	pal, err := skin.Parse([]byte(`
panel:
  background: black
  cursor:
    background: yellow
`))
	if err != nil {
		fmt.Println(err)
		return
	}
	fmt.Println(pal.Background == lipgloss.Black)
	fmt.Println(pal.CursorBackground == lipgloss.Yellow)
	fmt.Println(pal.Frame == styles.DefaultPalette().Frame)
	// Output:
	// true
	// true
	// true
}

// This example shows that every problem of a skin is reported: two
// unknown keys, then a bad color in a file without them.
func ExampleParse_errors() {
	_, err := skin.Parse([]byte("panel:\n  backgroud: black\n  cursor:\n    bg: cyan\n"))
	fmt.Println(err)
	_, err = skin.Parse([]byte("panel:\n  frame: purple\n  header: '#12'\n"))
	fmt.Println(err)
	// Output:
	// parse skin: line 2: field backgroud not found in type skin.PanelColors
	// line 4: field bg not found in type skin.ColorPair
	// panel.frame: color "purple": use an ANSI name, 0-255 or #rrggbb
	// panel.header: color "#12": hex needs 3 or 6 digits
}

// This example loads a skin by name. A file in the skin directory wins
// over a built-in skin of the same name.
func ExampleLoad() {
	dir, err := os.MkdirTemp("", "skins")
	if err != nil {
		fmt.Println(err)
		return
	}
	defer func() { _ = os.RemoveAll(dir) }() // a temporary directory; nothing to report
	if err := os.WriteFile(filepath.Join(dir, "dark.yaml"), []byte("panel:\n  background: magenta\n"), 0o600); err != nil {
		fmt.Println(err)
		return
	}

	fmt.Println(skin.Builtins())
	builtin, _ := skin.Load("dark", "")
	fmt.Println(builtin.Background == lipgloss.Black)
	own, _ := skin.Load("dark", dir)
	fmt.Println(own.Background == lipgloss.Magenta)
	_, err = skin.Load("nosuch", "")
	fmt.Println(err)
	// Output:
	// [dark mc]
	// true
	// true
	// skin "nosuch" is not built in; built-in skins: dark, mc
}

// This example colors a frame by the name of the cluster a panel shows.
// The first rule that matches wins; a bad rule is reported and left out.
func ExampleRules() {
	var rules skin.Rules
	for i, r := range []skin.Rule{
		{Match: "*prod*", Color: "red"},
		{Regex: "^stage-[0-9]+$", Color: "yellow"},
		{Match: "*dev*", Color: "pink"},
	} {
		if err := rules.Add(r); err != nil {
			fmt.Printf("rule %d: %v\n", i, err)
		}
	}
	for _, name := range []string{"eu-prod-1", "stage-2", "dev"} {
		c, ok := rules.For(name)
		fmt.Println(name, ok, c == lipgloss.Red, c == lipgloss.Yellow)
	}
	// Output:
	// rule 2: color "pink": use an ANSI name, 0-255 or #rrggbb
	// eu-prod-1 true true false
	// stage-2 true false true
	// dev false false false
}
