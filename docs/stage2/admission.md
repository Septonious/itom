# Stage II admission and mailbox evidence

12 December 2026 · offline candidate · integration and field acceptance pending

## Provenance and boundaries

Base `82203a272f69199fefff5826d7e0e83dcf999b96` contains the CP14 restoration, six audit fixes, loopback campaign and stricter evidence checks. Only the flight controller, its directional regressions and its TLS fixture came from the earlier `e87a5e7c` work. The separate paused pacing experiment provided a starting hypothesis. No historical branch was merged.

| Commit | Change |
|---|---|
| `879ff873` | Reproduced the flight budget and its regressions on the corrected CP14 engine |
| `71fca29e` | Verified TLS delivery with independent expected content, retained uncertain charges and bounded cancellation |
| `08239a43` | Added optional paced admission and shared return path tests |
| `f4cf48af6ba6829cadf06bbf91a93eb11c836218` | Integrated pacing with one local timer and passive timing observations in the TLS fixture |

Tested engine tree `7bf98e74bf71af9d378d1e812968787d8709d35d`. The pinned go-imap fork tree remains `298b5a705cedb62ac6c6636608d72dcaaee6c286`. The engine tree pins the implementation, tests and workload definitions together. No Android, provider, DNS or production wire changes.

## Decisions and rejected alternatives

The scheduler owns directional byte limits and outstanding tickets within one generation. A path has 16 slots per direction. A policy tick can reduce future grants while existing work drains. Repeated healthy demand permits bounded recovery. No budget decision releases a storage charge. On each direction the first grant selects the admission mode for the generation.

The paced option allows a batch of max(unit, limit / 32) useful bytes every 63% of target / 32. At a 4 MiB limit, 64 KiB units and a 200 ms target this gives two units every 3.9375 ms. The caller waits for progress on capacity exhaustion or schedules a monotonic deadline on a pacing hold. A wakeup delayed by at most a quarter interval preserves cadence. Larger slips restart it without accumulated credit. Timing constants are experimental and calibrated on these fixtures.

- Unpaced delivery missed the 200 ms target even when small probes sampled just before a burst looked healthy. Schedule observers 1 ms after the tick to catch the queue.
- Four large batches reduced the 60 s data service peak from 221 to 182 ms, yet including sender wait still yielded a 278 ms peak and 203 ms p95. Reject that approach.
- A 4 ms period met the latency check but missed a local 99% relative throughput guard on the finer grid. The chosen cadence passed both resolutions. Both grids informed tuning. They provide regression checks, with independent validation still required.
- The pacing allocation check observes zero allocations for a successful grant and completion after construction. It says nothing about total app CPU, timer cost or battery life.

## Shared return path

Use the published home workload, seed 1, eight fixed grants of 15, 500/500 Mbps client, 1 Gbps peer, 40 ms per publication, two cycles of 100 kbps through 5 Mbps light bursts and idle gaps, then download, upload and duplex with quiet recovery. Bulk phases each last the indicated duration. Each data unit and its 64-byte receipt cross both virtual links. Count bytes on simulated arrival at the receiver. Check every complete 10 s window at 1 s steps after 5 s. This model omits TCP, real mailbox contention, retries and cryptography.

The primary delay starts when an offered unit is ready and ends on receipt. Each saturated stream offers its next unit on admission of its previous one. Light units become ready when their last byte is available. Record admitted work through drain. The generator stops requesting new grants at phase end. The counts below cover all admitted units, with zero losses. Late means over 200 ms. Values are milliseconds with nearest-rank percentiles. The rate is the slowest qualifying window across all bulk phases and directions.

| Grid | Bulk | Policy | Sent and received | Late | Min | Median | p95 | p99 | Max | Mbps |
|---|---|---|---:|---:|---:|---:|---:|---:|---:|---:|
| 1 ms | 15 s | Budget | 39,280 | 2,207 | 118 | 143 | 205 | 238 | 277 | 243.637 |
| 1 ms | 15 s | Paced | 39,071 | 0 | 118 | 150 | 176 | 181 | 189 | 242.798 |
| 1 ms | 60 s | Budget | 124,848 | 6,122 | 118 | 144 | 200 | 231 | 317 | 241.697 |
| 1 ms | 60 s | Paced | 123,465 | 0 | 118 | 150 | 176 | 181 | 200 | 242.745 |
| 0.5 ms | 15 s | Budget | 39,626 | 2,058 | 117 | 142 | 200.5 | 232.5 | 274 | 246.573 |
| 0.5 ms | 15 s | Paced | 39,250 | 0 | 117 | 149 | 174.5 | 180.5 | 186.5 | 244.423 |
| 0.5 ms | 60 s | Budget | 125,909 | 4,622 | 117 | 142.5 | 196 | 227.5 | 314 | 246.153 |
| 0.5 ms | 60 s | Paced | 124,158 | 0 | 117 | 149.5 | 174.5 | 181.5 | 197.5 | 244.371 |

