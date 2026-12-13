# Stage II · cellular account recovery

13 December 2026 · [Profile handoff](profiles.md) · [Home setup study](account-control.md) · [Combined results](results/28b15a790aa2.md) · [Manifest](results/28b15a790aa2.json)

**Continue standalone testing.** Recovering from a small grant is materially faster under writer contention. The change reduced failures on new cellular schedules without a new failing direction. It did not eliminate long tails. The strongest adaptive floor tested here was four. On the fixed eight control the relative gates passed in all cases at a cost of 32 continuously allocated socket roles. No product default was selected.

## Revisions and cause

[21c93033](https://github.com/Septonious/itom/commit/21c93033725d339ae088442d83b2ce1515f732e3) adds the [cellular exercise](studies/cell_grants_test.go) and [verifier](studies/cell_grants.py) to the [sparse pressure engine](account-control.md#pressure-on-sparse-grants). [28b15a79](https://github.com/Septonious/itom/commit/28b15a790aa2d3a6f534eb7507248162df9fa937) changes only [target recovery](../../engine/conductor/target.go) and adds [regression tests](../../engine/conductor/target_recovery_test.go).

On screening seed 1 with two remaining writers and 100 ms command time the link improved at 38 s. In the next full intervals both writers were occupied and application work was waiting. With four to six verifications per direction per interval, several receipts continued to miss the 200 ms target by 1–2 ms. The previous rule needed four consecutive intervals without even one such miss. The two writers could admit at most 2 × 16,384 × 8 / 0.1 = 2.62144 Mbps each way even as the client link returned to 10 Mbps up and 20 Mbps down.

Below baseline only, two consecutive windows with fully occupied writers on the same side can now restore at most three grants, never more than doubling or crossing baseline. A pending verification blocks another step. This requires a real refused admission, busy counters, more than 1/16 of delivered bytes pending, at least two verified deliveries and at least one per usable writer on average. If an interval contains absolute deadline misses, it also needs on-time progress and zero misses against the existing adaptive pressure threshold. Old or missing evidence, terminal failures, overdue work, near-limit samples and adverse peer feedback still veto this recovery. The regular one-grant restore still needs four clean windows. Expansion above baseline keeps the original strict test. Later clean expansion can therefore take the *ending* count above eight.

## Measurement design

* The [standard cellular campaign](../../engine/qualification/profiles.go) supplies five seconds idle, five seconds at 500 kbps each way in 1 KiB writes, 40 seconds of simultaneous saturation with four logical sources each way, and ten seconds of idle and drain. A busy source's next head becomes ready on admission. This is a closed-loop bulk offer. Light writes retain scheduled ready times, including a partial final write.
* Access rates up/down step from 10/20 to 5/10, 1/1, 3/5 and 10/20 Mbps. The modeled access RTT changes from 30 to 80, 200, 120 and 50 ms. Each publication adds 40, 70, 100, 80 and 50 ms respectively. Loss draws are keyed by logical identity, hop and seed. The separate 1 Gbps peer contributes 30 ms RTT. Times are evaluated on a 1 ms grid.
* Each device starts with four or eight verified grants out of fifteen. Fixed controls hold that count. Adaptive arms start at eight and allow minimums of 1, 2 or 4. There are four socket roles per grant. The 256 KiB directional budget, 16 KiB maximum unit and 16 receipt slots per path stay fixed. Commands release independently of the verified delivery deadline. Setup delays are modeled in parallel, with no TLS traffic cost. An observer issues a 64-byte exchange every 250 ms per direction sharing the queues. Only application evidence reaches the controller.
* Screening uses seeds 1–16, commands occupied 20 or 100 ms, 500 ms setup. Subsequent validation uses seeds 4001–4032, 60 or 120 ms occupancy, 750 ms setup. These are synthetic service assumptions. No live account, mailbox, device radio or production endpoint was exercised.
* Each direction and seed must deliver at least 70% of the shared four-path fixed-depth reference, both across the 40-second bulk interval and in its final five seconds. Observer p95 and the sum of lost and late observers must each be strictly below half the reference. Late here means over 750 ms. The four-writer control with command occupancy is distinct from that original reference. This comparison does not establish the home maximum or throughput gate. The simulated physical writer preference advances by attempt modulo the full inventory, with fallback to the next eligible writer. Physical mailbox service is identical across slots. Real carrier variation and within-device fairness need independent tests.

## Results

Screening fell from 152 to 111 missed directions of 320. Validation fell from 386 to 335 of 640. No passing direction became a failure. Among the adaptive arms alone the counts were 120 → 79 of 192 and 321 → 270 of 384 respectively. Every fixed control row was identical.

The rates below are arithmetic means over seeds of actual sink bytes in each interval converted to decimal Mbps. Each direction is gated separately on each seed. Socket counts are mean charged roles across the 160 bulk ticks, including setup and retirement. End counts are mean verified grants at the last sampled bulk tick.

| Occupancy ms | Policy and floor | Missed directions | Bulk up / down | Final 5 s up / down | Sockets | End |
|---:|---|---:|---:|---:|---:|---:|
| 20 | fixed 4 | 0 / 32 | 4.337 / 4.200 | 9.839 / 9.889 | 16.00 | 4.00 |
| 20 | fixed 8 | 0 / 32 | 4.740 / 4.811 | 9.811 / 9.989 | 32.00 | 8.00 |
| 20 | before ≥1 | 31 / 32 | 3.327 / 3.367 | 9.680 / 9.794 | 9.22 | 2.19 |
| 20 | selected ≥1 | 29 / 32 | 3.359 / 3.398 | 9.771 / 9.904 | 10.63 | 3.69 |
| 20 | before ≥2 | 1 / 32 | 3.900 / 3.973 | 9.870 / 9.865 | 11.30 | 2.31 |
| 20 | selected ≥2 | 1 / 32 | 3.900 / 3.973 | 9.870 / 9.865 | 12.35 | 3.31 |
| 20 | before ≥4 | 0 / 32 | 4.279 / 4.326 | 9.834 / 9.893 | 16.71 | 4.00 |
| 20 | selected ≥4 | 0 / 32 | 4.279 / 4.326 | 9.834 / 9.893 | 16.71 | 4.00 |
| 60 | fixed 4 | 1 / 64 | 3.996 / 3.971 | 8.724 / 8.732 | 16.00 | 4.00 |
| 60 | fixed 8 | 0 / 64 | 4.819 / 4.634 | 9.839 / 9.874 | 32.00 | 8.00 |
| 60 | before ≥1 | 64 / 64 | 2.481 / 2.276 | 7.590 / 7.562 | 8.50 | 3.84 |
| 60 | selected ≥1 | 64 / 64 | 2.980 / 2.761 | 9.754 / 9.618 | 10.99 | 6.78 |
| 60 | before ≥2 | 64 / 64 | 2.809 / 2.593 | 7.139 / 7.067 | 10.37 | 3.56 |
| 60 | selected ≥2 | 57 / 64 | 3.416 / 3.198 | 9.648 / 9.573 | 13.29 | 6.84 |
| 60 | before ≥4 | 1 / 64 | 4.207 / 3.985 | 9.455 / 9.478 | 17.19 | 4.66 |
| 60 | selected ≥4 | 1 / 64 | 4.270 / 4.047 | 9.686 / 9.732 | 19.00 | 6.56 |
| 100 | fixed 4 | 32 / 32 | 2.545 / 2.544 | 5.233 / 5.236 | 16.00 | 4.00 |
| 100 | fixed 8 | 0 / 32 | 4.760 / 4.921 | 9.796 / 9.988 | 32.00 | 8.00 |
| 100 | before ≥1 | 32 / 32 | 2.265 / 2.270 | 5.993 / 6.000 | 11.32 | 5.25 |
| 100 | selected ≥1 | 32 / 32 | 3.045 / 3.062 | 9.748 / 9.858 | 14.28 | 7.88 |
| 100 | before ≥2 | 32 / 32 | 2.548 / 2.560 | 5.623 / 5.659 | 13.04 | 4.69 |
| 100 | selected ≥2 | 15 / 32 | 3.505 / 3.531 | 9.663 / 9.727 | 16.60 | 7.94 |
| 100 | before ≥4 | 24 / 32 | 3.443 / 3.453 | 7.627 / 7.605 | 18.29 | 6.12 |
| 100 | selected ≥4 | 2 / 32 | 3.960 / 3.983 | 9.783 / 9.789 | 20.42 | 8.00 |
| 120 | fixed 4 | 64 / 64 | 2.202 / 2.206 | 4.352 / 4.357 | 16.00 | 4.00 |
| 120 | fixed 8 | 0 / 64 | 4.423 / 4.462 | 8.728 / 8.721 | 32.00 | 8.00 |
| 120 | before ≥1 | 64 / 64 | 2.046 / 1.999 | 4.555 / 4.548 | 12.76 | 4.72 |
| 120 | selected ≥1 | 64 / 64 | 2.698 / 2.645 | 8.146 / 8.092 | 15.78 | 8.75 |
| 120 | before ≥2 | 64 / 64 | 2.390 / 2.352 | 4.766 / 4.776 | 14.89 | 4.88 |
| 120 | selected ≥2 | 59 / 64 | 3.234 / 3.182 | 8.800 / 8.728 | 19.21 | 10.06 |
| 120 | before ≥4 | 64 / 64 | 3.099 / 3.056 | 5.800 / 5.801 | 19.65 | 5.97 |
| 120 | selected ≥4 | 25 / 64 | 3.713 / 3.674 | 8.800 / 8.829 | 22.67 | 9.28 |

### Recovery example

The 120 ms validation group with a minimum of four is shown in full below. The **ready** series includes the sender queue. The **observer** uses the same links without waiting for a flight grant. The series pool replies across 32 seeds. All durations are in milliseconds.

| Revision | Direction | Series | Attempts / replies / lost / late | Min / median / p95 / p99 / max |
|---|---|---|---|---|
| before | up | observer | 5120 / 5036 / 84 / 44 | 144 / 273 / 564 / 705 / 921 |
| before | up | ready | 30562 / 30307 / 255 / 1762 | 178 / 317 / 870 / 1433 / 2567 |
| before | down | observer | 5120 / 5027 / 93 / 42 | 144 / 269 / 574 / 738 / 1016 |
| before | down | ready | 30109 / 29824 / 285 / 1748 | 169 / 310 / 879 / 1466 / 3335 |
| selected | up | observer | 5120 / 5036 / 84 / 44 | 144 / 273 / 564 / 705 / 921 |
| selected | up | ready | 36640 / 36367 / 273 / 1762 | 178 / 266 / 718 / 1395 / 2567 |
| selected | down | observer | 5120 / 5027 / 93 / 42 | 144 / 269 / 574 / 738 / 1016 |
| selected | down | ready | 36239 / 35941 / 298 / 1748 | 169 / 269 / 722 / 1422 / 3335 |

The adaptive screening arms recorded 1,144 lost or unconfirmed out of 195,821 writes before and 1,194 of 218,601 after (0.584% → 0.546%). Validation recorded 2,320 of 328,286 and 2,473 of 392,914 (0.707% → 0.629%). Late counts changed from 12,684 to 12,684 and 26,026 to 26,007. The sender saw more completions in recovery. The share above the deadline can therefore fall even when the worst event is unchanged.

### Regressions and costs

The counts are matched directions, selected minus previous. Useful and tail deltas are bytes, timing deltas are milliseconds. Positive delay is worse. The largest screening tail regression of 786,432 bytes in five seconds costs about 1.26 Mbps in that individual window. The rule may open more sockets earlier. Active roles and radio energy need device measurements.

| Set | Metric | Lower | Higher | Minimum delta | Maximum delta |
|---|---|---:|---:|---:|---:|
| measured | useful | 2 | 107 | -786432 | 8.83098e+06 |
| measured | tail | 3 | 106 | -786432 | 4.78413e+06 |
| measured | ready_P95 | 95 | 2 | -1031 | 57 |
| measured | ready_Max | 0 | 0 | 0 | 0 |
| measured | P95 | 0 | 0 | 0 | 0 |
| measured | Max | 0 | 0 | 0 | 0 |
| measured | ready_late | 0 | 0 | 0 | 0 |
| validation | useful | 0 | 376 | 0 | 8.6016e+06 |
| validation | tail | 15 | 348 | -49152 | 5.04627e+06 |
| validation | ready_P95 | 302 | 0 | -945 | 0 |
| validation | ready_Max | 0 | 0 | 0 | 0 |
| validation | P95 | 0 | 0 | 0 | 0 |
| validation | Max | 0 | 0 | 0 | 0 |
| validation | ready_late | 4 | 1 | -12 | 1 |

## Selection and rejected experiments

The screening overlays compared restoring a single grant after four intervals (148 directional misses with some on-time progress required), three (144) and two (137). Two strict intervals without deadline misses gave 143. With two occupied intervals, half-width growth gave 130, adding two gave 116, and adding three unconditionally within baseline gave 113. At most double with up to three additions gave 111. The first draft also restored a seven-writer request on just two verifications. The existing response test detected that regression. Requiring at least one verification per usable writer on average fixed it and retained 111. The final rule also refuses to count alternating mixed intervals as four clean windows. The separate validation cases were run after selection.

The old policy failed the new targeted recovery test on the second interval of the one-writer case. The selected policy passed the prior tests, the new veto and pending checks, and ten targeted race repetitions. The first parser draft read the Go source line number as an owner field. Parsing only the marked data fixed it. Twelve negative checks rejected missing, duplicated, malformed or contradictory observations. All 148 home allocation schedules reproduced the earlier directional tables byte for byte.

[GitHub CI](https://github.com/Septonious/itom/actions/runs/49058444246) passed. The clean local combined run passed all 19 shared checks. Its four independent tables matched the previous run with 6/84 fixed, 0/24 additional, 4/24 alternating and 141/288 exclusive-writer misses. The combined verdict remains **FAIL**. All 23 log hashes verified. Shared home, cellular and sensitivity summaries and 4,284 transition records matched 13a02ad9.

### Evidence

The CSVs record every gate and both types of timing. Integer firstCut and firstRestore values inside the structure are nanoseconds from campaign start, with zero indicating no action. All RTT distribution fields are milliseconds. Useful and tail columns count bytes. Each pair of up/down rows shares the same device ownership record.

| Revision | Group | Directional | Distributions | SHA-256 of raw Go log |
|---|---|---|---|---|
| before | measured | [per seed](results/21c93033725d-measured-cell.csv) | [pooled](results/21c93033725d-measured-pooled.csv) | 4781a995d6f104664f897163ea5c56fb43fc53aa6bc400f75060529cba5f54a7 |
| selected | measured | [per seed](results/28b15a790aa2-measured-cell.csv) | [pooled](results/28b15a790aa2-measured-pooled.csv) | fa751f356acf5ddf315803e707a34ebe73526fdcc2f4566247edd109d1168fae |
| before | validation | [per seed](results/21c93033725d-validation-cell.csv) | [pooled](results/21c93033725d-validation-pooled.csv) | 2237ee941f9d89028b3ab00717a64841ca61d43604eaa671bf901a3bffda23c3 |
| selected | validation | [per seed](results/28b15a790aa2-validation-cell.csv) | [pooled](results/28b15a790aa2-validation-pooled.csv) | c13e5daa040f741af598c5ee922db1d7481e6ec8358e5ad4f7e6ffbd8854d51e |

### Reproduce on each revision

Use a new external directory per revision. The study returns 1 for observed misses and 2 for invalid evidence. Keep both study groups and the [full workflow](workflow.md).

```sh
python3 -B docs/stage2/studies/cell_grants.py --out "$OUT/screen"
python3 -B docs/stage2/studies/cell_grants.py --validation --out "$OUT/new"
go -C engine test -mod=readonly -race -count=10 -run '^Test(Target|Device|Writer|Profile|Pacing)' ./conductor
python3 -B scripts/stage2/qualify.py --with-demand --out "$OUT/combined"
```

Keep investigating the first second of a collapse, which this recovery change leaves largely untouched. Compare per-direction tail events, losses, socket cost and received bytes. Do not select an adaptive minimum on this one network schedule.
