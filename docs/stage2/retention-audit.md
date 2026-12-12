# Stage II local retention resource audit

Base: 3a12c98a3530fe357a76c8b7c27ddac831ce9cfa. Scope: offline ledger accounting and local durable snapshot representation. No provider commands, automatic collection, transport, policy, protocol, estimator or runtime changes.

Repeated retirement of an already committed generation now returns the existing unchanged sentinel without persisting again. State and evidence requirements on first retirement are unchanged. Version 2 canonical JSON is assembled from a single state serialization and the digest of those exact bytes, instead of marshaling state twice. A test independently constructs the previous representation and verifies byte identity, including escaping, Unicode and nil/empty slices. Version 1 decode remains unchanged; version 2 canonical comparison and checksum rejection remain strict. Snapshot limits are retained.

The resource stress model independently tracks byte totals, reserve separation, record counts, accepted IDs and durable writes across 128 seeds with 512 attempts each and periodic local restore. Additional tests cover uint64 limits, concurrent diagnostic snapshots, idempotent retirement under a failing persistence callback, and local canonical decoding fuzz. Encoder-only benchmarks compare the former encoding with the candidate at 128, 1,024 and 8,192 records. These measurements do not represent disk fsync, provider quota or production throughput. Verify exact-revision CI. The snapshot backend remains a reference implementation, not a production journal.

Second campaign uses real temporary local bbolt databases: 32 close/reopen cycles with 512 committed records; 16 concurrent close races with up to 32 writers each, comparing accepted identifiers to durable state; both outcomes of an uncertain persistence callback; and a canonical encode/decode of the maximum physical metadata shape of 1,024 slots and 131,072 records. The full-size fixture is skipped in short race mode. Disk file length and canonical snapshot length are reported for the fixture only; bbolt file length is a high-water allocation, not currently used payload. No claim of power-loss certification, disk quota prediction or provider storage cleanup.

Third checkpoint clears obsolete local metadata references when an existing local removal is committed, including dropping the empty slice allocation. The removal preconditions are unchanged. Version 2 decode now compares the canonical envelope only once, preserving checksum and canonical validation. A deterministic local regression checks the backing array after removal and confirms that unrelated state is preserved.

## Final exact-revision qualification

Tested revision: `c1faa906ec4317a5f6e3f44d90cb42db4ecd28f9`. [CI run 49029344727](https://github.com/Septonious/itom/actions/runs/49029344727) completed successfully, including targeted regressions, complete retention package (90.4% statement coverage), five repeated short race suites, bounded canonical snapshot fuzz, benchmarks, all eleven engine packages in short mode and retention vet. Earlier checkpoints 49028965483 and 49029138579 also passed.

The independent accounting model exercised 65,536 attempts in 128 seeded traces, with periodic restore. Actual temporary databases passed 32 close/reopen cycles with 512 confirmed reservations. The final fixture file was 262,144 bytes with a 50,074-byte canonical snapshot. Sixteen concurrent shutdown fixtures attempted 512 concurrent reservations, plus 16 initial committed reservations; the final run restored all 99 accepted records without inventing or losing an accepted identifier. The maximum supported slot/record shape (1,024 slots and 131,072 pending records) round-tripped a 12,744,271-byte canonical snapshot. That number is for the fixture's short identities and small record sizes, not a universal maximum serialized byte size. Both persistence callback failure outcomes were tested: no commit, and commit followed by an error. The old ledger remained fenced in either case.

The final canonical snapshot fuzz campaign executed 408,334 inputs without reported failure; the earlier two campaigns executed 135,382 and 168,142 inputs, or 711,858 combined across the three runs. This is finite fuzzing, not a proof of complete coverage.

Encoder-only benchmark results for the final run:

| Records | Former ns/op | Candidate ns/op | Former B/op | Candidate B/op | Former allocs/op | Candidate allocs/op |
|---:|---:|---:|---:|---:|---:|---:|
| 128 | 80764 | 41827 | 27766 | 27354 | 8 | 4 |
| 1024 | 574240 | 324656 | 223772 | 230543 | 8 | 5 |
| 8192 | 5521092 | 3419931 | 2212685 | 2264694 | 15 | 11 |

The candidate lowers encoder time by approximately 38–48% on this runner. Allocation count decreases but allocated bytes do not consistently decrease; these measurements exclude validation, transaction, fsync and other runtime work. The snapshot format is byte-identical to the former canonical version 2 encoding. Legacy restoration and corruption rejection continue to pass. Repeated retirement no longer writes a redundant durable snapshot and obsolete local metadata references are cleared after removal.

Scope verdict: local ledger invariants, resource accounting and reference snapshot durability qualified for tested cases. The full-snapshot backend still has work proportional to the ledger size for each mutation; no claim of production storage efficiency, power-loss durability, real provider reconciliation or physical disk compaction. The checksum detects corruption, not malicious tampering or rollback. Existing transport and external maintenance behavior are unchanged. Production resource budgets and crash/power-loss acceptance remain open.
