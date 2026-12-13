# Stage II · writer ownership and independent delivery

13 December 2026 · [Development branch](https://github.com/Septonious/itom/tree/work-2.0-stage2-development) · [Architecture](../ITOM-2.0-PLAN.md) · [Earlier study](imap-discovery.md)

**Keep the changes for standalone work. Hold promotion.** The offline pair can now deliver ordered bytes from independent TLS readers while the matching writer is still awaiting its command result. A complete independent replay continues to show delay under sustained overload and simultaneous pauses. No production service, accounts, credentials or application changes were used.

## Revisions and decisions

| Checkpoint | Scope | Validation |
|---|---|---|
| [21317e95](https://github.com/Septonious/itom/commit/21317e95e5ea77db42323bdeb1b4f59a65829ab7) | Opt-in writer ownership | Race tests on two completion orders, cold, busy and retired writers, stale callbacks, byte and slot limits. [Actions](https://github.com/Septonious/itom/actions/runs/49050033494) |
| [727e28d1](https://github.com/Septonious/itom/commit/727e28d1227bf4f2d589ae935907cba532b7f7fc) | Independent writer replay before pacing refinement | [576 directional records](results/727e28d1227b-owners.csv). No standalone promotion |
| [1df2e105](https://github.com/Septonious/itom/commit/1df2e1052c0874f4f5b284a4fb5d648bbd643230) | Bound extra wait after corroborated occupancy | Writer, pacing and responsive tests under the race detector ×20. Repeated the replay at the next clean checkpoint |
| [5da4e729](https://github.com/Septonious/itom/commit/5da4e729e32336b66db20028bbce48c1b3bb4fe3) | One read-only selection per discovery | [Shared suite](results/5da4e729e323.md) · [Manifest](results/5da4e729e323.json) · [Actions](https://github.com/Septonious/itom/actions/runs/49050561293) |
| [4e653664](https://github.com/Septonious/itom/commit/4e65366415813209477807f418603910e0520576) | Independent duplex TLS fixture with leases | Seven repeats and three race repeats. [Data](results/4e6536641581-pair.csv) · [Actions](https://github.com/Septonious/itom/actions/runs/49051247278) |
| [4f03167c](https://github.com/Septonious/itom/commit/4f03167cd3de216cb3913abde1bc22adf4ba18b6) | Verify dense inventories with one less command | [Paired records](results/4f03167cd3de-pair.csv) · [Shared suite](results/4f03167cd3de.md) · [Manifest](results/4f03167cd3de.json) · [Actions](https://github.com/Septonious/itom/actions/runs/49051452121) |
| [9e0d2eda](https://github.com/Septonious/itom/commit/9e0d2eda1c02a4b5a7a8922884bfda049ae751c5) | Automated independent verdicts and command delay experiment | [Combined report](results/9e0d2eda1c02.md) · [Actions](https://github.com/Septonious/itom/actions/runs/49051963274) · [Manifest](results/9e0d2eda1c02.json) · [Command samples](results/9e0d2eda1c02-cost.csv) |

## 1. Two liabilities per dispatch

[Writer admission](../../engine/conductor/writer.go) runs on the one scheduler. Only a verified ready owner can receive work. A physical completion releases the command slot in `WriterDone`. The independently observed outcome settles flight in `Finish`. Either may arrive first. A timeout does not free the physical owner. Retirement prevents new work and the previous worker must be joined. Rebinding also requires both liabilities to clear. Existing flight constructors retain their previous behavior.

A grant uses the preferred path or the next eligible path within the fixed grant. It cannot authorize another account. The same 4 MiB useful-byte ceiling per direction, 16 receipt slots per path, pacing and pressure rules apply. When at least two active commands block all choices, the controller can briefly use the existing minimum spacing. This needs recent clean verified progress of at least half the full window, a wide uncapped grant and no elevated threshold. The hold lasts at most two minimum ticks per qualifying observation. It never grants extra credit.

### Fixed and interrupted demand

60 s of duplex traffic and 5 s of drain. Eight sources each write 65,536 bytes at fixed release times. Home uses a 500/500 Mbps link and 1 Gbps peer. Raw write time starts at scheduled release. The independent scripts preserve all failures. The same source can release another write before its previous one completes. The shared closed-loop schedule and the fixed-offer replay answer different questions.

| Independent set | Duplex misses | Attempts | Lost | Late above 200 ms |
|---|---:|---:|---:|---:|
| [Fixed](results/9e0d2eda1c02-fixed.csv) | 6 / 84 | 3,717,696 | 0 | 40,369 |
| [Additional grid](results/9e0d2eda1c02-additional.csv) | 0 / 24 | 1,100,640 | 0 | 0 |
| [Alternating](results/9e0d2eda1c02-alternating.csv) | 4 / 24 | 1,152,000 | 0 | 6,150 |
| [Exclusive writers](results/9e0d2eda1c02-owners.csv) | 141 / 288 | 13,335,040 | 0 | 614,028 |

The initial exclusive-writer run recorded 615,217 late writes and a 488 ms peak. The guarded version cut 1,189 late writes and the peak reached 475 ms. Of 576 directional series, 23 improved their late count and one worsened by three. Six minimum service windows increased. One dropped from 209.086 to 209.034 Mbps in aligned upload with a 1 ms clock, 40 ms publication, 20 ms period, 20 ms writer interval and isolated 107 ms pauses. All minimum service windows and peaks after refinement matched the [earlier writer-choice prototype](imap-discovery.md). The single late-count regression against that prototype was 2,214 to 2,217 on aligned upload, 250 µs clock, 45 ms publication, faster alternating releases first and simultaneous 107 ms pauses at 12 ms command spacing.

The 141 missed cases include **112/112 simultaneous pauses**. No alternative writer exists during those pauses. At 20 ms spacing and a 20 ms offer period, eight writers have a theoretical ceiling of `8 × 65536 × 8 / 0.020 = 209.7152 Mbps` per direction. Exactly that much is offered. A common pause leaves no spare long-term service to clear the queue. With three 107 ms interruptions, maximum observed grant wait reached 319 ms. For aligned 1 ms samples at 40 ms publication, 24,000/24,000 writes per direction completed, 20,000 late each way. Times below and throughout use min / median / p95 / p99 / max in ms.

| Direction | Release to ordered verification | Slowest 10 s Mbps |
|---|---|---:|
| Upload | 119 / 326 / 455 / 474 / 475 | 207.199 |
| Download | 119 / 326 / 456 / 474 / 475 | 207.199 |

The early 1 ms aligned screen also tried suppressing blocked-demand evidence, holding faster spacing for 250 ms, changing credit-only responses, combining holds, and changing the overlap guard. Suppression conflated a busy writer with application silence. The shorter hold expired too early. Credit alone failed to remove the occupancy penalty. The retained change preserves the pressure vetoes. No variant resolved common outages. The normal fixed-rate replay remained unchanged.

## 2. Remove an avoidable read round trip

[ReadNext](../../engine/carrier/imap/next.go) works on one explicitly supplied retention folder. Read-only EXAMINE checks generation and the 128-message inventory limit. When N distinct positive UIDs all lie below UIDNEXT and UIDNEXT = N+1, the inventory has to contain every UID from 1 through N. A reader can directly request the exact next UID. A cursor at UIDNEXT−1 is caught up at that instant. An unknown or non-contiguous range goes through bounded UID SEARCH. An inconsistent count or stale generation fails closed. The exact UID, size, requested section, bounded body and tagged completion are checked before exposing bytes. The caller advances its own cursor only after accepting the verified body.

Five new assertions failed on the previous reader, including unnecessary searches, contradictory counts and a vanished candidate. They now pass. Reader tests also cover an absent UIDNEXT, reconnect, failed enqueue and sparse ranges. The first cost fixture used a literal limit too small for 64 KiB plus message headers. The corrected fixture uses the same 128 KiB local limit as the paired run. Production limits were unchanged.

[Command test](studies/reader/selection_cost_test.go) alternates two read strategies on the same connection and message. A reference ignores the UIDNEXT hint and requires SEARCH. The dense path retains the hint. Three runs × 20 literal bodies of 64 KiB per delay. Every row has 60/60 replies for each method and zero losses. The experiment adds delay to each reader command only. It excludes publication, setup, application delivery and the return trip. **These are local read times. They cannot establish field RTT.**

| Injected ms per command | EXAMINE + SEARCH + FETCH | EXAMINE + FETCH | Median paired saving | Late across both |
|---:|---|---|---:|---:|
| 0 | 0.202 / 0.299 / 0.578 / 0.951 / 0.951 | 0.159 / 0.246 / 0.434 / 0.577 / 0.577 | 0.058 | 0 |
| 6 | 18.746 / 19.013 / 20.078 / 38.601 / 38.601 | 12.526 / 12.703 / 13.265 / 13.412 / 13.412 | 6.279 | 0 |
| 30 | 91.138 / 91.487 / 94.314 / 108.537 / 108.537 | 60.784 / 61.036 / 61.692 / 62.102 / 62.102 | 30.456 | 0 |

## 3. What the local pair exercises

[Peers](../../engine/carrier/imap/pair_peer_test.go) · [Scheduling and checks](../../engine/carrier/imap/pair_scheduler_test.go) · [Evidence validator](studies/reader/pair_results.py)

The test owns two local session lifecycles. Each uses one data writer and one reader per account, with 32 TLS sockets across both endpoints at eight accounts. There is one separate in-memory store per direction and account. A coalesced wake signal conveys no UID or payload. One variant suppresses all wake signals on the last path and gives that test reader a 60 ms fallback ticker. No polling interval is selected for production. The first writer is deliberately held through its first verified read. The second write prefers the occupied owner and has to move to a free writer when one exists. After cancellation the test joins workers, closes sockets, then returns their leases.

In each direction the application releases ten groups of eight messages, 10 ms apart. Each group contains one 1 KiB message and seven 64 KiB messages. Total useful data is 4,597,760 bytes each way. This forces credit reuse. A single-account trial is capped at 1 MiB and the four- and eight-account trials at 4 MiB. Two-stream cases reserve 64 KiB of that existing budget for the small writes. The memory limits apply to logical outstanding bytes. TLS, mail storage, test data, runtime overhead and Go heap usage are separate. A precomputed corpus and a local byte oracle establish message identity. Only accepted data advances the read cursor. The ledger cross-checks each receipt against its eventual command UID and verifies that the passive estimator captured all three timings.

**Boundaries.** All operations use ordinary synthetic mailbox messages on loopback. The sender and receiver share a process and a monotonic clock. The local ledger callback has no persistence. There is no authenticated remote receipt exchange, independent host clock, live provider, production account allocation, controller-driven socket handoff or Android integration in this experiment. Separate application streams are explicitly supplied by the workload. No new classifier or wire representation is involved.

No-action controls matter. At steady local delivery with functioning wakeups, separate buffers alone gave very little change. Under missed notifications on one reader, the median of seven upload run medians for the wait after verification fell from 19.95 to 0.01 ms when small writes belonged to an independent ordered stream. They could still wait at admission behind unrelated bulk writes. This motivated the source scheduling study. No bypass is valid for two offsets in the same ordered stream.

## 4. Scheduling independent streams

[Tested e57a2630](https://github.com/Septonious/itom/commit/e57a263067cb5024b98e5cab21736b2d425103c5) · [Shared and demand checks](results/e57a263067cb.md) · [Manifest](results/e57a263067cb.json) · [Actions](https://github.com/Septonious/itom/actions/runs/49052621634) · [FIFO](results/e57a263067cb-fifo.csv) · [Rotation](results/e57a263067cb-rotation.csv)

[BeginReady](../../engine/conductor/ready.go) accepts a bounded view of at most 64 eligible ordered sources per scheduling group. One slot supplies the next whole write in each stream, or zero when it is not ready. The owner rotates only after a successful grant. There is no payload queue in the controller. An exhausted budget, occupied writer or pending pacing deadline cannot make a smaller write jump ahead of a continuously waiting source every time. The caller must supply stable slots and preserve ordering, authorization, generation, send credit and storage limits. The scheduler shares command turns, with no promise of equal bandwidth. Tests cover sparse views, both directions, invalid inputs, busy owners, recovery from a blocked full-size grant and zero allocations in a repeated 64-slot cycle.

Seven uninstrumented runs per case on the same host. Both variants use **two** independent application streams and the same release times, budgets, data and preferred paths. The FIFO reference offers only the next global write. Rotation offers each eligible stream's next write. This measures whole-write delay on a local TLS fixture, including application ordering. It is not a forecast of RTT on a phone.

The median paired change over 28 comparisons (seven runs × two directions × two notification modes) was **−39.579 ms** for the 1 KiB median and **−80.527 ms** for its p95. All 28 improved. The 64 KiB median rose **7.219 ms**, p95 changed by −0.089 ms and the median change in finite useful rate was −0.492 Mbps. The 1 KiB series has ten observations per run, so nearest-rank p95 and p99 equal its maximum. The reference ran before rotation in each repeat. This was an exploratory comparison with no randomization.

The following table gives **medians of seven per-run statistics**. It sums observation counts, losses and late writes over seven runs. The ordered column is min / median / p95 / p99 / max in ms. The next column gives three medians in ms for release to grant, grant to verified body, and verified body to in-order application consumption. Percentiles do not add. Each rate counts both sizes and appears twice. “Silent” means the last reader receives no wake hints.

| Accounts | Hints | Policy | Direction | KiB | Attempts | Lost | Late | Ordered ms | Wait / receipt / ordering | All sizes Mbps |
|---:|---|---|---|---:|---:|---:|---:|---|---|---:|
| 8 | live | FIFO | down | 1 | 70 | 0 | 0 | 0.60 / 41.44 / 91.26 / 91.26 / 91.26 | 40.46 / 0.44 / 0.01 | 187.30 |
| 8 | live | FIFO | down | 64 | 490 | 0 | 0 | 1.48 / 56.32 / 101.81 / 106.38 / 106.38 | 55.59 / 0.90 / 0.05 | 187.30 |
| 8 | live | FIFO | up | 1 | 70 | 0 | 0 | 0.47 / 40.89 / 91.14 / 91.14 / 91.14 | 40.45 / 0.41 / 0.01 | 187.40 |
| 8 | live | FIFO | up | 64 | 490 | 0 | 0 | 1.18 / 56.22 / 101.46 / 106.28 / 106.28 | 55.58 / 0.87 / 0.04 | 187.40 |
| 8 | silent | FIFO | down | 1 | 70 | 0 | 0 | 1.43 / 33.48 / 69.17 / 69.17 / 69.17 | 33.12 / 0.39 / 0.01 | 201.46 |
| 8 | silent | FIFO | down | 64 | 490 | 0 | 0 | 2.14 / 67.66 / 101.79 / 111.54 / 111.54 | 42.84 / 1.01 / 12.33 | 201.46 |
| 8 | silent | FIFO | up | 1 | 70 | 0 | 0 | 1.55 / 33.50 / 67.23 / 67.23 / 67.23 | 33.11 / 0.40 / 0.01 | 201.39 |
| 8 | silent | FIFO | up | 64 | 490 | 0 | 0 | 2.46 / 66.63 / 102.65 / 111.62 / 111.62 | 42.83 / 1.00 / 11.55 | 201.39 |
| 8 | live | rotate | down | 1 | 70 | 0 | 0 | 0.53 / 0.96 / 1.56 / 1.56 / 1.56 | 0.39 / 0.45 / 0.01 | 186.87 |
| 8 | live | rotate | down | 64 | 490 | 0 | 0 | 1.93 / 66.05 / 101.24 / 106.83 / 106.83 | 65.20 / 0.88 / 0.05 | 186.87 |
| 8 | live | rotate | up | 1 | 70 | 0 | 0 | 0.59 / 0.88 / 1.66 / 1.66 / 1.66 | 0.39 / 0.43 / 0.01 | 187.09 |
| 8 | live | rotate | up | 64 | 490 | 0 | 0 | 2.10 / 66.20 / 101.33 / 106.61 / 106.61 | 65.19 / 0.87 / 0.06 | 187.09 |
| 8 | silent | rotate | down | 1 | 70 | 0 | 0 | 0.49 / 1.08 / 4.60 / 4.60 / 4.60 | 0.70 / 0.45 / 0.01 | 200.76 |
| 8 | silent | rotate | down | 64 | 490 | 0 | 0 | 1.77 / 67.59 / 101.70 / 111.53 / 111.53 | 54.12 / 0.81 / 1.65 | 200.76 |
| 8 | silent | rotate | up | 1 | 70 | 0 | 0 | 0.45 / 1.02 / 4.79 / 4.79 / 4.79 | 0.69 / 0.41 / 0.01 | 199.89 |
| 8 | silent | rotate | up | 64 | 490 | 0 | 0 | 1.40 / 67.70 / 102.01 / 111.52 / 111.52 | 54.12 / 0.87 / 1.66 | 199.89 |

**Tradeoff under contention.** The clean run completed all 2,240 writes per policy in the paired eight-account cells without a late write. Across the full FIFO matrix including one and four accounts, 140/6,720 writes were late. Earlier staging with concurrent CPU-intensive fuzzing recorded 10 late writes for [FIFO](results/e57a263067cb-fifo-contention.csv) and 13 for [rotation](results/e57a263067cb-rotation-contention.csv) in the paired cells. The median change in bulk median was +27.524 ms and the median change in finite rate was −12.749 Mbps. Those staging runs used the candidate source as a Go overlay on 9e0d2eda. Contention was uncontrolled, so these numbers motivate a controlled CPU campaign. The second, quiet, precommit run had zero paired late writes, a +9.741 ms change in bulk median and −0.267 Mbps change in rate. Keep rotation opt-in. The shared simulations and fixed-demand studies exercise their established policies, so they cannot qualify this new scheduling option.

All 4,284 transition output records and the parsed home, sensitivity and cellular series from the shared run matched the 13a02ad9 reference. Re-running the four independent schedules at e57a2630 reproduced each 9e0d2eda CSV byte for byte. The independent failure remains open. The 1 KiB timing gains do not change the sustained demand thresholds.

To reproduce the two scheduling policies on e57a2630, run the following without other CPU-intensive jobs.

```sh
go -C engine test -mod=readonly -count=7 -v -run '^Test(Independent|Rotating)WriterPair$' ./carrier/imap > /tmp/itom-turns.log
python3 docs/stage2/studies/reader/pair_results.py --repeats 7 /tmp/itom-turns.log > /tmp/itom-fifo.csv
python3 docs/stage2/studies/reader/pair_results.py --rotating --repeats 7 /tmp/itom-turns.log > /tmp/itom-rotation.csv
```

## 5. Reproduction

Use a clean checkout of the exact source for each report, with the [pinned Go setup](workflow.md). All checks run on local fixtures. Never point them at production mailboxes.

```sh
python3 scripts/stage2/qualify.py --with-demand
python3 docs/stage2/studies/reader/recheck.py
python3 docs/stage2/studies/reader/recheck.py --cost
go -C engine test -mod=readonly -count=7 -v -run '^TestIndependentWriterPair$' ./carrier/imap > /tmp/itom-pair.log
python3 docs/stage2/studies/reader/pair_results.py --repeats 7 /tmp/itom-pair.log > /tmp/itom-pair.csv
```

The combined run exits nonzero while any required schedule misses. Its report shows both verdicts. The default 19 checks still run independently in Actions. The extended mode requires the study directory and produces four CSV files. Reported loss and late count belong to the exact schedule and observation boundary. Columns ending in `_ms` or timing ranks are milliseconds. `all_sizes_mbps` in the pair records counts both sizes once per direction from start to the last ordered consumption or tagged completion, whichever is later. It repeats across the two size rows. Only the independent simulated studies have ten-second throughput windows. Do not compare finite loopback rates against the sustained home target.

**Experiment notes.** An early in-memory prototype regenerated synthetic literals during admission. This work was removed from the scheduler before the pair checkpoint. In the first cost run the fixture rejected all three payloads before measurement. The first runner test in a staging directory lacked the expected sibling engine directory. Repeating in a matching repository layout passed. None of these attempts supplied timing evidence. The race detector exercises correctness and timing under instrumentation. Its durations are excluded from performance comparisons.

**Next work.** Reconcile ambiguous commands through a cold restart in the paired fixture, including an independently verified receipt preceding a missing APPEND response. Preserve the originally charged bytes until exact ownership and consistent generation evidence are available. Compare the cost of slow, missing and coalesced notifications over longer runs. Keep simultaneous stalls, sustained overload, stale owners and cellular recovery visible. No promotion, automatic deletion or integration follows from this report.
