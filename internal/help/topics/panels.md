# Panels and object lists

kc shows two panels side by side, as Midnight Commander does. Each panel
browses the cluster like a file system: folders are lists, rows are
objects. One panel is active; most keys act on it. The other panel often
shows details of the row under your cursor, see
[Panel mode](panel-mode.md).

## How it works

A panel in List mode starts at its root and goes deeper with `Enter`:

- the root lists `/overview`, `/helm`, the resource types of the panel's
  namespace scope, then namespaces and the cluster-scoped types;
- a resource type lists its objects, read live from the cluster;
- an object lists its sub-resources: a pod's containers, a Deployment's
  ReplicaSets, `/owners`, `/used-by`, `/requires`, `/diagnosis`,
  `/timeline`, a container's `logs` and `/root`, and so on.

A type that two API groups serve is listed once per group, with the
group in the Group column. `/events` appears twice: `v1` and
`events.k8s.io/v1` list the same Event objects, and the status line says
which row is which.

The first row of a folder is `/..`; `Enter` on it goes back up. The frame
title shows the path, the bottom border the context and namespace scope
(`prod : shop`), the filter, and on the right the position and the mode
(`3/9 • 100% • List`). In a narrow panel the position is cut first, so the
scope and the filter stay readable. The status line above the bottom
border shows the full text of the row under the cursor. A text wider
than the panel wraps, to three lines at most (fewer in a short panel);
once it has grown, the status line keeps its height until you leave the
folder or the panel width changes, so the list does not jump while the
cursor moves. A list across all namespaces gets a Namespace column.
Rows kc considers faults are red: a pod that is Pending, not ready, or
waiting in CrashLoopBackOff, ImagePullBackOff, ErrImagePull or
CreateContainerConfigError, a Deployment with missing replicas, a node
that is not Ready.

Above the shell line, the command line shows the kubectl command that
lists the active panel, for example `kubectl get pods -n shop`. `M-c` or
the copy button at its right copies it.

## Keys

- `Enter` enters the row; on `/..` it goes up. On a row that cannot be
  entered, such as a `logs` row, a key of a ConfigMap or a file, it does
  what `F3` does.
- `Up`, `Down`, `PgUp`, `PgDn`, `Home`, `End` move the cursor.
- `Tab` switches to the other panel. When one panel fills the screen,
  `Tab` shows both panels again and goes to the one that was hidden.
- `F1` help, `F2` user menu, `F3` view, `F4` edit, `F5` copy,
  `F7` create namespace (in `/namespaces`), `F8` delete,
  `F9` menu bar, `F10` quit (it asks first while port forwards, a node
  shell or a copy would stop). `Esc` then a digit works as the F-key
  (`Esc 0` is `F10`), and so does `M-` with a digit unless a custom
  command takes it. While `Esc` or `C-x` waits for its key, the bar at
  the bottom starts with `Esc-` or `C-x-`.
- `C-s` (or `M-s`) starts quick search: type to jump to the first row
  whose name starts with the text. `C-s` again finds the next match,
  `Backspace` removes a character, `Esc` ends it, and any other key ends
  it and does its usual job (`M-n` acts on the found node). Text typed
  while the list is still loading is kept and applied when the rows
  arrive. In a list of resource types, text that matches no row finds a
  type the list does not show, and `Enter` opens it (see
  [Resource visibility](resource-visibility.md)).
- `M-o` sorts by the next column, `M-r` reverses the sort. The sorted
  column title ends in an up or down arrow. In an Events list, Last Seen
  and First Seen sort by the Event's own times, most recent first, and
  count on with the clock; the wide Name column sorts by name.
- `M-f` filters rows; `C-z` keeps only rows in a fault state.
- `C-w` switches the columns of this panel between normal and wide: the
  wide mode adds the columns of `kubectl get -o wide`. In the normal mode
  a pod's Restarts shows the count only; the wide mode adds the time of
  the last restart, as in `8 (5m58s ago)`.
- `C-r` reads the list again ("Reread" in the Left and Right menus).
- `F4` runs `kubectl edit` on the row in `$KUBE_EDITOR`, else `$EDITOR`,
  else `vi`. When kubectl exits, the line above the shell line shows its
  last words, such as `configmap/demo edited` or `Edit cancelled, no
  changes made.`. When kubectl refuses the change, a dialog shows its
  error and the file where it saved your changes; `Copy path` copies the
  path, `Enter` or `Esc` closes it.
- `Ins` or `C-t` marks the row, `*` inverts the marks, `C-a` marks all.
  `+` (Select group) and `-` (Unselect group) ask for a shell pattern and
  mark or unmark the rows whose name matches it: `*` any text, `?` one
  character, `[a-z]` a set. The pattern matches the whole name and
  ignores case, so `web-*` takes `web-0` and `web-1`. The `..` row is
  never marked.
  While rows are marked, the status in the bottom border starts with
  their count (`3 marked • 4/9 • 100%`). `F8` delete, `F2` commands, node actions (`M-n`) and
  `F5` between a container and a local panel work on the marked rows
  instead of the cursor row; see [Delete](delete.md).
- `M-c` copies the kubectl command shown above the shell line.
- `M-y` and `M-u` go back and forward in the panel's history.
- `C-u` swaps the two panels.
- `M-w` widens the active panel to the next of 33%, 50%, 66%, 75% and
  100% of the screen, and from 100% goes back to 50%. At 100% the other
  panel is hidden and the top border says `M-w or Tab: both panels`.
- `C-1` and `C-2` step the left or right panel to its next mode.

## Limits

- Letters, digits and `Space` go to the shell line below the panels,
  as in mc. While the shell line holds text it gets every key but the
  function keys, `C-o`, `C-1`, `C-2`, `Up`, `Down`, `PgUp` and `PgDn`
  (see [Shell and terminal](shell.md)), so `Tab`, `C-u`, `C-r` and the
  Meta keys of this page wait until you run, cancel or erase the line.
  Use `Esc` plus a letter where Option does not send Meta, and `Esc F1`
  or `Esc F2` for `M-F1` and `M-F2`; with text on the shell line, `Esc`
  goes to the shell. Every `M-` key of this page is also in the `F9`
  menus. See [Terminal setup](terminal-setup.md).
- Rows that a filter hides are unmarked.
- The sort belongs to the panel and follows it through navigation. The
  row filter belongs to the folder: it stays while you look at its
  objects and come back, and a new listing starts unfiltered.
- Marked rows are yellow in the default skin; `panel.skin` can change
  the colors.

## See also

- [Panel mode](panel-mode.md)
- [Panel options](panel-options.md)
- [Row filter](row-filter.md)
- [Context and namespace](context-namespace.md)
- [Hotlist](hotlist.md)
- [Panel history](history.md)
- [Menu bar](menu-bar.md)
- [Shell and terminal](shell.md)
- [Delete](delete.md)
- [Overview](overview.md)
