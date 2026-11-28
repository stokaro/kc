# 0380. The frame marks an unreachable server

- Status: Accepted
- Date: 2026-11-28
- Issue: #380 (the frame of a bad connection and stale cells; the lists,
  the message log and port forwards of deleted pods are separate
  changes)

## Context

When the API server stopped answering during a session, the Ready,
Status, Restarts and Age cells of a list went blank within seconds while
the names stayed. The table list failed, and `populateRows` fell back to
the shared informer, whose rows carry none of the server's columns; its
cache was no newer than the rows the list already had. The only sign was
a toast about every 30 s. After recovery the cells came back late, once
only after `C-r`. 0380 (a list says why it is empty) left this case open:
a failed reload that keeps its rows still showed them as current.

## Decision

1. **An outage keeps the rows of the last load.** A table list that
   fails with a connection error (`kubeerr.Kind.Connection`: unreachable,
   401, an untrusted certificate) returns the error instead of falling
   back to the informer. The live source keeps its rows, as for any
   failed reload, and retries.
2. **A folder says that its rows are stale through `models.StaleFolder`.**
   `Stale` returns when the first failing load began and the last error,
   while the source holds rows and the last load failed with a
   connection error. It reads memory only, so `View` can call it. A
   refusal (403) or another failure is no outage; an empty list says why
   through `ListProblem` instead. The failure clock now starts when the
   load was sent, not when it returned: a list that hangs until its 30 s
   timeout began to fail when it was sent, so the time is close to the
   start of the outage. The read-failure toast keeps its 10 s grace on
   that clock.
3. **The top border carries the alert.** `FrameInfo.Alert` lists the
   forms of the alert, longest first: `unreachable since 15:04:05,
   retrying`, then without `, retrying`, then only `unreachable`
   (`credentials rejected` and `certificate not trusted` for those
   errors). The time is local. The panel draws the first form that fits
   at the right end of the top border, before the type mark, in the red
   of the dialogs that change the cluster. The path keeps its width, up
   to a third of the border; a form is drawn whole or not at all. At 80
   columns a `/pods` panel shows `unreachable since 15:04:05`.
4. **Stale rows keep their cells in dark gray.** The list draws every
   cell of a stale row in dark gray (color 8), so status colors (not
   ready, deleting) no longer claim to be current. The back row keeps
   its color.
5. The mark goes with the first load that succeeds; nothing else has to
   happen, also not `C-r`.

## Alternatives considered

- **The bottom border, next to the context.** It already holds the
  context, the namespace, the filter and the position; at 80 columns
  the alert would push out the position or be cut to "unreachable s…".
  The top border holds only the path.
- **`HeaderStatus`.** The framed panel does not draw it; drawing it now
  would also show the loading and reconnecting states of the other
  modes, which their own footers carry.
- **Keep the informer fallback and mark its rows.** Its rows have no
  server columns, so the cells would still be blank.

## Consequences

- During an outage a list shows what it last read, marked, instead of
  names without values; the toast still comes after 10 s of failures.
- Folders that build rows from the informer cache without a table list
  do not know about the outage and are not marked.
- A server that refuses connections is marked with the next load. A
  server that takes connections but never answers is marked when the
  first list reaches its 30 s timeout, dated by the time that list was
  sent.
