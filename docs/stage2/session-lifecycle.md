# Stage II local session lifecycle

Base: e0a5d748adba146206d65e7463190077e914a151. Scope: local resource ownership and cancellation state only.

Parent cancellation is reconciled when the lifecycle observes it, moving Active or Draining to Closing without releasing any holder. Status therefore no longer reports Active after observing parent cancellation. An Advance blocked on old holders can return ErrClosed when the parent is cancelled; the old epoch remains fenced and holders must still release after joining their own workers. Close remains the explicit final acknowledgement. No background watcher or implicit resource acknowledgement is introduced.

Regression tests exercise parent cancellation while Active and while Advance is draining with a held lease. The latter must return without falsely declaring that lease joined. Qualification is restricted to the local session package and exact-revision CI. No live mailbox/provider, transport runtime, wire, Android, DNS, authentication or performance changes. Stage I is frozen; Stage III remains deferred.

## Exact-revision evaluation

Tested source: `4c3fdfa4a9185b5d9083fcca38ad137a16c52f10`. [CI 49025560505](https://github.com/Septonious/itom/actions/runs/49025560505) completed successfully: both targeted parent-cancellation tests, full session suite (90.3% statement coverage), 20 repeated selected race tests and vet. Local contract verdict: passed. The subsequently expanded session-data suite is documented separately in [session data audit](session-data-audit.md). Actual worker I/O shutdown, join ownership, process restart and production integration remain open.
