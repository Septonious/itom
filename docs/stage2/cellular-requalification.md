# Stage II independent rerun and cellular integration

**Decision.** Retain the opt-in cellular candidate on its task branch. The handoff suite and historical local contracts reproduced. The standard home timing fixture passed at its boundary. **Three of eleven home sensitivity cases failed the unchanged 200 ms ceiling.** The product remains unqualified. No provider, production runtime, Android integration or field measurements were involved.

## Provenance

| Item | Exact identity |
|---|---|
| Branch | `work-2.0-stage2-cellular-requalification` |
| [Handoff](codex-handoff.md) | `bf498c38472defba195409f1e11a8569ba8c2f91` |
| Baseline engine | `50d1f7b3001b0a2651f2a008d8ff093656f78848` |
| Original local code and report | `0c25cf8632843d616f15d4ce5c43e8db6d1688e9` and `f14161f5ce6ab4454fe563430905a3539d43a350` |
| Pacing replay | `d52b945bce033c39ee464e62fc9ecc6983e3d8ba` |
| Replay tested with documentation | `fc81c065757cfa2b3edb6b1ddad88d4191bb6eed` |
| Receive storage | `ee801ccd81acf6b4c994a60b9d4bb82ebbf50710` |
| Full combined tests | `6a213ace04498b5541c1137538df8836f1a2be60` |
| External home sensitivity runner | `522e85138959ab557f7fc646b2becd4364a470c6` |
| Engine at both last revisions | `b57d58235a7a6b8467008211dc784032fbfd264d` |
| UI8 and pinned fork, unchanged | `af79e31a398e2c1677968e24d939e376acbf6d8f` and `298b5a705cedb62ac6c6636608d72dcaaee6c286` |

The audit branch and local branch diverged at `856719ed`. The two local commits were cherry-picked with attribution. Only the opening of continuation.md conflicted. Both histories and links were retained. No controller code differed between local and replay. No update was made to the main integration branch.

## Why the home maximum landed at exactly 200 ms

The [simulation](../../engine/conductor/duplex_test.go) records elapsed time by subtracting each unit's ready time from the actual simulated receipt time. The [distribution](../../engine/qualification/metrics.go) sorts the successful samples and takes the last value. The gate checks this result afterward. The 200 ms setting also influences admission, so it is a control input. It never replaces a measured maximum.

On the 1 ms grid, four of 123,465 admitted units hit 200 ms, all during the first third of a second of upload. Their zero-based submission indices were 65, 67, 69 and 71. A 4 MiB window holds 64 full 64 KiB units. The first maximum became ready at 118.111 s, obtained a grant at 118.156 s and completed at 118.311 s. That is **45 ms waiting plus 155 ms after admission**. The first wave had filled the window before the earliest receipts returned. Go timers and real network clocks play no role here.

The original 1 ms and 0.5 ms grids both informed [earlier calibration](admission.md). The two new finer grids reduce rounding at each simulated hop and change grant timing, so sample counts can change. Shifting demand relative to the link and controller clock did not remove the 1 ms boundary. Raising each publication from 40 to 41 ms made the worst interval 47 + 157 = 204 ms. Both the data and its receipt incur a publication delay. There is no reliable safety margin.

[Reproducible external study](experiments/home_boundary_test.go) uses the responsive controller, fixed eight grants, seed 1, plus mode, 500/500 Mbps and three 60 s load phases. Shifts extend initial idle and preserve the entire final drain. One preliminary shifted run accidentally shortened final idle, leaving an observer in flight at simulation end. It failed as incomplete and was discarded. All eleven corrected runs had zero loss. Times below include sender wait, in milliseconds. Near counts include all samples ≥195 ms. Late means strictly over 200 ms.

