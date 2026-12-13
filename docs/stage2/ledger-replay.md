# ITOM 2.0 Stage II · Ledger replay and endpoint recovery

13 December 2026 · [Account budget](account-budget.md) · [Qualification](results/629dfc9660ee.md) · [Manifest](results/629dfc9660ee.json) · [Actions](https://github.com/Septonious/itom/actions/runs/49095115692)

**Keep the changes for standalone work. Promotion remains blocked.** Repeated evidence and refused reservations now take no heap allocations in the paired tests. The same workloads still expose application delays above 200 ms. There is no measured reduction in field RTT or demonstrated increase in useful network throughput.

## What changed

[Starting point](https://github.com/Septonious/itom/commit/748c3a9acad1fc5dc32f53342cc278450280d00d) → [Reservation checks](https://github.com/Septonious/itom/commit/eef086bae1516376e6a250ad6d9736479b93901e) → [Independent endpoints](https://github.com/Septonious/itom/commit/50a55294a69f2eee81fcadf148d1be5bc4809cd4) → [Observer checks](https://github.com/Septonious/itom/commit/d4be37aba51b22cb95f8b3717ba819e3c99182c1) → [Tested engine](https://github.com/Septonious/itom/commit/629dfc9660eec220df3d65e48e9aeec7db366b1e) → [Comparison tools](https://github.com/Septonious/itom/commit/af63b7f070a4c5a413e1fe4d7c8c0de60181295a)

The [ledger](../../engine/carrier/imap/retention/ledger.go) checks the persistence fence, exact slot, operation ID and existing UID evidence under one mutex. A matching receipt or terminal tag can return directly because the committed snapshot already proved uniqueness in this generation. A different proof for the same operation must agree, and a new UID cannot belong to another operation. The two evidence kinds remain independent. Repeating retirement also checks the fence and generation before returning.

New evidence still gets a deep copy, full validation and detached synchronous persistence before publication. No capacity is released after an ambiguous write. The existing collection and empty-audit requirements, storage format, control reserve, authentication and wire behavior are unchanged. Public API callers still need verified evidence before invoking a ledger mutation.

## Comparison

[Tests](../../engine/carrier/imap/retention/replay_test.go) · [History comparison](studies/retention/replay_comparison_test.go) · [Driver](studies/retention/admission.py) · [Ordinary costs](results/629dfc9660ee-cost.csv) · [Run order](results/629dfc9660ee-cost.json) · [Concurrent costs](results/629dfc9660ee-busy.csv) · [Run order](results/629dfc9660ee-busy.json)

Eight targeted repetitions and two race repetitions passed, followed by the full retention package and vet. Cases include a reversed record order with interleaved IDs and reused UIDs, concurrent repeated proofs, wrong validity, another operation's UID and both kinds of evidence across a failure after writing. The committed snapshot must stay unchanged on failure. The fenced owner refuses even an exact repeat.

The paired comparison compiled the earlier 748c3a9a ledger and 629dfc96 with the same tests. Eight deterministic histories of 512 updates produced identical decisions and snapshot digests. Across 4,096 updates there were 1,952 rejections, 1,228 unchanged repeats and 916 save attempts. Of those attempts, 46 simulated uncertain outcomes before or after a write. Both builds reopened the last stored image. The combined SHA-256 was `53d4d6c9d58cceba2856aa107a3fa353d2f186bf2a746f523db929efc663d0c0`. This comparison checks compatibility with previous behavior. Separate expected-outcome tests check correctness.

The figures below are medians of six paired runs in each setting. Build order is fixed, execution order alternates. One replay operation includes both an existing receipt and its existing terminal confirmation. The refusal column uses one fewer record to leave a free metadata position. A preliminary sequential benchmark was superseded by an identical odd stride through all slots on both builds. The ordinary run used one Go processor after qualification. The concurrent run shared the machine with qualification. Neither used provider accounts.

| Records | Replay before → after, ns | Refusal before → after, ns | Replay heap bytes before → after | Replay allocations before → after |
|---:|---:|---:|---:|---:|
| 128 | 1,377 → 145.05 | 1,371 → 22.75 | 8,576 → 0 | 6 → 0 |
| 1,024 | 7,728 → 188.15 | 9,908 → 37.89 | 67,520 → 0 | 20 → 0 |
| 8,192 | 61,815 → 319.45 | 82,054 → 160.15 | 537,536 → 0 | 132 → 0 |

Each replay and refusal improved in all six ordinary and all six concurrent pairs. At 8,192 records a repeat now costs about 0.32 µs. A successful new update still takes milliseconds at this size. In the ordinary test the median of run means changed from 45.71 to 44.26 µs at 128 records, 435.0 to 434.3 µs at 1,024, and 3.790 to 3.524 ms at 8,192. The candidate improved 5/6, 3/6 and 6/6 run means respectively. The 1,024-record median of run maxima increased from 1.113 to 1.143 ms. At 8,192, median p95 improved from 5.539 to 5.334 ms. Only one of six new run means cleared the illustrative 3.495 ms update budget at that size. Memory-backed bbolt timings do not establish device performance.

Under concurrent work, the 8,192-record median replay cost fell from 109,812 to 488 ns and a refusal fell from 124,879 to 238 ns. The median of fresh commit means fell from 5.738 to 5.415 ms. None of the six new means met the illustrative 3.495 ms budget. Median p95 was 31.254 ms. The 1,024-record mean rose from 731 to 739 µs. A paired benchmark cannot isolate scheduler and garbage-collector effects. Full synchronous commits remain the expensive path under contention.

## Independent endpoints on the tested engine

One profile controls admission to one persistent account. Both endpoints run in isolated child processes and use a local TLS mailbox. Each repetition exercises both orders over two rounds. The first unconfirmed record remains charged across replacement. The second remains charged after the final reopen. Every DATA write is compared with the receiving child's content digest and the reopened ledger. Test barriers determine when the child is called. The final ordinary comparison used af63b7f0 with the same reader files and engine as 629dfc96. The concurrent and instrumented comparisons used the clean 629dfc96 checkout. [Method and controls](account-budget.md#independent-owners) explain the role count and why this fixture cannot establish autonomous peer behavior.

Elapsed time runs from ready before admission to the durable receipt on the parent's monotonic clock. The receiver separately measures read and body verification. The waiting interval starts when the parent observes publication. There is no subtraction between machines or child clocks. Each row gives nearest-rank milliseconds. Late means above 200 ms. The concurrent timing run overlapped the race suite. The instrumented run used the race detector on the endpoints themselves.

| Run | Direction and ordering | Attempts | Verified | Lost | Late | Min | Median | p95 | p99 | Max |
|---|---|---:|---:|---:|---:|---:|---:|---:|---:|---:|
| Ordinary | Upload first | 40 | 40 | 0 | 0 | 0.336 | 0.490 | 0.715 | 3.253 | 3.253 |
| Ordinary | Upload last | 40 | 40 | 0 | 0 | 64.023 | 66.529 | 69.792 | 88.297 | 88.297 |
| Ordinary | Download | 1360 | 1360 | 0 | 0 | 0.308 | 3.721 | 4.789 | 5.533 | 18.628 |
| Concurrent | Upload first | 40 | 40 | 0 | 0 | 0.328 | 0.655 | 6.828 | 44.565 | 44.565 |
| Concurrent | Upload last | 40 | 40 | 0 | 0 | 64.724 | 94.867 | 135.699 | 192.669 | 192.669 |
| Concurrent | Download | 1360 | 1360 | 0 | 0 | 0.300 | 3.719 | 10.942 | 36.462 | 43.619 |
| Race | Upload first | 6 | 6 | 0 | 0 | 1.727 | 2.020 | 5.239 | 5.239 | 5.239 |
| Race | Upload last | 6 | 6 | 0 | 0 | 73.002 | 99.929 | 133.838 | 133.838 | 133.838 |
| Race | Download | 204 | 204 | 0 | 0 | 1.525 | 3.351 | 8.306 | 26.744 | 28.366 |

In the ordinary run, delayed uploads had a median wait of 65.864 ms and a median reader service time of 0.244 ms. With competing CPU work those rose to 94.104 and 0.247 ms. The median verified receipt moved from 66.529 to 94.867 ms. This isolates the delay caused by ordering the upload read behind seventeen reverse deliveries in this fixture. It does not show that live IMAP traffic will follow the same schedule. No claim about application goodput follows from these short runs.

The race run exercised six initial endpoint pairs and six replacements. The seven earlier reader checks also passed, including 30 opposite-direction cases. [Parsed local timing summaries](results/629dfc9660ee-process.txt) include command occupancy, wait, service and persistence costs. A missing terminal tag increases estimator ambiguity. A verified receipt retains its measured delay. Duplicated observations are rejected. The estimator's minimum, median, p95, p99 and maximum are checked against the actual delivery list in each direction and size class.

## Unchanged gates

GitHub Actions and all 19 shared offline checks passed on 629dfc96. The suite counted 394 tests and eight fuzz seed suites. The combined runner returned 1 for independent demand. Each of the 23 log digests matched its manifest. The four independent CSVs matched eef086ba and df04d046 byte for byte. All 4,284 home transition records, including the 42 campaign identity lines, matched across all three runs. Home, sensitivity and cellular summaries were unchanged. Neither the engine nor the offline tests exercised live credentials or a production carrier.

| Shared simulation · ready to receipt | Attempts | Replies | Lost | Late | Min | Median | p95 | p99 | Max |
|---|---:|---:|---:|---:|---:|---:|---:|---:|---:|
| Home, both directions, 60 s phases, 1 ms grid | 123,279 | 123,279 | 0 | 0 | 118 | 151 | 175 | 180 | 186 |
| Original cellular upload | 592,077 | 588,130 | 3,947 | 24,724 | 171 | 263 | 714 | 1,356 | 3,565 |
| Original cellular download | 596,307 | 592,499 | 3,808 | 24,697 | 176 | 263 | 703 | 1,356 | 3,565 |

The thresholds are 200 ms at home and 750 ms for the recorded cellular late counters. The eight-account home simulation sustained 242.221 Mbps each way in the worst complete post-ramp sliding ten-second duplex window. Its median misses the strict goal below 125 ms. The independent fixed, additional, alternating and physical-writer schedules missed 6/84, 0/24, 4/24 and 137/288 respectively. Across them, 602,391 of 19,305,376 writes were late and none were lost. The independent failures prevent promotion regardless of the shared result.

[Bursts](bursts.md) repeated 104/336 failed directional phases across three policies. With a cap of eight or sixteen already-ready writes per command, all 100 and 500 kbps phases met 200 ms. At both 2 and 5 Mbps, each cap missed 12 of 28 directional phases. In the eight-write runs, moving from 40 to 80 ms simulated command occupancy took upload p95 from 175 to 211 ms. The corresponding upload distributions were 118 / 149 / 175 / 191 / 193 and 118 / 167 / 211 / 226 / 233 ms, with 5,572 attempts and replies in each, no losses and 0 versus 722 late. Download was 118 / 149 / 175 / 192 / 193 versus 118 / 167 / 211 / 226 / 233 ms with the same counts and 0 versus 720 late. The order is min, median, p95, p99, max. No new grouping policy was selected.

The cellular allocation study still missed 111/320 screen and 335/640 validation directions. The separate single-stream screens returned 200 and 144 rows. In the validation light workload, eight-write grouping delivered all 150,336 original writes with zero over 750 ms, but 22,800 still exceeded 200 ms. All ten extra CSVs matched d4be37ab. These timing models do not use the wall-clock cost of the local ledger.

## Next decision

Keep one writer decision owner. Test what happens when the budget owner dies after reservation, after publication and after reading the receipt but before the save. Recover with no parent hint about the failure. Preserve the refusal path, stale-owner rejection, exact body comparison, control reserve and closed-store fence. Then measure readiness with a delayed or missing notification under the same 2 and 5 Mbps workloads. Separate release-to-read wait from reader service, ordered delivery, command occupancy and durable commit. Keep automatic maintenance off, the current account policy unchanged and product integration, provider testing and Stage III deferred.

## Reproduce

Use the engine commit 629dfc96 for full qualification and af63b7f0 for the comparison script. They have the same engine tree. Use Go 1.27.1, the pinned dependencies, fresh external output directories and separate runs for timing and race instrumentation. The paired comparison needs the earlier ledger in local Git history. The full command and adverse controls preserve exit 1 when their independent gates fail.

```sh
export GOMAXPROCS=2 GOWORK=off GOPROXY=off GOTOOLCHAIN=local
out=$(mktemp -d)
reader=docs/stage2/studies/reader
python3 -B scripts/stage2/qualify.py --with-demand --out "$out/full"
python3 -B "$reader/recheck.py" --process-budget > "$out/race.log" &&
  python3 -B "$reader/process_budget_results.py" "$out/race.log"
python3 -B "$reader/recheck.py" --process-budget --timing > "$out/timing.log" &&
  python3 -B "$reader/process_budget_results.py" "$out/timing.log" --rounds 20
GOMAXPROCS=1 python3 -B docs/stage2/studies/retention/admission.py --replay --out "$out/replay"
```

Repeat the [reader checks](workflow.md#retention), [burst suite](bursts.md#verification) and [cellular studies](streams.md#reproduction-and-limits) without changing their schedules. Retain the full delivery and control logs. Exit codes and raw hashes belong with the revision tested.
