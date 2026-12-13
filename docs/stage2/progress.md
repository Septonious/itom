# Stage II checkpoint · what works and what remains

13 December 2026 · [Architecture](../ITOM-2.0-PLAN.md) · [Qualification](results/629dfc9660ee.md) · [Writer study](refill.md) · [Results register](results/README.md)

**Current field checkpoint.** The [UI9 field pair](field-guide.md) adds a bounded serial IMAP trial on one dedicated mailbox. [Build and test evidence](field-evidence.md#arm64-field-pair) covers the exact APK, Linux peer and local fixtures. Application traffic, distributed account allocation, eight-account field throughput and phone stability remain unverified. Stage II is open. Stage III is deferred.

## Earlier standalone assessment at 629dfc96

**Estimated coverage was 64/100. Promotion was blocked.** This is a judgment about demonstrated scope using the [previous review's rubric](interim-review.md). It cannot predict elapsed time, field latency or the probability of shipping. Each of the ten rows retains the same five deliverables. A completed local check gets two points, a partial demonstration one, and missing evidence zero. The score rises from 46 because there is now evidence for startup, multi-user grants, restart, receiver timing, shared queues and guarded pacing. A passing unit suite cannot substitute for a working product pair.

## What changed and how to interpret the numbers

**Keep the guarded writer changes and recovery checks in standalone development.** Keep automatic maintenance disabled. The shared qualification and GitHub Actions passed on [629dfc96](results/629dfc9660ee.md). The independent schedules still miss the target. [Subsequent reader evidence](consumer.md#reverse-progress-while-the-upload-reader-is-down) covers interruption of both directions using one local account. A [shared account ledger](consumer.md#one-decision-owner-and-one-account-ledger) also survived repeated missing tags in one process. The [process study](account-budget.md) now puts the two endpoints in separate processes behind the same scheduler. [Replaying ledger evidence](ledger-replay.md) no longer copies the account for an exact repeat. These strengthen the existing partial checks. The score stays at 64 because the coordinator still controls the entire schedule. No live carrier or deployed pair was tested.

* **Latency.** At equal independent demand, [guarded writer timing](refill.md) reduced writes over 200 ms from 614,028 to 555,872 across the 288 physical-writer cases, a 9.47% reduction. Four more cases passed. Of 576 directions, 370 improved at p95 and none got worse at that percentile. Maximum delay got worse in 26 directions by up to 2.75 ms. Keep the adverse cases in every comparison.
* **Capacity.** Minimum ten-second service across those mixed offers changed from 153.302 to 153.249 Mbps. Some schedules offer only about 155 Mbps. This aggregate cannot qualify a 200 Mbps offer. The [lower bound](refill.md) forces a late write in 136 of the remaining 137 failed schedules for their fixed arrivals, clocks, service and byte limits. It is specific to that workload. Timing adjustments alone will not clear this gate.
* **Recovery.** [Joint planning](joint-recovery.md) can fill a vacancy even if the requested account count does not change. Failure stays charged until the owner joins. [Planned retirement](maintenance.md) remains opt-in. The [timing study](timing.md) cut late writes by 24.1% under its separate simulated maintenance workload but still missed 76/104 cases. No automatic scheduling policy was adopted.
* **Resource use.** [Reusable network estimates](rolling-estimator.md) removed the two output allocations after sizing. [Snapshot work](snapshot-cost.md) roughly halved bytes allocated per full encoding at 8,192 records. The median of six mean commit times at that size fell from 4.477 to 3.574 ms on memory-backed storage. That still exceeds the illustrative 3.495 ms per update needed at 200 Mbps in each direction on eight equally loaded ledgers.

In the shared simulation the 60-second bulk phases used eight accounts, a 1 ms observation interval and a 40 ms storage delay. The worst sliding ten seconds of duplex service after the five-second ramp were 242.221 Mbps in each direction. The strict median goal remains unmet. Each row below uses a single clock, in milliseconds. The first row is the admission regression across all workload phases. The following two rows are subsets. Grant-to-receipt timing excludes admission waiting, and observer probes form a separate population.

| Recorded interval | Attempts | Replies | Lost | Over 200 ms | Min | Median | p95 | p99 | Max |
|---|---:|---:|---:|---:|---:|---:|---:|---:|---:|
| Ready to receipt, all writes | 123,279 | 123,279 | 0 | 0 | 118 | 151 | 175 | 180 | 186 |
| Ready to receipt, duplex up | 28,030 | 28,030 | 0 | 0 | 134 | 151 | 176 | 179 | 184 |
| Ready to receipt, duplex down | 28,028 | 28,028 | 0 | 0 | 134 | 151 | 176 | 180 | 186 |
| Grant to receipt, all writes | 123,279 | 123,279 | 0 | 0 | 118 | 134 | 155 | 156 | 157 |
| Observer probes | 1,984 | 1,984 | 0 | 0 | 118 | 134 | 154 | 154 | 155 |

Across the independent fixed, additional, alternating and physical-writer suites, 147/420 cases missed at least one gate. The [complete report](results/629dfc9660ee.md) gives every schedule family, cellular samples and timings. These results remain separate from local TLS accounting and field performance.

## Demonstrated scope

| Area | Checks in the original order | Evidence and largest remaining gap |
|---|---|---|
| A · Qualification | 2 + 2 + 2 + 2 + 1 = 9 | [Clean combined run](workflow.md) preserves red demand results. Additional device, turnover and recovery studies still require separate runs. |
| B · IMAP | 2 + 2 + 2 + 2 + 0 = 8 | [Local TLS commands, cancellation and discovery](imap-discovery.md) work under injected faults. Provider behavior under sustained load remains unknown. |
| C · Retention | 2 + 2 + 2 + 2 + 1 = 9 | [Process boundaries and recovery](history-restart.md) exercise ambiguity, old records and exact release. [Synchronous writes](snapshot-cost.md) still need durable-device timings and crash coverage. |
| D · Session | 2 + 2 + 2 + 2 + 0 = 8 | The [stalled consumer test](consumer.md) verifies isolation across processes and [reader recovery at both credit boundaries](consumer.md#recovery-at-the-credit-boundary). Local ordered and duplicate delivery, fences, bounded reassembly and [worker joins](startup.md) are covered. Authenticated peer recovery after an independent process restart is open. |
| E · Passive estimation | 2 + 2 + 2 + 2 + 0 = 8 | [Measured mailbox stages](local-mailbox-evidence.md) and [reusable snapshots](rolling-estimator.md) have local evidence. Confidence and per-device cost under sustained operation remain open. |
| F · Fixed grants | 2 + 2 + 1 + 1 + 1 = 7 | [Independent home failures](refill.md) and [cellular misses](cell-grants.md) persist. The [order experiment](admission-delay.md) moved misses between streams. Admission waiting remains material. |
| G · Accounts | 2 + 2 + 2 + 2 + 1 = 9 | [Profile ownership](profiles.md), [bounded startup](startup.md), handoff and [turnover](waiting.md) work locally. [Joint feedback and vacancy recovery](joint-recovery.md) improve coverage. A [planned restart](maintenance.md) can preserve the existing mailbox and ledger. An affected device can still wait indefinitely under overload. |
| H · Standalone pair | 2 + 2 + 0 + 1 + 1 = 6 | [Reverse progress during a held upload](consumer.md#reverse-progress-while-the-upload-reader-is-down), [independent loopback readers](timed-pair.md) and [competing workloads](shared-link.md) exercise both directions. A reusable pair with complete matched startup, receiver and recovery evidence is still missing. |
| I · Matched product builds | 0 + 0 + 0 + 0 + 0 = 0 | Owner approval precedes matched server, Android and JNI work, credential lifecycle, signing and rollback. |
| J · Field acceptance | 0 + 0 + 0 + 0 + 0 = 0 | No Stage II field pair or owner acceptance. Historical releases inform workloads only. |

[Loopback demand decisions](feedback.md), [comparable outages](rotation.md) and [independent process evidence](process-pair.md) extend the partial local checks. They leave the sustained runtime, matched product and field requirements open.

The component rows A–F score 49/60. G–J score 15/40. Giving the latter twice the weight gives 79/140, or 56%. The score is sensitive to weighting because the last two stages have no evidence. Keep the existing limits and gates at either weighting.

## Next work in dependency order

1. **Connect evidence to one decision owner.** The [duplex TLS test](duplex-limits.md) covers separate accounts for the two directions, a lost tag and missing counters. Verify the same accounting over independent endpoints. Use a monotonic event order. Separate tagged completion, independently verified bytes and ordered consumption. Reject stale, ambiguous and missing evidence. Verify active, starting and draining roles after every change. Confirm that canceling one worker leaves other users able to progress.
2. **Separate available capacity from interruption.** Keep the fixed eight-writer schedules untouched. Use [overlapping wait measurements](duplex-limits.md) to distinguish physical credit limits from a common outage and the backlog after it. The [planned restart trials](maintenance.md) now include drain and verification costs. The [equal-work test](timing.md) reduced late writes at unchanged restart counts, but missed 76/104 cases. Keep automatic interruption off. Test partial pressure shared across users and simultaneous receiver backpressure. Preserve the shared outage as an adverse control. Report both application delay and receiver delivery in every direction. Keep cellular controls and light traffic in every comparison.
3. **Complete the independent pair.** The [shared budget fixture](ledger-replay.md) now exercises startup, transfer, replacement, exact reconciliation and teardown across processes. Next interrupt the decision owner while the two endpoints are active. Preserve [independent reverse progress](consumer.md#reverse-progress-while-the-upload-reader-is-down) and [the joint budget test](consumer.md#one-decision-owner-and-one-account-ledger) as separate controls. Recover from a missing response without supplying a hint to the new owner. Exercise the same limits with simultaneous users. Record reader readiness, actual start and verification separately so scheduled waiting can be isolated from mailbox service. Record missing and duplicated bytes, command occupancy, late receipts, ordered delivery, service windows and the cost of persistence. Reconcile both endpoint records before accepting a run. Include failure after a write and before acknowledgment, lost wake hints and stalled consumers.
4. **Requalify before promotion.** Keep the shared checks, independent schedules, supplemental tests and owner-only gates distinct. Show matched strict and practical results. No averaging over a failed direction, a smaller offer or an unavailable path. Do not move to the product or field phases until authorized.
