# ITOM 2.0 — Stage II intermediary Codex handoff

Date: 2026-12-13. **Stage I accepted; Stage II in development; Stage III deferred.** This is a source and evidence handoff, not a release or production qualification.

## Start here

- Cumulative task branch: `work-2.0-stage2-imap-adapter-audit`.
- Last tested source revision: `38c6d6b449abc215330bbfdfda333df60f5443ba`.
- Pre-handoff documentation revision: `49bd743080dcd9d42ce130e966a233b9ae24172e`.
- Exact engine tree: `50d1f7b3001b0a2651f2a008d8ff093656f78848`.
- Integration baseline: `2.0-rework` at `fca88b5ebd40cbf664a4ccfbe6dd23204a91a3bc`. The pre-handoff candidate is 36 commits ahead and zero behind that baseline.
- Accepted UI tree: `af79e31a398e2c1677968e24d939e376acbf6d8f`. The historical UI-final branch remains separate; no UI merge is implied.
- Pinned IMAP fork tree: `298b5a705cedb62ac6c6636608d72dcaaee6c286`. Go 1.27.1. See [repository instructions](../../AGENTS.md) and [architecture](../ITOM-2.0-PLAN.md).

All six recent audit tracks are ancestors of this branch. Their branch-specific CI files and historical commits are retained to preserve reproducibility. Do not select an older task branch as the continuation base. Create a separate task branch/worktree from the handoff branch in accordance with AGENTS.md; no merge or promotion without owner approval.

## Evaluated changes and evidence

| Area | Exact tested revision | Successful CI | Evaluation |
|---|---|---|---|
| Offline report output | `48220c55cb7551050a0c2d7e542fdd14b9533cb5` | [49023101350](https://github.com/Septonious/itom/actions/runs/49023101350) | [Offline verification](offline-verification.md) |
| Snapshot integrity | `e0a5d748adba146206d65e7463190077e914a151` | [49023838568](https://github.com/Septonious/itom/actions/runs/49023838568) | [Persistence integrity](persistence-integrity.md) |
| Session lifecycle | `4c3fdfa4a9185b5d9083fcca38ad137a16c52f10` | [49025560505](https://github.com/Septonious/itom/actions/runs/49025560505) | [Lifecycle](session-lifecycle.md) |
| Estimator edge cases | `a8048ab861d654c90d16bc629f819f536274d62f` | [49026405515](https://github.com/Septonious/itom/actions/runs/49026405515) | [Estimator audit](estimator-audit.md) |
| Estimator profiles | `21bbb6853db962beb9499b11232ecfbfebe1a4ee` | [49027502263](https://github.com/Septonious/itom/actions/runs/49027502263) | [Simulation](estimator-simulation.md) |
| Session data | `0a9cf1c0647658121421b7781857e37ea9e11368` | [49028401033](https://github.com/Septonious/itom/actions/runs/49028401033) | [Session data](session-data-audit.md) |
| Retention resources | `c1faa906ec4317a5f6e3f44d90cb42db4ecd28f9` | [49029344727](https://github.com/Septonious/itom/actions/runs/49029344727) | [Retention audit](retention-audit.md) |
| IMAP adapter lifecycle | `38c6d6b449abc215330bbfdfda333df60f5443ba` | [49030044892](https://github.com/Septonious/itom/actions/runs/49030044892) | [Adapter audit](imap-adapter-audit.md) |

See [change inventory and remaining limitations](codex-change-evaluation.md) for all production-code changes, local contract implications and known gaps.

## Status at transfer

| Subsystem | Verdict |
|---|---|
| Passive estimator | Standalone measurement and offline fixture correctness qualified; production observation provenance not qualified. |
| Session lifecycle | Local ownership/cancellation qualified; actual worker joining and runtime ownership pending. |
| Session data | Local byte and credit contracts qualified; physical memory and actual runtime integration pending. |
| Retention | Local accounting and reference persistence qualified; sustained storage cost and recovery acceptance pending. |
| IMAP adapter | Local lifecycle and existing ordinary-mailbox regressions passed; provider and production resource/field qualification pending. |
| Conductor | Prior reference experiments retained; not finalized or promoted by these audits. |
| Qualification framework | Offline evidence tools retained; independent review and evidence provenance remain open. |
| Production runtime / app integration | Not complete. |
| IP packet classifier / Stage III | Deferred; standalone source not located in the examined branch history. Owner explicitly requested no scratch implementation here. |

## Development handoff

Codex should start with independent review of the current source, exact-revision regression evidence and outstanding limitations, not assume all components are production complete. Preserve the existing contracts and keep scope isolated. The owner has requested the next development/refinement work be done with Codex. The intermediary checkpoint itself is documentation only.

Run the existing local regression commands from `engine/` as described in [continuation](../../continuation.md). Record the actual source and toolchain, test results and any failures; no unsupported readiness or throughput claims. Keep old evidence and protected branches intact. Existing product/field gates in the architecture remain unchanged; no Stage III work before Stage II field acceptance.
