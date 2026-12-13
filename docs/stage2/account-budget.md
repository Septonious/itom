# Stage II · One account budget across two endpoint processes

13 December 2026 · [Progress](progress.md) · [Earlier reader work](consumer.md) · [Storage costs](snapshot-cost.md)

**Keep the reservation check for standalone work.** It reduces the local cost of refusing a write on a full account. The separate endpoint study shows how an upload can remain unconfirmed while the reverse direction progresses. It also distinguishes a busy command from a slow reader. The tests use a local TLS mailbox and deterministic fixture content. They provide no field latency or provider throughput estimate.

## Tested revisions

| Commit | Change | Evidence |
|---|---|---|
| [748c3a9a](https://github.com/Septonious/itom/commit/748c3a9acad1fc5dc32f53342cc278450280d00d) | Starting point | [Previous budget and interruption controls](consumer.md#one-decision-owner-and-one-account-ledger) |
| [eef086ba](https://github.com/Septonious/itom/commit/eef086bae1516376e6a250ad6d9736479b93901e) | Ledger reservation and restore | [Full report](results/eef086bae151.md) · [Manifest](results/eef086bae151.json) · [Actions](https://github.com/Septonious/itom/actions/runs/49093717796) |
| [50a55294](https://github.com/Septonious/itom/commit/50a55294a69f2eee81fcadf148d1be5bc4809cd4) | Independent endpoints with one decision owner | All eight [reader checks](studies/reader/recheck.py) passed, including 30 opposite-direction cases. The new study verified 216 data deliveries with the race detector and 1,440 in an ordinary run. |
| [d4be37ab](https://github.com/Septonious/itom/commit/d4be37aba51b22cb95f8b3717ba819e3c99182c1) | Passive timing and comparison tools | Same engine. Overlay vet passed. The new test repeated both sets of deliveries and checked duplicate observations and ambiguous command outcomes. |

The full runner at eef086ba returned 1. Shared checks passed 19/19, including 391 tests and eight fuzz seed suites. Independent demand still missed 147/420 cases with 602,391 late writes and no losses in 19,305,376 writes. The four independent CSVs matched df04d046 byte for byte. All 23 log hashes checked out. Home, sensitivity and cellular summaries agreed. The shared home median was 151 ms on the 1 ms grid. The strict target remains below 125 ms.

## What changes in the ledger

The [account ledger](../../engine/carrier/imap/retention/ledger.go) computes remaining aggregate bytes, DATA bytes and records during full validation of a committed image. Restore reconstructs those values. Each mutation still validates the complete candidate and passes a detached copy to persistence. A successful save publishes the new image and capacities together under the same lock. A save error fences the owner until durable state can be reopened.

`CheckReserve` allows the single scheduler to avoid assigning an occupied writer to a request that cannot fit. A positive result is advisory. `Reserve` repeats the checks under lock and returns an ID only after persistence. Keeping these decisions separate matters for concurrent callers. In the contention test all 32 callers saw room, one won the last DATA byte and the control byte was still available. A concurrent user of this API must handle a failed reservation after a positive check. The process fixture uses one serialized allocator.

[Tests](../../engine/carrier/imap/retention/reservation_test.go) cover 2,880 deterministic comparisons with full candidate validation, uncertain saves, overflow, exhausted IDs, metadata, foreign collection evidence, stale folders and exact release. No durable or wire format changed. Active and retired slots count toward the same account. There is no automatic folder removal.

## Paired cost of refusal

[First six pairs](results/eef086bae151-cost.csv) · [Hashes](results/eef086bae151-cost.json) · [Repeat](results/eef086bae151-repeat.csv) · [Hashes](results/eef086bae151-repeat.json)

The same Go 1.27.1 binary build procedure used `GOMAXPROCS=1` and memory-backed temporary storage. Each six-pair experiment alternated run order. The baseline uses the ledger from 748c3a9a. The candidate uses eef086ba. The [benchmark](../../engine/carrier/imap/retention/reservation_benchmark_test.go) leaves one record slot and requests one byte more than ordinary data can claim. Values are medians of twelve reported operation costs. Every paired refusal was faster and allocated zero bytes on the candidate.

| Slots | Records | Before ns | After ns | Before B / allocations | After B / allocations |
|---:|---:|---:|---:|---:|---:|
| 1 | 127 | 1,595.50 | 24.17 | 4,288 / 3 | 0 / 0 |
| 8 | 1,023 | 11,083.00 | 37.44 | 33,760 / 10 | 0 / 0 |
| 64 | 8,191 | 85,884.50 | 164.45 | 274,608 / 72 | 0 / 0 |

An initial variant copied each generation descriptor during the lookup. It took about 235 ns per rejection on the largest input. The retained version shares an indexed lookup with other ledger methods. Lookup still scales with generation count.

Successful updates have different costs. Each run grew the last slot from zero to 128 records and synchronously committed 384 separate changes, alternating receipt-first and tag-first ordering. Every final snapshot was reopened and compared. The median of run means changed from 46.7 to 49.7 µs at 128 records, 450.3 to 455.9 µs at 1,024 and 3.752 to 3.623 ms at 8,192. The candidate improved 6, 6 and 9 of 12 pairs respectively. At 1,024 it improved just one of six in the first experiment, then five of six in the repeat. At 8,192 only four candidate run means fell below the illustrative 3.495 ms budget. There is no consistent fast path for fresh commits or evidence of phone durability from this comparison.

## Independent owners

[Coordinator](studies/reader/process_budget_test.go) · [Endpoints](studies/reader/budget_endpoint_test.go) · [Transcript checker](studies/reader/process_budget_results.py)

The coordinator owns one profile, one fixed account, a bidirectional flight and one locked disk ledger. Two child processes each own four TLS roles. Four roles per endpoint means eight physical sockets across the pair. The profile counts one local set. Bootstrap inspection finishes before the two leases start. A separate inventory audit runs after both children exit.

Each trial uses two generations per direction. Each round publishes two setup bodies, one upload and seventeen downloads. The local mailbox accepts the upload and withholds its terminal response until all seventeen reverse deliveries finish. The missing tag stays ambiguous. One ordering reads the upload immediately and the other waits until the reverse completions. The second round reverses that order.

* The first replacement waits for the last reverse command and both owner exits. A stale owner cannot change its successor. At the second limit, the reverse writer is ready and the ledger denies further DATA before a grant. All 40 literals remain charged, including two receipt-only writes. Each literal is 1,186 bytes. The DATA charge is 47,440 bytes, with 1,186 more available to control. A separate copy tests the control reservation.
* Each child reconstructs expected content locally. It receives no sender UID or expected receipt from the parent. The two logs contain references and digests. Both are checked against the reopened ledger, generation inventory and exact sequence. Negative cases drop and duplicate entries, change the body digest or validity and reverse a tag outcome. Nine altered transcripts were separately rejected during development.
* Read, verified receipt and command completions enter separate timing histories. Repeated observations must be ignored. An uncertain tag increments ambiguity and contributes no measured command duration. The estimator's receipt percentiles must agree with the source samples after replacement. The diagnostic command interval still shows how long a worker was occupied.

## Local timing

The primary interval starts before admission and ends when the parent has persisted a verified receipt. This includes pacing, reservation, scheduling and local process overhead. The wait begins at the parent's observation of publication and ends at its read request. Service is measured inside the reader from calling `ReadNext` through the local body check. Each duration uses one monotonic clock. Service sits inside the parent call interval. Never add it again or subtract timestamps across processes.

These results are for d4be37ab. All values are milliseconds, nearest rank, with late defined as strictly above 200 ms. Each ordinary series covers 20 repetitions of both orderings. Instrumented results use three repetitions.

| Run and direction | Attempts | Verified | Lost | Late | Min | Median | p95 | p99 | Max |
|---|---:|---:|---:|---:|---:|---:|---:|---:|---:|
| Ordinary, upload read first | 40 | 40 | 0 | 0 | 0.306 | 0.450 | 0.723 | 1.374 | 1.374 |
| Ordinary, upload read last | 40 | 40 | 0 | 0 | 64.260 | 65.821 | 69.251 | 120.032 | 120.032 |
| Ordinary, download | 1,360 | 1,360 | 0 | 0 | 0.328 | 3.697 | 4.722 | 5.028 | 49.297 |
| Race, upload read first | 6 | 6 | 0 | 0 | 1.791 | 2.180 | 2.667 | 2.667 | 2.667 |
| Race, upload read last | 6 | 6 | 0 | 0 | 68.742 | 69.998 | 73.510 | 73.510 | 73.510 |
| Race, download | 204 | 204 | 0 | 0 | 1.521 | 3.216 | 4.166 | 5.601 | 6.341 |

When the reader went last, median wait was 65.288 ms and median service 0.247 ms. Reading first yielded 0.001 ms wait and 0.204 ms service. Despite the early receipt, the median occupied upload command lasted 65.733 ms before the injected failure. A stalled command and a stalled receipt can have very different costs. The fixture imposes this ordering. It cannot attribute a field spike to the same cause.

The ordinary and race log SHA-256 values were `d8ccfeaadc297f89dd42be63fa9a8eca38ff4ce8e0a95642177d96c7eb3de042` and `8df0c4139cecd7cbba9e8dac7ab768d5add0bde0d4bec8b926b7663ec1e97d6e`. The exercise only proves ordered fixture-body delivery. Real peer authorization, independent scheduling without coordinator barriers, sustained demand, process death during a common reservation and device storage remain open.

## Reproduction

Use d4be37ab for the original cost and endpoint tests. Use fresh output paths outside the checkout. The four-way result includes ordinary, race, rejection and commit evidence. Repeat the cost command with a second empty output directory for twelve pairs.

```sh
set -eu
out=$(mktemp -d)
export GOMAXPROCS=2
reader=docs/stage2/studies/reader
python3 -B "$reader/recheck.py" --process-budget > "$out/race.log"
python3 -B "$reader/process_budget_results.py" "$out/race.log"
python3 -B "$reader/recheck.py" --process-budget --timing > "$out/timing.log"
python3 -B "$reader/process_budget_results.py" "$out/timing.log" --rounds 20
GOMAXPROCS=1 python3 -B docs/stage2/studies/retention/admission.py --out "$out/cost"
```
