// Package overlay draws one block of terminal text over another, the way a
// dialog covers the panels behind it.
//
// Composite takes the foreground and the background as rendered strings,
// lines separated by "\n", and returns the background with the foreground
// in place of the cells it covers. The position is a Position on each
// axis (Left, Center or Right; Top, Center or Bottom) plus an offset in
// cells, and the foreground is kept inside the background. Widths are
// counted in terminal cells, and ANSI styling on both sides survives, so
// a program can lay a styled dialog over a styled screen. A foreground at
// least as large as the background on both axes is returned as it is.
//
// Model does the same for two values with a View method, such as two
// Bubble Tea models, and is itself a tea.Model.
//
// The code is adapted from github.com/rmhubbert/bubbletea-overlay,
// Copyright (c) 2024 Hubby, under the MIT License. The license text is in
// LICENSE.bubbletea-overlay in this directory.
package overlay
