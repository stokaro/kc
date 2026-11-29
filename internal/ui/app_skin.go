package ui

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"github.com/stokaro/kc/pkg/appconfig"
	"github.com/stokaro/kc/tui/skin"
	uistyles "github.com/stokaro/kc/tui/styles"
)

// applyLook applies the configured panel skin and the per-context frame
// colors. Problems are returned, not hidden: a bad skin falls back to the
// default mc palette and a bad context entry is skipped, and the caller
// shows the error.
func (a *App) applyLook(cfg *appconfig.Config, skinsDir string) error {
	var errs []error
	pal, err := skin.Load(cfg.Panel.Skin, skinsDir)
	if err != nil {
		errs = append(errs, err)
	}
	uistyles.Apply(pal)
	colors, err := compileContextColors(cfg.Contexts)
	if err != nil {
		errs = append(errs, err)
	}
	for _, p := range []*Panel{a.leftPanel, a.rightPanel} {
		if p != nil {
			p.SetContextColors(colors)
		}
	}
	return errors.Join(errs...)
}

// defaultSkinsDir is where user skins live: ~/.kc/skins.
func defaultSkinsDir() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("skins dir: %w", err)
	}
	return filepath.Join(home, ".kc", "skins"), nil
}

// compileContextColors turns the contexts config into frame color rules,
// matched against the kubeconfig context name. Bad entries are reported,
// all of them, by their index; the good ones still work.
func compileContextColors(cfg []appconfig.ContextColorConfig) (skin.Rules, error) {
	var rules skin.Rules
	var errs []error
	for i, c := range cfg {
		if err := rules.Add(skin.Rule{Match: c.Match, Regex: c.Regex, Color: c.Color}); err != nil {
			errs = append(errs, fmt.Errorf("contexts[%d]: %w", i, err))
		}
	}
	return rules, errors.Join(errs...)
}
