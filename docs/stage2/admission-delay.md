# Stage II · When a write misses its deadline

13 December 2026 · [Study source](https://github.com/Septonious/itom/commit/5ee256b22b94b438002732f6284abbc455530f21) · [Reference qualification](results/94c59c0a5d1c.md) · [576 directional rows](results/5ee256b22b94-totals.csv) · [Original service bounds](refill.md)

**Every late write in the exclusive-writer simulation spent time waiting for admission.** Of 13,335,040 whole writes, 13,335,040 were verified, none were lost and 555,872 took more than 200 ms. None exceeded 200 ms in service alone. That result is specific to the simulated access links, publication delays and command holds. It does not identify the cause of late provider responses on a phone.

## Measurement

[The observer](studies/attribution_test.go) records the actual writer and grant time for each 64 KiB block. For source release R, grant A, verified receipt V and previous ordered completion P on the same source stream, the release point is C = max(V, P). The latency C − R is exactly (A − R) + (V − A) + (C − V). A − R includes observation grid, pacing, byte credit and writer availability. No result here separates those four terms. V − A includes the transport and response. C − V is additional delay behind a prior write. Equality at 200 ms is on time.

The reference replay uses eight simultaneous writers in each direction, 4 MiB credit, 16 tickets per writer, 60 seconds of independent offers and a five-second drain. The source stream is the release index modulo eight. Its physical writer can differ. Service times agree as multisets with the original per-writer receipts. The observer runs outside admission decisions and checks complete release counts. The [verifier](studies/attribution.py) requires unchanged reference inputs, the original log digest and exact equality of all 576 directional summary rows, including sliding delivery windows. The 4,608 writer and 4,608 stream series are alternative partitions of the same data. Never add their totals together.

| Writer availability | Writes | Late | Already over at grant | Wait plus service over, each alone within |
|---|---:|---:|---:|---:|
| All available | 2,974,208 | 42,369 | 0 | 42,369 |
| One paused 73 ms | 2,206,208 | 42,399 | 0 | 42,399 |
| One paused 107 ms | 2,974,208 | 45,533 | 0 | 45,533 |
| All paused 73 ms | 2,206,208 | 97,025 | 0 | 97,025 |
| All paused 107 ms | 2,974,208 | 328,546 | 92,340 | 236,206 |
| All | 13,335,040 | 555,872 | 92,340 | 463,532 |

Across these schedules the largest wait was 316 ms and the slowest post-grant service was 167 ms. Ordered delay peaked at 472 ms. The three maxima need not come from one write. The reference had zero holds behind a later-arriving predecessor on its own stream. The [TLS experiment](joint-recovery.md) deliberately changes read order to exercise the other case. The [optimistic fixture-clock bound](refill.md) forces at least 527,455 late writes under the modeled constraints. Removing all waiting would require changing those constraints. The controller cannot assume the receiver has confirmed more bytes than it actually has.

## Position bias

With releases aligned, stream 1 had 32,033 late writes and stream 8 had 43,302 out of 833,440 each. With releases staggered the counts were 32,089 and 31,449. The physical writer partitions also show the difference. In the aligned half writer 1 had 32,442 late of 833,802 and writer 8 had 43,046 of 833,464. Those labels describe schedule position, without evidence of a faster mailbox provider or a better account.

The following aligned example uses 250 µs resolution, 40 ms publication, 20 ms per source group, 20 ms occupancy and a 107 ms individual interruption. Durations include waiting, in ms.

| Direction and stream | Attempts | Replies | Lost | Late | Min | Median | p95 | p99 | Max |
|---|---:|---:|---:|---:|---:|---:|---:|---:|---:|
| Up, 1 | 3,000 | 3,000 | 0 | 0 | 117.5 | 153 | 180.5 | 188.5 | 188.5 |
| Up, 8 | 3,000 | 3,000 | 0 | 144 | 134.5 | 168.5 | 198.5 | 208 | 208 |
| Down, 1 | 3,000 | 3,000 | 0 | 0 | 117.5 | 152.5 | 179.5 | 188.5 | 188.5 |
| Down, 8 | 3,000 | 3,000 | 0 | 143 | 135 | 170 | 197.5 | 208.5 | 208.5 |

The full baseline replay exited 1 with the original 137 misses in 288 schedules. Its raw SHA-256 is `9bffc1b8298fc9e55502e45007d0f2b466f263f46727bac344281bfe67f783f5`. Nineteen malformed or contradictory controls were rejected. The exploratory parser also rejected a still-running file. Wait for the command to finish before consuming its evidence.

## Does sharing the first position help?

[The ordering study](studies/order_test.go) changes only the mapping of aligned releases to logical streams. Within release group g, physical slot j maps to stream j by default, (j + g) modulo 8 under forward rotation, (j − g) modulo 8 under backward rotation, or 7 − j for odd groups under reflection. Slots and groups start at zero. Each stream keeps its own ordered completion frontier. The same receipt and admission sequence is used for every variant. This isolates the effect of tie order when the writes are interchangeable. It gives no permission to reorder bytes within a real TCP stream.

| Order | Attempts | Verified | Lost | Late | Held behind predecessor | Extra late through ordering | Sum of within-group late gaps |
|---|---:|---:|---:|---:|---:|---:|---:|
| Fixed | 6,667,520 | 6,667,520 | 0 | 299,947 | 0 | 0 | 11,275 |
| Forward | 6,667,520 | 6,667,520 | 0 | 299,947 | 0 | 0 | 2,166 |
| Backward | 6,667,520 | 6,667,520 | 0 | 299,948 | 189 | 1 | 2,086 |
| Reflect odd groups | 6,667,520 | 6,667,520 | 0 | 299,950 | 286 | 3 | 2,469 |

For each of 144 aligned schedules in each direction, take the largest minus smallest late count among the eight streams and sum the 288 differences. Forward rotation reduced this gap in 132 comparisons and increased it in none. It transferred misses to streams that previously had few. Across 2,304 stream comparisons, p95 improved in 695 and worsened in 1,433, by up to 17 ms. Maximum latency improved in 442 and worsened in 1,722, by up to 20 ms. In the example above forward rotation gives the following results in ms.

| Direction and stream | Attempts | Replies | Lost | Late | Min | Median | p95 | p99 | Max |
|---|---:|---:|---:|---:|---:|---:|---:|---:|---:|
| Up, 1 | 3,000 | 3,000 | 0 | 82 | 117.5 | 162.5 | 197.5 | 205 | 208 |
| Up, 8 | 3,000 | 3,000 | 0 | 83 | 117.5 | 162.5 | 197.5 | 204 | 208 |
| Down, 1 | 3,000 | 3,000 | 0 | 82 | 117.5 | 160.5 | 192.5 | 205.5 | 208.5 |
| Down, 8 | 3,000 | 3,000 | 0 | 85 | 117.5 | 160.5 | 192.5 | 203.5 | 208.5 |

**Keep the existing order.** No option reduced the total misses. The fairer split alone cannot meet the latency requirement. The next measurement should isolate bytes awaiting independent confirmation, unavailable writers and pacing at the time of each unserved offer. Count overlaps explicitly.

## Reproduction

Use clean checkouts with the pinned toolchain and new directories under an absolute `OUT` outside the repository. First run `python3 -B scripts/stage2/qualify.py --with-demand --out "$OUT/feedbackFull"` on [94c59c0a](https://github.com/Septonious/itom/commit/94c59c0a5d1c56b4a382eb132f6affdad94b7c66). Repeat with `stableFull` on [5fa0e8a3](https://github.com/Septonious/itom/commit/5fa0e8a3d13c9e31af50f04cb20111c854c69bee). Use [5ee256b2](https://github.com/Septonious/itom/commit/5ee256b22b94b438002732f6284abbc455530f21) for the first command below and [fb694d19](https://github.com/Septonious/itom/commit/fb694d19d1038d1158acb57b503c90e63596ca9f) for the second. Each observer checks the matching engine. Run each command separately. Completed campaigns return 1 for the preserved deadline failures. Check the reported counts and hashes before interpreting an exit status.

```sh
python3 -B docs/stage2/studies/attribution.py --qualification "$OUT/feedbackFull" --out "$OUT/attribution"
GOMAXPROCS=1 python3 -B docs/stage2/studies/order.py --qualification "$OUT/stableFull" --out "$OUT/order-final-study"
```

An exploratory build omitted the attribution helper and failed before measurement. The corrected run includes both Go study files. The fixed controls must reproduce every directional summary and stream distribution. In the ordering table, stream 0 is the aggregate of streams 1 through 8.

The clean order replay reproduced the exploratory comparison on all 10,368 rows. Its log SHA-256 is `5514f4a9ab49378bc4ac9a3daecd4b303ea4104561e966e88d9fcbbd6309a7d9`.
