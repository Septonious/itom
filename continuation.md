# ITOM 2.0 — continuation

**Stage 1 complete; Stage 2 in progress; Stage 3 deferred.** Updated 2026-12-13. This is the current repository navigation and handoff, not a release declaration.

**Current checkpoint** — [Independent Stage II rerun and cellular integration](docs/stage2/cellular-requalification.md) on `work-2.0-stage2-cellular-requalification`. Tested engine `6a213ace`, supplementary home study `522e8513`. Both standard offline suites passed. Three home sensitivity cases exceeded 200 ms. Review sender wait and first-window pressure before promotion. Stage II remains open.

**Prior handoff: [Stage II intermediary Codex handoff](docs/stage2/codex-handoff.md).** The prior branch `work-2.0-stage2-imap-adapter-audit` contains the cumulative lifecycle, estimator, session data, retention and IMAP adapter audits. Last tested source `38c6d6b449abc215330bbfdfda333df60f5443ba`; exact engine tree `50d1f7b3001b0a2651f2a008d8ff093656f78848`. The handoff documents are later documentation-only changes. See [consolidated evaluation](docs/stage2/codex-change-evaluation.md) and exact-revision CI links. Do not create a replacement packet classifier here.

**Cellular checkpoint.** [The local refinement](docs/stage2/cellular-refinement.md) at `0c25cf86` was replayed on the handoff as `d52b945b`. This preserves the opt-in controller and its original evidence separately from requalification.

**Earlier experiment:** [Simultaneous cellular recovery](docs/stage2/cellular-recovery.md) pins the tested engine at `7c4ca0d6` on `work-2.0-stage2-cellular`. The responsive controller remains an opt-in standalone candidate with service recovery and increased tail delay. It is not a production verdict.

**Earlier evidence:** [Stage II admission and mailbox evidence](docs/stage2/admission.md) pins `f4cf48af` and builds on [baseline reconciliation](docs/stage2/baseline-reconciliation.md), [local mailbox evidence](docs/stage2/local-mailbox-evidence.md) and [evidence integrity](docs/stage2/evidence-integrity.md). The historical inventory below describes the CP14 integration baseline, not the current task engine. Keep histories intact.

## 1. Start here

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

## 2. Verified checkpoints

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

## 3. Qualification and remaining gaps

Read [independent requalification](docs/stage2/independent-requalification.md) and [CP14 handoff](docs/stage2/cp14-handoff.md). CP14 passed 158 original tests, 20 short race repetitions and vet. Recheck passed 123 original tests, full and short race tests and vet. Both are reference/correctness results. CP14 fails six additional audit checks: account totals, two outage-boundary cases, retained timing freshness, redundant snapshot writes and strict paired-comparison accounting. The recheck fixes the first five but lacks CP14's strict paired-comparison component and other later evidence tools.

The earlier reconciliation branch includes the six audit corrections and selectively reconciles the flight controller with CP14's estimator and evidence tooling. Independent review remains open. Next examine abrupt rate drops under independent schedules, retry and recovery across a full process restart, and competing grants. Keep the existing paired tests and the prior paced mode for comparison. Do not infer end-to-end performance from virtual-link or local mailbox measurements. Complete production session, authorization, privacy, resource and lifecycle reviews remain outstanding, as do independent comparative evidence and field acceptance. Do not advance to Stage 3 before Stage 2 field acceptance.

## 4. Working procedure

Keep `2.0-rework` as the integration baseline. For follow-up, use a separate task branch from the current checkpoint branch and preserve its exact tested engine tree and evidence. Never force-push or overwrite the archived checkpoints. Pin the source revision, use the matching Go 1.27.1 toolchain and local verified dependency tree. Tests are offline/local fixtures. Run from `engine/`:

```sh
go mod verify
go test -mod=readonly -count=1 -cover -timeout 120s ./...
go vet -mod=readonly ./...
go test -mod=readonly -race -short -count=20 -timeout 180s ./...
```

Record failures and interrupted runs; do not lower or conflate the original qualification targets. The offline toolchain archive is separately preserved, SHA-256 `4ef012186c8d1cd078f60ce37fa16823af4ee20c4faf779d583ee28bc7519fba`. No toolchain or binary artifacts are committed here. No background work is implied.

**Stage 1:** accepted. **Stage 2:** not qualified. **Stage 3:** deferred.
