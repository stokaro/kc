# Configuration file

kc reads its settings from `~/.kc/config.yaml` once, at start. Without
the file kc runs with the defaults; the file needs only the settings you
change. Options > Configuration file... shows where the file is, whether
it loaded, and opens it in your editor.

## The dialog

F9, Options, Configuration file... shows:

- The path of the file, with `~` for your home directory.
- What kc made of it at start: `Loaded at start.`, `Not found at
  start`, or, in red, `Not loaded at start` with the reason, such as a
  YAML error or a field with a value kc does not accept.
- What that means: the sections that run with their defaults, and
  whether every context is read-only.

Its buttons:

- Edit opens the file in `$KUBE_EDITOR`, else `$EDITOR`, else `vi`, the
  editor `F4` opens on a local file. kc creates `~/.kc` first, so the
  editor can save a file that did not exist.
- Copy path copies the full path.
- OK, `Esc` or `F10` closes the dialog.

When the editor exits, kc reads the file again and says on the bottom
line whether it loads: `~/.kc/config.yaml loads; kc uses it from the
next start`, or the error. kc does not apply a change while it runs;
start it again.

## What the file holds

Each top-level section covers one area:

- `layout`: the menu bar and the modes the panels start in.
- `viewer`: theme, wrap mode and the options of logs.
- `panel`, `objects`, `resources`, `columns`, `health`: what the lists
  show and how: table mode, sort, wide columns, which types, your own
  columns and the health of your own resources.
- `readOnly`: the contexts kc does not change.
- `commands`: the `F2` user menu and its hotkeys.
- `input`: the `Esc` timeout and the double-click time.
- `contexts`: frame colors per context.
- `kubernetes`, `overview`, `timeline`, `metricsHistory`, `charts`,
  `nodeShell`, `portForward`, `terminal`, `confirm`: the other features.

`config-default.yaml` in the kc repository lists every setting with its
default and a comment, and `docs/configuration.md` describes them.

kc writes the file itself only when you save a setting: `C-s` in an
options dialog, Options > Menu bar visible, the resource visibility
editor, or `C-x m`. It then writes every setting with its current value
and keeps keys it does not know, but not comments.

## When it does not load

A red bar above the command line names the file, the section and the
field. A section with a bad value runs with its defaults; the others
load. When the `readOnly` section does not load, or none of the file
does, every context is read-only, because kc cannot tell which contexts
the file protects; `kc --write` allows writes for one run. kc does not
save settings over such a file. Fix it and start kc again.

## Debug log

`kc --v=1` writes a debug log to `~/.kc/debug.log`, and moves the log
of the run before to `~/.kc/debug.log.1`. Level 1 has kc's own messages
and the requests kc sends, 3 adds each informer's list and watch, 6
every HTTP request. From level 8 the log holds response bodies, Secrets
included, so read it before you share it.

## See also

- [Read-only mode](read-only.md)
- [Panel options](panel-options.md)
- [Custom commands and the user menu](custom-commands.md)
- [Keys](keys.md)
- [Terminal setup](terminal-setup.md)
