package skin_test

import (
	"image/color"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"charm.land/lipgloss/v2"

	"github.com/stokaro/kc/tui/skin"
	"github.com/stokaro/kc/tui/styles"
)

func sameColor(a, b color.Color) bool {
	if a == nil || b == nil {
		return a == b
	}
	ar, ag, ab, aa := a.RGBA()
	br, bg, bb, ba := b.RGBA()
	return ar == br && ag == bg && ab == bb && aa == ba
}

func TestParseColor(t *testing.T) {
	t.Parallel()
	tests := []struct {
		in      string
		want    color.Color
		wantErr string
	}{
		{in: "red", want: lipgloss.Red},
		{in: " Bright-Cyan ", want: lipgloss.BrightCyan},
		{in: "gray", want: lipgloss.BrightBlack},
		{in: "1", want: lipgloss.Red},
		{in: "196", want: lipgloss.ANSIColor(196)},
		{in: "#ff0000", want: color.RGBA{R: 0xff, A: 0xff}},
		{in: "#F00", want: color.RGBA{R: 0xff, A: 0xff}},
		{in: "", wantErr: "empty color"},
		{in: "redd", wantErr: `color "redd"`},
		{in: "256", wantErr: "0-255"},
		{in: "-1", wantErr: "0-255"},
		{in: "#ff00", wantErr: "3 or 6 digits"},
		{in: "#gggggg", wantErr: "not a hex value"},
	}
	for _, tc := range tests {
		t.Run(tc.in, func(t *testing.T) {
			t.Parallel()
			got, err := skin.ParseColor(tc.in)
			if tc.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tc.wantErr) {
					t.Fatalf("ParseColor(%q) error = %v, want it to mention %q", tc.in, err, tc.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatalf("ParseColor(%q): %v", tc.in, err)
			}
			if !sameColor(got, tc.want) {
				t.Fatalf("ParseColor(%q) = %v, want %v", tc.in, got, tc.want)
			}
		})
	}
}

func TestParse(t *testing.T) {
	t.Parallel()
	t.Run("partial skin keeps the other defaults", func(t *testing.T) {
		t.Parallel()
		p, err := skin.Parse([]byte("panel:\n  background: black\n  cursor:\n    background: '#00ff00'\n"))
		if err != nil {
			t.Fatal(err)
		}
		want := styles.DefaultPalette()
		want.Background = lipgloss.Black
		want.CursorBackground = lipgloss.Color("#00ff00")
		if !reflect.DeepEqual(p, want) {
			t.Fatalf("palette = %+v, want %+v", p, want)
		}
	})
	t.Run("every bad color is reported", func(t *testing.T) {
		t.Parallel()
		p, err := skin.Parse([]byte("panel:\n  frame: purple\n  title:\n    foreground: '#12'\n  header: yellow\n"))
		if err == nil {
			t.Fatal("expected an error")
		}
		for _, want := range []string{"panel.frame", `"purple"`, "panel.title.foreground"} {
			if !strings.Contains(err.Error(), want) {
				t.Errorf("error %q does not mention %q", err, want)
			}
		}
		if !reflect.DeepEqual(p, styles.DefaultPalette()) {
			t.Errorf("a bad skin should fall back to the default palette, got %+v", p)
		}
	})
	t.Run("unknown key", func(t *testing.T) {
		t.Parallel()
		_, err := skin.Parse([]byte("panel:\n  backgroud: black\n"))
		if err == nil || !strings.Contains(err.Error(), "backgroud") {
			t.Fatalf("error = %v, want it to name the unknown key", err)
		}
	})
	t.Run("every unknown key is reported", func(t *testing.T) {
		t.Parallel()
		p, err := skin.Parse([]byte("panle: {}\npanel:\n  backgroud: black\n  frame: red\n  cursor:\n    bg: cyan\n"))
		if err == nil {
			t.Fatal("expected an error")
		}
		for _, want := range []string{"line 1: field panle", "line 3: field backgroud", "line 6: field bg"} {
			if !strings.Contains(err.Error(), want) {
				t.Errorf("error %q does not mention %q", err, want)
			}
		}
		if !reflect.DeepEqual(p, styles.DefaultPalette()) {
			t.Errorf("a bad skin should fall back to the default palette, got %+v", p)
		}
	})
	// Keys are matched as written, as in the built-in skins.
	t.Run("keys are lower case", func(t *testing.T) {
		t.Parallel()
		_, err := skin.Parse([]byte("panel:\n  Background: black\n"))
		if err == nil || !strings.Contains(err.Error(), "Background") {
			t.Fatalf("error = %v, want it to name the key", err)
		}
	})
	t.Run("wrong type names the line", func(t *testing.T) {
		t.Parallel()
		_, err := skin.Parse([]byte("panel:\n  frame: white\n  cursor: red\n"))
		if err == nil || !strings.Contains(err.Error(), "line 3") {
			t.Fatalf("error = %v, want it to name line 3", err)
		}
	})
	t.Run("bad YAML", func(t *testing.T) {
		t.Parallel()
		_, err := skin.Parse([]byte("panel:\n\tbackground: black\n"))
		if err == nil || !strings.Contains(err.Error(), "line 2") {
			t.Fatalf("error = %v, want it to name line 2", err)
		}
	})
	// A number is read as written: 010 is ANSI color 10, not octal 8.
	t.Run("numbers as written", func(t *testing.T) {
		t.Parallel()
		p, err := skin.Parse([]byte("panel:\n  background: 010\n  frame: 196\n"))
		if err != nil {
			t.Fatal(err)
		}
		if !sameColor(p.Background, lipgloss.BrightGreen) || !sameColor(p.Frame, lipgloss.ANSIColor(196)) {
			t.Fatalf("background %v, frame %v; want ANSI 10 and 196", p.Background, p.Frame)
		}
	})
	t.Run("empty file is the default skin", func(t *testing.T) {
		t.Parallel()
		for _, data := range []string{"", "# only a comment\n", "panel:\n"} {
			p, err := skin.Parse([]byte(data))
			if err != nil {
				t.Fatalf("Parse(%q): %v", data, err)
			}
			if !reflect.DeepEqual(p, styles.DefaultPalette()) {
				t.Fatalf("Parse(%q) = %+v, want the default palette", data, p)
			}
		}
	})
}

