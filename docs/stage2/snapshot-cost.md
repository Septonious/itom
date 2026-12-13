# Stage II · Complete snapshot write cost

13 December 2026 · [Engine](https://github.com/Septonious/itom/commit/ee2186f79c54c19e93063132fc45e7328d2fce12) · [Actions](https://github.com/Septonious/itom/actions/runs/49070355171) · [Qualification](results/ee2186f79c54.md) · [Manifest](results/ee2186f79c54.json) · [All 54 measurements](results/ee2186f79c54-cost.csv) · [Run order and hashes](results/ee2186f79c54-cost.json)

**Keep the encoder for standalone use.** The full synchronous update improved against both the original and the [intermediate regression](ordered-evidence.md). At 8,192 records the candidate reduced the median by 19.4% against the original and 37.1% against ordered validation alone. Only two of six run means met the illustrative service budget. This remains a reference store.

## Change and integrity checks

[Disk store](../../engine/carrier/imap/retention/store.go) · [Canonical equivalence](../../engine/carrier/imap/retention/resource_audit_test.go) · [Process exit cases](history-restart.md)

Each commit still saves a complete, canonical version 2 JSON snapshot. The new writer reserves the checksum field, writes JSON state into the same output buffer, hashes exactly the state bytes and replaces the encoder's final newline with the outer closing brace. It rejects an unexpected terminator. This avoids the old extra copy of the full encoded state. The JSON library still uses its own internal storage. There is no pooling of account data, deferred sync, change to the checksum, change to version 1 recovery, or change to the provider protocol.

The exploratory comparisons used direct canonical byte checks, including empty versus absent generations, escaped account strings and pending, mixed and complete states. A size hint based on average record length failed to improve the large commit median. Copying only the changed generation looked cheaper on some calls but left additional aliasing risk and had inconclusive full cost under contention. Neither alternative was kept. The implementation retains both deep copies across the persistence boundary. On source, two uncached package repetitions, three focused race repetitions for validation, canonical equivalence, corruption and disk behavior, and vet passed.

## Matched comparison

[Driver](studies/retention/compare_store.py) · [Mutations and reopen test](studies/retention/commit_test.go) · [Earlier reference study](retention-cost.md)

* Original [5a0bbf9c](https://github.com/Septonious/itom/commit/5a0bbf9c043a146122ce6e438ca577fd4fc452a6) and ordered [c4f147f0](https://github.com/Septonious/itom/commit/c4f147f08a92f816010d93a314ff702ccb65e6ab) differ only in ledger.go in the engine. Ordered and candidate ee2186f7 differ only in store.go. Each test process used Go 1.27.1 on Linux amd64, GOMAXPROCS 1, the same fork, test sources and memory-backed temporary storage. All six permutations ran sequentially.
* All 18 raw logs matched the saved digests. Each inventory received 384 synchronous mutations, for 20,736 calls. All final snapshots matched both the independent model and the reopened database. The first negative check of the reader exposed a missing parent test verdict check. The driver now requires the named parent and three child verdicts. Fourteen missing or repeated evidence trials were rejected.
* Encoding columns use full inventories of **pending** records. Time and allocation figures are medians of six run results. Complete mutation timings use a different workload starting with complete earlier generations. The final generation fills with records and alternating receipt and confirmation order. The five commit quantiles are medians of within-run nearest-rank times. The last column summarizes the six run means, in milliseconds. Use that column for sustained serialized service cost.

| Records | Version | Encode µs | Bytes / encode | Allocations | Commit min / median / p95 / p99 / max, µs | Run means min / median / max, ms |
|---:|---|---:|---:|---:|---|---|
| 128 | original | 58.62 | 27,329 | 4.0 | 8.50 / 42.63 / 127.99 / 241.26 / 465.69 | 0.050 / 0.054 / 0.066 |
| 128 | ordered | 51.67 | 27,329 | 4.0 | 8.26 / 37.16 / 111.75 / 226.90 / 398.68 | 0.043 / 0.047 / 0.057 |
| 128 | candidate | 51.43 | 13,920 | 5.0 | 8.53 / 36.38 / 100.16 / 181.40 / 318.06 | 0.038 / 0.045 / 0.047 |
| 1024 | original | 449.97 | 213,193 | 4.0 | 365.67 / 459.24 / 980.80 / 1151.27 / 1423.15 | 0.546 / 0.569 / 0.580 |
| 1024 | ordered | 409.68 | 213,193 | 4.0 | 306.15 / 373.58 / 709.64 / 854.17 / 1407.00 | 0.445 / 0.450 / 0.473 |
| 1024 | candidate | 384.51 | 106,852 | 5.0 | 301.98 / 364.34 / 704.99 / 826.69 / 1027.37 | 0.428 / 0.442 / 0.482 |
| 8192 | original | 4249.97 | 1,622,276 | 5.0 | 3429.70 / 3853.72 / 7270.23 / 8799.94 / 22751.77 | 4.283 / 4.477 / 4.552 |
| 8192 | ordered | 3536.37 | 1,622,276 | 5.0 | 2854.99 / 4942.08 / 5698.41 / 7677.38 / 16837.03 | 4.331 / 4.525 / 4.626 |
| 8192 | candidate | 3283.22 | 811,406 | 5.0 | 2747.01 / 3106.84 / 5372.05 / 6496.49 / 18746.65 | 3.417 / 3.574 / 3.963 |

Against the original, commit median improved in 6/6 pairs at every size. The paired p95 counts were 5/6, 6/6 and 6/6. Against the intermediate, medians improved in 4/6, 4/6 and 6/6, p95 in 5/6, 4/6 and 6/6. At 8,192 records the median of the six maxima rose from 16.84 to 18.75 ms against the intermediate. The two smaller encodes took one more allocation even though they allocated about half the bytes. No result isolates a garbage collector effect.

At 200 Mbps per direction with full 64 KiB writes, three commits per write and eight equally loaded shared ledgers, one ledger needs to sustain 286.10 updates/s or 3.495 ms each. At 150 Mbps that budget becomes 4.660 ms. The candidate's 8,192-record means were below the second limit in six runs. There is no margin for smaller messages, account skew, waiting on the lock, CPU competition or slower storage in this calculation. It cannot establish actual goodput, phone durability, energy use or a network latency gain.

## Reproduce

Run on a clean clone with both earlier commits present. Use fresh output directories. Record the filesystem where `TMPDIR` resides.

```bash
python3 -B docs/stage2/studies/retention/compare_store.py \
  --original 5a0bbf9c043a146122ce6e438ca577fd4fc452a6 \
  --ordered c4f147f08a92f816010d93a314ff702ccb65e6ab \
  --out "$HOME/itom-store-cost"
python3 -B scripts/stage2/qualify.py --with-demand --out "$HOME/itom-store-full"
```

Shared local and GitHub checks passed, including the 19 local checks, 365 tests and eight seed suites. Independent demand remained red. All 23 log hashes were verified. The 4,284 transition records, home, sensitivity and cellular results and all four independent CSVs matched 11f3882c. The combined qualification returned 1 with 6/84 fixed, 0/24 additional, 4/24 alternating and 141/288 physical writer misses. The synthetic transport uses separate simulated service delays. These storage timings have no effect on the simulated RTT distribution.
