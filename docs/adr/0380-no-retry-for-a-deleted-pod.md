# 0380. No "Try again" for a forward whose pod was deleted

- Status: Proposed
- Date: 2026-11-29
- Issue: #380 (a follow-up to the port forward that ends with its pod)
- Amends: [0380](0380-port-forward-ends-with-its-pod.md), the message of decision 1

## Context

Every report on the read-error path ends with "Try again.", because a
list read that failed usually works on the next try. A port forward that
ends with its pod used the same path, so it read `Port forward
127.0.0.1:8080 -> pod/web-0:80 ended: pod web-0 was deleted. Try again.`
Trying the same forward again cannot work: the pod is gone, and a new
forward needs another pod.

## Decision

`readErrorText` leaves out "Try again." when the error is a
`portforward.PodGoneError`. The message now reads `Port forward
127.0.0.1:8080 -> pod/web-0:80 ended: pod web-0 was deleted.` Other
reports keep it, including a forward that lost its connection, which can
be started again.

## Consequences

The decision is made by error type, so a new kind of report that cannot
be retried needs its own case. A general "retryable" flag on the reports
was not worth it for one case.
