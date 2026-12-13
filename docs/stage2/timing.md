# Stage II · When to interrupt one account

13 December 2026 · [Engine df04d046](results/df04d0464f66.md) · [Optional interruptions 95373fc3](https://github.com/Septonious/itom/commit/95373fc3216c309900788a77c848d09a1b9154b6) · [Bounded postponement bd7b5f32](https://github.com/Septonious/itom/commit/bd7b5f324691bb2be133a86245b075ae36fb1320)

**Keep the scheduling rule experimental.** Under changing command times, waiting up to two seconds for writers to free up reduced late writes by 24.1% with the same number of restarts. Every 10-second directional minimum held or improved in the comparison. Yet 76 of 104 schedules still missed the latency requirement. Under a long slowdown, two seconds can simply move work to the end of a cycle. No automatic restart was added to the engine.

The independent process experiment below also extends the [original sequential recovery test](process-pair.md) to a reader that exits while a writer still owns a command.

## Optional work at constant command times

The [first comparison](studies/headroom_test.go) covers all 64 uninterrupted exclusive-writer schedules of the combined qualification. It keeps original application offers and receiver clocks. There are 40 [previously studied schedules](maintenance.md) and 24 more with 16 or 19 ms command spacing or alternating application periods. Each policy requests 24 restarts per schedule. A completed restart drains both directions, then pays 500 ms of modeled setup. A skipped request stays unfulfilled. No work is dropped from the offered payload.

* **Fixed** starts every request.
* **Writers** counts how long actual commands were occupied in the preceding second in each direction. At seven or more writer-seconds on either side, taking one writer away from eight would leave no margin under the observed load. The policy skips the request. The test observes occupancy before processing completions. It never reads future arrival or service times.
* **Both** also requires four complete recent 250 ms decisions with verified progress, no uncertainty, late, overdue or timed-out work, full credit limit and average outstanding bytes below seven eighths of the limit in both directions. It uses passive history. The last full tick ends 250 ms before the decision. This sampling assumption belongs to this simulation.

| Policy | Schedules missed | Restarts completed | Deferred | Schedules with zero restarts | Late writes | Highest delay, ms |
|---|---:|---:|---:|---:|---:|---:|
| No interruptions requested | 7/64 | 0 | 0 | 64 | 42,369 | 240 |
| Fixed | 17/64 | 1,536 | 0 | 0 | 296,419 | 2,029 |
| Writers | 9/64 | 1,248 | 288 | 12 | 43,608 | 244 |
| Both | 8/64 | 778 | 758 | 14 | 42,639 | 240 |

All arms delivered 2,974,208 of 2,974,208 writes with zero loss. The minimum over all 10-second windows was 154.875 Mbps. In the 24 additional schedules, misses were 8, 4 and 3 in the fixed, writers and combined arms. The combined check deferred 470 additional actions to avoid 969 additional late writes. It can starve a busy account. These results only support studying deferrable work. Safety deadlines, forced recovery, mandatory rollover and account limits cannot be postponed on this evidence.

[All 384 rows](results/95373fc3216c-headroom.csv) include the complete ordered, observer, admission and wait distributions. In each 24-character record Y means started, W means skipped due to occupancy and C means skipped due to credit or recent evidence. Restart data appear on both direction rows. Count one row per schedule for restart totals.

## Equal work under changing command times

[The second comparison](studies/reschedule_test.go) holds all 2,496 restarts per policy and the same 4,992,000 application writes per policy. Each 60-second run has three 20-second cycles. Each path is due once in each cycle at seconds 10 through 17, with at most one start per second. The setup charge is again 500 ms after both directions drain. The two-second limit is an experiment, with no change to the 200 ms delivery gate. Commands keep their duration at admission.

Each source writes 64 KiB every 20 ms on eight accounts per direction. The grid is 1 ms or 250 µs, the store input is 40 or 45 ms, and releases are aligned or staggered. Normal command occupancy is 12 ms. In each indicated interval it is 20 ms on upload alone, download alone or both. The baseline has eight cases. Each slowdown adds 24. No simulation injects real IMAP traffic.

1. Fixed begins at the requested time.
2. Blind moves all starts two seconds later regardless of conditions.
3. Passive examines the previous second of actual writer occupancy. It waits if at least seven writer-seconds are occupied in either direction, preserving order. At two seconds of delay it must start the next request. It never catches up by overlapping interruptions.

| Rule | Cases missed | Restarts completed | Delayed | Starts under pressure | Writes late | Lost | Minimum 10 s Mbps | Max ms |
|---|---:|---:|---:|---:|---:|---:|---:|---:|
| Fixed | 97/104 | 2,496 | 0 | 1,080 | 876,149 | 0 | 194.983 | 858 |
| Blind | 76/104 | 2,496 | 2,496 | 1,080 | 726,085 | 0 | 195.297 | 841 |
| Passive | 76/104 | 2,496 | 1,440 | 792 | 664,800 | 0 | 195.297 | 841 |

All writes were verified. The difference between passive and blind was 61,285 late writes, or 8.4%. All 21 recovered cases relative to fixed occurred when the slowdown ended at second 12. A fixed two-second shift recovered those same cases. The passive decision's additional value showed up in the number of late writes during other phases.

| Slow interval in each cycle | Cases | Misses fixed / blind / passive | Late fixed | Late blind | Late passive |
|---|---:|---:|---:|---:|---:|
| None | 8 | 1 / 1 / 1 | 24 | 24 | 24 |
| [8, 12) | 24 | 24 / 3 / 3 | 77,675 | 72 | 72 |
| [13, 17) | 24 | 24 / 24 / 24 | 237,003 | 237,313 | 189,928 |
| [8, 20) | 24 | 24 / 24 / 24 | 463,548 | 376,877 | 376,877 |
| [17, 20) | 24 | 24 / 24 / 24 | 97,899 | 111,799 | 97,899 |

### Matched directional examples

These cases use a 250 µs grid, 40 ms store input, aligned application bursts and simultaneous slowdowns in both directions. All delays in ms start at the application offer and include ordered delivery. The last column is the minimum receiver rate in any complete 10-second interval starting after the five-second ramp.

| Interval | Rule | Direction | Attempts | Verified | Lost | Late | Min | Median | p95 | p99 | Max | Mbps |
|---|---|---|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|
| [13, 17) | blind | up | 24000 | 24000 | 0 | 6582 | 117.5 | 142.5 | 391.5 | 437.5 | 460 | 203.057 |
| [13, 17) | blind | down | 24000 | 24000 | 0 | 6598 | 117.5 | 142.5 | 392 | 437.5 | 460 | 203.057 |
| [13, 17) | fixed | up | 24000 | 24000 | 0 | 6589 | 117.5 | 142.5 | 391.5 | 436.5 | 456.5 | 203.057 |
| [13, 17) | fixed | down | 24000 | 24000 | 0 | 6601 | 117.5 | 142.5 | 392 | 437 | 456.5 | 203.057 |
| [13, 17) | passive | up | 24000 | 24000 | 0 | 4698 | 117.5 | 141.5 | 242 | 281.5 | 302 | 206.36 |
| [13, 17) | passive | down | 24000 | 24000 | 0 | 4697 | 117.5 | 141.5 | 241.5 | 281.5 | 302.5 | 206.36 |
| [17, 20) | blind | up | 24000 | 24000 | 0 | 3354 | 117.5 | 139.5 | 317 | 370.5 | 380.5 | 204.734 |
| [17, 20) | blind | down | 24000 | 24000 | 0 | 3350 | 117.5 | 139.5 | 316.5 | 371 | 380.5 | 204.734 |
| [17, 20) | fixed | up | 24000 | 24000 | 0 | 2987 | 117.5 | 139.5 | 224 | 241 | 242 | 207.67 |
| [17, 20) | fixed | down | 24000 | 24000 | 0 | 2989 | 117.5 | 139.5 | 224.5 | 240.5 | 241.5 | 207.67 |
| [17, 20) | passive | up | 24000 | 24000 | 0 | 2987 | 117.5 | 139.5 | 224 | 241 | 242 | 207.67 |
| [17, 20) | passive | down | 24000 | 24000 | 0 | 2989 | 117.5 | 139.5 | 224.5 | 240.5 | 241.5 | 207.67 |
| [8, 12) | blind | up | 24000 | 24000 | 0 | 0 | 117.5 | 138 | 161.5 | 165 | 166 | 209.243 |
| [8, 12) | blind | down | 24000 | 24000 | 0 | 0 | 117.5 | 138.5 | 161.5 | 165.5 | 166.5 | 209.243 |
| [8, 12) | fixed | up | 24000 | 24000 | 0 | 2340 | 117.5 | 139.5 | 241.5 | 295 | 303.5 | 206.307 |
| [8, 12) | fixed | down | 24000 | 24000 | 0 | 2340 | 117.5 | 139.5 | 241.5 | 295.5 | 303.5 | 206.307 |
| [8, 12) | passive | up | 24000 | 24000 | 0 | 0 | 117.5 | 138 | 161.5 | 165 | 166 | 209.243 |
| [8, 12) | passive | down | 24000 | 24000 | 0 | 0 | 117.5 | 138.5 | 161.5 | 165.5 | 166.5 | 209.243 |
| [8, 20) | blind | up | 24000 | 24000 | 0 | 10441 | 117.5 | 161.5 | 702.5 | 755 | 766 | 196.608 |
| [8, 20) | blind | down | 24000 | 24000 | 0 | 10385 | 117.5 | 161.5 | 700.5 | 755 | 766 | 196.608 |
| [8, 20) | fixed | up | 24000 | 24000 | 0 | 13300 | 117.5 | 243.5 | 767 | 782.5 | 787 | 196.241 |
| [8, 20) | fixed | down | 24000 | 24000 | 0 | 13267 | 117.5 | 243.5 | 767 | 782 | 787.5 | 196.241 |
| [8, 20) | passive | up | 24000 | 24000 | 0 | 10441 | 117.5 | 161.5 | 702.5 | 755 | 766 | 196.608 |
| [8, 20) | passive | down | 24000 | 24000 | 0 | 10385 | 117.5 | 161.5 | 700.5 | 755 | 766 | 196.608 |

[All 624 directional rows](results/bd7b5f324691-reschedule.csv) preserve per-series timings and individual drain durations. Each group of ten decision characters represents the available seconds 10 through 19 of one cycle. Y marks a start below the occupancy threshold, B a start under pressure, W a wait and a dash an unused slot after eight starts. A blind wait ignores occupancy. A pair of directions shares one restart schedule.

Across 208 matched directional rows versus fixed, p95 fell in 101 and held in 107. Minimum throughput increased in 98 and held in 110. Three download maxima increased by 0.25, 0.5 and 1 ms under prolonged upload-only pressure. In one more download row late writes rose from 12 to 15 at 1 ms resolution with 45 ms store, aligned releases and upload slowdown in seconds 13–17. Against blind timing, the passive rule increased late counts in two directions and one maximum rose by 0.25 ms. Keep these regressions visible.

The stress cases are deterministic. Equal work rules out credit for quietly skipping required actions. A deadline can still postpone work toward the end of a slow phase. No mechanism here predicts future changes, cures a common outage or establishes field latency. The command occupancy observed for eight independent test writers cannot establish aggregate carrier headroom. Before any promotion, measure shared capacity, unrelated users, variable command timing and longer pressure with per-account due dates. Keep the default free of automatic interruptions.

## Reproduction

Use the pinned Go toolchain. Run df04d046 for the combined qualification, 95373fc3 for the first comparison and bd7b5f32 for the second. Set OUT to a fresh directory outside the repository. The first four commands return 1 on the complete failing studies. The qualification must still report a shared pass. Reuse an existing verified qualification directory if available.

```sh
GOMAXPROCS=2 python3 -B scripts/stage2/qualify.py --with-demand --out "$OUT/qualification"
GOMAXPROCS=1 python3 -B docs/stage2/studies/headroom.py --qualification "$OUT/qualification" --out "$OUT/headroom"
GOMAXPROCS=1 python3 -B docs/stage2/studies/reschedule.py --qualification "$OUT/qualification" --out "$OUT/timing"
GOMAXPROCS=1 python3 -B docs/stage2/studies/maintenance.py --qualification "$OUT/qualification" --out "$OUT/maintenance"
```

The [optional verifier](studies/headroom.py) compares all 80 earlier fixed-500 directional rows to the measurements at the original demand and checks that complete deferral agrees with the steady case. The [timing verifier](studies/reschedule.py) checks 24 completed actions per schedule, the wait limit, unchanged controls and the original no-slowdown results. All three tools check the engine, shared scripts and replay fixture identity via the prior qualification. The studies are external overlays. An engine code change requires another clean run.

Targeted validation included ten race repetitions of the credit and deadline boundaries, vet, 11 malformed optional transcripts and nine malformed bounded transcripts. The initial timing comparison comprised 80 schedules with two policies. Adding a fixed shift and the 17–20 second case showed that an unconditional wait can worsen later congestion. The first independent analysis command picked up the earlier two-policy Python module in the scratch directory and rejected the expanded case labels. It was rerun with the committed definitions. Both study summaries reproduced. The full old maintenance tables matched at both revisions. The complete optional table also matched at bd7b5f32.

| Raw Go study log | SHA-256 |
|---|---|
| Optional 95373fc3 | `308466b4c5aa3e101c4f9da0a4c99e1d5c30c69987b8cbb6361bc4121785c00e` |
| Required bd7b5f32 | `5d571240ddf6900fae51b6a40e4efbd4c730120a2a561a379c730dc24dcd16e0` |
| Optional repeat bd7b5f32 | `3d3748159b10f9151c5058a0a84cf34b5ca04eff5e6e889657ac97a46d0f3695` |
| Earlier maintenance repeat bd7b5f32 | `65b2b421483f969684d7aa88c9ddadd0e33b08c2195c6c9c29579788224be89d` |

The same-engine [home and cellular tables](results/df04d0464f66.md) remain separate. These tests cover one synthetic device with timed interruptions. They change neither the default engine nor the independent acceptance result.

## Independent reader exit during a live write

13 December 2026 · [Study 1ae4304c](https://github.com/Septonious/itom/commit/1ae4304c2329efa670d43f8b51f22389f4c8a62e) · [Concurrent test](studies/reader/overlap_test.go) · [Original recovery controls](process-pair.md)

A local TLS IMAP fixture allows separate writer and reader processes to operate at the same time. The writer uses the original disk-backed test ledger. Its reader receives the loopback coordinates, test certificate and generation, with no sender state or fault selection. The parent observes each FETCH by UID. After the server accepts body 64 it withholds the APPEND reply. Reader one checks that body, saves and syncs a prefix containing 63 or 64 receipts, then exits with code 74. The parent checks the prefix, launches a fresh reader in the same reader directory and releases the reply. The reader independently discovers the next UID without a wake hint. The replacement stores one copy of each accepted operation in order.

The writer exits with code 73 either just before publishing its last reservation or after the last publication with a missing UID. In the former case the fixture inserts a same-length unrelated message. In the latter case the replacement reader must finish before the last reply is released. Reopening, partial receipt application and duplicate replay use the [original three-pass reconciliation](studies/reader/process_pair_test.go). No request is retransmitted. Each test ends with 128 visible messages, 127 fully confirmed records and 151,808 bytes still charged. No case is eligible for collection.

| Sender exit | Saved receipts | Server FETCH count | Repeated FETCH | Verified records | Receipt only | Unresolved | Unmatched |
|---|---:|---:|---:|---:|---:|---:|---:|
| Before last publication | 63 | 129 | 1 | 127 | 0 | 1 | 1 |
| Before last publication | 64 | 128 | 0 | 127 | 0 | 1 | 1 |
| After last publication | 63 | 129 | 1 | 128 | 1 | 0 | 0 |
| After last publication | 64 | 128 | 0 | 128 | 1 | 0 | 0 |

For this dense test folder the only repeated read was UID 64 with a 63-record prefix. Every other UID was fetched exactly once, including the unrelated final message. Repeated reads added one literal, 1,186 bytes, to the 151,808 literal bytes for a full read. These counts exclude IMAP and TLS framing. The test checks the receipt file, with no claim of exactly-once external application effects.

The original tests passed after extracting common local fixture setup. Initial overlap checks ran once and then three times under race. After adding server-side UID counts all four cases passed ten ordinary repetitions, vet and three shuffled race repetitions with the original cases. Three clean race repetitions per case then passed on 1ae4304c. Ten malformed transcripts were rejected for each of the ordinary and clean race sets. The same revision passed three original process runs, five maintenance runs per direction and 20 reader rechecks under race. The clean overlap log SHA-256 is `e73debfb79e9c2e79a072063f05905037af2fd46449ed3acf80725ff68b52b56`.

```sh
python3 -B docs/stage2/studies/reader/recheck.py --overlap
python3 -B docs/stage2/studies/reader/recheck.py --process-pair
python3 -B docs/stage2/studies/reader/recheck.py --maintenance
python3 -B docs/stage2/studies/reader/recheck.py
```

The parent always survives. This tests one local stream, deterministic fixture bodies, trusted local files and process exit on memory-backed storage. There is no new protocol, test of power loss, live account access, cross-process clock subtraction or RTT measurement. Independent authentication, device persistence, simultaneous bidirectional workloads and receiver backpressure still need separate evidence.
