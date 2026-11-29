# Terminal setup

kc uses the function keys, `M-` keys (Meta: Option on a Mac, Alt
elsewhere), `C-1`, `C-2` and `Insert`. Many terminals do not send some
of them as they come out of the box. Every action still works without
them, and a few settings make the keys themselves work.

## Without changing anything

- `Esc` then a digit is the function key: `Esc 3` is `F3`, `Esc 0` is
  `F10`. `M-` with a digit does the same (`M-3` is `F3`) unless a
  custom command takes the key.
- `Esc` then a letter is the `M-` key: `Esc f` is `M-f`, `Esc H` is
  `M-H`. `Esc F1` and `Esc F2` are `M-F1` and `M-F2`.
- While kc waits for the key after `Esc`, the bar at the bottom starts
  with `Esc-`, at the panels, in the dashboard and in viewers; after
  `C-x` it starts with `C-x-`. kc waits for `input.escTimeout` (1 second
  by default). So a lone `Esc` closes a viewer or steps back in the
  dashboard only after that wait; `q` closes both at once, and `Esc Esc`
  closes a viewer at once.
- `F9` (or `Esc 9`) opens the menus. Every `M-` key and `C-x` chord of
  the panels has an entry there, and each entry shows its key.
- `C-t` marks a row where the keyboard has no `Insert` key.
- The Left and Right menus switch the panel mode, for terminals that
  do not send `C-1` and `C-2`.
- `Esc` then a digit or a letter works at the panels and in viewers,
  and `Esc` then a digit in the dashboard. Other dialogs close on
  `Esc`; there `M-` with a digit is the function key. At the panels the
  shell line must be empty: once it holds typed text, `Esc` goes to the
  shell.

## macOS: Option and fn

Option types a character (`ƒ` for Option-f, `∂` for Option-d) unless
the terminal sends it as Meta. When such a character starts the shell
line, kc says once that Option is not sent as Meta. To send Option as
Meta:

- Terminal.app: Settings > Profiles > Keyboard, turn on "Use Option as
  Meta key".
- iTerm2: Settings > Profiles > Keys > General, set "Left Option key"
  to "Esc+".
- kitty: `macos_option_as_alt yes` in `kitty.conf`.
- Ghostty: `macos-option-as-alt = true` in its config file.
- Alacritty: `option_as_alt = "Both"` in the `[window]` section.
- VS Code: `"terminal.integrated.macOptionIsMeta": true` in the
  settings.

On a Mac laptop the top row sets brightness and volume unless you hold
`fn`. System Settings > Keyboard > Keyboard Shortcuts > Function Keys
has "Use F1, F2, etc. keys as standard function keys"; or use `Esc`
and a digit.

## tmux and screen

tmux before 3.5 (Ubuntu 22.04 and 24.04, Debian 12) waits 500 ms after
`Esc` and sends `Esc` and a key typed in that time as one Meta key. kc
reads `M-3` as `F3` and `M-f` as `M-f`, so `Esc 3` and `Esc f` still
work, but a lone `Esc` arrives half a second late. tmux also sends
`C-1` as `1` unless extended keys are on. In `~/.tmux.conf`:

```
set -sg escape-time 10
set -s extended-keys on
set -as terminal-features 'xterm*:extkeys'
```

The last line says that the terminal around tmux reports extended
keys; change `xterm*` to match its `TERM`. Reload with
`tmux source-file ~/.tmux.conf`. GNU screen waits 300 ms; set
`maptimeout 10` in `~/.screenrc`.

## VS Code

The integrated terminal leaves `F1`, `F5`, `F6` and other keys to VS
Code. With `"terminal.integrated.sendKeybindingsToShell": true` in the
settings, they reach kc while the terminal has the focus. On a Mac set
`terminal.integrated.macOptionIsMeta` too (see above).

## GNOME Terminal and desktops

GNOME Terminal opens its menu on `F10` and its help on `F1`. In
Preferences > General, turn off "Enable the menu accelerator key (F10
by default)". In Preferences > Shortcuts, select Help > Contents and
press `Backspace` to free `F1`.

GNOME, KDE and Xfce keep `Alt-F1` and `Alt-F2` for themselves. Use
`Esc F1` and `Esc F2`, or Options > Left panel options and Right panel
options.

Terminal.app, GNOME Terminal and other VTE terminals, and tmux and
screen by default, send `1` or nothing for `C-1` and `C-2`; use the
Left and Right menus.

## See also

- [Panels](panels.md)
- [Menu bar](menu-bar.md)
- [Shell and terminal](shell.md)
