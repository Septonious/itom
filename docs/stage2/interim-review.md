# ITOM 2.0 · Stage II interim architecture review

13 December 2026 · [Development tip reviewed](https://github.com/Septonious/itom/commit/f98c3925adb517018183ddf09365ed82ad181c51) · [Measured engine](https://github.com/Septonious/itom/commit/ca3312b193e821e45d0dc2acdfbf41c288038455) · [Architecture and gates](../ITOM-2.0-PLAN.md) · [Results register](results/README.md)

**Estimated Stage II completion is 46%. Keep the current engine for standalone development. Hold promotion.** The individual components have good local evidence. The biggest remaining risk is whether two independent endpoints can recover, deliver and account for the same bytes under sustained pressure. Another successful simulation alone would leave that question open.

**Next decision.** Preserve the eight-account throughput. First make fixed-rate failures visible alongside the shared suite, then connect a small, independently observed IMAP sender and receiver in the offline harness. Use that path to identify which delays the engine can actually reduce. Leave UI8, the integration branch and Stage III unchanged.

## 1. Substages and ownership

The plan defines exit criteria without assigning percentages. This review gives each of ten substages five evidence checks. Each demonstrated item at the stated boundary earns two points, each partial item one, and each open item zero. Each line in an evidence cell is one item. The estimate measures demonstrated scope and weights substages equally. Doubling the weight of G–J would give 49/140, or 35%. Future effort and the probability of passing in the field may differ substantially.

| Substage and owner | Demonstrated locally · 2 each | Partial · 1 each | Open · 0 each | Points |
|---|---|---|---|---:|
| A · [Qualification](workflow.md) · `scripts/stage2` and `engine/qualification` | Revision and fixture inventory<br>Input and comparison validation<br>Repeatable regression, race and fuzz runs<br>CI verdict and artifact | — | Automated promotion verdict covering all write schedules | 8/10 |
| B · [Mailbox adapter](imap-adapter-audit.md) · `carrier/imap` | Verified TLS and deadlines<br>Bounded APPEND and read-only FETCH<br>Identity and size checks<br>Fault and cancellation handling | — | Sustained provider behavior and resource limits | 8/10 |
| C · [Retention](retention-audit.md) · `carrier/imap/retention` | Reservation and ambiguous debt<br>Exact UID and UIDVALIDITY reuse rules<br>Idempotent proofs and checked restore | Reconciliation after a local reopen | Whole-process crash, disk and migration qualification | 7/10 |
| D · [Session](session-lifecycle.md) · `engine/session` | Generation and explicit drain<br>Send and consumer credit<br>Bounded ordered reassembly | Worker retirement across components | Authenticated peer lifecycle through restart | 7/10 |
| E · [Estimator](estimator-audit.md) · `engine/estimate` | Size and phase timing<br>Directional counters and freshness<br>Arithmetic and simulation oracles | Local mailbox event ingestion | Confidence and cost on the running pair | 7/10 |
| F · [Fixed-grant admission](admission.md) · `conductor.Flight` | Byte and ticket bounds<br>Directional pacing and feedback | Home latency under fixed demand<br>Cellular recovery with bounded delay | Live estimator-to-decision loop | 6/10 |
| G · Account orchestration · Conductor and lease owner | — | Versioned budget decision for fixed accounts | Per-user allocation<br>Shared device and provider limits<br>Apply, drain and reconcile partial grants<br>Churn and handover trials | 1/10 |
| H · [Standalone pair](local-mailbox-evidence.md) · endpoint runner and independent verifier | — | Cross-component TLS tests<br>Comparative synthetic workloads | Reusable two-endpoint runtime<br>Independent receiver evidence<br>Complete startup and matched campaigns | 2/10 |
| I · Matched product integration · Go server, JNI and Android service | — | — | Matched engine and server build<br>Service and permission handling<br>Readiness and recovery on device<br>Credential lifecycle<br>Signing, migration and rollback | 0/10 |
| J · Field acceptance · release verification and owner | — | — | Home evidence<br>Cellular and rebind evidence<br>Sustained resource and energy results<br>Reconciled client and server records<br>Owner acceptance | 0/10 |

**A–F total 43/60, about 72% of the component scope. G–J total 3/40.** The latter includes work that requires explicit authorization. A zero means the required Stage II evidence is absent. The accepted standalone app belongs to Stage I. Legacy releases and independent classifier experiments earn no integration points here. No score overrides a safety or performance failure.

## 2. Changes reviewed

The reviewed branch is 51 commits ahead of the [integration baseline](https://github.com/Septonious/itom/commit/fca88b5ebd40cbf664a4ccfbe6dd23204a91a3bc). Of these, [14 follow the audit handoff](https://github.com/Septonious/itom/compare/bf498c38472defba195409f1e11a8569ba8c2f91...f98c3925adb517018183ddf09365ed82ad181c51). Only `conductor/flight.go`, `conductor/response.go` and `session/receive.go` changed among non-test engine Go files in those 14 commits. Most recent work improved control behavior and the ability to detect regressions.

| Checkpoint | Benefit | Remaining cost or risk |
|---|---|---|
| [Recovered CP14 and reconciliation](baseline-reconciliation.md) through [audit handoff](codex-change-evaluation.md) | Corrected six contradictory or stale evidence cases. Hardened cancellation, offset credit, snapshot integrity, freshness and mailbox deadlines. | [Storage v2](persistence-integrity.md) reads v1. Older binaries cannot read v2. Rollback needs a tested migration path. |
| [Cellular changes](cellular-requalification.md) · `d52b945b`, `ee801ccd`, `6a213ace` | Original late observer replies fell from 1,666 to 677. Small residual receive tails can release a large backing array. | One more observer loss. Upload p95 including sender delay rose from 693 to 714 ms. Copying tails adds work under the lock. |
| [Shared workflow](workflow.md) · `522e8513` through `052a0e4c` | Preserved three failing home variants and consolidated the qualification route. | The later [fixed-write study](studies/home_writes.py) sits outside the [CI checkout](../../.github/workflows/itom-2-stage2.yml). |
| [Initial pacing](home-pacing.md) · `abcff57d` | Late replies in the eleven sensitivity cases fell from 172 to zero. | Changing publication delay still caused late completions. |
| [Receipt feedback](home-transitions.md) · `2b62a35a` | All 42 transition cases cleared the 200 ms ceiling. | Fifteen exact 200 ms samples on the 1 ms clock left no margin. Fixed-rate late writes rose from 47,834 to 55,625. |
| [Intermittent demand](home-writes.md) · `ca3312b1` | Late writes fell to 40,369, down 27.4%. Of 168 directional comparisons p95 improved in 93 and held in 75. | One maximum rose 0.25 ms and one median rose 1.5 ms. Six fixed and four alternating cases still fail. |

### What actually runs together

- The [TLS flight test](../../engine/carrier/imap/flight_integration_test.go) performs real local mailbox operations with independent readers. It passes references over a local channel, uses `NewFlight`, measures upload and allows twelve 1 KiB units in the three-pair test. The [restart test](../../engine/carrier/imap/flight_restart_test.go) uses `NewResponsiveFlight` with one unit. It reopens storage and the reader while application credit stays live.
- The [wide-window rule](../../engine/conductor/response.go) requires at least 32 units. Neither path above can exercise it. The [estimator fixture](../../engine/carrier/imap/observed_timing_test.go) checks observations. The [budget tick](../../engine/conductor/flight.go) still lacks a runtime connection to a complete passive network model and lease manager.
- The three engine commands, `mailaudit`, `qualcheck` and `qualmanifest`, serve qualification. A validator can reject incompatible observations but cannot establish who collected them. The [UI8 manifest](../../app/client/src/main/AndroidManifest.xml) still has neither internet permission nor a VPN service. This is consistent with the integration boundary.

## 3. What the numbers establish

These are **offline simulations**. The first row measures ready-to-receipt in the standard closed-loop workload. The next three measure whole writes from scheduled release to ordered verification. The last row includes cellular sender wait. Counts are attempts, replies, lost and late. A successful response is late above 200 ms at home or above 750 ms in the cellular comparison. Times are milliseconds. No row substitutes for fresh per-account or Android RTT.

| Selected series | Attempts | Replies | Lost | Late | Min | Median | p95 | p99 | Max |
|---|---:|---:|---:|---:|---:|---:|---:|---:|---:|
| Home standard, 60 s, 1 ms | 123,279 | 123,279 | 0 | 0 | 118 | 151 | 175 | 180 | 186 |
| Fixed 21 ms, aligned, 45 ms publication, upload | 22,856 | 22,856 | 0 | 0 | 129 | 151 | 177 | 178 | 178 |
| Fixed 20 ms, same setup, upload | 24,000 | 24,000 | 0 | 30 | 129 | 153 | 191 | 198 | 203 |
| Fixed 19 ms, aligned, 45 ms publication, download | 25,256 | 25,256 | 0 | 6,951 | 129 | 166 | 229 | 237 | 244 |
| Cellular original, upload ready | 592,077 | 588,130 | 3,947 | 24,724 | 171 | 263 | 714 | 1,356 | 3,565 |

Fixed examples use the 1 ms grid and unsplit 64 KiB writes. See the [complete standard distributions](results/ca3312b193e8.md) and [all directional comparisons](results/ca3312b193e8-writes.csv).

**Why green checks coexist with large spikes.** In the standard saturated test, admitting one unit releases the next. An admission stall postpones demand. In the fixed-rate test the application keeps writing. Queue time remains visible. The standard minimum sampled 10 s service window was 242.378 Mbps. Even the worst fixed example above delivered at least 218.785 Mbps over the sampled windows while 27.5% of its writes were late.

| Fixed period per path | Nominal Mbps each way | Cases passing | Late writes | Largest write RTT, ms |
|---|---:|---:|---:|---:|
| 21, 22, 25 or 27 ms | 155.34–199.73 | 48/48 | 0 | 178 |
| 20 ms | 209.72 | 23/24 | 60 | 203 |
| 19 ms | 220.75 | 7/12 | 40,309 | 244 |

- Eight paths each offer 65,536 bytes per period. The 20 ms set also repeats with two fragments. Across the 84 configurations 40,369 of 3,717,696 writes were late and none were lost. **99.85% of late writes came from the 19 ms trials.** Grouping the same failures by publication cost gives 0 at 40 ms, 759 at 42 ms and 39,610 at 45 ms. These are counts across repeated fixtures, not a forecast of field frequency.
- **The comparison gives no reason for a 150 Mbps cap.** Match 27 ms to 21 ms by clock, publication delay, alignment and direction, keeping 64 KiB units. Across 24 pairs the median change in the slowest sampled window was −44.302 Mbps. The median paired changes in median, p95 and maximum RTT were all zero. Per-pair p95 changes ranged from −1 to +1 ms. These are different source offers. A real rate limiter under identical demand still needs its own comparison.
- None of the 168 primary directional series reached median below 125 ms or p95 at most 150 ms. In the extra grid 24/24 cases passed. Alternating 19 and 21 ms intervals failed 4/24 with 6,150 late writes out of 1,152,000. The faster-first order accounted for 6,030 of them. Averages hide that dependence on order.
- Cellular throughput under load and during the final five seconds retained worst matched ratios of 71.08% and 85.86% across 576 schedules. The four-account fixture holds only 16 units per direction, below the new pacing threshold. Unchanged results demonstrate preservation on that fixture. They leave the transition between large and small windows untested.

### Latency budget

Within one fixed phase, two 40 ms publications plus 35–70 ms of modeled propagation consume 115–150 ms before serialization, clock rounding and queues. Pacing alone cannot give this fixture a 100 ms median. Live provider costs remain unknown.

At a sustained 165 ms turnaround, 4 MiB of credit can support about `4 × 2²⁰ × 8 / 0.165 = 203.36 Mbps` per direction. Sustaining 220.75 Mbps within that ceiling needs average credit turnover in about 152 ms or less. This is a steady-state bound. A 165 ms service p95 does not imply a 165 ms mean. The worst fixed download had 78 ms sender-wait p95 and 165 ms service p95. Measure both on the same writes before attributing delay. Adding their percentiles would misstate the end-to-end p95.

## 4. Recommended checkpoint sequence

The substage letters name the accountable subsystem. They can overlap. Complete the first three steps offline before selecting another pacing change.

1. **A · Make the verdict reproducible.** Keep the original suite and its history intact. Add a separate, required promotion result for 84 fixed, 24 additional and 24 alternating cases. Pin the study, schedule and toolchain identities, check the exact case and direction sets including all 42 transitions, publish failed rows and fail closed on missing records. The current engine should produce a passing shared verdict and a blocked promotion verdict. Check schedule completeness independently of the test process exit code.
2. **B + C + D into H · Prove one complete delivery and restart.** Use two isolated owners and local TLS mailboxes. Replace the test channel carrying message references with receiver discovery. Bind authenticated ownership, generation, direction and mailbox identity before reservation. Track APPEND, visibility, readback, verification, ordered delivery and consumption separately. Inject a lost acknowledgement, duplicate, stale callback, delayed visibility, cancellation and full endpoint restart at each boundary. Require byte-for-byte reconstruction, one credit release, no double delivery, persistent ambiguous debt, bounded worker joins and no false readiness. Preserve verified-before-reuse and disabled automatic folder deletion.
3. **E + F into H · Exercise the controller that was measured.** Start fixed at eight accounts, then run one and four as controls. Feed real operation observations into the [estimator](estimator-simulation.md) and one versioned decision owner. Require both directions, a window of at least 32 units, and evidence that fast pacing actually activates and is revoked. Compare ordinary and responsive admission with identical application release times. Separate genuine gaps from scheduler pauses, a delayed writer and credit starvation. Switch to continuous demand while the two-second faster pacing preference is active. Verify drain, missed ticks, stale observations and pressure suppress it. No new runtime probes, timers, credit or sockets.
4. **F · Optimize the measured source of delay.** Hold releases fixed and compare staggered vs synchronized bursts at 19–21 ms, both alternating orders and unseen delay sequences. Record application queue, grant, publication, read, receipt, head-of-line wait and useful bytes received per operation. Pair timestamps only within a monotonic clock domain. If sender wait dominates, compare earlier withdrawal of fast pacing on verified pressure. If service dominates, first identify the slow leg. Keep 4 MiB per direction and 16 tickets per path. Reject gains that shift delay before measurement, discard work or reduce throughput for negligible tail relief. Repeat cellular drops, loss, asymmetric links and recovery after each change.
5. **G into H · Qualify allocation independently.** Define baseline rounding, minimum grants and fair sharing before activating variable grants. Model five users and twenty devices per profile. Twenty independent requests for eight accounts with four sockets each would total 640 sockets. Enforce a shared provider budget. Track requested, granted and actually usable resources. Test simultaneous arrivals, partial failures, starvation, lease expiry and handover. Require graceful drain, bounded churn, stable recovery and no grant overlap outside the sharing policy. Keep fixed-eight trials fixed.
6. **H · Collect independent evidence.** Drive both endpoints through reusable Go entry points without Android. Record sender and receiver manifests separately. Reconcile attempts, useful bytes, losses, retries, outstanding debt and sample completeness across startup, idle, light bursts, stream churn, duplex load and recovery. Reject missing windows, targets or phases. Compare pinned historical versions only where matched inputs and receiver evidence exist. Label reconstructions separately.
7. **I then J · Integrate only after approval.** Bind the qualified engine through one JNI boundary and a matched server. Publish usable state only after verified progress. Exercise permission denial, process death, credentials, upgrades, rollback and supported device behavior. Obtain controlled IMAP-only home and cellular results and owner acceptance before opening Stage III.

### Optimizations worth measuring before product integration

- **Storage first.** The [previous benchmark](results/ca3312b193e8.md) allocated 1.84 MB per 8,192-record snapshot encode. The clean repeat allocated 1.62 MB on the same code. Repeat in isolation before attributing the difference to code. Measure end-to-end commit latency, sync time, lock wait and disk high-water at realistic mutation rates before choosing a storage change. Preserve corruption rejection, explicit creation and crash recovery.
- **Estimator and telemetry.** An eight-path timing snapshot allocated 90,112 bytes. At four snapshots per second this would allocate 352 KiB/s per instance. Measure actual cadence, retained memory, CPU and wakeups with optional diagnostics on and off. Keep required counters independent of tracing and redact identifiers. Only share immutable snapshots if profiling shows a benefit.
- **Receive memory.** Repeat the [reverse-order and partial-tail benchmarks](cellular-requalification.md) under matched conditions. The earlier roughly 10.6% reverse-order slowdown was provisional. Measure retained heap and lock hold time as well as allocations. Preserve [send and receive invariants](session-data-audit.md).

### Gates that stay in force

Use [the architecture plan](../ITOM-2.0-PLAN.md#4-qualification-and-promotion) for all thresholds. Home uses eight of fifteen accounts, 500/500 Mbps access and a 1 Gbps peer. Practical requires ≥150 Mbps verified each way and ≤200 ms maximum app RTT. A throughput trade toward 150 Mbps requires substantial latency improvement. Aim near 100 ms median and p95 ≤150 ms. Strict separately requires >200 Mbps in each complete post-ramp sliding 10 s window, median <125 ms, ramp ≤5 s and all quiet, account and completeness checks. The fixed replay samples windows at one-second steps. It cannot certify every sliding start or the full [campaign policy](../../engine/qualification/campaign.go).

Cellular requires matched directional comparisons on four accounts with a 70% floor and reported added delay. Startup targets are ≤2 s to first verified byte, ≤3 s on slower providers and ≤5 s fully warm. Keep correctness, standalone comparison, product integration and field acceptance as separate verdicts.

## 5. Verification record

Reviewed `work-2.0-stage2-development` at `f98c3925adb517018183ddf09365ed82ad181c51` with Go 1.27.1. The [engine commit](https://github.com/Septonious/itom/commit/ca3312b193e821e45d0dc2acdfbf41c288038455) and the reviewed revision have identical runtime, tests, studies and shared qualification code.

- Engine `e72725c1ef3219918670c19148c307a7f50bd370`, IMAP fork `298b5a705cedb62ac6c6636608d72dcaaee6c286`, sensitivity fixtures `b96a053fa49b702c4e056274065b40e8e7b5628b`, fixed-write study `a5f72475c5107bd5c5204dd2699e012c32fbea86`.
- Checked all 19 saved log digests against the [previous manifest](results/ca3312b193e8.json) and verified the [standalone CI job](https://github.com/Septonious/itom/actions/runs/49044681169). The clean rerun passed all 19 shared checks including 259 top-level tests, eight fuzz seed suites, 20 short race repetitions and seven timed fuzz targets. See the [local report](results/f98c3925adb5.md) and [manifest](results/f98c3925adb5.json).
- A separate module, vet, uncached full regression and sensitivity repeat reproduced the standard home, cellular and sensitivity summaries. All 42 distinct transition cases passed. All 4,284 transition output records matched, as did 9,874 normalized cellular records with SHA-256 `6d243b953e31de4b90fa573a84a5fac9dc46891effdf94d10ffc8830732d07b9`.
- Replayed the [primary study](studies/home_writes_test.go) on the current code and using `flight.go`, `response.go` and `pacing_test.go` overlays from `abcff57d` and `2b62a35a`. All three returned exit 1. Repeated the [additional and alternating schedules](home-writes.md#additional-checks-after-freezing-the-code) via temporary overlays on the two latest controllers. Each extra grid exited 0 and each alternating order exited 1. All 696 directional rows matched the preserved CSV at published precision. An early read of an unfinished comparison log was discarded and repeated after completion.
- Reproduction starts with `python3 scripts/stage2/qualify.py` and separately `python3 docs/stage2/studies/home_writes.py`. The latter runs the primary 84 cases only. These reruns check reproducibility on the same fixtures. No production integration, live mailbox, historical device rerun or new field measurement occurred.
