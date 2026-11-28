package appconfig

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"

	yaml "sigs.k8s.io/yaml"
)

// LoadError reports a configuration file that exists but did not load in
// full. Store.Update returns it, too, when it refuses to write over such a
// file.
type LoadError struct {
	Path string
	// Err is why: the read or YAML error of the whole file, or the problems
	// of the sections that did not load, one per section, each naming the
	// field that failed.
	Err error
	// Sections names the top-level sections that did not load, in the
	// order of Config and spelled as kc spells them ("readOnly"). Load
	// kept the other sections. Empty when nothing of the file loaded.
	Sections []string
}

func (e *LoadError) Error() string { return e.Path + ": " + e.Reason() }
func (e *LoadError) Unwrap() error { return e.Err }

// Reason is the error without the path, on one line.
func (e *LoadError) Reason() string { return strings.ReplaceAll(e.Err.Error(), "\n", "; ") }

// ReadOnlyLost reports whether the readOnly settings of the file are not in
// force: nothing of the file loaded, or its readOnly section did not. Load
// then makes every context read-only.
func (e *LoadError) ReadOnlyLost() bool {
	return len(e.Sections) == 0 || slices.Contains(e.Sections, readOnlySection)
}

// Load reads ~/.kc/config.yaml like Store.Load. A home directory that
// cannot be found is a file that did not load.
func Load() (*Config, error) {
	p, err := DefaultPath()
	if err != nil {
		lerr := &LoadError{Path: "~/.kc/config.yaml", Err: err}
		return failClosed(nil, lerr), lerr
	}
	return NewStore(p).Load()
}

// Store reads and writes one configuration file. A Store never writes over a
// file that does not load: Update reads the file again, refuses when it still
// fails, and otherwise changes only the fields its caller sets.
type Store struct {
	path string

	mu      sync.Mutex // serializes Update's read, change and write
	loadErr error
	found   bool
}

// NewStore returns a Store for the file at path. The file need not exist.
func NewStore(path string) *Store { return &Store{path: path} }

// Path returns the configuration file path.
func (s *Store) Path() string { return s.path }

// Found reports whether the last Load found the file. A file that exists
// but does not load counts as found.
func (s *Store) Found() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.found
}

// LoadErr returns the error of the last Load, or nil when it succeeded or the
// file did not exist.
func (s *Store) LoadErr() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.loadErr
}

// Load reads the file. A missing file yields the defaults and no error.
//
// A file that does not load in full yields a *LoadError. One that cannot be
// read or is not valid YAML is not used at all: Load returns the defaults.
// Otherwise every top-level section that loads is kept, and a section that
// does not keeps its defaults as a whole (see decodeFile).
//
// Load fails closed: whenever the readOnly settings of the file are not in
// force (LoadError.ReadOnlyLost), the configuration it returns makes every
// context read-only, so a file that does not load never protects fewer
// contexts than it asked for. The --write flag still overrides it.
func (s *Store) Load() (*Config, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	file, err := s.read()
	s.loadErr = err
	s.found = file.found
	if err != nil {
		return failClosed(file.cfg, err), err
	}
	return file.cfg, nil
}

// failClosed returns cfg, or the defaults when nothing loaded, with every
// context read-only when err says the readOnly settings did not load.
func failClosed(cfg *Config, err error) *Config {
	if cfg == nil {
		cfg = Default()
	}
	if le, ok := errors.AsType[*LoadError](err); !ok || le.ReadOnlyLost() {
		cfg.ReadOnly = ReadOnlyConfig{Enabled: true}
	}
	return cfg
}

// Update reads the file again, applies change to it and writes the result
// atomically. It fails with a *LoadError, and leaves the file untouched,
// when the file on disk does not load in full: writing kc's defaults for a
// section that did not load would replace what the user wrote there. Keys
// kc does not know are kept. Update returns the configuration it wrote.
func (s *Store) Update(change func(*Config)) (*Config, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	file, err := s.read()
	if err != nil {
		return nil, err
	}
	cfg := file.cfg
	change(cfg)
	normalizeForSave(cfg)
	data, err := marshalOver(file.raw, cfg)
	if err != nil {
		return nil, fmt.Errorf("encoding %s: %w", s.path, err)
	}
	if err := writeFileAtomic(s.path, data); err != nil {
		return nil, err
	}
	return cfg, nil
}

