# Stage II · Multi-device decisions and recovery

13 December 2026 · [Latest combined run](results/5fa0e8a3d13c.md) · [All 1,440 directional rows](results/5fa0e8a3d13c-coverage.csv) · [Waiting order](waiting.md) · [Decision register](results/README.md)

**A failed account can now be replaced while the target stays constant.** A second change prevents an identical queued request from retiring a healthy device and reduces needless moves when a shared account fails. Existing stream delay, cellular results and independent demand failures remain unchanged. The changes are standalone and opt-in.

## One decision owner

[The feedback implementation](https://github.com/Septonious/itom/commit/bfc3639bdf4069ed40ae4c5fc96a8a40f2530f03) attaches a dedicated passive estimator to a newly bound flight with `EnableDemand`. Start with half its authorized inventory rounded up. Seed both directions on attachment. The scheduler ticks devices, folds their own aggregate observations, then calls `Profile.ApplyDemand` once for the due group. It uses the actual most recent plans. A device cannot submit a plan from another flight.

All participants must have the same scheduler time and profile revision. Duplicate participants, generation changes, detachment, a stale revision or a grant or settlement after the tick invalidate the batch, even on the same clock reading. An error publishes no partial target or streak. An explicit manual demand change disables the binding. No new probe traffic is generated. This is a single-owner API, without concurrent writers or a background scheduler.

[The two-user TLS test](https://github.com/Septonious/itom/commit/d936a0b77fb453e1ac4401d2dd8c5f5a88830b3e) uses four local mailbox servers and 16 charged roles. Two delayed reads on the left and withheld tagged completions on the right exercise opposing decisions in one round. Across three windows including idle, targets move from 2 and 2 to 1 and 3. Cancellation after independent verification leaves a received record with its exact receipt UID, unknown publication UID and unresolved debt. The other device makes progress while the old lease is still charged. Joining precedes replacement. Role counts go from 16 to 12 to 16 to zero. A stale owner cannot retire its replacement.

Local timings in ms from the clean 5fa0e8a3 regression log follow. Rows represent two observations of the same releases. Each device loads one direction and explicitly declares the other idle. The delayed reads are deliberate. These are process-local TLS timings, with no WAN, product authentication or durable-storage costs.

| Device and endpoint | Attempts | Replies | Lost | Late | Min | Median | p95 | p99 | Max |
|---|---:|---:|---:|---:|---:|---:|---:|---:|---:|
| Left upload verified | 4 | 4 | 0 | 2 | 0.177 | 0.208 | 210.468 | 210.468 | 210.468 |
| Left upload ordered | 4 | 4 | 0 | 3 | 0.177 | 206.252 | 210.468 | 210.468 | 210.468 |
| Right download verified | 6 | 6 | 0 | 0 | 0.163 | 0.242 | 4.806 | 4.806 | 4.806 |
| Right download ordered | 6 | 6 | 0 | 0 | 0.206 | 0.258 | 4.806 | 4.806 | 4.806 |

## Two reproducible faults

1. **Unfilled vacancies.** A failed grant retired immediately but remained in the plan if the feedback target held. Tests first failed with inventories of 1, 2, 3, 4 and 15 accounts. [The repair](https://github.com/Septonious/itom/commit/574aae542d3da401a93110c726827ace6f9e5bb9) reconciles when a due device has a failed planned grant, including a pending or hold decision. Only authorized spares can be selected. Failed accounts require explicit retry. In `TestProfileMailboxVacancy` two authorized accounts share a four-socket budget. A lost APPEND reply blocks reuse until the first lease is joined. The independent audit retains the uncertain record, and the replacement delivers exactly once. With no eligible spare the plan remains short.
2. **Unnecessary turnover.** A new random holdout exposed a lost grant after an unchanged request at PCG(311413, 18), decision index 451. The minimal five-device, three-account test lost device 2's only shared grant. A separate failure case retired two owners where one was sufficient. Both failed on 574aae54. [The fix](https://github.com/Septonious/itom/commit/5fa0e8a3d13c9e31af50f04cb20111c854c69bee) preserves a valid queued plan on identical requests while advancing the revision. Explicit retries and failed planned grants still replan. During sharing only, two devices of one user with equal targets and one grant each can keep an existing loan if the narrower device already retained its only eligible previous loan and the broader device has a primary and an eligible prior loan. Normal matching still checks compatibility. The ordinary profile policy is unchanged.

## Matched recovery study

[The driver](studies/vacancies.py) replays the same [device schedule](studies/vacancies_test.go) on d936a0b7, 574aae54 and 5fa0e8a3 using historical production files. There are 240 cases per source and two directions per case. Five users run 10 or 20 devices. Ten users run 50 devices as an overload control. Fifteen accounts allow either one owner each with 60 total sockets, or explicitly authorized sharing with two owners each and 120 sockets. Every device offers one 4 KiB opportunity per direction per 250 ms tick for 32 ticks. A denied opportunity expires. A granted write that lost its reply is uncertain. Neither becomes a successful sample. Arrival times of 120–190 ms are imposed by the simulation.

Step 4 fails the selected upload on the first or last one or five served devices. Include a no-fault control, two or six ticks of cold setup, at most two concurrent starts, reversal of the demand application order, and a manual replan control. Joins are delayed to the following tick. The table counts only the automatic, forward order for 20 cases per row. Covered means an opportunity was admitted. Each number applies independently to either direction, except for the final two columns. Upload had 48 uncertain writes per row. Download had none. All verified replies were on time by construction.

| Devices | Offered | Covered d936 | Covered 574a | Covered 5fa0 | Denied 5fa0 | Up verified 5fa0 | Down verified 5fa0 |
|---:|---:|---:|---:|---:|---:|---:|---:|
| 10 | 6,400 | 6,076 | 6,292 | 6,292 | 108 | 6,244 | 6,292 |
| 20 | 12,800 | 10,228 | 10,898 | 10,908 | 1,892 | 10,860 | 10,908 |
| 50 | 32,000 | 13,104 | 14,032 | 14,032 | 17,968 | 13,984 | 14,032 |

The new automatic policy improved coverage in 32 of 60 pairs without decreasing it in the rest. The first repair matched an explicit replan. With 20 devices sharing, one early failure and two ticks of setup, preserving the loan raises coverage from 637 to 640 of 640. With six ticks, it raises 633 to 640. Both need one replacement instead of two. Across the 20 cases, new starts fell from 54 to 52.

**Coverage can increase while all affected devices still wait.** With 20 devices, exclusive access, the last five served devices failing and two ticks of setup, coverage rose from 345 to 457 of 640. None of those five delivered again in the remaining 27 ticks. Previously waiting devices received openings first. With sharing, coverage rose from 505 to 613. The affected five delivered 108 of 135 post-failure opportunities per direction, all back by tick 8 after failure (2 s). With six ticks of setup that became 569 total, 64 of 135 and 20 ticks (5 s). At 50 devices neither policy restored the affected devices during the observation window. This study measures availability under a fixed inventory. It cannot establish a bound on time to service, sustained throughput or field latency.

## Regressions and costs

A broader preference for borrowers caused unsolicited turnover at seed 20 step 575 and seed 14 step 628. Five provisional variants (equal, scope, inclusive, local and eligible) also failed the independent holdout that exposed unchanged demand. Equal, local and eligible failed the saturated variant. A primary-compatibility restriction still retired an extra owner. All were discarded. The final policy preserved the original 92,000 decisions' results. It passed the new 108,000-decision holdout and a separate exploratory 108,000-decision saturated variant. The largest wait in the original queued runs was still 281 decisions. Planning decisions have no fixed wall time.

Three 200 ms benchmark repetitions on the local AMD EPYC 9V74 with GOMAXPROCS=2 measured the following warm unchanged decision costs, including passive evidence updates. Startup and changed-plan costs are excluded.

| Devices | Whole round, µs per operation, in run order | Bytes and allocations per operation |
|---:|---|---|
| 1 | 1.988, 1.994, 2.070 | 0, 0 |
| 20 | 38.216, 39.863, 50.342 | 0, 0 |
| 50 | 106.151, 110.579, 115.193 | 0, 0 |

## Verification

The initial decision checks ran ten times and twelve times under the race detector. The joint TLS case passed ten race runs and joined the startup group for three more. The vacancy regression passed twenty race repetitions after repair. The allocation regressions passed five repetitions plus three under race with related cases. All 45 corrupted recovery inputs were rejected. The coverage CSV SHA-256 is `e9063b847969b466d06d7a52138d47a72b4a639613e46c8ab384e45870a9a1f9`.

Use a clean checkout of 5fa0e8a3 with full history and the pinned Go toolchain. Set `OUT` to a fresh absolute path outside the checkout.

```sh
go -C engine test -mod=readonly -race -run '^Test(ProfileMailbox(Joint|Vacancy)|QueuedUnchangedDemand|QueuedPreserveBorrower|ApplyDemand.*|EnableDemand)$' -count=3 ./carrier/imap ./conductor
go -C engine test -mod=readonly -count=1 -run '^Test(GrantTurnover|QueuedAdditionalTurnover)$' ./conductor
GOMAXPROCS=2 go -C engine test -mod=readonly -run '^$' -bench '^BenchmarkProfileDemand$' -benchmem -count=3 -benchtime=200ms ./conductor
GOMAXPROCS=1 python3 -B docs/stage2/studies/vacancies.py --out "$OUT/cohort-final"
python3 -B scripts/stage2/qualify.py --with-demand --out "$OUT/stableFull"
```

The final command exited 1. All 19 shared checks passed with 380 regression tests and eight fuzz seed suites. The independent schedules missed 6/84 fixed, 0/24 additional, 4/24 alternating and 137/288 exclusive-writer cases. For both 574aae54 and 5fa0e8a3, all 23 raw log hashes were checked against their respective manifests. The 4,284 home transition records matched exactly. So did home, cellular, sensitivity and all four independent CSV files. The shared 60 s, 1 ms home model delivered 123,279/123,279 with zero lost or late and min/median/p95/p99/max of 118/151/175/180/186 ms. Both duplex directions sustained a minimum 242.221 Mbps across all ten-second windows after ramp. The stricter median and the independent latency gates are still open. See [admission delay](admission-delay.md) for write-level attribution.
