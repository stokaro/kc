package skin

import (
	"bytes"
	"embed"
	"errors"
	"fmt"
	"image/color"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"go.yaml.in/yaml/v3"

	"github.com/stokaro/kc/tui/styles"
)

// DefaultName is the built-in skin Load returns for an empty name. It is
// the look of styles.DefaultPalette.
const DefaultName = "mc"

//go:embed builtin/*.yaml
var builtinFS embed.FS

// File is the on-disk form of a skin. Every color is optional; a missing one
// keeps the value of the default mc skin.
type File struct {
	Panel PanelColors `json:"panel" yaml:"panel"`
}

// PanelColors are the colors of the panel area.
type PanelColors struct {
	Background string    `json:"background,omitempty" yaml:"background,omitempty"`
	Foreground string    `json:"foreground,omitempty" yaml:"foreground,omitempty"`
	Frame      string    `json:"frame,omitempty" yaml:"frame,omitempty"`
	Header     string    `json:"header,omitempty" yaml:"header,omitempty"`
	Marked     string    `json:"marked,omitempty" yaml:"marked,omitempty"`
	Cursor     ColorPair `json:"cursor" yaml:"cursor"`
	Title      ColorPair `json:"title" yaml:"title"`
	Context    string    `json:"context,omitempty" yaml:"context,omitempty"`
	Namespace  string    `json:"namespace,omitempty" yaml:"namespace,omitempty"`
}

// ColorPair is a foreground and background color.
type ColorPair struct {
	Foreground string `json:"foreground,omitempty" yaml:"foreground,omitempty"`
	Background string `json:"background,omitempty" yaml:"background,omitempty"`
}

// Parse reads a skin file. Unknown keys and bad colors are errors; all of
// them are reported, not only the first. Keys are lower case, as in the
// built-in skins. On error the default palette is returned along with the
// error.
func Parse(data []byte) (styles.Palette, error) {
	var f File
	dec := yaml.NewDecoder(bytes.NewReader(data))
	dec.KnownFields(true)
	// An empty file, or one of comments only, has no document: io.EOF.
	if err := dec.Decode(&f); err != nil && !errors.Is(err, io.EOF) {
		return styles.DefaultPalette(), fmt.Errorf("parse skin: %w", decodeError(err))
	}
	return f.Palette()
}

// decodeError turns the decoder's list of errors, one line per unknown
// key or wrong type, into one error per line.
func decodeError(err error) error {
	var te *yaml.TypeError
	if !errors.As(err, &te) || len(te.Errors) == 0 {
		return err
	}
	errs := make([]error, len(te.Errors))
	for i, e := range te.Errors {
		errs[i] = errors.New(e)
	}
	return errors.Join(errs...)
}

// Palette resolves the file on top of the default palette.
func (f File) Palette() (styles.Palette, error) {
	p := styles.DefaultPalette()
	var errs []error
	set := func(dst *color.Color, field, value string) {
		if value == "" {
			return
		}
		c, err := ParseColor(value)
		if err != nil {
			errs = append(errs, fmt.Errorf("panel.%s: %w", field, err))
			return
		}
		*dst = c
	}
	pc := f.Panel
	set(&p.Background, "background", pc.Background)
	set(&p.Foreground, "foreground", pc.Foreground)
	set(&p.Frame, "frame", pc.Frame)
	set(&p.Header, "header", pc.Header)
	set(&p.Marked, "marked", pc.Marked)
	set(&p.CursorForeground, "cursor.foreground", pc.Cursor.Foreground)
	set(&p.CursorBackground, "cursor.background", pc.Cursor.Background)
	set(&p.TitleForeground, "title.foreground", pc.Title.Foreground)
	set(&p.TitleBackground, "title.background", pc.Title.Background)
	set(&p.Context, "context", pc.Context)
	set(&p.Namespace, "namespace", pc.Namespace)
	if len(errs) > 0 {
		return styles.DefaultPalette(), errors.Join(errs...)
	}
	return p, nil
}

var validName = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]*$`)

// Load returns the skin called name. A file <dir>/<name>.yaml wins over a
// built-in skin of the same name, so users can override the shipped ones;
// an empty dir means the built-in skins only. An empty name means
// DefaultName. A name is letters, digits, '.', '_' and '-', so it cannot
// reach outside dir. On error the default palette is returned along with
// the error.
func Load(name, dir string) (styles.Palette, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		name = DefaultName
	}
	if !validName.MatchString(name) {
		return styles.DefaultPalette(), fmt.Errorf("skin %q: name may only use letters, digits, '.', '_' and '-'", name)
	}
	if dir != "" {
		p := filepath.Join(dir, name+".yaml")
		data, err := os.ReadFile(p)
		switch {
		case err == nil:
			pal, err := Parse(data)
			if err != nil {
				return pal, fmt.Errorf("skin %s: %w", p, err)
			}
			return pal, nil
		case !errors.Is(err, fs.ErrNotExist):
			return styles.DefaultPalette(), fmt.Errorf("skin %q: %w", name, err)
		}
	}
	data, err := builtinFS.ReadFile("builtin/" + name + ".yaml")
	if err != nil {
		builtins := strings.Join(Builtins(), ", ")
		if dir == "" {
			return styles.DefaultPalette(), fmt.Errorf("skin %q is not built in; built-in skins: %s", name, builtins)
		}
		return styles.DefaultPalette(), fmt.Errorf("skin %q not found in %s; built-in skins: %s", name, dir, builtins)
	}
	pal, err := Parse(data)
	if err != nil {
		return pal, fmt.Errorf("built-in skin %q: %w", name, err)
	}
	return pal, nil
}

// Builtins lists the names of the built-in skins, sorted.
func Builtins() []string {
	entries, _ := fs.ReadDir(builtinFS, "builtin") // the embedded directory always exists
	names := make([]string, 0, len(entries))
	for _, e := range entries {
		names = append(names, strings.TrimSuffix(e.Name(), ".yaml"))
	}
	slices.Sort(names)
	return names
}
