# 0386. Keys page, configuration file dialog, help search and debug log

- Status: Proposed
- Date: 2026-11-28
- Issue: #386
- Follows: [0048](0048-menu-bar.md) for the menu bar, [0381](0381-keys-for-default-terminals.md) for the Esc forms and `builtinHotkeys`

## Context

The key documentation had drifted from kc. `docs/keys.md` left out
`Enter`, the cursor keys, `C-u`, `C-1` and `C-2`, `M-w` and `C-w`. The
menu bar page said the menus hold every action and that every entry
that does not apply is gray; Port forward, Owners and a few others are
never gray. The Delete page said read-only mode stops a port forward
from being stopped, and the README said every change asks in a red
dialog, while `F4` hands the object to `kubectl edit`.

Nothing in kc said where `~/.kc/config.yaml` is or whether it loaded,
except the error bar at start. `docs/configuration.md` said "Run kc
once to materialize defaults", but kc never creates the file on its
own. `kc --help` did not mention the file or `F1`, and `--v` said only
"klog verbosity". Each start truncated `~/.kc/debug.log`, so starting kc
again after a problem lost the log of the run that had it.

The help had no page with every key and no search: a reader had to know
which page talks about a key or a setting.

The issue left open what the configuration entry does (show, open,
reload), how a key page stays in step with the code, whether the help
gets a search, and how many old logs to keep.

## Decision

1. **The key docs describe kc as it is** (#416). `docs/keys.md` gains
   the missing keys, the menu bar page lists which entries go gray and
   which instead say why on the bottom line, the Delete page says that
   stopping a forward is allowed in read-only mode, and the README says
   which changes ask first.
2. **`kc --help` names the files and the help** (#416). The description
   says that `F1` opens the help and `F9` the menus, that settings come
   from `~/.kc/config.yaml` at start and that kc runs with the defaults
   without it, and that `--v=1` writes `~/.kc/debug.log`. The `--v` help
   lists what each level adds: 1 kc's requests, 3 informer list and
   watch, 6 every HTTP request, 8 and more response bodies, Secrets
   too. `docs/cli.md` gains "Files kc keeps" and "Troubleshooting".
3. **The previous debug log is kept as `debug.log.1`** (#416). Before
   kc opens the log it renames the old one. If the rename fails, kc
   removes the old file, so the new log never continues an old one.
   Only one previous run is kept.
4. **Options > Configuration file... shows the file and its state.** The
   dialog shows the path with `~` for the home directory and what kc
   made of the file at start: loaded, not found (kc runs with the
   defaults), or not loaded with the reason, the sections that use
   their defaults and whether every context is read-only. It reads
   nothing from disk when it opens: it shows what kc runs with, from
   `Store.Found` and the load error kept at start. Buttons: Edit (the
   default), Copy path, OK. `F1` opens the new Configuration file page.
5. **Edit opens the file in the editor `F4` uses on a local file**
   (`KUBE_EDITOR`, `EDITOR`, else `vi`), through the same hand-over of
   the terminal. Before that, a command off the update loop creates
   `~/.kc` (mode 0700) and refuses a path that is not a regular file.
   After the editor exits, a second command loads the file as kc does
   at start and reports one of: the file loads and kc uses it from the
   next start; the file does not load, with the reason; the file was
   not saved. kc does not apply the change to the running session.
6. **The Keys help page is generated from kc's key tables.**
   `help.KeysPage` builds `topics/keys.md` from the function key and
   panel key tables in `internal/help/keys.go` and from
   `appconfig.BuiltinHotkeys()`, the table that keeps custom hotkeys off
   kc's own keys: each `M-` key with its `Esc` form, each `C-x` chord,
   each function key with `Esc` and `M-` and its digit. The file is
   checked in so it also reads on GitHub; `go generate ./internal/help`
   writes it again. Tests fail when the file differs from `KeysPage`,
   when a built-in key or its Esc form is missing, and when a key shown
   in the menus is missing. The `builtinHotkeys` texts are rewritten to
   read as list entries ("the width of the active panel"); they are also
   quoted in the error for a custom hotkey that takes a built-in key.
7. **`F7` or `/` searches every help page.** An input line opens on the
   last row of the help window; it is the dialog input line, so the last
   search comes back selected and typing replaces it. `Enter` shows a
   results page: every page that holds the text, ignoring case, those
   with the text in the title first, then by the number of matches. Link
   text counts, link targets do not. Lines the source wraps are joined
   into paragraphs, so a phrase split by a wrap is found and quoted in
   context. Each result links the page and shows its number of matches
   and up to 64 characters around the first match, cut at spaces. The
   results page goes on the `F3` history like any page. `Esc`, `C-g` and
   `C-c` end the search and leave the window open; `F10` still closes.

## Alternatives considered

- **Reload the file after Edit.** The configuration feeds the panel
  modes, the caches and their refresh times, the skins, the read-only
  state and the custom commands, all set up at start. A reload needs
  each of them to take a new value safely while it runs, and a broken
  edit would have to leave the session as it was. The dialog says to
  start kc again; a reload can come later on its own.
- **Read the file when the dialog opens.** That puts disk I/O on the
  update loop and shows the file, not what kc runs with. The check
  after Edit already tells whether the new file loads.
- **Write the file with every default on first start.** The user's file
  would pin today's defaults, so a later release could not change them,
  and kc's writer drops comments. `config-default.yaml` lists the
  defaults instead, and the docs now say kc does not create the file.
- **Build the Keys page only at run time.** The help would have it, but
  a file is needed for links from `docs/` and for reading on GitHub.
  `go generate` plus the equality test keeps one source.
- **Generate `docs/keys.md` too.** It explains each key at length and
  covers the viewer keys, which the short table texts do not. It stays
  written by hand and links the generated page.
- **Search the current page only, as `less` does.** The need in the
  issue is which page covers a key or a setting. A search across pages
  answers that, and its results are links.
- **A search index with stemming or fuzzy matching.** About 60 short
  pages are embedded in the binary; a substring scan over them takes
  milliseconds and finds exactly what was typed.
- **Keep more than one old debug log, or one per start.** A report needs
  the run that went wrong, which is the previous one; more files need a
  cleanup rule.

## Consequences

- A new key in `builtinHotkeys` or in the key tables needs
  `go generate ./internal/help`; the test failure says so.
- `internal/help` imports `pkg/appconfig`.
- The results page has no file. `help.SearchID` names it, `Lookup` does
  not find it, and the `F3` history keeps its text.
- The error for a custom hotkey that takes a built-in key quotes the new
  texts.
- `debug.log.1` keeps what the previous run logged, response bodies too
  at `--v=8`; it keeps mode 0600.
- `kc --help` names `~/.kc/config.yaml` but not the Options entry, since
  the two land in separate pull requests; the entry can be added to the
  description once both are in.
- The live check used `vi` in tmux on a throwaway kind cluster; other
  editors and real terminal emulators were not tried.