| Grid | Shift | Store | Attempts = replies | Near | Exactly 200 | Late | Min | Median | p95 | p99 | Max |
|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|
| 1.0 | 0 | 40 | 123465 | 40 | 4 | 0 | 118 | 150 | 176 | 181 | 200 |
| 0.5 | 0 | 40 | 124158 | 40 | 0 | 0 | 117 | 149.5 | 174.5 | 181.5 | 197.5 |
| 0.25 | 0 | 40 | 124617 | 4 | 0 | 0 | 116 | 148.25 | 173.5 | 178.25 | 195.75 |
| 0.1 | 0 | 40 | 124960 | 0 | 0 | 0 | 115.4 | 147.7 | 172.7 | 177.6 | 194.6 |
| 1.0 | 35 | 40 | 123455 | 40 | 4 | 0 | 118 | 150 | 176 | 181 | 200 |
| 1.0 | 125 | 40 | 123456 | 40 | 4 | 0 | 118 | 151 | 176 | 181 | 200 |
| 1.0 | 225 | 40 | 123457 | 32 | 4 | 0 | 118 | 150 | 176 | 181 | 200 |
| 0.25 | 125 | 40 | 124616 | 4 | 0 | 0 | 116 | 148.25 | 173.5 | 178.25 | 195.75 |
| 1.0 | 0 | 41 | 122246 | 40 | 0 | 40 | 120 | 153 | 178 | 181 | 204 |
| 1.0 | 0 | 45 | 117277 | 1481 | 0 | 92 | 128 | 161 | 187 | 195 | 220 |
| 0.25 | 0 | 45 | 118505 | 530 | 0 | 40 | 126 | 158.25 | 186.75 | 193.25 | 215.75 |

The separate 1 ms observer series had 1,984/1,984 replies, zero late or lost, 118 / 134 / 154 / 154 / 155 ms min / median / p95 / p99 / max. Worst full post-ramp ten-second service was 242.850 Mbps up and 242.745 Mbps down. The standalone home regression met its own checks. The <125 ms strict median goal was missed. These fixture measurements do not certify application RTT, complete per-account probes or actual end-to-end goodput.

## Cellular comparison

[Original fixture](cellular-recovery.md) and [local change and rejected experiments](cellular-refinement.md). The four granted paths share each directional budget. A high service floor caps exposure at six full units. Pacing accounts for how many units fit. Moderate delay permits faster recovery only after corroborated clean progress. Outstanding debt, the 3 s ticket timeout, original reporting target and all existing relative tests remain in force.

- Original uses seeds 1–384 and 1001–1064. The local tuning included these runs.
- Asymmetric repeats the earlier 64 seeds 2001–2064 with the drop at 19 s and 1 Mbps up, 2 Mbps down.
- Lagged uses 64 additional seeds 3001–3064. Rate and loss change at 20 s, while raw RTT and store delay rise at 21 s. No tuning was performed on this set.

The base columns use the handoff code with the same two cellular test files as the final branch. Each original case runs fixed, paced and responsive. The two added schedules compare fixed and responsive. Both variants passed every existing comparison across 1,152 directional cases each. Every case requires ≥70% of fixed service over the load and final five seconds, plus p95 and combined misses each below half of fixed. All 2,048 fixed and paced control records matched across both builds, including probe series. The 2,688 original replay records also matched the final run.

Original late probes fell 1,666 → 677, while lost probes changed 2,749 → 2,750. Combined misses fell 4,415 → 3,427. Of the 677 late probes, 638 were sent in the first second of the 1 Mbps drop. Total mean throughput declined about 0.9%. Asymmetric late probes fell 85 → 33 and lagged late probes fell 242 → 35. **Sender delay remains a problem.** Original upload p95 including sender wait rose 693 → 714 ms. Lagged upload p95 rose 682 → 714 ms. The original maximum including sender wait stayed at 3,565 ms.

### Independent bulk observers

Times are nearest-rank milliseconds over successful replies. Late is over 750 ms. Decimal Mbps count in-window receiver bytes only. Last5 is mean Mbps in the last five seconds. Minimum shares compare each seed to its own fixed reference. Control and receiver clocks are simulated. The 64-byte observers share the link and supply no control input.

