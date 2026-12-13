# Stage II IMAP discovery and writer availability

13 December 2026 · Offline tests only · **Hold promotion**

**The best result came from avoiding a busy writer before assigning a new write.** Under an isolated 107 ms pause and spare capacity, that removed 107,987 late writes out of 2,206,208 attempts. The number of late writes fell from 153,747 to 45,760, matching the control without a pause. When all writers paused together, the same change saved zero. Once writer capacity matched demand exactly, even an isolated pause caused some failures.

**Independent discovery benefited from early visibility.** Moving the same 20 ms delay from after storage to before storage changed a median 18.570 ms saving into a 1.594 ms penalty. A faster reader also cannot release the synchronous writer.

These are results from separate fixtures. No provider traffic was generated. [Rambler field observations](../research/2026-12-10-rc37-field-latency-diagnosis.md) supply historical reference points only. No wire format, authentication, encryption, carrier selection or runtime code changed.

## Test identity

| Item | Source and outcome |
|---|---|
| Baseline | [ceacfb31](https://github.com/Septonious/itom/commit/ceacfb310bd5816edf7e576bcbc1c7d5708f7506) · [interim review](interim-review.md) |
| Five new test functions | [13a02ad9259d3a48c93666eba83d23e046212b23](https://github.com/Septonious/itom/commit/13a02ad9259d3a48c93666eba83d23e046212b23) · [local report](results/13a02ad9259d.md) · [manifest](results/13a02ad9259d.json) · [Actions passed](https://github.com/Septonious/itom/actions/runs/49048407968) |
| External studies | [83349acc59135946a6c71bb7dca2f42f6ccca1d8](https://github.com/Septonious/itom/commit/83349acc59135946a6c71bb7dca2f42f6ccca1d8) · same engine tree `dadd48a59813c43a073e9a8c176b6ba72f246fd2` · Go 1.27.1 |
| Output | [1,056 directional records](results/83349acc5913-writers.csv) · [200 margin records](results/83349acc5913-margin.csv) · [paired samples](results/83349acc5913-overlap.csv) · [eight writers](results/83349acc5913-burst.csv) |

## 1. Where time is spent

The historical RC36 trace reports median APPEND completion of 73 ms on Wi-Fi and 107 ms on cellular, with 6 and 30 ms raw IMAP round trips. Average control sizes were 375 and 297 bytes. These measurements do not identify when another reader can verify a message, how often a writer stalls or how long a 64 KiB command occupies it. None measures a provider's internal disk or lock time.

The [paired test](../../engine/carrier/imap/discovery_test.go) reads each synthetic message twice on separate loopback TLS connections. The control waits for the APPEND result and reads its UID. The other reader independently examines the expected generation, searches the bounded folder and reads the exact next UID. Only the test oracle compares the results. Each read checks the complete text. All times start just before issuing the work on a shared monotonic clock. The independent path includes a second read-only selection in the normal Read method. Running the readers together can introduce contention.

Three repeats of 40 messages per delay, with 64 KiB of useful text each. Each row has 120/120 verified results per reader, zero losses and zero observations over 200 ms. All distributions use nearest ranks in **min / median / p95 / p99 / max** order, in ms. The saving is the median of paired differences. Negative savings mean the independent read took longer.

| Delay placement | Independent verification | Wait for tag, then verify | Median saved | Before tag | Searches |
|---|---|---|---:|---:|---:|
| None | 0.515 / 2.988 / 3.948 / 4.160 / 5.107 | 0.258 / 0.606 / 1.178 / 1.847 / 2.021 | −2.413 | 0 | 205 |
| 6 ms after storage | 0.407 / 2.848 / 3.374 / 3.603 / 3.746 | 6.580 / 7.240 / 7.902 / 7.966 / 9.477 | 4.535 | 120 | 201 |
| 20 ms after storage | 0.515 / 2.952 / 3.681 / 4.022 / 4.077 | 20.635 / 21.464 / 22.418 / 29.246 / 29.893 | 18.570 | 120 | 216 |
| 20 ms before storage | 20.770 / 23.159 / 23.768 / 24.009 / 24.748 | 20.512 / 21.132 / 21.980 / 23.149 / 24.896 | −1.594 | 0 | 1,421 |

The 2 ms search ticker is measurement equipment. In the last row it took 11.84 searches per message on average. It should stay out of mobile defaults. The separate barrier test withholds the reply until verification, eliminating scheduler timing as a condition for correctness. The absolute loopback times do not predict a phone's RTT.

## 2. Writer occupancy changes the capacity estimate

The [eight-store experiment](../../engine/carrier/imap/discovery_capacity_test.go) uses eight separate in-memory TLS stores and one independent reader plus one synchronous writer per store. Each run publishes seven messages per writer, 3,679,088 bytes including text headers. Peak concurrent APPEND calls reached eight. There is no controller or shared access link in this experiment.

Each row covers 168/168 messages across three runs with zero missing and zero operation durations above 200 ms. Rates are medians of the three runs and count only 64 KiB of useful text per message. The receiver interval ends at the last verified body. The complete interval also waits for the final writer confirmation. The short burst can finish reading before the writers are reusable.

| Added time after storage | APPEND ms | Dispatch to independent verification ms | Receiver Mbps | Complete Mbps |
|---|---|---|---:|---:|
| None | 0.123 / 1.672 / 3.127 / 4.214 / 5.122 | 3.261 / 6.760 / 10.790 / 12.511 / 12.913 | 1543.556 | 1543.556 |
| 20 ms | 20.145 / 20.862 / 22.184 / 22.596 / 23.812 | 0.447 / 2.355 / 4.235 / 4.702 / 4.744 | 224.930 | 198.020 |
| 40 ms | 40.344 / 40.987 / 42.180 / 43.510 / 43.612 | 0.393 / 2.268 / 4.148 / 5.251 / 5.369 | 117.305 | 101.655 |
| 73 ms | 73.142 / 74.160 / 75.596 / 84.859 / 84.875 | 0.357 / 2.393 / 4.266 / 11.028 / 11.076 | 65.601 | 56.371 |
| 107 ms | 107.147 / 107.865 / 109.822 / 110.030 / 110.050 | 0.680 / 2.617 / 4.297 / 5.454 / 5.710 | 44.956 | 38.741 |

For eight balanced, serial writers with one 65,536-byte body per command, the long-run rate in decimal Mbps is bounded by `4194.304 / mean interval in ms`. At 40 ms this gives 104.86 Mbps before overhead. The required mean intervals are at most 27.96 ms for 150 Mbps and 20.97 ms for 200 Mbps. Past field results used other implementations and workloads. These figures cannot establish a capacity limit for Rambler.

## 3. Which stalls can be avoided

The [writer study](studies/writer_occupancy_test.go) reuses the [fixed-offer workload](studies/home_writes_test.go) and real standalone flight controller. Eight active accounts, 4 MiB per direction, 16 slots per path, 500/500 Mbps access, 1 Gbps peer, plus mode, seed 1. Each direction emits 64 KiB per source at 27, 21, 20 or 19 ms periods or alternating groups of 25 at 19 and 21 ms in either order. The 48 workload combinations cover 1 ms and 250 µs grids, 40 and 45 ms publication delays and aligned or staggered sources. Each runs for 60 s plus a 5 s drain.

Only admission of **new** work changes. At 10, 30 and 50 s, either one rotating owner per direction or all owners stop accepting work for 73 or 107 ms. The next eligible choice scans the currently available owners in cyclic order. Outstanding grants, receipt timing and original source ordering stay intact. The model assumes perfect local knowledge of writer availability and normally permits another grant after 12 ms. This optimistic assumption is tested below. Publication and the shared return path still run in the virtual link. The study does not simulate slowing accepted commands or model the IMAP cost of receipt publication.

Each condition has 2,206,208 attempted and confirmed application writes, zero missing. A case fails when either direction misses a target. Across 528 cases, 333 failed. These are repeated workloads, so this fraction is not a forecast of field reliability.

| Writer condition | Cases over gate / 48 | Writes over 200 ms | Worst ms |
|---|---:|---:|---:|
| Original unrestricted, steady 12 ms, or steady with choice, each | 9 | 45,760 | 244 |
| One pauses 73 ms, wait | 48 | 116,239 | 311 |
| One pauses 73 ms, choose | 9 | 45,760 | 244 |
| All pause 73 ms, either policy | 48 | 126,228 | 312 |
| One pauses 107 ms, wait | 48 | 153,747 | 335 |
| One pauses 107 ms, choose | 9 | 45,760 | 244 |
| All pause 107 ms, either policy | 48 | 159,969 | 338 |

The isolated-pause comparison reduced worst latency in all 96 directional comparisons for each pause length. No matched p95 or slowest 10 s throughput worsened. All nine remaining failures in the choice cases already occur in the unrestricted control at 45 ms publication delay. The observer never exceeded 165 ms across the entire matrix. It missed the queueing experienced by application writes.

### Example at 209.715 Mbps offered per direction

Each row shows 24,000 attempted and confirmed writes, zero lost. Aligned sources, 20 ms period, 40 ms publication, 1 ms grid. The primary metric includes waiting from the original application release through ordered verification. Mbps is the slowest complete 10 s receiver window after ramp.

| 107 ms pause | Direction | Late | Min | Median | p95 | p99 | Max | Mbps |
|---|---|---:|---:|---:|---:|---:|---:|---:|
| One, wait | Up | 1,183 | 119 | 142 | 199 | 251 | 275 | 207.880 |
| One, wait | Down | 1,148 | 119 | 142 | 195 | 249 | 274 | 207.933 |
| One, choose | Up | 0 | 119 | 141 | 167 | 168 | 168 | 209.401 |
| One, choose | Down | 0 | 119 | 142 | 167 | 168 | 168 | 209.401 |
| All, choose | Up | 1,206 | 119 | 142 | 201 | 253 | 275 | 207.828 |
| All, choose | Down | 1,194 | 119 | 142 | 199 | 253 | 275 | 207.828 |

The 107 ms isolated pause raised maximum sender wait to 119 ms. With choice it was 15 ms. The observer maximum was 155 ms in both directions for every row. The 200 ms gate remains inclusive, while the 100 ms median and 150 ms p95 goals remain unmet.

### Repeat with less spare capacity

The extra 100 cases retain the 40 ms store and 20 ms source period. For each gap the four cases per policy span both grids and both source alignments. Each cell below represents 192,000/192,000 writes and no losses. This includes a 12 ms repeat. Values show late count and maximum ms.

| Reuse interval | One pauses 107 ms, wait | One pauses 107 ms, choose | All pause 107 ms, choose |
|---|---:|---:|---:|
| 12 ms | 8,555 / 275 | 0 / 168 | 8,835 / 275 |
| 16 ms | 8,597 / 275 | 0 / 171 | 8,865 / 275 |
| 18 ms | 9,126 / 275 | 0 / 173 | 9,396 / 276 |
| 19 ms | 9,728 / 275 | 0 / 178 | 10,254 / 275 |
| 20 ms | 159,996 / 471 | 3,174 / 212 | 160,000 / 475 |

At a 20 ms interval the eight writers can only match the input rate. A pause consumes capacity that cannot be recovered during sustained demand. For one stalled writer, both aligned cases missed the gate despite the alternate choice. Both staggered cases passed. A controller needs a separate response for shared congestion and insufficient capacity. The current evidence does not justify a universal rate cap.

## 4. Delivery and recovery checks

- [Notification replay](../../engine/carrier/imap/discovery_events_test.go) captured an update during FETCH, one before the IDLE continuation and two coalesced updates. The pinned client delivered both callbacks and the one-slot test latch retained one wakeup. The reader recovered both nonconsecutive UIDs. The missing-tail case required an explicit inventory check supplied by the test. The standalone adapter has no such loop.
- The first pipe fixture closed before the client finished reading. Eleven subtests across eight repetitions failed with a closed pipe. Keeping the scripted peer open through client cleanup fixed that fixture. The three deterministic discovery tests then passed 50 race-enabled repetitions. All five discovery tests passed three race-enabled repetitions and three timed repetitions. Timing tables use only the latter.
- A hidden APPENDUID after actual storage left a durable uncertain record. A reopened ledger and new reader rejected mismatched UIDVALIDITY. Two verified fixture receipts caused no second APPEND, false terminal confirmation or refund of storage.
- [Reader recheck](studies/reader/reader_recheck_test.go) passed 20 race-enabled repetitions per case. After the local insert was rejected, the test retained the prior cursor and confirmed the outstanding ledger debt. After draining and reconnecting, one message was accepted, duplicate bytes were ignored and only consumption released receive credit. A byte-complete FETCH with a missing final command response produced no body. These are explicit harness actions. Process-wide restart and end-to-end peer integration remain separate.

## 5. Qualification and next decisions

All 19 shared checks passed, covering 264 top-level tests and eight fuzz seed suites. All 19 raw log hashes matched the manifest. Home, sensitivity and cellular summaries and 4,284 transition output records across 42 cases matched the earlier clean run at `f98c3925adb5`. The 60 s home run at 500 µs had 123,991/123,991 replies and zero late, with 117 / 149.5 / 174 / 179 / 185 ms. The shared minimum service window was 242.378 Mbps. See the [full report](results/13a02ad9259d.md) for all cellular losses and distributions. No cellular improvement is claimed.

The separate [84-case study](home-writes.md) still failed six cases with 40,369 late, 3,717,696/3,717,696 verified, worst 244 ms. All 168 directional measurements matched the prior replay. The 528-case study includes only a subset of the earlier cases and adds new conditions. It is a separate verdict. The two 528-case runs used the same Go files, first via a temporary overlay and then from the committed study. All 3,307 workload, measurement and gate output lines matched. The margin run changed only the writer spacing in a temporary overlay.

1. Test the choice of a free, authorized writer inside a bounded local owner pair, with measured release time and no reassignment after publication. Include cold and revoked owners before considering allocation changes.
2. Keep the 45 ms publication failures and common pauses as distinct gates. Measure ordinary small transactions alongside bulk and test recovery after demand drops. A passing observer cannot qualify the application.
3. Isolate the cost of repeated EXAMINE, including generation change and reconnect, before considering persistent selection. Confirm the visibility window on Rambler from suitable paired evidence before assuming a benefit from earlier reads. No new field work was required for this batch.

### Reproduce from the repository root

Use the [pinned offline environment](workflow.md) and a clean checkout. Use `13a02ad9259d` for the first command and `83349acc5913` for the others. Both independent write studies return nonzero when a case misses the target.

```sh
python3 scripts/stage2/qualify.py
go -C engine test -mod=readonly -v -count=3 -run '^TestDiscovery' ./carrier/imap
go -C engine test -mod=readonly -race -v -count=3 -run '^TestDiscovery' ./carrier/imap
python3 docs/stage2/studies/reader/recheck.py
python3 docs/stage2/studies/home_writes.py
python3 docs/stage2/studies/home_writes.py --writers
```

For the additional margin sweep, use the same writer overlay with `spacing: 12 * ms` set to 12, 16, 18, 19 or 20 ms in a temporary copy. Select `^TestWriterOccupancy$/.*/^store40$/^period20$/^first0$/.*/^(steady|choose0|single107|choose107|commonChoose107)$`. All five runs returned nonzero. The directional CSVs include count, late, lost, observer, service, wait, ordered turnaround, receiver window and per-writer confirmed unit counts.
