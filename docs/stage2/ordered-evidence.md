# Stage II · Delayed capacity and ordered evidence

13 December 2026 · [Qualification](results/c4f147f08a92.md) · [Manifest](results/c4f147f08a92.json) · [Device rows](results/c4f147f08a92-delayed.csv) · [Paired costs](results/c4f147f08a92-cost.csv) · [Study manifest](results/c4f147f08a92-cost.json) · [Unordered costs](results/c4f147f08a92-disorder.csv)

**Keep the stable planner as the default. Track full commits separately from validation.** Faster validation alone did not reduce the synchronous cost of large updates. These are standalone Go comparisons. No external service, device, wire or authentication change was involved.

[5a0bbf9c](https://github.com/Septonious/itom/commit/5a0bbf9c043a146122ce6e438ca577fd4fc452a6) · [Test checkpoint CI](https://github.com/Septonious/itom/actions/runs/49069471625) · [c4f147f0](https://github.com/Septonious/itom/commit/c4f147f08a92f816010d93a314ff702ccb65e6ab) · [Implementation CI](https://github.com/Septonious/itom/actions/runs/49069520247)

## Can first grants survive setup delays?

The [delayed-start test](../../engine/conductor/delayed_test.go) extends the [immediate-completion comparison](waiting.md). Each policy received the same 36 demand schedules, with five users and twenty devices initially requesting eight of fifteen accounts each. Each account permits two four-role grants. At each setup limit, seed 0 through 11 selects 6 to 28 total grants in steps of two, with three extra sockets. The extra sockets cannot supply a partial grant. Limit counts concurrent starts across the profile.

PCG(17740, seed) selects one device per decision. It parks, changes target, changes permissions, changes sharing or makes no change. Each run has 700 decisions and a final drain, for 25,200 demand decisions per policy. The demand changes are paired. The actual assignment determines which failures are encountered. Each grant takes 1–3 turns to be eligible for verification, or 9 on a deterministic slow path. A path and turn dependent fault interrupts the data reader at setup. Eligible failures can be retried every eleventh decision after joining. Retiring grants still count against both limits for 1–3 turns. Stale verification and duplicate joins must fail.

The fixture uses local Go leases and startup callbacks with synthetic evidence for both directions. It checks plan constraints, membership, resource charges and complete shutdown at every applicable step. It has no sockets or wall-clock readiness measurements. Counts below sum all seeds. A served device has a usable grant, regardless of how many other grants it requested. Waiting counts eligible device decisions **after** ten consecutive decisions with no usable grant. Longest is the maximum such run including its first ten decisions.

| Limit | Policy | Starts = joins | Opened | Failed | Interrupted | Usable grant decisions | Served device decisions | Waiting | Longest |
|---:|---|---:|---:|---:|---:|---:|---:|---:|---:|
| 1 | stable | 3046 | 2522 | 166 | 358 | 66169 | 57899 | 16109 | 214 |
| 1 | queued | 2891 | 2395 | 152 | 344 | 66668 | 58586 | 15539 | 152 |
| 4 | stable | 5850 | 4734 | 291 | 825 | 110653 | 70791 | 7497 | 214 |
| 4 | queued | 5675 | 4620 | 261 | 794 | 111749 | 71812 | 6819 | 126 |
| 8 | stable | 6165 | 4951 | 298 | 916 | 113097 | 71449 | 7204 | 214 |
| 8 | queued | 6088 | 4897 | 320 | 871 | 113553 | 71942 | 6681 | 126 |

Served device decisions improved in 8/12, 12/12 and 6/12 pairs. At eight starts the new order encountered 22 more failures. The worst wait across seeds improved at each limit but one paired run at each limit regressed. The four-start case warrants further comparison. It does not set a production limit. A waiting queue cannot create capacity when no compatible incumbent releases its grant. The full clean test produced the same 72 rows as the exploratory run. Ten short race repetitions and a full isolated race comparison passed.

## Does order remove allocation safely?

[Ledger](../../engine/carrier/imap/retention/ledger.go) · [Order tests](../../engine/carrier/imap/retention/order_test.go) · [Earlier comparison](retention-cost.md)

Strictly increasing record IDs across **all** generations prove uniqueness. The per-generation proof for UIDs skips only unresolved zeros, retaining the previous nonzero value across gaps. If either proof fails, use the corresponding duplicate set. Preserve every other check, including tag and receipt agreement, account limits and exact folder and generation ownership. No sorting or in-place mutation. The per-generation proof can still succeed when global IDs interleave.

The initial screen included the previous implementation, ordered checks, a dense bitmap and a UID-only variant. For 8,192 ordered complete records the four took 43, 6, 7 and 39 allocations each. The bitmap needed only seven on interleaved IDs compared to 39 with ordered checks, but took 44 on the sparse reversed case versus 43 before. The simpler ordered path was selected for matched evaluation. The screen ran alongside other work, so its timing did not contribute to the paired numbers below.

The old validator from [50e3d71e](https://github.com/Septonious/itom/commit/50e3d71e05abbdc1a6690af9ee3328b291c5c985) and this candidate produced identical results across 20,000 generated cases with PCG(5472, 331). They accepted 5,922, rejected 3,312 for capacity and rejected 10,766 for invalid state. Directed cases cover 64 permutations, reversed evidence, gaps, maximum UID, duplicate record IDs across generations and conflicting receipts. Three focused race repetitions, two uncached package runs and vet passed.

### Matched costs

Go 1.27.1, Linux amd64, GOMAXPROCS 1, six alternating pairs, identical build inputs apart from the ledger source. Compare 5a0bbf9c → c4f147f0. Medians of six runs. The final column counts paired reductions in validation time.

| Records | Evidence | ns / validation | Bytes / validation | Allocations / validation | Faster |
|---:|---|---:|---:|---:|---:|
| 128 | pending | 3,248 → 721 | 4,904 → 0 | 3 → 0 | 6 |
| 128 | mixed | 4,839 → 755 | 7,296 → 0 | 7 → 0 | 6 |
| 128 | complete | 5,278 → 785 | 7,296 → 0 | 7 → 0 | 6 |
| 1024 | pending | 27,460 → 5,724 | 36,944 → 0 | 5 → 0 | 6 |
| 1024 | mixed | 39,261 → 6,034 | 39,336 → 0 | 9 → 0 | 6 |
| 1024 | complete | 43,234 → 6,164 | 39,336 → 0 | 9 → 0 | 6 |
| 8192 | pending | 225,084 → 49,038 | 301,392 → 5,840 | 39 → 6 | 6 |
| 8192 | mixed | 312,678 → 49,616 | 303,784 → 5,840 | 43 → 6 | 6 |
| 8192 | complete | 344,248 → 50,809 | 303,784 → 5,840 | 43 → 6 | 6 |

The additional layouts use 8,192 complete records. A reversed UID does not imply a reversed account ID. The combination that defeats both proofs has a small time regression.

| Layout | ns / validation | Bytes / validation | Allocations / validation | Faster |
|---|---:|---:|---:|---:|
| interleave | 359,878 → 225,019 | 303,784 → 301,392 | 43 → 39 | 6 |
| sparse | 342,446 → 49,198 | 303,784 → 5,840 | 43 → 6 | 6 |
| backwards | 344,662 → 179,227 | 303,784 → 8,232 | 43 → 10 | 6 |
| interleaved-sparse-reversed | 344,225 → 351,848 | 303,784 → 303,784 | 43 → 43 | 2 |

The [reference store](../../engine/carrier/imap/retention/store.go) commits a complete snapshot for each reservation and each of two pieces of evidence. Across 13,824 timed changes all final inventories matched in memory and after reopen. Each row gives the medians of six within-run nearest-rank statistics for 384 calls. The bbolt write counter is cumulative over those calls. One uncontended account on tmpfs, without simulated network delay.

| Final records | Code | Min / median / p95 / p99 / max, µs | bbolt write ms | File bytes |
|---:|---|---|---:|---:|
| 128 | base | 8.37 / 43.14 / 115.68 / 228.32 / 308.86 | 1.652 | 65536 |
| 128 | candidate | 8.59 / 38.81 / 110.32 / 208.46 / 381.49 | 1.928 | 65536 |
| 1024 | base | 362.37 / 453.93 / 793.63 / 996.00 / 1230.77 | 3.631 | 524288 |
| 1024 | candidate | 304.09 / 371.50 / 694.48 / 792.89 / 896.19 | 3.539 | 524288 |
| 8192 | base | 3405.64 / 3707.90 / 5895.44 / 7796.10 / 43247.60 | 30.12 | 4194304 |
| 8192 | candidate | 2872.66 / 4964.04 / 5691.94 / 7644.22 / 26600.74 | 32.157 | 4194304 |

Full commit median improved in 5/6, 6/6 and **0/6** pairs at increasing sizes. The corresponding p95 counts were 3/6, 5/6 and 5/6. At 8,192 records every candidate run mean (4.479–4.641 ms) exceeded every baseline run mean (4.112–4.406 ms). This was a regression even though ordered validation alone cost 85% less. Neither version fits the [3.50 ms illustrative service budget](retention-cost.md#matched-measurements). No inference about phone flash, actual user throughput, provider behavior or RTT follows. Check the full encoding and copy path against both revisions.

## Verification

Both shared CI runs passed. At c4f147f0 the local combined run passed all 19 shared checks, including 365 tests and eight fuzz seed suites across eleven packages, and failed the independent gate as expected. All 23 log hashes were verified. The 4,284 transition messages, home, sensitivity, cellular and four independent CSVs matched 11f3882c. There were still 6/84 fixed, 0/24 additional, 4/24 alternating and 141/288 physical writer misses. These storage and device simulations do not establish a reduction in those misses.

From a clean c4f147f0 checkout, run the following on the same storage class. Use fresh output locations.

```bash
go -C engine test -mod=readonly -v -count=1 -run '^TestProfileDelayedSelection$' ./conductor
go -C engine test -mod=readonly -race -count=3 -run '^Test(Validation|DiskStore|SnapshotChecksum)' ./carrier/imap/retention
python3 -B docs/stage2/studies/retention/measure.py --base 5a0bbf9c043a146122ce6e438ca577fd4fc452a6 --out "$HOME/ordered-cost"
GOMAXPROCS=1 go -C engine test -mod=readonly -run '^$' -bench '^BenchmarkAuditValidationOrder$' -benchtime=180ms ./carrier/imap/retention
python3 -B scripts/stage2/qualify.py --with-demand --out "$HOME/ordered-full"
```

For the extra layout table use the same source overlay as the driver for the old ledger. Build both test binaries with `go test -c` and run each six times in alternating order at 180 ms per benchmark.
