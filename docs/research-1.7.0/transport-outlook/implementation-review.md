# ITOM 1.7 transport implementation review

This review checks the Go and Android entry points against the repository's [transport outlook](architecture.md), including the component boundaries and acceptance criteria adopted from the two draft designs. The 200 ms ceiling applies to all qualifying application and same-account RTT samples. The throughput criterion is over 200 Mbps at verified sinks in each direction with eight of fifteen accounts. Sequential and simultaneous workloads each require evidence.

The 2 December RC1 plan compares the public transport, bounded pacing and both receive-owner experiments with historical field measurements. It retains the bounded reference for throughput comparisons and gives ordinary interactive traffic and feedback first priority in the next physical writer trials. [Current measurements and development order](architecture.md#9-development-branches-and-release-decision)

| Architecture contract | Implementation and evidence | Remaining gap |
|---|---|---|
| Session, stream mux and carrier ownership | The authenticated session retains offsets, replay state and absolute consumption credit. Independent carrier readers and publication workers hand results back to one owner. The dispatcher skips a full publication class. WINDOW and GAP use a dedicated bounded queue, and a saturation test exercises stream credit and setup DATA while the control queue is full. [Session](../../../src/mailstream/session.go) · [Direction owner](../../../src/mailstream/direction.go) | The mux still depends on the compact carrier type for dispatch. A carrier-independent session interface and a dedicated physical feedback reserve are open. |
| Directional pacing and useful-byte evidence | Authenticated consumption drives directional writer-count trials. The 384 KiB cap and short-request queues are tested in the native fixture. [Worker admission](../../../src/mailstream/direction.go) · [Publication](../../../src/mailstream/compact_application.go) | Packet pacing still uses the older receipt-driven delivery window. Provider visibility, command service and access queueing need separate estimates before changing its congestion response. Batching uses a fixed ceiling. |
| Reception and discovery | Independent selected readers validate UIDVALIDITY and consume UID-ordered messages. The receive owner advances after authenticated acceptance. [Reader and recovery](../../../src/mailstream/compact_async_read.go) | Idle polling has a high command rate. The fixed shared-budget experiment below reduced verified duplex goodput. Demand-sensitive discovery, a wakeable idle path and explicit lost-notification coverage remain open. |
| Mailbox custody and repair | The durable registry reserves MIME bytes and count before APPEND. Uncertain writes remain charged. Deletion requires independent proof. A failed data writer can reopen in place and retry the same ciphertext after proving the APPEND did not start. [Registry](../../../src/mailstream/v160/registry.go) · [Writer](../../../src/mailstream/compact_async_write.go) | An ambiguous write still ends the session. Selective, authenticated reconciliation of that outcome and a standalone maintenance service budget remain open. |
| Account entitlement and physical roles | Server admission prefers disjoint grants in configured order. Both peers acknowledge a live addition before the server publishes to it. Native tests exercise a survivor reclaiming account eight. [Admission](../../../src/core/tunnel/compact_admission.go) · [Live grant](../../../src/mailstream/live_roster.go) | Grants are additive. Device subdivision, physical drain and dynamic release are open. The measured reference opens four roles per active account per endpoint. The anchor topology and startup on a minimal ready path remain experiments. |
| Bearer recovery | Local native tests preserve the original TLS stream across overlapping bearer changes. A full outage restores traffic with a fresh authenticated session in the local fixture. [Migration](../../../src/mailstream/compact_migration.go) · [Native rebind](../../../src/native/network_rebind.go) | Authenticated resumption across complete path loss, recovery after server restart, and physical Android handovers remain open. |
| Qualification | The home runner checks separate transfers and 60/180-second simultaneous duplex, with 120 seconds of diagnostic idle observation in the full matrix. Both directions must independently pass receiver checks. Negative controls reject missing pinned coverage and an underperforming duplex direction. [Runner](../../../src/qualification/run_home.py) · [Gate](../../../src/qualification/fieldgate/home.go) | The home gate fails on latency and simultaneous throughput. The full fault matrix, owned-store adapter comparison, held-out field replay and Android qualification remain open. |

## Fixed discovery budget experiment

Both runs used the local 500 Mbps model, LITERAL+, eight accounts and the encrypted exit with 20 ms of modeled inter-VPS RTT. These short runs establish the observed behavior for each implementation. Per-endpoint NOOP rates are deltas during the opening application and account probe interval.

| 15-second duplex screen | Verified download / upload | Loaded application RTT min / median / p95 / max (ms) | Client / server NOOPs per second |
|---|---:|---:|---:|
| Dispatch isolation with existing discovery | 184.2 / 138.0 Mbps | 126.96 / 234.26 / 404.33 / 446.73 (32) | 1,021 / 1,465 |
| Fixed shared discovery budget | 166.1 / 118.2 Mbps | 164.25 / 247.27 / 405.27 / 456.47 (35) | 400 / 400 |

The production checkpoint retains the existing discovery schedule. The lower command count came with worse application throughput and a missed latency ceiling. The earlier one-direction screens and these simultaneous screens measure different workloads.

## Sustained duplex screen

The 60-second LITERAL+ run on transport checkpoint `03c3142` verified all eight uploads and eight downloads. Idle application RTT in that run was 125.76 / 141.41 / 154.78 / 161.26 ms (24 samples, min / median / p95 / max). The measured load results are in the comparison below.

Both directional schedulers retained eight bulk workers in the loaded interval. From about 43 seconds into the transfer, repeated client snapshots showed queued upload bytes and send pacing as low as 7.4 MB/s. The receipt-based delivery window also contracted. This identifies the delivery window and pacing as a remaining point of interaction after the worker-count controller has granted capacity. The trace alone cannot apportion the original delay among access queueing, provider visibility and endpoint service.


## Independent stream-credit admission

With WINDOW and GAP on a separate publication queue, a 15-second duplex screen measured 182.2 Mbps down and 148.7 Mbps up. Loaded application RTT was 127.24 / 244.05 / 339.50 / 388.19 ms (32 samples, min / median / p95 / max). Pooled same-account RTT was 103.87 / 211.58 / 322.22 / 573.80 ms (65 samples). The queue isolation meets the scheduler invariant and the home performance gates remain open.

## Bounded pacing control

A local reference capped each direction at 34 MB/s and 8 MiB of wire bytes in flight. It recorded receipt timing and omitted desktop window cuts based on interactive receipts. The replay carried those changes onto the updated source with independent stream-credit admission. The batch-size trial kept the same rate and window and matched the desktop admission quantum to the 384 KiB production container cap. A separate trial preferred other CONTROL writers for routine receipts, keeping the full pool available as a fallback. Each row describes one matched 60-second native workload with the 500 Mbps home model, 20 ms modeled encrypted exit, LITERAL+ and eight of fifteen accounts. All eight streams in each direction verified receiver bytes.

| 60-second simultaneous workload | Verified download / upload (Mbps) | Weakest post-ramp 10 s down / up (Mbps) | Time to four consecutive bins above 200 Mbps down / up (s) |
|---|---:|---:|---:|
| Adaptive delivery window | 166.63 / 137.49 | 159.80 / 65.09 | 9.5 / 30.5 |
| Bounded pacing control | 187.26 / 174.37 | 165.52 / 170.84 | 13.0 / 32.5 |
| Bounded pacing with feedback admission | 197.99 / 178.11 | 182.98 / 172.39 | 21.5 / 29.0 |
| Container-aligned pacing quantum | 180.36 / 162.99 | 157.39 / 155.14 | Not reached in either direction |
| CONTROL writer preference for receipts | 177.86 / 165.30 | 159.70 / 153.62 | Not reached in either direction |

| Workload under duplex load | Application RTT min / median / p95 / max (ms) | Same-account RTT min / median / p95 / max (ms) |
|---|---:|---:|
| Adaptive delivery window | 121.55 / 252.27 / 353.62 / 555.49 (123) | 100.74 / 238.25 / 393.46 / 611.39 (224) |
| Bounded pacing control | 160.08 / 244.87 / 334.75 / 450.64 (122) | 119.01 / 233.09 / 362.16 / 572.07 (223) |
| Bounded pacing with feedback admission | 177.40 / 261.03 / 365.41 / 422.23 (122) | 89.27 / 214.52 / 382.80 / 575.83 (237) |
| Container-aligned pacing quantum | 143.96 / 260.45 / 347.50 / 451.23 (122) | 87.09 / 219.78 / 352.14 / 487.54 (236) |
| CONTROL writer preference for receipts | 142.78 / 253.54 / 348.90 / 416.34 (122) | 87.74 / 222.94 / 369.50 / 619.41 (237) |

Parentheses indicate successful sample counts. Same-account columns pool pinned probes across the eight mailboxes. The replay exposed 111 of 122 application and 145 of 237 same-account samples above 200 ms during duplex. Its 100 kbps–2 Mbps burst phases gave application RTT of 98.03 / 116.13 / 159.39 / 205.68 ms (109 samples) and same-account RTT of 72.02 / 102.31 / 206.94 / 267.79 ms (149 samples).

Of the replay's 237 pinned requests, 231 had all paired control timing markers inside the load interval. For the 139 matched probes above 200 ms, client request-to-submission delay was 0.07 / 19.78 / 150.76 / 302.73 ms. Server receipt-to-reply-submission delay was 0.04 / 1.33 / 89.94 / 228.84 ms. Each interval is measured on its owning endpoint. These host-side stalls can already exceed the entire RTT budget. Their separate percentiles cannot be added to compute RTT or used to infer provider-side storage time.

Both changes to the replay reduced throughput. The receipt-writer preference also saw a larger worst same-account spike. The bounded replay remains the local throughput reference at `refs/checkpoints/itom-1.7/best-rtt`. All measured variants miss the RTT, throughput and ramp gates, so their pacing and writer experiments remain local.

## Writer admission under duplex load

The session owner now records when a pinned probe first sees a blocked writer and when the blocker changes. Markers distinguish application records including WINDOW and GAP, standalone receipts and slot acknowledgements, other probes, mailbox maintenance, writable-slot limits and authenticated record credit. Each interval below runs from the first observed blocker to the next observed reason or submission using that endpoint's monotonic clock. The interval includes owner scheduling time between observations. It does not measure work inside the provider.

The instrumented replay used the 34 MB/s, 8 MiB pacing checkpoint and the same 60-second home workload. The trace matched 229 submitted requests and 229 submitted replies in the measured interval. It observed a wait for 74 requests and 79 replies. Application and feedback APPENDs accounted for 8.66 of 9.25 seconds of observed wait across both endpoints. A probe can appear in more than one row if the observed reason changed.

| Endpoint and observed blocker | Probes | Admission wait min / median / p95 / max (ms) |
|---|---:|---:|
| Client application APPEND | 46 | 0.76 / 47.11 / 95.06 / 149.67 |
| Client feedback APPEND | 28 | 6.38 / 62.90 / 161.47 / 162.90 |
| Client mailbox maintenance | 2 | 138.37 / 177.73 / 217.09 / 217.09 |
| Server application APPEND | 48 | 6.80 / 47.30 / 121.12 / 169.00 |
| Server feedback APPEND | 31 | 0.65 / 53.31 / 112.74 / 150.16 |
| Server mailbox maintenance | 2 | 114.82 / 118.70 / 122.58 / 122.58 |

One trial offered ordinary receipts to ready application control batches before standalone APPEND. It scheduled slot acknowledgements first and attempted any remaining receipts in the same scheduling turn. The stream-credit trial increased established desktop credit intervals from 512 KiB to 768 KiB. It preserved immediate first expansion and the mobile threshold. At most 64 streams can leave less than 48 MiB of consumed payload below their next update threshold, against the 60 MiB shared bulk budget. Both trials started from the instrumented bounded replay.

| 60-second home duplex trial | Verified down / up (Mbps) | Weakest post-ramp 10 s down / up (Mbps) | Client / server CONTROL APPEND tags per second |
|---|---:|---:|---:|
| Instrumented bounded replay | 169.13 / 158.24 | 152.20 / 144.62 | 34.08 / 36.49 |
| Piggyback receipts before standalone publication | 173.48 / 166.61 | 150.26 / 167.41 | 34.83 / 37.57 |
| Desktop stream credit at 768 KiB | 184.85 / 163.23 | 165.62 / 161.19 | 32.67 / 34.47 |

| 60-second trial | Application RTT min / median / p95 / max (ms) | Same-account RTT min / median / p95 / max (ms) |
|---|---:|---:|
| Instrumented bounded replay | 179.61 / 259.83 / 358.08 / 499.72 (122) | 87.98 / 222.62 / 383.69 / 694.58 (233) |
| Piggyback receipts before standalone publication | 132.62 / 259.97 / 345.85 / 439.82 (122) | 81.94 / 212.35 / 336.46 / 657.29 (244) |
| Desktop stream credit at 768 KiB | 131.12 / 269.55 / 355.27 / 420.85 (123) | 102.98 / 211.80 / 365.90 / 839.04 (236) |

All three runs completed eight verified streams in each direction and recorded no failed or invalid RTT samples in duplex. The CONTROL tag rates use trace counter deltas within the loaded interval. None reached sustained 200 Mbps in either direction. The larger credit interval reduced CONTROL tag rate and saw a worse maximum pinned RTT. The instrumented replay also ran slower than the previous strongest bounded run, so a single pair of screens cannot establish a repeatable gain from either change.

The longest same-account RTT in each run matched the same sequence on the client writer. A feedback APPEND was followed by slot availability, maintenance, another slot availability check, and a second maintenance interval before submission. The 768 KiB trial also observed this sequence on the server reply writer for the same probe. Routine APPENDs dominate observed wait time overall. Slot rotation compounds the rare worst delays and is a distinct bottleneck from routine CONTROL command count. The two scheduling trials remain local, and the original bounded reference remains the strongest sustained throughput checkpoint.

## Rotation with a confirmed UID inventory

The predecessor still stops publication before its inventory is used to authenticate the successor. When the complete durable inventory has `N` distinct positive APPENDUID confirmations and the highest UID is `N`, those UIDs must be `1..N`. Provider STATUS must independently agree on UIDVALIDITY, message count `N` and UIDNEXT `N+1`. The writer can then compute the existing authenticated marker without EXAMINE, UID SEARCH and UNSELECT. Any gap, different starting UID, uncertain APPEND or insufficient confirmation retains the explicit read-only search. The peer still verifies the exact digest against the fully consumed predecessor before accepting a successor. Reclamation still audits exact provider UIDs and verifies absence before releasing storage.

The integration test covers consecutive UIDs, an actual UID gap created by expunging a fixture message, and a stored APPEND whose confirmation is withheld from the ledger. Separate hard-cap tests verify slot wrap, stopped publication, rejection of a premature successor and wrong-generation acknowledgement, and deletion only after an authenticated drain.

Both comparisons used 60-second LITERAL+ duplex on the 500 Mbps home model, 20 ms modeled encrypted exit, eight active accounts out of fifteen, the same writer-wait tracing, and the 34 MB/s, 8 MiB pacing checkpoint. Rotation durations below are per-completion differences in cumulative microsecond timing counters. The analysis uses snapshot intervals fully inside duplex and a single completion per lane and interval. The first pair was exploratory because test execution overlapped part of the baseline and the candidate did not yet explicitly require zero uncertain ledger entries. The repeated pair ran serially on unchanged fixture settings with the final guard.

| Trial | Verified down / up (Mbps) | CONTROL rotation preparation min / median / p95 / max (ms) | DATA rotation preparation min / median / p95 / max (ms) |
|---|---:|---:|---:|
| Exploratory baseline | 164.33 / 123.52 | 55.09 / 117.05 / 137.62 / 137.62 (11) | 24.54 / 115.30 / 222.68 / 328.01 (155) |
| Exploratory candidate | 181.51 / 165.60 | 20.99 / 56.19 / 81.69 / 81.69 (10) | 16.74 / 58.12 / 100.94 / 146.02 (189) |
| Repeat baseline | 184.03 / 171.44 | 62.84 / 117.53 / 172.41 / 172.41 (11) | 40.26 / 114.37 / 175.62 / 215.65 (195) |
| Final candidate | 159.99 / 146.99 | 25.66 / 55.66 / 103.48 / 103.48 (10) | 16.07 / 55.34 / 98.44 / 123.18 (167) |

| Trial | Loaded application RTT min / median / p95 / max (ms) | Loaded same-account RTT min / median / p95 / max (ms) |
|---|---:|---:|
| Exploratory baseline | 147.67 / 266.77 / 386.21 / 510.72 (122) | 98.37 / 216.75 / 388.14 / 848.10 (227) |
| Exploratory candidate | 111.47 / 260.29 / 362.88 / 415.79 (123) | 121.05 / 212.03 / 360.95 / 499.54 (241) |
| Repeat baseline | 162.54 / 256.96 / 327.56 / 446.26 (122) | 88.33 / 221.15 / 387.29 / 772.91 (232) |
| Final candidate | 163.03 / 256.27 / 374.53 / 425.56 (122) | 89.50 / 217.80 / 369.19 / 505.46 (234) |

| Latest comparison | Idle application RTT min / median / p95 / max (ms) | Idle same-account RTT min / median / p95 / max (ms) |
|---|---:|---:|
| Repeat baseline | 119.55 / 139.05 / 155.30 / 189.01 (24) | 79.56 / 96.32 / 163.50 / 166.64 (36) |
| Final candidate | 127.25 / 139.16 / 227.15 / 252.73 (24) | 74.18 / 94.82 / 175.14 / 258.70 (38) |

Parentheses indicate sample counts. All four runs verified eight transfers per direction with no failed or invalid RTT attempts during idle and duplex. The final candidate reduced median CONTROL preparation by 52.6% and the highest same-account RTT under duplex by 34.6% in the repeat. The same-account p95 also fell. Idle tails and loaded application p95 worsened in the repeat. Throughput moved in opposite directions across the two comparisons, so the results establish a rotation improvement and leave the throughput effect unresolved. All versions still fail the sustained home release gates. The rotation change is independent of the local bounded pacing policy.

## Encoding and container assembly cost

The profiled reference used `27ad1aa` with the rotation fix and bounded pacing. Each run used the same eight-account, 60-second LITERAL+ home duplex fixture and collected a Go CPU profile over the entire worker lifetime. The ASCII85 encoder now emits the same two lower digit pairs with a lookup table and two divisions per full word. A differential test compares the full MIME envelope with the standard encoder across payload sizes, zero shorthand and line boundaries. A 384 KiB encode microbenchmark on amd64 dropped from 1.010 ms to 0.341 ms median over three runs. An experimental decoder was slower. The standard decoder continues to handle incoming MIME.

The combined change also validates record lengths before allocating the exact container size. This removes growth copies while preserving the original length prefixes and 384 KiB cap. The profile attributed 6.95 CPU seconds to `v160.Pack` in the reference and 2.27 seconds in the combined run, inclusive of calls below `Pack`. ASCII85 encoding took 6.88 CPU seconds in the reference and 3.23 seconds in the combined run. The two workers collected 119.07 and 119.56 CPU seconds in total.

| Profiled 60-second trial | Verified down / up (Mbps) | Sustained 200 Mbps ramp down / up (s) | Loaded application RTT min / median / p95 / max (ms) | Loaded same-account RTT min / median / p95 / max (ms) |
|---|---:|---|---:|---:|
| Bounded reference with rotation fix | 182.37 / 166.30 | 51.5 / never | 160.71 / 260.76 / 361.97 / 388.30 (122) | 96.53 / 205.36 / 361.20 / 539.75 (237) |
| ASCII85 encoder | 166.17 / 153.41 | never / never | 159.66 / 258.63 / 364.54 / 530.29 (122) | 110.89 / 223.75 / 382.29 / 568.54 (231) |
| Encoder with longer bulk fill window | 174.82 / 161.83 | never / never | 160.02 / 267.83 / 338.54 / 388.62 (122) | 83.66 / 224.83 / 366.46 / 626.89 (234) |
| Encoder with exact-size container | 192.44 / 170.25 | 42.0 / never | 160.93 / 253.43 / 357.72 / 439.67 (122) | 83.49 / 219.45 / 339.01 / 461.28 (237) |

| Profiled 60-second trial | Idle application RTT min / median / p95 / max (ms) | Idle same-account RTT min / median / p95 / max (ms) |
|---|---:|---:|
| Bounded reference with rotation fix | 122.31 / 145.31 / 157.88 / 158.40 (24) | 73.19 / 99.06 / 179.85 / 185.54 (36) |
| ASCII85 encoder | 114.44 / 137.07 / 157.59 / 202.47 (24) | 72.61 / 94.68 / 149.21 / 172.13 (37) |
| Encoder with longer bulk fill window | 122.72 / 138.14 / 167.58 / 274.59 (24) | 72.24 / 101.14 / 172.05 / 258.04 (35) |
| Encoder with exact-size container | 122.98 / 139.46 / 203.50 / 260.59 (24) | 78.27 / 94.77 / 219.09 / 261.18 (36) |

Parentheses indicate sample counts. All four runs verified eight transfers in each direction and recorded zero failed or invalid RTT attempts in idle and duplex. The combined run achieved higher throughput and an earlier download ramp than the matched reference, with a lower same-account p95 and maximum under load. It also showed higher idle tails and a larger loaded application maximum. The longer bulk fill window and custom decoder remain local. The release gates still fail, and the measurements do not establish a repeatable improvement in end-to-end RTT.

## Short-stream churn

The paired churn screen started from the combined encoding and container changes. Each run repeated idle, 16 simultaneous TLS opens, and 21 simultaneous TLS opens three times. It retained the eight-account home grant and encrypted exit and verified all 111 streams. The trial allowed up to four established short records already in the queue to share one CONTROL APPEND. It did not wait for additional records or change the bulk batch.

| Scope | Existing scheduling min / median / p95 / max (ms) | Already-ready short batch min / median / p95 / max (ms) |
|---|---:|---:|
| Idle application RTT | 96.73 / 115.59 / 165.87 / 178.83 (93) | 91.41 / 119.07 / 159.38 / 182.23 (93) |
| Churn application RTT | 93.03 / 117.41 / 164.89 / 229.87 (182) | 96.57 / 117.94 / 163.78 / 220.26 (186) |
| Idle same-account RTT | 72.07 / 101.41 / 179.13 / 268.74 (112) | 75.31 / 98.15 / 171.78 / 260.75 (111) |
| Churn same-account RTT | 75.03 / 105.21 / 197.61 / 292.46 (209) | 72.32 / 108.90 / 200.83 / 307.13 (212) |
| Idle heartbeat RTT | 84 / 90 / 117 / 117 (8) | 87 / 94.50 / 119 / 119 (8) |
| Churn heartbeat RTT | 71 / 98 / 117 / 117 (15) | 83 / 94 / 136 / 136 (15) |
| TLS open duration | 265.61 / 419.01 / 665.86 / 722.82 (111) | 259.80 / 403.98 / 576.81 / 620.46 (111) |

Batching shortened the observed TLS open p95 and maximum. It still missed the application RTT ceiling, increased the same-account RTT tail under churn, and exceeded the heartbeat jitter limit. The short batching experiment remains local.

## Eight-account RTT-first checkpoint

The home gate now requires 150 Mbps each way and reports 200 Mbps as the preferred target. The lower-rate pacing trial sustained the revised throughput floor in all three repetitions. It reduced the frequency of loaded RTT breaches while producing a larger worst ordinary spike. The updated traces identify WINDOW/GAP publications as the largest observed application writer blocker for pinned replies and requests. [Paired runs, RTT distributions and checkpoint decisions](writer-admission-and-pacing.md)
