# Stage II · Receiver windows and estimator cost

13 December 2026 · [Full local report](results/11f3882ce25f.md) · [Manifest](results/11f3882ce25f.json) · [Shared CI](https://github.com/Septonious/itom/actions/runs/49061584013)

**Keep both changes. Hold promotion.** Exact rolling service exposes dips missed by whole-second samples. Reusing the network snapshot eliminates the two output allocations per steady update. Neither result demonstrates a reduction in device latency.

## Network snapshots

[27a7a838](https://github.com/Septonious/itom/commit/27a7a838338371092d06623ef9193e56ad586e97) → [c9acf254](https://github.com/Septonious/itom/commit/c9acf25401908a1aff17948d3c81a3021468703a) · [CI](https://github.com/Septonious/itom/actions/runs/49061243147)

The allocation study now keeps its own network snapshot between decisions. `ModelInto` rewrites the output, including cold, expired and reset slots. A consumer retaining an older model needs independent storage. `Model` keeps that contract. No sharing of mutable storage between devices or concurrent readers is required.

Median of five single-worker 250 ms benchmark runs on Go 1.27.1. Fresh and reused columns use the two APIs at the same revision. Bytes are Go allocations per update, excluding retained caller storage. Reuse measurements are after sizing.

| Paths | Samples | Fresh ns | Reused ns | Fresh B / allocations | Reused B / allocations |
|---:|---|---:|---:|---:|---:|
| 1 | Empty | 1,536 | 780 | 11,776 / 2 | 0 / 0 |
| 1 | Dense | 28,209 | 26,408 | 11,776 / 2 | 0 / 0 |
| 8 | Empty | 11,322 | 6,520 | 96,640 / 2 | 0 / 0 |
| 8 | Dense | 230,314 | 226,544 | 96,640 / 2 | 0 / 0 |
| 15 | Empty | 19,626 | 12,188 | 176,128 / 2 | 0 / 0 |
| 15 | Dense | 457,321 | 422,350 | 176,128 / 2 | 0 / 0 |

At four updates per second, one aggregate scope as used in the study saves 46 KiB/s in transient allocations. Eight independent path slots in one model save 377.5 KiB/s. The dense eight-path CPU ranges overlap at 226,452–243,524 and 220,378–228,115 ns. In the separate timing-only benchmark eight paths cost 104,370 ns before and 97,906 ns after, with the same 90,112 B allocation. Treat the allocation result as the reproducible gain. No battery or mobile CPU estimate follows.

The comparison covered 60 snapshots over cold and populated paths, freshness boundaries and reset. Serialized results matched on both implementations. The seven CSVs for the three allocation groups and two cellular groups (per-seed and pooled) matched [08626660](https://github.com/Septonious/itom/commit/086266601ba1c7beea8b826df461fbbad5cbc4d1) byte for byte on c9acf254. Repeated race checks covered the estimator and controller.

## All starts, measured at the receiver

[11f3882c](https://github.com/Septonious/itom/commit/11f3882ce25f68d93eeaee8bde449ff2081fd800) · [Implementation](../../engine/qualification/windows.go) · [Reference enumeration](../../engine/qualification/windows_test.go)

For each direction, sum verified sink bytes in every complete half-open ten-second window after five seconds of ramp. Between departures from the left boundary, the sum can only increase. Checking the first legal start and one nanosecond after each distinct departing timestamp therefore gives the exact minimum on the simulated clock. Tied arrivals move together. The first minimum wins. The comparison uses integer bytes. The time offset describes a window boundary, with arrival precision still limited to the simulation clock.

The tests compare the linear scan against exhaustive enumeration on 1,000 deterministic series and cover replacement at exactly one window width, tied arrivals, overflow, gaps and invalid input. The home sink timeline must reproduce every pre-existing per-second bucket. The evidence parser checks the earliest start range, byte granularity, clock, duplicate fields and reported rates. A boundary fixture goes from 150.1036544 to 149.9987968 Mbps and fails the practical threshold. Use the historical parser when replaying logs that lack receiver timestamps.

## What changed in the measured data

The combined run passed all 19 shared checks. Independent demand failed with 6/84 fixed, 0/24 additional, 4/24 alternating and 141/288 owner schedules missing at least one gate. The 60-second 1 ms shared home replay recorded 123,279 attempts and 123,279 replies with zero missing or late. Ready-to-receipt RTT in ms was 118 minimum, 151 median, 175 p95, 180 p99 and 186 maximum. The maximum clears 200 ms. The median still exceeds the strict 125 ms limit.

Worst post-ramp ten-second service in Mbps for the same shared replay, before and after checking all starts.

| Direction | Aligned | All starts |
|---|---:|---:|
| Upload | 242.431 | 242.221 |
| Download | 242.588 | 242.378 |
| Duplex upload | 242.431 | 242.221 |
| Duplex download | 242.378 | 242.221 |

Matched against [7a36aa89](results/7a36aa89e7de.md) for shared and demand, and c9acf254 for variable allocation. Log digests matched the manifests on both combined runs. Reconstructing the earlier aligned report matched all 4,284 transition lines after normalizing source line numbers. Home RTT, sensitivity and cellular results reproduced. All previous demand and allocation CSV fields matched after reconstructing the old rounded rate. Cellular grant CSVs were byte-identical across 960 directional rows and 80 pooled summaries.

| Study | Directional rows | Lower minimum | Largest reduction, Mbps |
|---|---:|---:|---:|
| Fixed | 168 | 64 | 0.1572864 |
| Additional | 48 | 17 | 0.1048576 |
| Alternating | 48 | 42 | 0.6291456 |
| Owners | 576 | 436 | 1.9922944 |
| Allocation primary | 128 | 90 | 0.1048576 |
| Allocation additional | 96 | 60 | 0.5242880 |
| Allocation validation | 72 | 43 | 1.0485760 |

In 752 of 1,136 directional rows the exact minimum was lower. None crossed the 150 or 200 Mbps rate thresholds. The biggest correction was 199.1245824 to 197.132288 Mbps. These are measurement corrections on identical offers. Keep the practical speed floor conditional on a substantial latency improvement.

Repeating the [credit calculation](recovery-capacity.md) showed four of six fixed misses were unavoidable even in continuous time under the modeled service and credit limit. Two of four alternating misses have a lower bound only on the quantized clock. Six of twenty finer-clock holdouts missed, four unavoidable on either bound. No miss is waived.

## Reproduction

Use fresh output directories and a clean source with the pinned toolchain. Reproduce the independent nonzero exits as well as the successful checks.

```sh
GOMAXPROCS=1 go -C engine test -mod=readonly -count=5 -run '^$' -bench '^Benchmark(AuditTimingSnapshot|NetworkModel)$' -benchtime=250ms ./estimate
go -C engine test -mod=readonly -race -count=10 -run '^Test(MinimumWindow|ModelInto|Target)' ./qualification ./estimate ./conductor
python3 -B scripts/stage2/qualify.py --with-demand --out "$OUT/combined"
python3 -B docs/stage2/studies/feasibility.py --qualification "$OUT/combined" --out "$OUT/bounds"
```

Use the three [home allocation](account-control.md) and two [cellular grant](cell-grants.md) study commands on the same source. No provider requests, runtime wire changes, app integration or field acceptance were part of this comparison.