| Schedule | Source | Flow | Attempts | Replies | Loss | Late | Min | Median | p95 | p99 | Max | Mbps | Last5 | Min% | Last5Min% |
|---|---|---|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|
| Original | base | Down | 71680 | 70333 | 1347 | 865 | 144 | 270 | 612 | 770 | 1190 | 4.3461 | 9.7615 | 70.83 | 84.06 |
| Original | final | Down | 71680 | 70332 | 1348 | 308 | 144 | 268 | 568 | 681 | 954 | 4.3235 | 9.8657 | 72.55 | 85.86 |
| Original | base | Up | 71680 | 70278 | 1402 | 801 | 146 | 272 | 610 | 767 | 1169 | 4.3449 | 9.7568 | 71.79 | 91.33 |
| Original | final | Up | 71680 | 70278 | 1402 | 369 | 146 | 267 | 563 | 671 | 921 | 4.2881 | 9.8568 | 71.18 | 90.53 |
| Asymmetric | base | Down | 10240 | 10058 | 182 | 56 | 144 | 274 | 542 | 646 | 975 | 4.2601 | 9.7038 | 76.91 | 91.39 |
| Asymmetric | final | Down | 10240 | 10059 | 181 | 20 | 144 | 274 | 536 | 608 | 809 | 4.2711 | 9.8214 | 71.08 | 93.37 |
| Asymmetric | base | Up | 10240 | 10039 | 201 | 29 | 146 | 276 | 554 | 656 | 984 | 4.2776 | 9.7538 | 73.61 | 94.93 |
| Asymmetric | final | Up | 10240 | 10039 | 201 | 13 | 146 | 273 | 546 | 607 | 812 | 4.2658 | 9.8771 | 79.37 | 96.83 |
| Lagged | base | Down | 10240 | 10013 | 227 | 120 | 144 | 269 | 610 | 769 | 1140 | 4.3200 | 9.7047 | 74.87 | 90.63 |
| Lagged | final | Down | 10240 | 10012 | 228 | 23 | 144 | 268 | 572 | 666 | 957 | 4.3143 | 9.8107 | 76.80 | 90.63 |
| Lagged | base | Up | 10240 | 10050 | 190 | 122 | 146 | 272 | 618 | 766 | 1111 | 4.3796 | 9.8025 | 77.42 | 95.23 |
| Lagged | final | Up | 10240 | 10050 | 190 | 12 | 146 | 267 | 569 | 677 | 829 | 4.3018 | 9.8992 | 78.55 | 97.05 |

### Data from ready to receipt

A saturated stream makes one unit ready when the previous unit gets a grant. This includes time waiting for admission. Loss here combines missing data and missing return receipts. Late counts use 750 ms for comparison. The actual ticket timeout stays at 3 s. The sample population changes with admissions.


| Schedule | Source | Flow | Attempts | Replies | Missing | Late | Min | Median | p95 | p99 | Max |
|---|---|---|---:|---:|---:|---:|---:|---:|---:|---:|---:|
| Original | base | Down | 599548 | 595602 | 3946 | 25269 | 176 | 272 | 714 | 1393 | 3565 |
| Original | final | Down | 596307 | 592499 | 3808 | 24697 | 176 | 263 | 703 | 1356 | 3565 |
| Original | base | Up | 599903 | 595787 | 4116 | 24066 | 171 | 264 | 693 | 1394 | 3565 |
| Original | final | Up | 592077 | 588130 | 3947 | 24724 | 171 | 263 | 714 | 1356 | 3565 |
| Asymmetric | base | Down | 83953 | 83345 | 608 | 4222 | 176 | 272 | 758 | 1362 | 3226 |
| Asymmetric | final | Down | 84133 | 83546 | 587 | 3908 | 176 | 263 | 714 | 1305 | 3093 |
| Asymmetric | base | Up | 84396 | 83789 | 607 | 4071 | 171 | 264 | 722 | 1350 | 3285 |
| Asymmetric | final | Up | 84138 | 83558 | 580 | 3929 | 171 | 263 | 714 | 1314 | 3156 |
| Lagged | base | Down | 85158 | 84597 | 561 | 3581 | 176 | 273 | 714 | 1408 | 3435 |
| Lagged | final | Down | 85043 | 84490 | 553 | 3428 | 176 | 263 | 710 | 1358 | 3323 |
| Lagged | base | Up | 86364 | 85779 | 585 | 3417 | 171 | 264 | 682 | 1445 | 3557 |
| Lagged | final | Up | 84833 | 84279 | 554 | 3490 | 171 | 263 | 714 | 1356 | 3062 |

## Estimator observations

