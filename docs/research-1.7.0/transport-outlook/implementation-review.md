# ITOM 1.7 transport implementation review

This review checks the Go and Android entry points against the repository's [transport outlook](architecture.md), including the component boundaries and acceptance criteria adopted from the two draft designs. The 200 ms ceiling applies to all qualifying application and same-account RTT samples. The throughput criterion is over 200 Mbps at verified sinks in each direction with eight of fifteen accounts. Sequential and simultaneous workloads each require evidence.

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

Both changes to the replay reduced throughput. The receipt-writer preference also saw a larger worst same-account spike. The bounded replay remains the local throughput reference at `refs/checkpoints/itom-1.7/best-rtt`. All measured variants miss the RTT, throughput and ramp gates, so their pacing and writer experiments remain local. The long tail before submission supports investigating wait time by writer occupant, including slots awaiting rotation and prior APPEND completion. The current markers identify when a probe waited but cannot tell which condition held that writer.
