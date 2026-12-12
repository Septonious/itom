# Stage II cellular pacing refinement

12 December 2026 · local checkpoint · standalone Go simulation

Baseline `856719edbe4de08b2a1f7501e477a756fc545905` · tested code `0c25cf8632843d616f15d4ce5c43e8db6d1688e9` · engine tree `8d60ae7de69b3732e5d03d07015054ba5dd67cc1`.

## Decision

Keep the opt-in responsive controller for further comparison. Late bulk probes fell by 59.4% on the [previous cellular fixture](cellular-recovery.md). Mean simultaneous service fell by 1.3% up and 0.5% down. **Upload p95 including sender wait rose 21 ms**, and worst-case ready-to-receipt time still reached 3.565 s. Stage II qualification remains open.

The prior cadence still assumed 32 batches when a cut left room for a handful of messages. With elevated delay, the controller now spaces the number of whole units that fit, up to 32. It distributes them over 80% of the target, switching to 80% of the learned threshold above 1.5 times target. At high delay it caps total exposure at 1.5 units per granted path, pooled by direction. Four grants therefore allow six units. A pacing hold records demand. Verified clean windows at moderate elevation permit doubling within the existing ceiling. Existing debt stays charged. No new timers, traffic or path changes enter the controller.

A six-unit cap with spacing over the entire high threshold and the old recovery step missed the service floor in five seed-direction pairs. Seven units at 90% spacing retained service but left 1,261 late probes. Selection used the 448 original seeds. No thresholds in the fixture were relaxed.

## Paired observations

The 40 s bulk phase attempts 160 independent probes per direction per seed. Loss is separate from successful replies over 750 ms. Times are pooled nearest-rank milliseconds. Rates use in-window sink bytes in decimal Mbps. See the [fixture description](cellular-recovery.md) for rate changes, loss and caveats.

| 448 seeds | Mbps | Final 5 s | Replies | Lost | Late | Min | Median | p95 | p99 | Max |
|---|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|
| Previous up | 4.3449 | 9.7568 | 70278 | 1402 | 801 | 146 | 272 | 610 | 767 | 1169 |
| Refined up | 4.2881 | 9.8568 | 70278 | 1402 | 369 | 146 | 267 | 563 | 671 | 921 |
| Previous down | 4.3461 | 9.7615 | 70333 | 1347 | 865 | 144 | 270 | 612 | 770 | 1190 |
| Refined down | 4.3235 | 9.8657 | 70332 | 1348 | 308 | 144 | 268 | 568 | 681 | 954 |

Of the 677 remaining late replies, 638 were sent in the first second after the drop to 1 Mbps. Previously this was 1,105 of 1,666. Combined late and lost probes fell from 4,415 to 3,427. All 896 directional comparisons retained at least 70% of fixed service over the full load and the last five seconds. Minimum full shares were 71.18% up and 72.55% down. Both p95 and combined misses stayed below half the fixed reference per direction and seed.

### Data including sender wait

For saturated traffic each stream has another unit ready on the preceding admission. These are elapsed times from that instant until a real receipt, including returns after the local timeout. Missing counts cover data or receipt loss. Admission changes how many units enter the simulation.

| 448 seeds | Replies | Missing | Min | Median | p95 | p99 | Max |
|---|---:|---:|---:|---:|---:|---:|---:|
| Previous up | 595787 | 4116 | 171 | 264 | 693 | 1394 | 3565 |
| Refined up | 588130 | 3947 | 171 | 263 | 714 | 1356 | 3565 |
| Previous down | 595602 | 3946 | 176 | 272 | 714 | 1393 | 3565 |
| Refined down | 592499 | 3808 | 176 | 263 | 703 | 1356 | 3565 |

### Separate asymmetric check

After selection, seeds 2001–2064 moved the drop to second 19 and kept 2 Mbps down with 1 Mbps up. Each direction attempted 10,240 probes. This additional comparison used the evidence archive's temporary Go test. It did not change the standard suite.

| 64 seeds | Mbps | Replies | Lost | Late | Min | Median | p95 | p99 | Max |
|---|---:|---:|---:|---:|---:|---:|---:|---:|---:|
| Previous up | 4.2776 | 10039 | 201 | 29 | 146 | 276 | 554 | 656 | 984 |
| Refined up | 4.2658 | 10039 | 201 | 13 | 146 | 273 | 546 | 607 | 812 |
| Previous down | 4.2601 | 10058 | 182 | 56 | 144 | 274 | 542 | 646 | 975 |
| Refined down | 4.2711 | 10059 | 181 | 20 | 144 | 274 | 536 | 608 | 809 |

## Verification and limits

Go 1.27.1, Linux amd64. Module verification, vet, ten targeted pacing and response repetitions, shared home and cellular regressions, 202 top-level tests, two fuzz seed suites and one short race pass succeeded. Conductor statement coverage reached 98.1%. The manifest command still has no dedicated tests. The 5,376 cellular summary and observation rows matched between targeted and full runs after reassembling JSON output fragments. Home equivalence and the existing 200 ms home check passed.

Run from `engine/` with the pinned dependencies available.

```sh
go mod verify
go vet -mod=readonly ./...
go test -mod=readonly -run 'Test(Respons|Pacing)' -count=10 ./conductor
go test -mod=readonly -run 'Test(CellularShared|Respons|HomeShared|Pacing)' -count=1 -v ./conductor
go test -mod=readonly -p 1 -count=1 -cover -timeout 180s -json ./...
go test -mod=readonly -race -p 1 -short -count=1 -timeout 180s ./...
```

This covers local admission against virtual links with four fixed grants on cellular. The slowest phase imposes 430 ms before queueing. Actual provider service, retries, mobile integration and field performance remain unverified. No remote CI or independent EGM review was performed. The EGM-Lite preflight document was unavailable.