These are sampled loaded operations from a different FIFO fixture. Their timing includes queue residence and modeled service. A timeout and an ambiguous observation each remain separate from successful samples. Late counts above 750 ms are descriptive. No rate or timeout policy uses this additional statistic.

| Profile | Schedule | Flow | Attempts | Measured | Timeout | Ambiguous | Late | Min | Median | p95 | p99 | Max |
|---|---|---|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|
| home 500 | fixed | Up | 9632 | 9624 | 4 | 4 | 0 | 24 | 38 | 46 | 48 | 48 |
| home 500 | fixed | Down | 9632 | 9622 | 4 | 6 | 0 | 24 | 38 | 46 | 48 | 48 |
| cell good | fixed | Up | 9590 | 9516 | 42 | 32 | 0 | 35 | 86 | 169 | 179 | 185 |
| cell good | fixed | Down | 9632 | 9569 | 33 | 30 | 0 | 35 | 64 | 107 | 114 | 115 |
| cell mediocre | fixed | Up | 8563 | 8347 | 147 | 69 | 0 | 65 | 158 | 486 | 515 | 525 |
| cell mediocre | fixed | Down | 9543 | 9329 | 136 | 78 | 0 | 55 | 116 | 285 | 309 | 315 |
| cell bad | fixed | Up | 4951 | 4611 | 218 | 122 | 345 | 142 | 298 | 804 | 1294 | 2690 |
| cell bad | fixed | Down | 6215 | 5740 | 310 | 165 | 332 | 112 | 238 | 779 | 904 | 2645 |
| home 500 | varied | Up | 19264 | 19239 | 8 | 17 | 0 | 24 | 38 | 46 | 48 | 48 |
| home 500 | varied | Down | 19264 | 19243 | 10 | 11 | 0 | 24 | 38 | 46 | 48 | 48 |
| cell good | varied | Up | 19138 | 19001 | 69 | 68 | 0 | 36 | 96 | 154 | 171 | 185 |
| cell good | varied | Down | 19254 | 19117 | 75 | 62 | 0 | 35 | 67 | 99 | 109 | 115 |
| cell mediocre | varied | Up | 16841 | 16417 | 285 | 139 | 0 | 71 | 202 | 419 | 493 | 525 |
| cell mediocre | varied | Down | 19028 | 18503 | 338 | 187 | 0 | 55 | 139 | 256 | 289 | 315 |
| cell bad | varied | Up | 8246 | 7534 | 486 | 226 | 521 | 155 | 423 | 803 | 1946 | 4848 |
| cell bad | varied | Down | 10673 | 9731 | 606 | 336 | 238 | 115 | 328 | 682 | 896 | 4770 |

## Subsystem verification

I checked the eight historical push run IDs by commit against GitHub Actions. Each [linked run](codex-handoff.md) reported success. For each revision below I separately exported the engine and local fork, verified modules, ran vet and ran the corresponding full package tests with coverage. These are local repeats of the package tests. Historical time-limited fuzz campaigns and CI hardware timings cannot be reproduced exactly. No new Actions run is claimed.

| Tested source | Scope and local result |
|---|---|
| `48220c55` | Qualification, strict JSON, report writer and three CLIs passed. Short-write handling and invalid manifest inputs covered. Report writer coverage 100%. |
| `e0a5d748` | Retention 89.2%. V1 restore, V2 canonical checksum and unchanged corrupted snapshot tests passed. No rollback guarantee. |
| `4c3fdfa4` | Session 90.3%. Cancellation fenced old holders and required explicit drain. |
| `a8048ab8` | Estimator 96.1%. Boundary arithmetic, sequence and snapshot tests passed. |
| `21bbb685` | Estimator 96.6%. All 192 duplex sessions and 217,130 sampled observations reproduced. Original rate and timing summaries matched after adding tail reporting. |
| `0a9cf1c0` | Session 94.9%. 393,216 oracle steps and 8 MiB reconstruction with 4,096 gaps, 63,471 duplicates and 30,737 budget rejections. |
| `c1faa906` | Retention 90.4%. 32 reopen cycles, 512 committed records and 12,744,271-byte maximum-shape fixture reproduced. The concurrent close test restored 42 accepted records locally versus 99 in CI. Winner count is schedule dependent. Exact accepted IDs matched in both. |
| `38c6d6b4` | IMAP adapter 88.3%. Local TLS and pipe tests covered timeout identity, queued ownership, close and deadline cleanup. The handoff engine is byte-identical. |