// storedFile is what read made of the file.
type storedFile struct {
	cfg   *Config        // normalized; nil when nothing loaded
	raw   map[string]any // the file as read, with keys kc does not know
	found bool           // the file exists
}

// read parses the file into a normalized Config and into a generic map that
// keeps keys kc does not know, and reports whether the file exists. A
// missing file is not an error. When a section does not load, read returns
// the sections that did together with the *LoadError; when nothing loads,
// the Config is nil.
func (s *Store) read() (storedFile, error) {
	if s.path == "" {
		return storedFile{}, &LoadError{Path: "~/.kc/config.yaml", Err: errors.New("the configuration path is unknown")}
	}
	data, err := os.ReadFile(s.path)
	if errors.Is(err, fs.ErrNotExist) {
		return storedFile{cfg: Default()}, nil
	}
	if err != nil {
		return storedFile{found: true}, &LoadError{Path: s.path, Err: err}
	}
	f, err := decodeFile(data)
	if err != nil {
		return storedFile{found: true}, &LoadError{Path: s.path, Err: err}
	}
	file := storedFile{cfg: f.cfg, raw: f.raw, found: true}
	if len(f.problems) > 0 {
		return file, loadError(s.path, f.problems)
	}
	return file, nil
}

// marshalOver encodes cfg on top of raw, the file as it was read, so keys kc
// does not know survive. Maps merge key by key, matching keys the way the
// decoder does (ignoring case); every other value comes from cfg.
func marshalOver(raw map[string]any, cfg *Config) ([]byte, error) {
	encoded, err := yaml.Marshal(cfg)
	if err != nil {
		return nil, err
	}
	var fields map[string]any
	if err := yaml.Unmarshal(encoded, &fields); err != nil {
		return nil, err
	}
	if raw == nil {
		return encoded, nil
	}
	return yaml.Marshal(mergeMaps(raw, fields))
}

func mergeMaps(dst, src map[string]any) map[string]any {
	for k, v := range src {
		old, found := dst[k]
		if !found {
			for dk, dv := range dst {
				if strings.EqualFold(dk, k) {
					// The file spells the key differently; write it the way
					// kc does and drop the old spelling.
					old, found = dv, true
					delete(dst, dk)
					break
				}
			}
		}
		if sub, ok := v.(map[string]any); ok && found {
			if oldSub, ok := old.(map[string]any); ok {
				v = mergeMaps(oldSub, sub)
			}
		}
		dst[k] = v
	}
	return dst
}

// writeFileAtomic replaces path with data through a temporary file in the
// same directory, so a failed write never leaves a truncated file. It keeps
// the mode of the file it replaces and writes through a symbolic link to its
// target instead of replacing the link.
func writeFileAtomic(path string, data []byte) error {
	target := path
	if resolved, err := filepath.EvalSymlinks(path); err == nil {
		target = resolved
	}
	mode := fs.FileMode(0o644)
	if info, err := os.Stat(target); err == nil {
		mode = info.Mode().Perm()
	}
	dir := filepath.Dir(target)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf("creating %s: %w", dir, err)
	}
	tmp, err := os.CreateTemp(dir, "."+filepath.Base(target)+".*.tmp")
	if err != nil {
		return fmt.Errorf("writing %s: %w", target, err)
	}
	tmpName := tmp.Name()
	fail := func(err error) error {
		_ = tmp.Close()
		_ = os.Remove(tmpName)
		return fmt.Errorf("writing %s: %w", target, err)
	}
	if _, err := tmp.Write(data); err != nil {
		return fail(err)
	}
	if err := tmp.Chmod(mode); err != nil {
		return fail(err)
	}
	if err := tmp.Sync(); err != nil {
		return fail(err)
	}
	if err := tmp.Close(); err != nil {
		_ = os.Remove(tmpName)
		return fmt.Errorf("writing %s: %w", target, err)
	}
	if err := os.Rename(tmpName, target); err != nil {
		_ = os.Remove(tmpName)
		return fmt.Errorf("writing %s: %w", target, err)
	}
	return nil
}
