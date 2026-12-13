# Stage II checkpoint · what works and what remains

13 December 2026 · [Architecture](../ITOM-2.0-PLAN.md) · [Qualification](results/df04d0464f66.md) · [Writer study](refill.md) · [Results register](results/README.md)

**Stay in standalone Stage II. Estimated coverage is 64/100. Promotion is blocked.** This is a judgment about demonstrated scope using the [previous review's rubric](interim-review.md). It cannot predict elapsed time, field latency or the probability of shipping. Each of the ten rows retains the same five deliverables. A completed local check gets two points, a partial demonstration one, and missing evidence zero. The score rises from 46 because there is now evidence for startup, multi-user grants, restart, receiver timing, shared queues and guarded pacing. A passing unit suite cannot substitute for a working product pair.

| Area | Checks in the original order | Evidence and largest remaining gap |
|---|---|---|
| A · Qualification | 2 + 2 + 2 + 2 + 1 = 9 | [Clean combined run](workflow.md) preserves red demand results. Additional device, turnover and recovery studies still require separate runs. |
| B · IMAP | 2 + 2 + 2 + 2 + 0 = 8 | [Local TLS commands, cancellation and discovery](imap-discovery.md) work under injected faults. Provider behavior under sustained load remains unknown. |
| C · Retention | 2 + 2 + 2 + 2 + 1 = 9 | [Process boundaries and recovery](history-restart.md) exercise ambiguity, old records and exact release. [Synchronous writes](snapshot-cost.md) still need durable-device timings and crash coverage. |
| D · Session | 2 + 2 + 2 + 2 + 0 = 8 | Local ordered and duplicate delivery, fences, bounded reassembly and [worker joins](startup.md) are covered. Authenticated peer recovery after an independent process restart is open. |
| E · Passive estimation | 2 + 2 + 2 + 2 + 0 = 8 | [Measured mailbox stages](local-mailbox-evidence.md) and [reusable snapshots](rolling-estimator.md) have local evidence. Confidence and per-device cost under sustained operation remain open. |
| F · Fixed grants | 2 + 2 + 1 + 1 + 1 = 7 | [Independent home failures](refill.md) and [cellular misses](cell-grants.md) persist. The [order experiment](admission-delay.md) moved misses between streams. Admission waiting remains material. |
| G · Accounts | 2 + 2 + 2 + 2 + 1 = 9 | [Profile ownership](profiles.md), [bounded startup](startup.md), handoff and [turnover](waiting.md) work locally. [Joint feedback and vacancy recovery](joint-recovery.md) improve coverage. A [planned restart](maintenance.md) can preserve the existing mailbox and ledger. An affected device can still wait indefinitely under overload. |
| H · Standalone pair | 2 + 2 + 0 + 1 + 1 = 6 | [Independent loopback readers](timed-pair.md) and [competing workloads](shared-link.md) exercise both directions. A reusable pair with complete matched startup, receiver and recovery evidence is still missing. |
| I · Matched product builds | 0 + 0 + 0 + 0 + 0 = 0 | Owner approval precedes matched server, Android and JNI work, credential lifecycle, signing and rollback. |
| J · Field acceptance | 0 + 0 + 0 + 0 + 0 = 0 | No Stage II field pair or owner acceptance. Historical releases inform workloads only. |

[Loopback demand decisions](feedback.md), [comparable outages](rotation.md) and [independent process evidence](process-pair.md) extend the partial local checks. They leave the sustained runtime, matched product and field requirements open.

The component rows A–F score 49/60. G–J score 15/40. Giving the latter twice the weight gives 79/140, or 56%. The score is sensitive to weighting because the last two stages have no evidence. Keep the existing limits and gates at either weighting.

## Next work in dependency order

1. **Connect evidence to one decision owner.** The [duplex TLS test](duplex-limits.md) covers separate accounts for the two directions, a lost tag and missing counters. Verify the same accounting over independent endpoints. Use a monotonic event order. Separate tagged completion, independently verified bytes and ordered consumption. Reject stale, ambiguous and missing evidence. Verify active, starting and draining roles after every change. Confirm that canceling one worker leaves other users able to progress.
2. **Separate available capacity from interruption.** Keep the fixed eight-writer schedules untouched. Use [overlapping wait measurements](duplex-limits.md) to distinguish physical credit limits from a common outage and the backlog after it. The [planned restart trials](maintenance.md) now include drain and verification costs. Keep voluntary interruptions off by default and quantify available service before scheduling them. Preserve the shared outage as an adverse control. Report both application delay and receiver delivery in every direction. Keep cellular controls and light traffic in every comparison.
3. **Complete the independent pair.** Run bounded worker startup, transfers, restart, exact retention reconciliation and teardown over separate endpoint processes. Record missing and duplicated bytes, command occupancy, late receipts, ordered delivery, service windows and the cost of persistence. Reconcile both endpoint records before accepting a run. Include failure after a write and before acknowledgment, lost wake hints and stalled consumers.
4. **Requalify before promotion.** Keep the shared checks, independent schedules, supplemental tests and owner-only gates distinct. Show matched strict and practical results. No averaging over a failed direction, a smaller offer or an unavailable path. Do not move to the product or field phases until authorized.
