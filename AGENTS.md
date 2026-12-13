# ITOM 2.0 development

Read [continuation.md](continuation.md) first, then the [Stage II workflow](docs/stage2/workflow.md), [architecture plan](docs/ITOM-2.0-PLAN.md) and [independent audit](docs/stage2/independent-requalification.md).

- `2.0-rework` is the integration/source baseline. It contains historical UI8 and restored CP14 as separate modules. Use the frozen UI9 app from `work-2.0-ui-final` at `94b7edb2` for field integration on the development branch. This is not a production-integrated release.
- Continue Stage II in the dedicated `work-2.0-stage2-development` branch. Use ordinary checkpoint commits there. Preserve [archived tips](docs/stage2/checkpoints.md) and their evidence. Historical handoffs describe their own revisions.
- Do not push main, dev or the protected RC41 rollback branch. No force pushes, automatic merges or PRs. Integration requires explicit owner approval.
- Stage 1 is closed. Stage 2 is IMAP-only work, with correctness, independently collected comparative evidence and controlled field acceptance as separate gates. Stage 3 is deferred.
- Go engine, Kotlin app; retain the pinned dependencies. No Rust. Preserve authentication, privacy, ownership, cancellation and generation fences, bounded resource usage and verified-before-reuse. No automatic folder DELETE. No production provider actions without authorization.
- Run `python3 scripts/stage2/qualify.py` from the repository root for full offline checks. The `--quick` option only checks basic functionality. Publish results separately after testing a clean commit.
- Record source identity, fixture identity, tests, failed or interrupted runs, open gates and evidence. No unmeasured performance or production-readiness claims.

See the pinned historical plans in the continuation document for the design record. The current three-stage sequence takes precedence over their obsolete phase order.