The 1 ms, 60 s candidate trades a 6 ms higher median for a 117 ms lower maximum. There is no margin at the hard limit. Its 1,984 separate observer exchanges all returned within 200 ms, with 118 / 134 / 154 / 154 / 155 ms min / median / p95 / p99 / max. These observers consume shared link service without application credit. The full campaign's application and per-account probe schedule remains outstanding. The strict median goal below 125 ms remains unmet.

## Variable cellular

The separate one-direction-at-a-time model uses four grants, 16 KiB units, 40 s saturated demand and 384 seeds. The return path is uncongested. This model applies one store delay. Each row pools 61,440 attempted probes, scheduled every 250 ms. Late means a successful response over the 750 ms deadline. Mbps is mean simulated completed payload rate. Loss draws depend on serialization phase, which can differ between policies.

| Direction | Policy | Replies | Lost | Late | Min | Median | p95 | p99 | Max | Mbps |
|---|---|---:|---:|---:|---:|---:|---:|---:|---:|---:|
| Up | Fixed depth | 60,896 | 544 | 12,339 | 100.051 | 408.522 | 2051.568 | 2123.872 | 2149.184 | 5.387 |
| Up | Budget | 60,835 | 605 | 0 | 100.051 | 203.317 | 474.624 | 521.384 | 725.800 | 4.298 |
| Up | Paced | 60,835 | 605 | 0 | 100.051 | 203.997 | 474.624 | 521.312 | 725.800 | 4.282 |
| Down | Fixed depth | 60,853 | 587 | 11,568 | 100.026 | 199.568 | 2032.544 | 2090.624 | 2186.432 | 8.764 |
| Down | Budget | 60,808 | 632 | 895 | 100.026 | 187.373 | 489.216 | 911.184 | 1394.232 | 6.871 |
| Down | Paced | 60,808 | 632 | 896 | 100.026 | 187.373 | 489.216 | 911.184 | 1394.232 | 6.870 |

Both adaptive modes retained at least 70% of fixed-depth service on every seed and direction. The flight budget accounts for nearly all the cellular tail reduction. Pacing added one late download probe and reduced mean upload service slightly versus budget only. No cellular improvement from pacing is established.

## Loopback and next gates

Three isolated TLS mailboxes each use an independent writer and reader, deterministic message IDs and a retention ledger. Both modes verified 96 of 96 bodies (98,304 useful bytes each run). One scheduler timer handles policy and pacing deadlines. The passive estimator records APPEND, read and verified delivery separately by literal size on the same local clock. The tests reject credit for uncertain or failed operations and exercise cancellation after a commit. These measurements describe local operation time with a synthetic 20 ms delay. They cannot establish provider performance.

Next, evaluate uncalibrated workloads with simultaneous cellular queues, lost receipts and retries. Reconcile retained debt across restart and generation changes, then test multi-user grants and draining separately. Independent endpoint accounting, session authorization, production lifecycle review, standalone qualification and owner-approved field acceptance remain open. Keep Stage III deferred.

## Verification

Module verification and vet passed. The full offline suite passed 192 top-level tests and two fuzz seed suites. Twenty short race repetitions and three targeted race repetitions of the final mailbox integration passed. The timed mailbox test and long sweeps are excluded or reduced in short mode. Local coverage was 97.4% for the conductor and 85.5% for the IMAP adapter. The manifest command has no dedicated tests. No remote CI result is asserted.

## Reproduction

From the engine directory at the pinned revision with Go 1.27.1 and the verified local dependencies, run the following offline checks. Preserve the JSON output for the per-phase, account and probe records.

```sh
go mod verify
go test -mod=readonly -run 'Flight|Concurrent' -race -count=3 ./carrier/imap
go test -mod=readonly -count=1 -v ./conductor
go vet -mod=readonly ./...
go test -p 1 -mod=readonly -count=1 -cover -timeout 120s -json ./... > test.json
go test -p 1 -mod=readonly -race -short -count=20 -timeout 180s ./...
```
