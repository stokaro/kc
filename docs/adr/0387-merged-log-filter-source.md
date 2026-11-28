# 0387. The log filter matches the source of a merged log

- Status: Proposed
- Date: 2026-11-28
- Issue: #387 (the merged log filter item)

## Context

A merged log shows `[pod/container]` in front of every line, but that
prefix is not part of the record's text. The text and regular
expression terms of the log filter (`M-g`) read only the text, so a
filter for a pod name kept 1 of 360 lines in the usability pass: only a
line whose text names the pod. `M-m` (Solo) and the sources dialog
(`M-s`) can narrow a log to one source, but the filter is where users
type a name first.

The live check also showed that some prefixes could not be seen: the
prefix colors included ANSI blue, the panel background of the default
skin, and both pods of the demo `web` Deployment hashed to it.

## Decision

1. A text term and a regular expression term match a record when they
   match its text or its source, `pod/container`. `web-1` keeps every
   line of pod `web-1`; `!sidecar` drops the sidecar's lines. Field
   terms read only the JSON, as before.
2. The source is matched apart from the text, without the brackets. A
   term that spans the prefix and the text does not match.
3. Blue is no longer a prefix color.

## Alternatives

- **Match the shown line, `[pod/container] text`.** A regular expression
  anchored with `^` would then have to start with `\[`, and every match
  would allocate the joined line.
- **A `source=` field term.** Exact, but users type the pod name first,
  and field terms are for JSON.
- **Keep blue and pick it only on another background.** The prefix
  colors do not know the skin; the palette has enough colors without it.

## Consequences

- A text term that happens to appear in a pod or container name keeps
  all of that source's lines.
- Every source changes its color once, since the palette has one color
  fewer.
