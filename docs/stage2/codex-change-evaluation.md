# Stage II — consolidated change evaluation

This document evaluates the cumulative ChatGPT audit changes between persistence-integrity base `e0a5d748adba146206d65e7463190077e914a151` and pre-handoff revision `49bd743080dcd9d42ce130e966a233b9ae24172e`. The two earlier offline/persistence changes are included for context. The comparison contains 19 commits, 30 changed files: 8 non-test Go files, 10 new test Go files, 6 branch-specific workflows and 6 subsystem reports. The handoff adds/updates documentation only. Exact tested revisions and CI links are in [the handoff](codex-handoff.md).

## Change inventory

| File | Change and assessment | Compatibility / limitation |
|---|---|---|
| `engine/session/lifecycle.go` | Reconcile canceled parent on observation; unblock draining Advance on parent cancellation. Explicit Close still acknowledges retirement after release. | No implicit holder release; no worker ownership integration. |
| `engine/estimate/size.go` | Reject invalid size enum before zero-counter shortcut. | Valid unknown sentinel unchanged; literal-size grouping is not IP classification. |
| `engine/estimate/capacity.go` | Add QueueAge to local capacity snapshots. | Additive field; consumers must respect unknown/stale state. |
| `engine/session/send.go` | Clamp advertised available credit to remaining absolute offset range. | Reservation semantics unchanged; offset exhaustion no longer advertises impossible credit. |
| `engine/carrier/imap/retention/ledger.go` | Duplicate retirement is idempotent; clear obsolete local metadata references after existing verified removal. | Existing evidence preconditions unchanged; empty generation slice normalized. |
| `engine/carrier/imap/retention/store.go` | Single serialization of canonical v2 state and single canonical comparison. | Existing v2 representation retained for identical state, v1 still readable. Not a journal or disk compactor. |
| `engine/carrier/imap/connect.go` | Preserve observed context cancellation/deadline instead of misclassifying it as authentication failure. | TLS verification and redacted authentication error retained. |
| `engine/carrier/imap/mailbox.go` | Total operation timeout includes ownership wait. | Intentional behavior change: no fresh timeout after admission; pre-admission expiry must not retire active owner. |

Earlier inherited changes: [offline report output integrity](offline-verification.md), including short-write refusal, and [snapshot integrity](persistence-integrity.md), introducing checksummed v2 writes with v1 read support. Older binaries cannot read v2; migration/rollback remains a separate decision.

New tests: session lifecycle parent, estimator arithmetic/state/simulation, session data oracle/pair, retention resource/durable, and adapter lifecycle/cleanup. Each test family is linked from the relevant subsystem report. Original tests, the pinned fork, legacy source, classifier, UI and conductor implementation were not modified by the 19-commit audit series.

## Evidence evaluation and residual risk

| Area | Strongest evidence | Still not established |
|---|---|---|
| Lifecycle | 20 repeated selected local race tests; explicit held-owner cancellation regressions | Complete production worker ownership, joining, restart and resource lifetimes |
| Estimator | 96.6% coverage; 192 duplex simulated sessions; exact oracle comparison; arithmetic and state fuzzing | Actual observation provenance, sampling bias, physical link capacity, device cost and field accuracy |
| Session data | 94.9% package coverage; 393,216 oracle operations; 8 MiB exact reconstruction; 437,468 final fuzz executions | Authenticated progress at runtime, actual process recovery, physical heap high-water and network performance |
| Retention | 90.4% coverage; 65,536 accounting attempts; 32 disk reopen cycles; 131,072-record fixture; 711,858 aggregate fuzz executions | Full-snapshot scaling at sustained mutation rates; real disk high-water, compaction, crash/power-loss and external reconciliation |
| Adapter | 88.3% coverage; full adapter suite and 10 targeted race repetitions; local deadline/close checks | Complete branch coverage, independent library review, sustained resource usage, provider interoperability and field acceptance |

Measurements are fixture-specific. Code coverage is statement coverage, not path or proof coverage. Fuzz counts are executions, not unique cases. Benchmark timings describe desktop CI process cost, not application RTT, network throughput or Android performance. The latest adapter revision ran the full engine in short mode, not a newly collected full non-short engine qualification. No production artifact is certified.

## Recorded failures and corrections

- Estimator audit workflow 49026360935 failed before Go tests because of CI quoting; corrected at `a8048ab`.
- Estimator simulation workflow 49027187778 failed the home-rate fixture sanity check due to an undersized FIFO. Corrected fixture and later no-demand accounting; final report supersedes earlier numbers.
- Session data workflow 49028309044 failed a short-mode test coverage assertion because two seeds did not guarantee budget pressure; corrected with a deterministic fixture. No data race or corruption was reported.
- All final subsystem CI verdicts are linked in [handoff](codex-handoff.md). Intermediate failures are retained, not erased.

## Cleanup and next owner review

The historical documents are preserved, with updated navigation and missing exact-revision results filled in. The branch-specific workflows remain unchanged; they are evidence for their exact historical task branches, not automatic CI guarantees on a new branch. No source formatting, dependency upgrades, artifact creation, merge, or branch deletion is performed in this intermediary documentation checkpoint. A separate independent review may normalize test formatting and establish the next branch's test workflow without changing historical evidence.

Keep local reference qualification distinct from integration and field acceptance. Do not treat the documented classifier design as an implemented package. The owner explicitly deferred writing a new classifier in this session. No new transport functionality is part of this handoff.
