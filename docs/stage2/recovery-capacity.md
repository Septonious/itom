# Stage II recovery and fixed-demand capacity

13 December 2026 · [Previous delivery study](writer-integration.md) · [Results register](results/README.md) · [Plan](../ITOM-2.0-PLAN.md)

**Keep recovery inspection and the study. Hold promotion.** The new reader can account for uncertainty after a local reopen. Four of six missed fixed schedules cannot meet 200 ms given this fixture's demand, service and credit. There is still avoidable waiting to investigate. Standalone integration, device behavior and field acceptance remain open.

## Reopening a mailbox with ambiguous writes

Clean [49e2fbd3](https://github.com/Septonious/itom/commit/49e2fbd3380067f74afb32edfb201911c6f42dd2) · [Report](results/49e2fbd33800.md) · [Manifest](results/49e2fbd33800.json) · [CI](https://github.com/Septonious/itom/actions/runs/49053310179)

[Ledger review](../../engine/carrier/imap/retention/review.go) validates the locally authorized account and generation, snapshots at most 128 records, releases the lock before I/O, then rechecks the ledger. [Mailbox inspection](../../engine/carrier/imap/review_mailbox.go) selects read-only, checks UIDVALIDITY and validates inventory size, ordering and UID ranges before comparing. The four partitions are reservations, terminal evidence only, independent receipt only, and both. A missing known UID overlaps these categories. An extra visible UID cannot establish the identity of a reservation. No retries, deletions, refunds, receipts or decisions about reuse follow from a comparison.

The [TLS test](../../engine/carrier/imap/review_mailbox_test.go) suppresses the final APPEND answer after publication, reads independently and reopens the durable ledger on either side of recording a receipt. A separate fixture oracle checks the exact bytes. Other tests cover interruption, unrelated same-size data, invalid generations, stale inventory, concurrent ledger changes and a full generation. Repeated race tests and the clean shared run passed. Reopening a local database is weaker evidence than a whole-system crash. The caller still has to establish the authorized connection and quiesce conflicting operations. A remote mutation between commands is possible. Preserve uncertainty.

All 19 shared checks passed. Each of 4,284 transition records and the parsed home, cellular and sensitivity sections matched the earlier `13a02ad9259d` run. All four demand CSVs match `9e0d2eda1c02` byte for byte. The combined run correctly exited 1. Its failures remain 6/84 fixed, 0/24 additional, 4/24 alternating and 141/288 writer scenarios. The default CI job covers the shared suite only.

## Effect of CPU scheduling on independent stream rotation

[One Go execution slot, FIFO](results/49e2fbd33800-fifo-cpu1.csv) · [Rotation](results/49e2fbd33800-rotation-cpu1.csv) · [Two slots, FIFO](results/49e2fbd33800-fifo-cpu2.csv) · [Rotation](results/49e2fbd33800-rotation-cpu2.csv)

Use the eight-account independent-stream subset of the loopback TLS pair. At each GOMAXPROCS value compare 7 repeats × 2 directions × healthy or stalled eighth writer, 28 pairs per size. All 28 small-write median and p95 values improved at each setting. Median paired changes were −36.133 and −72.464 ms at one slot, −36.526 and −75.555 ms at two. Bulk median worsened by 7.007 and 8.089 ms respectively. Mixed goodput changed by −0.686 and +0.118 Mbps respectively. These are paired descriptive results on this host. The earlier [contention regression](writer-integration.md) remains relevant. Keep rotation opt-in.

Each quantile below is the median of 14 run-level quantiles per direction, combining the two availability scenarios. Counts are summed. Ordered latency includes wait before admission. Rate is the median for both sizes together per direction, repeated on both size rows. GOMAXPROCS does not pin CPU cores.

| Slots | Grant order | Direction | Bytes | Attempts / verified / lost / late | Min / median / p95 / p99 / max ms | Mixed Mbps |
|---:|---|---|---:|---|---|---:|
| 1 | fifo | up | 1024 | 140 / 140 / 0 / 0 | 1.48 / 37.78 / 81.69 / 81.69 / 81.69 | 189.38 |
| 1 | fifo | up | 65536 | 980 / 980 / 0 / 0 | 2.23 / 59.67 / 101.95 / 111.19 / 111.19 | 189.38 |
| 1 | fifo | down | 1024 | 140 / 140 / 0 / 0 | 1.47 / 37.87 / 83.03 / 83.03 / 83.03 | 190.91 |
| 1 | fifo | down | 65536 | 980 / 980 / 0 / 0 | 2.13 / 60.55 / 102.12 / 111.21 / 111.21 | 190.91 |
| 1 | rotation | up | 1024 | 140 / 140 / 0 / 0 | 0.76 / 1.49 / 4.75 / 4.75 / 4.75 | 192.24 |
| 1 | rotation | up | 65536 | 980 / 980 / 0 / 0 | 2.13 / 67.14 / 102.30 / 111.28 / 111.28 | 192.24 |
| 1 | rotation | down | 1024 | 140 / 140 / 0 / 0 | 0.74 / 1.36 / 4.70 / 4.70 / 4.70 | 191.49 |
| 1 | rotation | down | 65536 | 980 / 980 / 0 / 0 | 1.94 / 66.90 / 102.49 / 111.68 / 111.68 | 191.49 |
| 2 | fifo | up | 1024 | 140 / 140 / 0 / 0 | 0.57 / 37.60 / 78.74 / 78.74 / 78.74 | 193.71 |
| 2 | fifo | up | 65536 | 980 / 980 / 0 / 0 | 1.40 / 59.91 / 101.47 / 109.59 / 109.59 | 193.71 |
| 2 | fifo | down | 1024 | 140 / 140 / 0 / 0 | 0.70 / 37.52 / 78.52 / 78.52 / 78.52 | 193.93 |
| 2 | fifo | down | 65536 | 980 / 980 / 0 / 0 | 1.54 / 60.23 / 101.68 / 110.05 / 110.05 | 193.93 |
| 2 | rotation | up | 1024 | 140 / 140 / 0 / 0 | 0.47 / 0.92 / 3.35 / 3.35 / 3.35 | 193.27 |
| 2 | rotation | up | 65536 | 980 / 980 / 0 / 0 | 1.67 / 66.10 / 101.58 / 109.00 / 109.00 | 193.27 |
| 2 | rotation | down | 1024 | 140 / 140 / 0 / 0 | 0.53 / 0.99 / 3.04 / 3.04 / 3.04 | 193.02 |
| 2 | rotation | down | 65536 | 980 / 980 / 0 / 0 | 1.82 / 65.92 / 101.87 / 109.28 / 109.28 | 193.02 |

## Why reducing clock error cannot fix every home miss

[Study e63244e9](https://github.com/Septonious/itom/commit/e63244e9b9f08105dc6f54e28c9566cf73a707cb) · [Calculation](studies/feasibility_test.go) · [Validation](studies/feasibility.py) · [All 304 directional records](results/e63244e9b9f0-bounds.csv)

This tests the simulated four-hop exchange in [duplex](../../engine/conductor/duplex_test.go). Nothing here establishes a universal minimum for IMAP or a provider. Each one-second constant-service interval begins with all credit free in the optimistic calculation. Ignore competition, pacing, link queues and previous debt. Count only work released in this interval, and cap the completion bound at its end so a later faster phase cannot invalidate it. All phases are lossless. The local timeout is longer than one interval.

* A 4 MiB directional ceiling admits 64 whole 64 KiB writes at once. Half-sized units double the number of slots and the fragments owed per write. The exchange holds credit through a verified receipt.
* One isolated fragment needs time S for two data hops, two 64-byte receipt hops and two publication delays. Round each hop up to the clock, including serialization and half the respective raw RTT. The fixture's publication delay is an integral multiple of the clock. Evaluate at 1 ns for the unquantized estimate and at each actual test quantum.
* For n releases the earliest possible completion of all n is at least `min(end, firstStart + ceil(n / 64) × S)`. At least one credit slot must serve that many fragments in succession. Subtract the nth release time to obtain a lower bound on the largest write delay. A deadline within the interval permits at most `64 × floor((deadline − firstStart) / S)` whole completions. Use the largest deficit over overlapping prefixes once, then add deficits only across disjoint intervals. A low bound cannot establish feasibility.

On the slowest plateau, 30 + 40 ms of raw RTT, 2 × 45 ms of publication and 1.5744 ms of serialization give S = 161.5744 ms for a full block. Eight sources at 19 ms release the 321st write 760 ms after the first. At least six turns require 969.4464 ms. The resulting 209.4464 ms lower bound exceeds the gate even before tick rounding. This gives at least 60 late per direction with staggered releases and 120 aligned over the full minute. More misses are possible. Neither delaying the start of the measurement nor growing the credit ceiling is an acceptable fix.

| Study | Duplex misses | Bound above 200 ms at 1 ns | Bound above 200 ms on test clock |
|---|---:|---:|---:|
| Fixed | 6 / 84 | 4 | 4 |
| Additional | 0 / 24 | 0 | 0 |
| Alternating | 4 / 24 | 0 | 2 |
| Finer holdouts | 6 / 20 | 4 | 4 |

The 100 and 50 µs holdouts keep the fixed schedules and two alternating orders, with an additional 42 ms publication control. All 980,096 writes were confirmed, 23,600 late. Both clocks still miss the 45 ms aligned faster-first alternating schedule. The unquantized bound there is only 190.2976 ms. Investigate waiting between grants and the serialization of aligned groups separately. Do not change the acceptance clock to obtain a pass.

Selected failing rows follow. Period / first are in milliseconds. Zero first means fixed releases. Delay runs from scheduled application release through ordered completion. Rate is the worst complete 10 s window in that direction.

| Clock µs | Period / first | Aligned | Direction | Attempts / replies / lost / late | Min / median / p95 / p99 / max ms | Mbps |
|---:|---|---|---|---|---|---:|
| 250 | 19/0 | false | up | 25256 / 25256 / 0 / 2959 | 127.5 / 148.25 / 208.0 / 215.0 / 219.25 | 219.048 |
| 250 | 19/0 | false | down | 25256 / 25256 / 0 / 2744 | 127.5 / 147.875 / 208.0 / 215.0 / 215.125 | 219.048 |
| 250 | 19/0 | true | up | 25256 / 25256 / 0 / 4192 | 127.5 / 156.0 / 215.5 / 223.5 / 233.0 | 219.048 |
| 250 | 19/0 | true | down | 25256 / 25256 / 0 / 4311 | 127.5 / 156.5 / 215.5 / 223.0 / 228.0 | 218.995 |
| 1000 | 20/19 | false | up | 24000 / 24000 / 0 / 630 | 129.0 / 145.5 / 198.375 / 203.0 / 204.875 | 208.876 |
| 1000 | 20/19 | false | down | 24000 / 24000 / 0 / 630 | 129.0 / 145.5 / 198.375 / 203.0 / 204.875 | 208.876 |
| 1000 | 20/19 | true | up | 24000 / 24000 / 0 / 2145 | 129.0 / 153.0 / 205.0 / 212.0 / 217.0 | 208.876 |
| 1000 | 20/19 | true | down | 24000 / 24000 / 0 / 2085 | 129.0 / 154.0 / 205.0 / 212.0 / 218.0 | 208.876 |
| 250 | 20/19 | true | up | 24000 / 24000 / 0 / 270 | 127.5 / 150.5 / 194.5 / 201.0 / 207.5 | 209.191 |
| 250 | 20/19 | true | down | 24000 / 24000 / 0 / 270 | 127.5 / 150.5 / 194.0 / 201.0 / 207.0 | 209.191 |
| 50 | 19/0 | false | up | 25256 / 25256 / 0 / 2092 | 126.7 / 141.875 / 202.425 / 210.2 / 214.05 | 219.152 |
| 50 | 19/0 | false | down | 25256 / 25256 / 0 / 2165 | 126.7 / 142.375 / 202.825 / 210.2 / 210.875 | 219.152 |
| 50 | 19/0 | true | up | 25256 / 25256 / 0 / 3451 | 126.7 / 153.55 / 210.8 / 219.45 / 227.95 | 219.1 |
| 50 | 19/0 | true | down | 25256 / 25256 / 0 / 3468 | 126.7 / 153.85 / 210.6 / 218.5 / 223.55 | 219.1 |
| 50 | 20/19 | true | up | 24000 / 24000 / 0 / 135 | 126.7 / 149.6 / 191.0 / 197.7 / 205.0 | 209.296 |
| 50 | 20/19 | true | down | 24000 / 24000 / 0 / 120 | 126.7 / 149.6 / 190.85 / 197.7 / 204.1 | 209.296 |

## Reproduction

Use clean `49e2fbd3380067f74afb32edfb201911c6f42dd2` for the first group. Select a new output directory outside the checkout and keep the qualification logs. Run the bounds command at `e63244e9b9f08105dc6f54e28c9566cf73a707cb` with the same engine and fixed fixture. Valid measurements with failed deadlines exit 1. Interrupted or inconsistent studies must be investigated before interpreting the CSV.

```sh
go -C engine test -mod=readonly -race -count=20 -run '^Test(Review|BoundedInventory)' ./carrier/imap/...
for n in 1 2
do
  GOMAXPROCS=$n go -C engine test -mod=readonly -count=7 -v -run '^Test(Independent|Rotating)WriterPair$' ./carrier/imap > "$OUT/cpu$n.log"
  python3 docs/stage2/studies/reader/pair_results.py "$OUT/cpu$n.log" --repeats 7 > "$OUT/fifo-cpu$n.csv"
  python3 docs/stage2/studies/reader/pair_results.py "$OUT/cpu$n.log" --repeats 7 --rotating > "$OUT/rotation-cpu$n.csv"
done
python3 scripts/stage2/qualify.py --with-demand --out "$OUT/review"
```

```sh
python3 -B docs/stage2/studies/feasibility.py --qualification "$OUT/review" --out "$OUT/bounds"
```
