# Stage II · Selecting sparse streams with local TLS workers

13 December 2026 · [Source 89584662](https://github.com/Septonious/itom/commit/89584662491b147f31d3e8bccb0b5f7ebfb8c5a1) · [Qualification](results/89584662491b.md) · [Manifest](results/89584662491b.json) · [Actions](https://github.com/Septonious/itom/actions/runs/49066773796)

**Keep ordinary rotation for sparse traffic.** Choosing the oldest eligible stream increased small-write p95 by roughly 5 ms, mostly before admission. This matters even with all 10,240 writes delivered in time. The [two-user benefit](shared-link.md) under sustained competing demand remains useful experimental evidence. Neither observation warrants a global switch. This source changes test coverage only.

## Design

One machine in an offline Go test ran real TLS IMAP clients against isolated local test mailboxes. Each direction had eight independent writers and readers. The two application streams shared a 4 MiB direction budget. Every ten milliseconds over ten releases, one 1 KiB and seven 64 KiB writes became available. Each command carried exactly one write. The first command held its tagged completion until verified visibility. In one of the two cases per run the last reader lost its wake hint and used a 60 ms fallback. It still served messages. No provider accounts were used.

Eight repeats per processor setting used an alternating policy order, reversed between GOMAXPROCS 1 and 2. Each comparison matches CPU setting, repeat number, direction, notification case and size. There are 32 differences per CPU setting and size. This is wall time under local contention. The test lacks carrier delay, storage durability, real cellular service, remote acknowledgement and a sustained ten-second window.

| CPUs | Size | Ordered p95 change | Sender wait p95 change | Grant to receipt p95 change | Ordered p95 improvements | Mixed rate change |
|---:|---:|---:|---:|---:|---:|---:|
| 1 | 1 KiB | +5.404 ms | +4.846 ms | +0.333 ms | 2/32 | −0.856 Mbps |
| 1 | 64 KiB | +0.347 ms | +0.111 ms | −0.042 ms | 12/32 | −0.856 Mbps |
| 2 | 1 KiB | +4.794 ms | +4.826 ms | +0.141 ms | 0/32 | +0.365 Mbps |
| 2 | 64 KiB | +0.467 ms | +0.597 ms | +0.098 ms | 13/32 | +0.365 Mbps |

Changes are medians of paired differences, timed minus rotating. Percentiles of stages need not sum to the end-to-end percentile. Small-write sender wait p95 never improved in these 64 pairs. Earlier exploratory runs with an overlay at ac9ab1a7 measured +4.844 and +4.992 ms for small ordered p95. Keep those exploratory samples separate.

## Directional results

CSV files for [one CPU rotating](results/89584662491b-1-Rotating.csv), [one CPU timed](results/89584662491b-1-Timed.csv), [two CPUs rotating](results/89584662491b-2-Rotating.csv) and [two CPUs timed](results/89584662491b-2-Timed.csv) include command, receipt, order and waiting time.

Counts sum 16 runs per row. For each timing column below take the median across those runs of the nearest-rank statistic within each run, measured in ms from original release to ordered consumption. The last column uses the median finite rate for both sizes combined in that direction. Repeated rates must only be counted once. Each small group has ten observations, so its p95 and p99 equal its maximum. A late observation exceeds 200 ms. These are local ordered delivery times, separate from simulated RTT and from field results.

| CPUs | Bytes | Direction | Selection | Attempted / verified / lost / late | Min / median / p95 / p99 / max | Mixed Mbps |
|---:|---:|---|---|---|---|---:|
| 1 | 1024 | up | rotate | 160 / 160 / 0 / 0 | 0.847 / 1.578 / 3.939 / 3.939 / 3.939 | 192.512 |
| 1 | 1024 | up | timed | 160 / 160 / 0 / 0 | 1.222 / 6.416 / 7.897 / 7.897 / 7.897 | 188.229 |
| 1 | 1024 | down | rotate | 160 / 160 / 0 / 0 | 0.797 / 1.667 / 4.054 / 4.054 / 4.054 | 196.367 |
| 1 | 1024 | down | timed | 160 / 160 / 0 / 0 | 1.219 / 6.35 / 7.711 / 7.711 / 7.711 | 188.361 |
| 1 | 65536 | up | rotate | 1120 / 1120 / 0 / 0 | 2.298 / 67.074 / 102.133 / 110.519 / 110.519 | 192.512 |
| 1 | 65536 | up | timed | 1120 / 1120 / 0 / 0 | 2.154 / 68.027 / 102.48 / 111.237 / 111.237 | 188.229 |
| 1 | 65536 | down | rotate | 1120 / 1120 / 0 / 0 | 2.521 / 67.107 / 102.507 / 111.791 / 111.791 | 196.367 |
| 1 | 65536 | down | timed | 1120 / 1120 / 0 / 0 | 2.15 / 67.681 / 102.738 / 111.323 / 111.323 | 188.361 |
| 2 | 1024 | up | rotate | 160 / 160 / 0 / 0 | 0.554 / 1.088 / 3.106 / 3.106 / 3.106 | 193.012 |
| 2 | 1024 | up | timed | 160 / 160 / 0 / 0 | 1.103 / 5.912 / 8.116 / 8.116 / 8.116 | 192.334 |
| 2 | 1024 | down | rotate | 160 / 160 / 0 / 0 | 0.614 / 1.077 / 3.23 / 3.23 / 3.23 | 192.422 |
| 2 | 1024 | down | timed | 160 / 160 / 0 / 0 | 1.154 / 5.986 / 7.753 / 7.753 / 7.753 | 192.623 |
| 2 | 65536 | up | rotate | 1120 / 1120 / 0 / 0 | 1.84 / 66.339 / 101.885 / 110.989 / 110.989 | 193.012 |
| 2 | 65536 | up | timed | 1120 / 1120 / 0 / 0 | 1.935 / 66.642 / 101.73 / 111.138 / 111.138 | 192.334 |
| 2 | 65536 | down | rotate | 1120 / 1120 / 0 / 0 | 2.064 / 66.45 / 101.482 / 111.01 / 111.01 | 192.422 |
| 2 | 65536 | down | timed | 1120 / 1120 / 0 / 0 | 1.993 / 66.445 / 102.018 / 111.231 / 111.231 | 192.623 |

The original logs also contain 34 connection warning lines, including 26 broken-pipe lines. In 104 of 128 directional cases the reader call count exceeded the sum of verified messages and completed empty checks. The excess was one call in 71 cases and two in 33. The test cancelled socket leases with the worker loops. An inventory check could still be running after the last accepted body. The counts warrant a separate shutdown test. They do not identify 137 lost payloads. Keep these logs and the original successful delivery results together.

## Alternatives rejected on the two-user simulation

Eight test overlays of [the shared-link replay](studies/shared_link_test.go) at 1e73d754 used the same engine as ac9ab1a7. Each completed the full 228-case comparison and reproduced every rotation control exactly. Each altered only eligibility for the optional age preference. The table shows cap 16. Counts of worse light p95 compare to unmodified age, per class, across the same 216 directional device comparisons. All light writes remained on time. No variant improved the bulk late count.

| Allow early service when | Late bulk | Bulk cases with misses | Worse 500 kbps p95 | Worse 2 Mbps p95 |
|---|---:|---:|---:|---:|
| Existing age rule | 41,905 | 24 | — | — |
| Turn has multiple writes or a full unit | 46,099 | 32 | 61 | 39 |
| Turn has multiple writes | 45,674 | 40 | 198 | 145 |
| Groupable work within 50 ms | 41,909 | 24 | 143 | 17 |
| Groupable work within 250 ms | 41,909 | 24 | 136 | 17 |
| Groupable work within 1 s | 41,909 | 24 | 136 | 17 |
| At least two full units on distinct streams | 41,905 | 24 | 156 | 136 |
| At least three full units on distinct streams | 41,905 | 24 | 159 | 144 |
| Two full streams or a groupable stream | 41,905 | 24 | 142 | 29 |

Keep the simpler ordinary option. Do not introduce a time-based classifier or additional traffic on the basis of this experiment. Independent demand and production integration remain open.

## Reproduction

Use Bash and a clean checkout at the tested source. The local toolchain was Go 1.27.1. The parser from this revision allows one interrupted tail check per reader. Use the historical mode if replaying these logs on a newer parser that requires full shutdown.

```bash
set -eo pipefail
dest=$(mktemp -d)
git rev-parse HEAD > "$dest/source"
test -z "$(git status --porcelain)"
go -C engine test -mod=readonly -c -o "$dest/pair" ./carrier/imap
for cpu in 1 2; do
    for n in {1..8}; do
        if (( (cpu+n)%2==0 )); then order="Rotating Timed"; else order="Timed Rotating"; fi
        echo "$cpu $n $order" >> "$dest/order.log"
        for name in $order; do
            GOMAXPROCS=$cpu "$dest/pair" -test.v -test.count=1 -test.run="^Test${name}WriterPair$" >> "$dest/$cpu-$name.log" 2>&1
        done
    done
    for name in Rotating Timed; do
        python3 -B docs/stage2/studies/reader/pair_results.py --repeats 8 "--${name,,}" "$dest/$cpu-$name.log" > "$dest/$cpu-$name.csv"
        test "$(grep -c '^PASS$' "$dest/$cpu-$name.log")" = 8
    done
done
test -z "$(git status --porcelain)"
git rev-parse HEAD |cmp - "$dest/source"
wc -l "$dest"/*.csv
```

The [reader](studies/reader/pair_results.py) checks run, parent and case completion as well as both directions, every account and each original index. The mixed suite passed three focused race repetitions. Twelve workflow tests passed. The validator rejected 21 deliberately incomplete or duplicated logs. The shared race group now always includes the timed comparison. The shared and independent results are recorded separately in the linked manifest.
