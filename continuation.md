# ITOM 2.0 continuation

**Stage I accepted · Stage II open · Stage III deferred**

Continue in [work-2.0-stage2-development](https://github.com/Septonious/itom/tree/work-2.0-stage2-development).
Read [working rules](AGENTS.md), the [workflow](docs/stage2/workflow.md), the
[results register](docs/stage2/results/README.md) and the [architecture plan](docs/ITOM-2.0-PLAN.md).
The integration baseline remains `2.0-rework`.

## Next checkpoint

1. Confirm a clean checkout and compare its engine, fork and fixture IDs with the [last measured commit](docs/stage2/results/052a0e4cbb2c.md). Read the [prior cellular evaluation](docs/stage2/cellular-requalification.md) for the comparison and tradeoffs.
2. Investigate sender wait and first-window pressure in the home sensitivity study. Standard home reaches exactly 200 ms. Three variants breach that limit. Keep the 11 cases, all deadlines, prior paced comparison and resource budgets intact. Check cellular loss and delay independently in each direction. The responsive controller remains opt-in.
3. Run targeted tests during edits and the full `python3 scripts/stage2/qualify.py` on a clean checkpoint. Update the register in a following commit. Keep production integration, independent campaign evidence and field acceptance open until separately demonstrated.

## Earlier handoffs

Use the [archive](docs/stage2/checkpoints.md) for exact identities. Older branch and workflow instructions describe their original runs.

**Prior handoff: [Stage II intermediary Codex handoff](docs/stage2/codex-handoff.md).** The prior branch `work-2.0-stage2-imap-adapter-audit` contains the cumulative lifecycle, estimator, session data, retention and IMAP adapter audits. Last tested source `38c6d6b449abc215330bbfdfda333df60f5443ba`; exact engine tree `50d1f7b3001b0a2651f2a008d8ff093656f78848`. The handoff documents are later documentation-only changes. See [consolidated evaluation](docs/stage2/codex-change-evaluation.md) and exact-revision CI links. Do not create a replacement packet classifier here.

**Cellular checkpoint.** [The local refinement](docs/stage2/cellular-refinement.md) at `0c25cf86` was replayed on the handoff as `d52b945b`. This preserves the opt-in controller and its original evidence separately from requalification.

**Earlier experiment:** [Simultaneous cellular recovery](docs/stage2/cellular-recovery.md) pins the tested engine at `7c4ca0d6` on `work-2.0-stage2-cellular`. The responsive controller remains an opt-in standalone candidate with service recovery and increased tail delay. It is not a production verdict.

**Earlier evidence:** [Stage II admission and mailbox evidence](docs/stage2/admission.md) pins `f4cf48af` and builds on [baseline reconciliation](docs/stage2/baseline-reconciliation.md), [local mailbox evidence](docs/stage2/local-mailbox-evidence.md) and [evidence integrity](docs/stage2/evidence-integrity.md). The historical inventory below describes the CP14 integration baseline, not the current task engine. Keep histories intact.

## Integration baseline inventory

The integration branch is `2.0-rework`. It now contains two separate, unconnected source modules:

| Location | Role |
|---|---|
| `app/` | Accepted UI8 compact source; offline UI, no transport |
| `engine/` | Restored CP14 standalone Go foundation |
| `engine/carrier/imap/` | Ordinary authenticated mailbox operations and local reference tests |
| `engine/estimate/`, `engine/session/`, `engine/conductor/` | Bounded reference models and evidence comparisons; not a complete runtime |
| `engine/qualification/`, `engine/internal/strictjson/`, `engine/cmd/` | Independent evidence checks and offline audit tools |
| `src/` and existing archives | Existing legacy implementation and reference material; unchanged |
| `docs/stage2/` | CP14 handoff, archive manifest and independent audit |
| `docs/ITOM-2.0-PLAN.md` | Reconciled three-stage architecture |
| `AGENTS.md` | Working rules |

No source from the divergent Flight branch is silently promoted. UI/engine integration is not implemented. Existing rollback source is protected.

## Historical checkpoints

| Reference | Revision |
|---|---|
| Accepted UI8 build | `d8f1077379455fe2b3fa1015a1bb369ad1f571b4` |
| UI8 owner acceptance | [a9fc285](https://github.com/Septonious/itom/commit/a9fc28524ef007dfe54202cb84ab81f75edb507a) |
| Recovered CP14 source | [8733238](https://github.com/Septonious/itom/commit/8733238fd0832e20e5ace8deaf03fb9399268ba6) on `work-2.0-stage2-imap-qualification` |
| Divergent Codex review | [e87a5e7](https://github.com/Septonious/itom/commit/e87a5e7cf980b5db3d932c380eeb246a5fa6fe3d) on `work-2.0-stage2-recheck` |
| Original Claude plan | [source](https://github.com/Septonious/itom/blob/cd7015c7a6d0de13726f09205265b07f6571fed3/docs/ITOM-2.0-PLAN.md) |
| Earlier ChatGPT plan | [source](https://github.com/Septonious/itom/blob/c9892df1078d6161d7450ffcb0363d14713f85cd/docs/ITOM-2.0-PLAN.md) |
| Protected rollback | `cc871c95b4157c7ad113532da1eb2c8fbb792a04` |

Exact CP14 engine tree `fec76237defdc6e3361e94abae8ee6e519ac726e` (66 files), pinned IMAP fork tree `298b5a705cedb62ac6c6636608d72dcaaee6c286` (117 files), accepted UI tree `af79e31a398e2c1677968e24d939e376acbf6d8f`. The source was recovered from archive SHA-256 `119eab89b4f98a650b5e875188b9b4534b70e21990a41c3b7ffa827dc99584be`; all 294 archive entries verified. The historical archive manifest in docs includes evidence files not checked into Git. Full logs and the original ZIP are retained as separate artifacts, not included in this source-only import.

## Earlier qualification and remaining gaps

Read [independent requalification](docs/stage2/independent-requalification.md) and [CP14 handoff](docs/stage2/cp14-handoff.md). CP14 passed 158 original tests, 20 short race repetitions and vet. Recheck passed 123 original tests, full and short race tests and vet. Both are reference/correctness results. CP14 fails six additional audit checks: account totals, two outage-boundary cases, retained timing freshness, redundant snapshot writes and strict paired-comparison accounting. The recheck fixes the first five but lacks CP14's strict paired-comparison component and other later evidence tools.

The earlier reconciliation branch includes the six audit corrections and selectively reconciles the flight controller with CP14's estimator and evidence tooling. Independent review remains open. Next examine abrupt rate drops under independent schedules, retry and recovery across a full process restart, and competing grants. Keep the existing paired tests and the prior paced mode for comparison. Do not infer end-to-end performance from virtual-link or local mailbox measurements. Complete production session, authorization, privacy, resource and lifecycle reviews remain outstanding, as do independent comparative evidence and field acceptance. Do not advance to Stage 3 before Stage 2 field acceptance.

The historical offline toolchain archive SHA-256 is `4ef012186c8d1cd078f60ce37fa16823af4ee20c4faf779d583ee28bc7519fba`. Toolchain binaries stay outside Git.
