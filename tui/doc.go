// Package tui is the root of the module github.com/stokaro/kc/tui: the
// parts of a two-panel terminal program in the style of Midnight Commander,
// built on Bubble Tea v2.
//
// kc's panels, function key bar, menu bar, dialogs, viewer and embedded
// shell move into this module one package at a time. It holds the table,
// the dialog widgets, the menu bar, the viewer and the parts they build on
// so far; the panels, the screen and the shell follow. The module imports
// nothing from kc, Kubernetes or controller-runtime, and a test in this
// package fails when it does.
//
// Versions are tags of the form tui/vX.Y.Z, and the changelog is
// CHANGELOG.md next to this file. Before v1, a minor version may change
// the API incompatibly.
package tui
