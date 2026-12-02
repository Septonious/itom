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

| 15-second duplex screen | Verified download / upload | Loaded application max | Client / server NOOPs per second |
|---|---:|---:|---:|
| Dispatch isolation with existing discovery | 184.2 / 138.0 Mbps | 446.7 ms | 1,021 / 1,465 |
| Fixed shared discovery budget | 166.1 / 118.2 Mbps | 456.5 ms | 400 / 400 |

The production checkpoint retains the existing discovery schedule. The lower command count came with worse application throughput and a missed latency ceiling. The earlier one-direction screens and these simultaneous screens measure different workloads.

## Sustained duplex screen

The 60-second LITERAL+ run on transport checkpoint `03c3142` verified all eight uploads and eight downloads. It measured **166.6 Mbps down and 137.5 Mbps up** over the complete phase. The lowest post-ramp ten-second windows reached 159.8 and 65.1 Mbps respectively. Idle application RTT was 141 ms median and 161 ms maximum. Loaded application RTT reached 555 ms, and the highest same-account sample reached 611 ms.

Both directional schedulers retained eight bulk workers in the loaded interval. From about 43 seconds into the transfer, repeated client snapshots showed queued upload bytes and send pacing as low as 7.4 MB/s. The receipt-based delivery window also contracted. This identifies the delivery window and pacing as a remaining point of interaction after the worker-count controller has granted capacity. The trace alone cannot apportion the original delay among access queueing, provider visibility and endpoint service.


## Independent stream-credit admission

With WINDOW and GAP on a separate publication queue, a 15-second duplex screen measured 182.2 Mbps down and 148.7 Mbps up. The loaded application maximum was 388 ms and the highest same-account sample was 574 ms. The queue isolation meets the scheduler invariant and the home performance gates remain open.

## Bounded pacing control

A local reference based on the same transport checkpoint capped each direction at 34 MB/s and 8 MiB of wire bytes in flight. It collected receipt timing and omitted desktop window cuts based on interactive receipts for this trial. The native fixture, IMAP service model, encrypted exit and negotiated accounts matched the 60-second run.

| 60-second simultaneous workload | Verified download / upload | Weakest post-ramp upload window | Loaded application max | Same-account max |
|---|---:|---:|---:|---:|
| Adaptive delivery window | 166.6 / 137.5 Mbps | 65.1 Mbps | 555 ms | 611 ms |
| Bounded pacing control | 187.3 / 174.4 Mbps | 170.8 Mbps | 451 ms | 572 ms |

The reference sustained higher upload late in its run. Both trials missed throughput, ramp and RTT requirements. The comparison measures the combined effect of fixing pacing and flight, and leaves each component's contribution unresolved.
