# 0387. Function keys do what the bar shows

- Status: Proposed
- Date: 2026-11-28
- Issue: #387 (the function key bar items; the other items are separate changes)
- Follows: [0384](0384-panel-quirks.md), decision 4 (F7 in the read-only panel modes)

## Context

A usability pass found keys that disagreed with the function key bar:

- `F2` on a row without built-in actions or custom commands did
  nothing. The bar drew it disabled, which is easy to miss.
- `F7` was labeled `Namespace` in every list but creates a namespace
  only in `/namespaces`. In read-only mode `M-7` and `Esc 7` said
  "Read-only mode: Create namespace is disabled" in every list, about a
  key that does nothing there anyway.
- Describe, Manifest, Logs and Info show the object under the other
  panel's cursor. The bar draws `F3` (but in Logs), `F4`, `F5`, `F7` and
  `F8` disabled there, and their help pages say these keys do nothing.
  0384 made `F7` do nothing. The other keys still acted on the followed
  object: the panel checked the keys against capabilities that ignored
  the mode, so `F4` started `kubectl edit`, `F8` a delete, `F5` the copy
  dialog and `F3` a viewer. In read-only mode `F4`, `F8`, `M-4` and
  `M-8` showed the read-only refusal.
- `M-d` is Requires and `M-s` quick search in the panels, and Fields and
  Sources in the logs viewer. A Logs panel shows the same log as the
  viewer, so the same key did different things on it.
- `C-v` in the list widget toggled a field that nothing read, and the
  key never reached the list: it goes to the shell line. `F6` and
  `Esc 6` do nothing; the bar shows an empty slot.

## Decision

1. **A panel checks a key against the capabilities its mode leaves.**
   The function key bar, the `F9` menus and the keys use the same
   mask (`Panel.modeCapabilities`). A key whose action the mode or the
   location does not have does nothing, also in read-only mode
   (`Panel.offers`). This generalizes 0384's rule for `F7`.
2. **`F7` is labeled only in `/namespaces`.** Elsewhere its slot is
   empty, as `F6`'s. In `/namespaces` it is grayed out when RBAC or
   read-only mode refuse it, and read-only mode still says why when it
   is pressed.
3. **`F2` says why it opens nothing**: "No user menu entries; see
   Custom commands in help (F1)", or "No user menu entry applies here"
   when commands are configured but none fits the row. It is an info
   message, not an error.
4. **In a Logs panel the logs viewer's keys point to the viewer.**
   `M-g`, `M-v`, `M-d`, `M-s` and `M-m` say "Fields (M-d) is in the logs
   viewer: F3 shows this panel's log there". `M-d` is not Requires
   there; the File menu entry is.
5. **`C-v` and the field it toggled are removed**, and so is the empty
   `F6` handler. `F6` and `Esc 6` stay without an action until a
   workflow needs them.

## Alternatives

- **Gray `F2` only.** The bar already did; the key still did nothing
  when pressed, and the bar cannot say why.
- **Keep `F7` labeled and disabled outside `/namespaces`.** That is how
  it was; a label on every list suggests the key works somewhere near.
- **Let `F3`, `F4` and `F5` act on the followed object in Describe,
  Manifest and Info.** It saves a `Tab`, but `F8` would then delete the
  object shown in the other panel's list from a panel that has no rows,
  and the bar and help would need to say so for each mode.
- **Keep `M-d` as Requires in a Logs panel.** The key then means one
  thing in the panel and another in its expanded viewer, on the same
  log.
- **Make `C-v` reach the list.** The table view it toggled is the only
  view; there is nothing to switch to.

## Consequences

- `F3` in a Describe or Manifest panel no longer opens the viewer of the
  followed object; `F3` on the row in the list does.
- `F3` in a Logs panel without a session does nothing, as the bar shows,
  instead of a message from the stream.
- `F2` messages need the user to open help and find Custom commands;
  the help index lists it.