The initial full handoff suite passed 247 top-level tests and eight fuzz seed suites. The combined source passed 253 and eight across 11 packages. Both passed vet, module verification and 20 short race repetitions. Final session coverage was 95.1%, conductor 98.1%. At `ee801ccd`, seven additional five-second fuzz runs with two workers completed 1,023,931 executions without a reported failure. These were the three session targets, three estimator targets and canonical snapshot target. This count includes repeats.

## Receive storage experiment

Before the change both one large read and many 4 KiB reads left a 1 KiB tail referencing the initial 1 MiB allocation. Both regressions failed on the replay code. The buffer now accounts for the consumed prefix of its only partially read segment. It copies the suffix when at least 64 KiB and three quarters of that segment have been consumed. Repeated copies shrink geometrically until the next merge. Replacing, draining or retiring the head clears its prefix accounting. The original slice can then be collected once other references disappear. Logical credit, missing-prefix reservation, conflict detection, segment and window caps are unchanged. This costs a copy under the buffer lock. No claim is made about device heap high-water or operating system memory reclamation.

Median of five 100 ms benchmark runs, Go 1.27.1 linux/amd64, GOMAXPROCS=1. Before uses the replay code with the same new benchmark. Allocation counts describe total allocations per operation. The partial-tail case adds a 1 KiB copy to avoid retaining the original storage. Reverse-order timing rose about 10.6% in this small sample. Treat timing differences as provisional.

| Local buffer workload | Before ns/op | After ns/op | Before → after bytes/op | Before → after allocations/op |
|---|---:|---:|---:|---:|
| Ordered 1 KiB | 142.3 | 147.9 | 1024 → 1024 | 1 → 1 |
| Ordered 16 KiB | 1702 | 1491 | 16384 → 16384 | 1 → 1 |
| Reverse 16 × 1 KiB | 3428 | 3792 | 17344 → 17344 | 20 → 20 |
| 1 MiB with 1 KiB tail | 89262 | 87493 | 1048576 → 1049600 | 1 → 2 |

The handoff estimator benchmark used one allocation per snapshot at 1, 8 and 32 paths, respectively 10,880, 90,112 and 344,064 bytes. The local 8,192-record retention benchmark used a median 10.15 ms for the former encoder and 5.83 ms for the single serialization. These CPU runs overlapped other tests and exclude fsync. No production capacity or throughput estimate follows.

## Reproduction and remaining work

Use Go 1.27.1 with the pinned module cache and fork. Run from repository root. The final command is a separate, deliberately strict sensitivity study. At this checkpoint it exits with failure after reporting all eleven variants. The normal regression suite has no changed acceptance threshold.

```sh
go -C engine mod verify
go -C engine vet -mod=readonly ./...
go -C engine test -mod=readonly -count=1 -cover -timeout 120s -json ./... > full.json
go -C engine test -mod=readonly -race -short -count=20 -timeout 180s ./...
go -C engine test -mod=readonly -count=1 -v -run '^TestCellular(SharedReturnPath|Transitions)$' ./conductor
GOMAXPROCS=1 go -C engine test -mod=readonly -run '^$' -bench '^BenchmarkReceive' -count=5 -benchmem -benchtime=100ms ./session
python3 docs/stage2/experiments/home_boundary.py
```

For the matched baseline, export `bf498c38` and copy only `engine/conductor/cellular_test.go` and `engine/conductor/cellular_series_test.go` from `6a213ace` into that disposable export. The pinned control profiles, virtual link and duplex runner are unchanged. The supplementary measurement study uses a Go overlay, leaving the engine tree untouched.

The next investigation should separate time waiting at the initial full window from time awaiting the first receipt. Retain the failed 41 and 45 ms cases as controls and evaluate fresh schedules before changing pacing. Still open are the upload p95 tradeoff, competing users and grants, realistic retries, bounded worker teardown, durable recovery across process death, resource high-water, observation provenance, provider behavior and matched field acceptance. No classifier, Stage III, UI, account or provider changes.