func TestBuiltins(t *testing.T) {
	t.Parallel()
	names := skin.Builtins()
	if !slices.Equal(names, []string{"dark", "mc"}) {
		t.Fatalf("Builtins() = %v", names)
	}
	for _, name := range names {
		if _, err := skin.Load(name, ""); err != nil {
			t.Errorf("built-in skin %s: %v", name, err)
		}
	}
	// The mc skin must be exactly the default palette.
	mc, err := skin.Load(skin.DefaultName, "")
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(mc, styles.DefaultPalette()) {
		t.Fatalf("mc skin = %+v, want the default palette %+v", mc, styles.DefaultPalette())
	}
}

func TestLoad(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	write := func(name, body string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(dir, name+".yaml"), []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write("prodlike", "panel:\n  background: red\n")
	write("dark", "panel:\n  background: magenta\n")
	write("broken", "panel:\n  background: nope\n")

	tests := []struct {
		name    string
		skin    string
		noDir   bool
		wantBg  color.Color
		wantErr string
	}{
		{name: "empty means mc", skin: "", wantBg: lipgloss.Blue},
		{name: "user file", skin: "prodlike", wantBg: lipgloss.Red},
		{name: "user file overrides built-in", skin: "dark", wantBg: lipgloss.Magenta},
		{name: "bad color names the file", skin: "broken", wantBg: lipgloss.Blue, wantErr: "broken.yaml"},
		{name: "missing", skin: "nosuch", wantBg: lipgloss.Blue, wantErr: "built-in skins: dark, mc"},
		{name: "missing without a dir", skin: "nosuch", noDir: true, wantBg: lipgloss.Blue, wantErr: `skin "nosuch" is not built in; built-in skins: dark, mc`},
		{name: "path traversal", skin: "../config", wantBg: lipgloss.Blue, wantErr: "name may only use"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			d := dir
			if tc.noDir {
				d = ""
			}
			p, err := skin.Load(tc.skin, d)
			if tc.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tc.wantErr) {
					t.Fatalf("Load(%q) error = %v, want it to mention %q", tc.skin, err, tc.wantErr)
				}
			} else if err != nil {
				t.Fatalf("Load(%q): %v", tc.skin, err)
			}
			if !sameColor(p.Background, tc.wantBg) {
				t.Fatalf("background = %v, want %v", p.Background, tc.wantBg)
			}
		})
	}

	t.Run("built-in without a user dir", func(t *testing.T) {
		t.Parallel()
		p, err := skin.Load("dark", "")
		if err != nil {
			t.Fatal(err)
		}
		if !sameColor(p.Background, lipgloss.Black) {
			t.Fatalf("dark background = %v", p.Background)
		}
	})
}
