# Stage II · Small writes under writer contention

13 December 2026 · [Shared qualification](results/6b0a390d8bfd.md) · [Manifest](results/6b0a390d8bfd.json) · [Earlier allocation tests](cell-grants.md)

**Keep bounded grouping as an opt-in standalone feature for ordered byte streams.** Fixed four- and eight-writer comparisons found substantial gains when the next physical command was already blocked. On the reserved cellular schedules, the same 150,336 original light writes produced 640 missing and 80,064 late replies in the control, and zero of either with a cap of eight. Still, 22,800 exceeded 200 ms. The speed and latency gates, integration and field validation remain separate.

## What delayed delivery

[Paired diagnostic f2554192](https://github.com/Septonious/itom/commit/f2554192c1be3f47124052d1a8dc5497a3ee1c07) · [Screen](results/f2554192c1be-screen.csv) · [Validation](results/f2554192c1be-validation.csv)

The [diagnostic](studies/cell_bands_test.go) assigns each admitted bulk write to its original ready interval. It follows replies into later phases, keeps missing commands separate, and reconciles all successful delays with the initial sender distribution. Each interval reports the two delays of the same worst write. The cause categories below partition successful replies that took more than 750 ms. Combined means neither part alone exceeded 750 ms. Missing commands are never counted as a zero duration.

| Adaptive floor 4 | Attempts | Lost | Late | Wait alone | Service alone | Both individually | Combined |
|---|---:|---:|---:|---:|---:|---:|---:|
| Screen | 81,591 | 551 | 3,627 | 973 | 112 | 4 | 2,538 |
| Validation | 154,895 | 1,160 | 6,927 | 1,965 | 314 | 5 | 4,643 |

For example, with a 120 ms writer and adaptive floor four, 183 downloads became ready in the first second of the 1 Mbps phase across 32 seeds. Of those, 174 returned, nine were lost and all 174 replies were late. Their minimum, median, p95, p99 and maximum were 1,093 / 1,467 / 2,015 / 3,058 / 3,335 ms. The slowest comprised 2,770 ms waiting and 565 ms in service. A ready-to-receipt measurement is essential.

The first version rejected an empty group. The fixed four-writer, 120 ms control had no new bulk heads ready in [12 s, 13 s). All four initial heads still waited behind light traffic. Empty and all-lost windows now report counts and blank percentiles. The verifier rejected 12 missing, duplicated or altered record variants per matrix. The original 960 directional and 80 pooled records stayed byte-identical.

## Experiments we excluded

Local overlays on [11f3882c](https://github.com/Septonious/itom/commit/11f3882ce25f68d93eeaee8bde449ff2081fd800) reused seeds 4001–4008, 750 ms setup, adaptive minimums 1, 2 and 4. This was screening on previously inspected conditions. At 120 ms, the original 8→12 expansion had reversed to nine accounts by 11.75 s on seed 4001, before the first link change at 12 s. The first expansion happened at 10.5 s. A wider grant cannot establish spare link capacity.

| Above-baseline step at 120 ms | Directional misses / 48 | Lost | Late | Attempts | Opens | Final 5 s up / down Mbps |
|---|---:|---:|---:|---:|---:|---:|
| Existing half-count step | 36 | 319 | 3,117 | 47,063 | 442 | 8.384 / 8.383 |
| One | 30 | 326 | 3,285 | 49,462 | 382 | 8.528 / 8.521 |
| Up to two | 33 | 327 | 3,263 | 49,557 | 386 | 8.519 / 8.532 |
| One near the delay threshold | 30 | 326 | 3,285 | 49,558 | 403 | 8.555 / 8.557 |
| Proportional to remaining delay margin | 30 | 326 | 3,285 | 49,534 | 389 | 8.547 / 8.545 |

Restricting growth when half the window was in use reproduced the one-step result. Combining that condition with the timing margin reproduced the margin result. None helped at 60 ms. Requiring three or four bad ticks below baseline, under half baseline or on sparse completions also produced mixed results. At 60 ms three ticks below baseline reduced misses from 31 to 25 but final upload declined from 9.466 to 9.270 Mbps. At 120 ms it increased late replies to 3,359. No growth or cut variant was selected.

## One stream, one deadline per original write

[5f166e3b](https://github.com/Septonious/itom/commit/5f166e3bdc5cf6d2d1e08b5f8d98e88722a28d6b) · [Admission](../../engine/conductor/stream.go) · [Reference tests](../../engine/conductor/stream_test.go)

A 500,000 bps source averages 61.04 full 1 KiB writes per second. Four occupied writers each returning after 120 ms can serve at most 33.33 commands per second. Five seconds offer 312,500 bytes across 306 writes. With one command per write the idealized occupation time is at least 306 × 0.120 / 4 = 9.18 seconds, ignoring other restrictions. Eight writers in the same scenario have room for 66.67 commands per second. Neither estimate predicts actual provider behavior.

`BeginStream` takes at most 16 whole, already ready writes from a single ordered stream. It immediately offers the largest prefix that fits one unit, current byte credit and pacing allowance. A blocked head still goes through the usual admission code. There is no timer, new queue, extra writer, automatic retry or change to authentication. The caller must enforce a single authorized stream, direction, generation and contiguous offsets, with credit and retention already available. Preserve application boundaries in the sender's measurements. Do not use this for datagrams, control records or independent streams.

Tests checked 2,000 deterministic randomized credit and pacing states per run. Five targeted race repetitions passed. Five single-worker, 250 ms benchmarks of 16 × 1 KiB per command including writer and scheduler settlement measured median 77.95 ns, range 75.14–84.29 ns and zero allocations per operation. This excludes payload copying, serialization, mailbox I/O and device costs.

[Local TLS check 6b0a390d](https://github.com/Septonious/itom/commit/6b0a390d8bfd8e9a3b90bbf80a96562dac549e41) uses [two independent mailboxes](../../engine/carrier/imap/stream_integration_test.go), delivering two groups of three and two writes in reverse order. The receiver discovers its UIDs, checks duplicate inserts and gaps, reconstructs 1,280 bytes and releases credit in three partial reads. A separate committed-but-unacknowledged APPEND preserves the physical charge and retires the writer. The scheduler offsets and expected contents are fixture data. There is no live peer or new wire format. Three ordinary, 25 race and three broader race runs passed.

## Cellular comparison

[Original test 0e31c716](https://github.com/Septonious/itom/commit/0e31c716605c2ae5ee110b9b094089d2d108d720) · [Source coverage b6452313](https://github.com/Septonious/itom/commit/b645231302b9effb206819fbe462fed4cc574aa0) · [Screen](results/b645231302b9-screen.csv) · [Validation](results/b645231302b9-validation.csv)

The [study](studies/cell_stream_test.go) changes only the light phase on a single stream each way. The fixed commands and virtual clocks apply in both arms. Reconstruct each original write's release by byte offset and offered rate, including the partial last write. A lost command loses every covered write. The bulk phase remains ungrouped and closed-loop. Socket counts are fixed at 16 or 32. The exercise models useful bytes and 64-byte receipts and excludes actual provider framing. Identical seeds do not imply identical losses when command counts and timestamps differ.

* Screening used 500 kbps, 60 / 100 / 120 / 160 / 200 ms commands, 4 or 8 writers and seeds 4001–4008. Group caps 1 / 2 / 4 / 8 / 16 produced 22,789 / 6,182 / 0 / 0 / 0 late light writes and 28,557 / 11,214 / 5,952 / 5,456 / 5,480 over 200 ms out of 48,960 per cap. Width eight went forward for validation.
* Validation used 100 / 330 / 850 kbps, 85 / 115 / 185 ms commands, 4 or 8 writers and seeds 8001–8016. The cap of eight reduced light p95 and maximum in 16 of 36 directional combinations. The other 20 stayed identical including bulk. Physical light commands fell from 150,336 to 96,864. Light data received within its phase increased from 97,222,656 to 150,306,816 bytes. No new network demand came from the estimator.

Ready-to-receipt times in ms. Late means over 750 ms. Fixed four writers at 500 kbps with 120 ms commands.

| Direction and cap | Attempts | Replies | Lost | Late | Min | Median | p95 | p99 | Max |
|---|---:|---:|---:|---:|---:|---:|---:|---:|---:|
| Upload 1 | 2,448 | 2,444 | 4 | 2,060 | 144 | 2,213 | 4,177 | 4,340 | 4,411 |
| Upload 8 | 2,448 | 2,448 | 0 | 0 | 144 | 159 | 209 | 215 | 216 |
| Download 1 | 2,448 | 2,446 | 2 | 2,062 | 144 | 2,213 | 4,176 | 4,339 | 4,424 |
| Download 8 | 2,448 | 2,448 | 0 | 0 | 144 | 159 | 207 | 213 | 214 |

## The two bulk p95 regressions

The reserved trials had 12 improved and two worse bulk p95 values. Three maxima worsened. Missing bulk receipts rose from 4,834/570,338 to 5,093/608,452. Late arrivals rose from 32,923 to 33,406. Four-stream sources release new work on admission, so faster admission changes the number and timing of observations. The absolute counts matter even when their fractions improve.

Both p95 regressions occurred at 850 kbps with 185 ms commands and four writers. Across 16 seeds the control issued zero bulk commands during the 20–28 s collapse. Grouping the preceding light writes allowed 685 upload and 695 download commands into that interval. The worst outstanding source wait changed from 19,547 to 2,696 ms up and 19,430 to 1,827 ms down. The time measure spans all four sources for all 40 seconds, including the initial blocked head and the final unadmitted head. In each interval of length `t` between admissions, time waiting longer than 750 ms is `max(0, t − 750 ms)`. Across all reserved combinations, that share decreased from 8,321,256 / 92,160,000 ms (9.03%) to 2,631,791 / 92,160,000 ms (2.86%).

| Bulk direction and preceding cap | Attempts | Replies | Lost | Late | Min | Median | p95 | p99 | Max |
|---|---:|---:|---:|---:|---:|---:|---:|---:|---:|
| Upload 1 | 6,041 | 5,988 | 53 | 283 | 382 | 382 | 728 | 19,321 | 19,904 |
| Upload 8 | 9,908 | 9,778 | 130 | 905 | 180 | 472 | 1,182 | 1,560 | 2,893 |
| Download 1 | 6,159 | 6,117 | 42 | 216 | 375 | 381 | 713 | 19,293 | 19,775 |
| Download 8 | 10,040 | 9,919 | 121 | 877 | 173 | 452 | 1,174 | 1,541 | 2,393 |

Time-based evidence exposes a blind spot in interpreting the control's p95. It does not waive the regressions. The test models individual verified receipts. The [separate multi-stream burst study](bursts.md) includes ordered completion. Neither establishes production acceptance.

## Reproduction and limits

The clean study at b6452313 matched the preliminary stream rows, including all 344 directional phase records. The cellular per-seed, pooled and phase CSVs reproduced the f2554192 controls. The stream parser rejected ten deliberately invalid logs per group. The four-writer, 120 ms comparison passed under the race detector. The original controller's grant failures stayed visible at 111/320 and 335/640. The eight-writer throughput objective continues to apply on the separate 500 Mbps home fixture.

```sh
go -C engine test -mod=readonly -race -count=5 -run '^Test(Stream|Writer|Ready|Device|Target|Profile)' ./conductor ./carrier/imap
GOMAXPROCS=1 go -C engine test -mod=readonly -run '^$' -bench '^BenchmarkStreamGrant$' -benchtime=250ms -count=5 ./conductor
python3 -B docs/stage2/studies/cell_grants.py --streams --out "$OUT/streams"
python3 -B docs/stage2/studies/cell_grants.py --streams --validation --out "$OUT/streams-validation"
python3 -B docs/stage2/studies/cell_grants.py --out "$OUT/grants"
python3 -B docs/stage2/studies/cell_grants.py --validation --out "$OUT/grants-validation"
python3 -B scripts/stage2/qualify.py --with-demand --out "$OUT/combined"
```

Run each on a clean revision and retain the raw log and source hash. The two stream commands are measurement-only. The separate grants and combined qualification commands return nonzero for measured failures. All network operations here used simulated links or local TLS fixtures. No provider testing or production default change is included.

## Unchanged regression controls

At [6b0a390d](results/6b0a390d8bfd.json) all 19 shared checks passed locally and [on GitHub](https://github.com/Septonious/itom/actions/runs/49063430840). The 23 raw log hashes in each combined run were verified. Compared with [11f3882c](results/11f3882ce25f.json), 4,284 transition lines, all shared cellular, sensitivity and home results, and all four independent demand CSVs matched. The misses remain fixed 6/84, additional 0/24, alternating 4/24 and owner schedules 141/288. The opt-in stream test does not replace those controls.
