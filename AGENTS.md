# ITOM 2.0 development

Read [continuation.md](continuation.md) first, then the [current Codex handoff](docs/stage2/codex-handoff.md), [architecture plan](docs/ITOM-2.0-PLAN.md) and [independent audit](docs/stage2/independent-requalification.md).

- `2.0-rework` is the integration/source baseline. It contains accepted UI8 and restored CP14 as separate modules. This is not a production-integrated release.
- Work in a separate `work-2.0-<track>-<description>` branch/worktree. Keep checkpoint source and evidence pinned. Do not discard the separate recheck history.
- Do not push main, dev or the protected RC41 rollback branch. No force pushes, automatic merges or PRs. Integration requires explicit owner approval.
- Stage 1 is closed. Stage 2 is IMAP-only work, with correctness, independently collected comparative evidence and controlled field acceptance as separate gates. Stage 3 is deferred.
- Go engine, Kotlin app; retain the pinned dependencies. No Rust. Preserve authentication, privacy, ownership, cancellation and generation fences, bounded resource usage and verified-before-reuse. No automatic folder DELETE. No production provider actions without authorization.
- Keep scope and provenance explicit: source identity, fixture identity, tests, failed or interrupted runs, open gates and evidence. No unmeasured performance or production-readiness claims.

See the pinned historical plans in the continuation document for the design record. The current three-stage sequence takes precedence over their obsolete phase order.
