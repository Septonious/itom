# Stage II · Reader shutdown and retention cost

13 December 2026 · [Shared and independent report](results/066e109a2677.md) · [Qualification manifest](results/066e109a2677.json) · [Matched measurements](results/066e109a2677-cost.csv) · [Study manifest](results/066e109a2677-cost.json)

**Keep the shutdown check and the validator change.** The paired reader fixture now finishes every pending check before a successful shutdown. The new validator reduced allocations in all nine inventories and agreed with the previous implementation on 20,000 generated snapshots. No authentication, public format, ledger version, receipt condition, storage ceiling or deletion rule changed.

## Reader accounting

[6e46e999](https://github.com/Septonious/itom/commit/6e46e999da7e0cd3fc93e8d76f34ed28263b80f5) · [CI](https://github.com/Septonious/itom/actions/runs/49067615870) · [Previous comparison](timed-pair.md)

The [pair](../../engine/carrier/imap/pair_scheduler_test.go) now stops worker loops first. The socket leases still have their original operation and case deadlines. Workers join before the test checks that both lanes have finished, the event channel is empty and each reader's call count equals verified bodies plus completed empty checks. The error path still cancels active I/O. The test fails on an extra unaccounted command. No warning filter or delay was added.

The previous run showed 137 unmatched tail calls and 34 connection warning lines. The exploratory and clean reruns after the change each showed zero unmatched calls and zero connection warnings. This is consistent with the fixture interrupting final reads at shutdown. It cannot explain a remote provider failure. The outcomes below are the separate clean rerun at 6e46e999, using the same command sequence as the previous comparison.

* [One CPU rotating](results/6e46e999da7e-1-Rotating.csv) · [One CPU timed](results/6e46e999da7e-1-Timed.csv) · [Two CPUs rotating](results/6e46e999da7e-2-Rotating.csv) · [Two CPUs timed](results/6e46e999da7e-2-Timed.csv)
* 10,240 attempted, 10,240 consumed, zero missing and zero over 200 ms. The log reader checks both directions and every ordered message. The timed selector added a median of 5.462 and 5.095 ms to paired small-write p95 on one and two execution slots. Rotation stays preferable here.
* For each row take the median of 16 within-run nearest-rank statistics in ms from release to ordered consumption. Rates include both sizes, counted once per direction. These are finite local TLS timings.

| CPUs | Bytes | Direction | Selection | Attempted / verified / lost / late | Min / median / p95 / p99 / max | Mixed Mbps |
|---:|---:|---|---|---|---|---:|
| 1 | 1024 | up | rotate | 160 / 160 / 0 / 0 | 0.853 / 1.448 / 3.744 / 3.744 / 3.744 | 188.733 |
| 1 | 1024 | up | timed | 160 / 160 / 0 / 0 | 1.638 / 6.933 / 10.19 / 10.19 / 10.19 | 189.262 |
| 1 | 1024 | down | rotate | 160 / 160 / 0 / 0 | 0.817 / 1.314 / 3.673 / 3.673 / 3.673 | 188.668 |
| 1 | 1024 | down | timed | 160 / 160 / 0 / 0 | 1.877 / 6.873 / 11.089 / 11.089 / 11.089 | 189.716 |
| 1 | 65536 | up | rotate | 1120 / 1120 / 0 / 0 | 2.312 / 67.055 / 101.906 / 111.071 / 111.071 | 188.733 |
| 1 | 65536 | up | timed | 1120 / 1120 / 0 / 0 | 2.218 / 70.648 / 101.883 / 108.419 / 108.419 | 189.262 |
| 1 | 65536 | down | rotate | 1120 / 1120 / 0 / 0 | 2.241 / 66.984 / 102.127 / 110.273 / 110.273 | 188.668 |
| 1 | 65536 | down | timed | 1120 / 1120 / 0 / 0 | 2.446 / 70.789 / 102.999 / 109.926 / 109.926 | 189.716 |
| 2 | 1024 | up | rotate | 160 / 160 / 0 / 0 | 0.488 / 1.102 / 3.344 / 3.344 / 3.344 | 187.815 |
| 2 | 1024 | up | timed | 160 / 160 / 0 / 0 | 0.724 / 5.95 / 7.944 / 7.944 / 7.944 | 188.897 |
| 2 | 1024 | down | rotate | 160 / 160 / 0 / 0 | 0.526 / 1.114 / 3.3 / 3.3 / 3.3 | 187.543 |
| 2 | 1024 | down | timed | 160 / 160 / 0 / 0 | 0.862 / 5.895 / 7.378 / 7.378 / 7.378 | 187.394 |
| 2 | 65536 | up | rotate | 1120 / 1120 / 0 / 0 | 1.861 / 66.313 / 101.538 / 109.089 / 109.089 | 187.815 |
| 2 | 65536 | up | timed | 1120 / 1120 / 0 / 7 | 1.668 / 66.562 / 102.066 / 111.547 / 111.547 | 188.897 |
| 2 | 65536 | down | rotate | 1120 / 1120 / 0 / 0 | 1.983 / 66.273 / 102.008 / 108.933 / 108.933 | 187.543 |
| 2 | 65536 | down | timed | 1120 / 1120 / 0 / 3 | 1.84 / 66.367 / 102.178 / 111.68 / 111.68 | 187.394 |

The [parser](../../scripts/stage2/pair_evidence.py) is available in the sparse CI checkout. The historical command still works. Only archived logs through 89584662 need `--legacy-tail`. All four old and all four exploratory CSVs reproduced byte for byte. Fourteen runner tests and three race repeats of all policies passed. An initial local sparse-runner mock omitted its engine working directory, which turned a deliberate failure into an incomplete subprocess run. Supplying the normal working directory restored the expected verdict without changing that test.

## Retention decisions

| Tested source | Check | CI |
|---|---|---|
| [50e3d71e](https://github.com/Septonious/itom/commit/50e3d71e05abbdc1a6690af9ee3328b291c5c985) | [Cases and benchmarks](../../engine/carrier/imap/retention/validation_test.go) · [Commit study](studies/retention/commit_test.go) | [Actions](https://github.com/Septonious/itom/actions/runs/49067773732) |
| [066e109a](https://github.com/Septonious/itom/commit/066e109a26774e88753efc7a8ed32c9d606ee79b) | [Ledger validation](../../engine/carrier/imap/retention/ledger.go) | [Actions](https://github.com/Septonious/itom/actions/runs/49067890840) |

The account ID set is sized from actual records, with at most 128 per generation counted toward the initial capacity and at most 1,024 generation slots. Uniqueness still spans the account, including unresolved records. A separate, lazily allocated UID set is cleared on each generation and discarded after validation. The previous code kept a record ID per UID. The checks already require matching UIDs when both sources have evidence and reject duplicate record IDs, so a set suffices. A receipt-first UID remains occupied even when no tag has arrived. No state survives to another validator invocation.

Screened size hints alone, one UID check per record, their combination, and reuse of the generation map with and without a size hint. The unhinted version took 14 allocations on 128 complete records versus seven for the chosen version. Separate per-generation sets used 295 allocations on 8,192 complete records versus 43 with reuse. Kept the bounded local set. No cache, parallel writer, deferred persistence, skipped verification or altered bbolt option.

All nine combinations of terminal, receipt-first and dual evidence reject a repeated UID in one generation, even at the uint32 maximum. The same UID can recur in another generation. A repeated account record ID across generations still fails. A separate deterministic Go overlay with PCG seeds 5472 and 331 ran the old and new functions over 20,000 identical inputs. Both returned success for 5,922, a capacity error for 3,312 and invalid state for 10,766. Five short race runs, three focused race repetitions covering persistence, reopen, process exit and corrupt data, two uncached package repetitions and vet passed.

## Matched measurements

Go 1.27.1 on Linux amd64, GOMAXPROCS 1, one process at a time. Six pairs in alternating order. The [driver](studies/retention/measure.py) requires the engine, fork and study inputs to match apart from ledger.go. Each test binary uses the identical benchmark and a temporary overlay for the study. For the baseline only, overlay the ledger at the pinned predecessor. A first parser attempt read the verbose benchmark announcement as a measurement. The corrected parser collects only result rows and rejected eight missing or duplicated evidence cases.

Validation medians, before → after. Mixed generations contain equal numbers of receipt-only, tag-only, dual and pending records. The final column counts paired reductions in time out of six.

| Records | State | ns / validation | Bytes / validation | Allocations / validation | Faster |
|---:|---|---:|---:|---:|---:|
| 128 | pending | 8,486 → 3,416 | 9,352 → 4,904 | 11 → 3 | 6 |
| 128 | mixed | 13,770 → 4,964 | 13,808 → 7,296 | 20 → 7 | 6 |
| 128 | complete | 19,800 → 5,464 | 18,704 → 7,296 | 22 → 7 | 6 |
| 1024 | pending | 71,228 → 27,894 | 74,264 → 36,944 | 20 → 5 | 6 |
| 1024 | mixed | 113,270 → 39,758 | 109,912 → 39,336 | 92 → 9 | 6 |
| 1024 | complete | 148,996 → 43,554 | 149,080 → 39,336 | 108 → 9 | 6 |
| 8192 | pending | 641,968 → 261,083 | 602,632 → 301,392 | 97 → 39 | 6 |
| 8192 | mixed | 971,518 → 335,886 | 887,816 → 303,784 | 673 → 43 | 6 |
| 8192 | complete | 1,272,718 → 344,511 | 1,201,160 → 303,784 | 801 → 43 | 6 |

Reference-store cost measures actual synchronous public updates with complete snapshots. Start from the indicated inventory minus one generation. Add 128 records, each with a reservation and two separate pieces of evidence in alternating order. Verify the complete snapshot both before shutdown and after reopening. All 13,824 timed mutations succeeded. The table reports the median of six within-run nearest-rank statistics across 384 calls, in **microseconds**. The bbolt column is the median cumulative write time over all 384 changes, in milliseconds. File size is the final logical file length.

| Final records | Code | Min / median / p95 / p99 / max, µs | bbolt write ms | File bytes |
|---:|---|---|---:|---:|
| 128 | base | 8.75 / 55.93 / 144.38 / 226.23 / 319.23 | 1.686 | 65536 |
| 128 | candidate | 8.45 / 45.74 / 121.05 / 198.62 / 283.47 | 1.615 | 65536 |
| 1024 | base | 545.00 / 677.21 / 1065.11 / 1374.51 / 1571.28 | 4.198 | 524288 |
| 1024 | candidate | 367.75 / 458.83 / 789.86 / 902.37 / 1035.12 | 3.73 | 524288 |
| 8192 | base | 5508.64 / 6961.79 / 8421.00 / 11579.77 / 41053.85 | 51.514 | 4194304 |
| 8192 | candidate | 3450.67 / 3803.56 / 5985.55 / 7327.68 / 25854.49 | 43.77 | 4194304 |

Commit median improved in 5/6, 6/6 and 6/6 pairs respectively. Commit p95 improved in 5/6 at each size. At 8,192 records, the median fell by 45%. This test used private temporary files on tmpfs, one uncontended ledger at a time. It measures neither device flash performance nor power loss. The bbolt write counter includes database work and does not isolate sync cost. Concurrent lock wait, disk allocation high-water and hardware sync still need separate evidence. No network RTT improvement follows from this study.

At 200 Mbps per direction and 64 KiB of useful data per publication, eight equally loaded accounts would see roughly 47.7 publications per account per second in each direction. With three separate mutations per publication, one shared account ledger would need about 286 mutations per second over both directions, or an average service budget of 3.50 ms each before any headroom. The six individual run means at 8,192 records were 7.182–7.423 ms before and 4.110–4.809 ms after. Every run mean still exceeds that service budget. The example assumes symmetric steady saturation and one serialized store per account. It cannot predict actual traffic or carrier speed. The full-snapshot reference backend still needs further study.

All three shared CI runs passed. The 066e109a local campaign passed the 19 shared checks. All 23 log hashes were verified. The 4,284 transition messages, home, sensitivity, cellular and all four independent CSVs matched 11f3882c. Independent failure counts remain 6/84 fixed, 0/24 additional, 4/24 alternating and 141/288 physical writer cases. The combined command correctly returned a failing exit status.

### Reproduce

Run in a clean checkout at 066e109a with pinned modules. Choose a new path outside the repository. Allow enough space for the two temporary Go binaries and databases. Preserve the actual filesystem type with results.

```bash
python3 -B docs/stage2/studies/retention/measure.py \
  --base 50e3d71e05abbdc1a6690af9ee3328b291c5c985 \
  --out "$HOME/itom-retention-pairs"
python3 -B scripts/stage2/qualify.py --with-demand --out "$HOME/itom-retention-qualification"
```
