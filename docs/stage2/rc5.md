# ITOM 2.0 RC5 · Server routing and home latency

**Engineering build. Stage II remains open.** [Tested revision 0f4de5c5](https://github.com/Septonious/itom/commit/0f4de5c59bedcacafe55b4c805c21a45ff14e9bc) restores the authenticated TCP exit, implements selective forwarding on the primary and revises how IMAP publishers share constrained slots. [Installation, migration, preset and CLI](exit-routing.md) · [Field data](#phone-observations) · [Run register](#trial-register)

## Decision

The 500 Mbps home model delivered **227.1–230.4 Mbps down and 215.1–236.1 Mbps up** across four full runs. All four failed both complete acceptance policies. With the encrypted exit, run 3 needed 6.0 s for sustained 200 Mbps upload and exceeded a light-load per-account p95 by 2.143 ms. In run 4 an account reached **221.451 ms** during recovery. The three runs with recovery maxima over 200 ms include both routes. The scope matters. The run 4 post-load application measured 52.6 / 71.3 / 99.1 / 99.8 ms while the adaptive exit probe measured 51.3 / 78.7 / 189.1 / 210.3 ms and slot a01 measured 42.9 / 74.3 / 221.5 / 221.5 ms. Seven successful pinned observations make nearest-rank p95 the maximum.

The [acceptance checker](../../src/qualification/home_gate.py) is unchanged. One policy has to pass as a whole on a single trial, in both directions. The strict policy requires over 200 Mbps, median under 125 ms and quiet p95 at most 150 ms. The latency policy permits 150 Mbps only with median at most 100 ms and p95 at most 150 ms. Both require maximum 200 ms, sustained ramp within five seconds, the ten-second floor, and the complete path and completion checks. No warm-up sample, delayed probe or failed trial was removed. The [home workflow](https://github.com/Septonious/itom/actions/runs/49168754638) is red. At the previous routing checkpoint one encrypted trial passed the latency option and three missed. One pass does not establish repeatability.

The [delayed-mailbox run](https://github.com/Septonious/itom/actions/runs/49168754602) completed all nine trials. The 64 ms fixed-eight fixture reached 189.8/155.5 and 185.1/179.7 Mbps. With a 96 ms service delay, 32 extra TLS connections and sustained datagrams it reached 73.4/54.9 and 62.9/62.3 Mbps. The corresponding frozen RC4 controls reached 60.8/50.4 and 80.7/39.2. The two-run means changed from 70.8/44.8 to 68.2/58.6 Mbps. This is a material improvement in upload in this batch with a slight download regression. The sample is too small to infer an expected field uplift.

- The two TCP download p95s in the packet replay moved from 420 and 412 ms to 331 and 328 ms. UDP download p95 moved from 636 and 627 ms to 474 and 489 ms. Each trial received all 600 download and 300 upload UDP replies. Full distributions are below. The 96 ms fixture is far from the latency target.
- The provider recorded 4,820 and 4,737 CONTROL publications against 6,005 and 6,010 on RC4, a 20.5% drop in total count. Runs differ in duration and bytes delivered. These counts summarize the whole trial.
- The sensitivity fixture did not recreate the full 3.48 Mbps collapse. It exercises bottlenecks seen in the traces. It cannot certify performance on the phone, determine the actual Rambler visibility split, or isolate the effect of TCP from the changes made to scheduling.

## RC4 phone and server diagnosis

The matched field session reached **3.48/14.9 Mbps** in Speedtest. Its three ping summaries were 238, 579 and 436 ms for idle, download and upload, with 24 ms jitter. These three numbers are separate phases. They cannot provide an RTT distribution. The trace has 243 completed adaptive exit probes out of 261. All 243 successful probes exceeded 200 ms. All 18 missing replies were in the inferred download interval. The 12 successful ingress observations also had a minimum above 200 ms. Changing only the exit cannot remove that delay.

- The session kept eight of fifteen accounts. No line failure or QUIC exit-unavailable transition was recorded in the matched interval. The exit reported one QUIC connection, 144 streams and 1,492 datagrams. Separate datagram counters recorded 15 oversized sends and zero discards. The server and phone clocks do not establish precise one-way latency.
- The controller most often reported resource pressure or an unchanged peer grant. The phone ended with 68 of 69 TCP opens, eight TCP retransmissions and no TCP timeout in its snapshot. DNS had 35 and 12 winning responses on the two direct resolvers and two failures. These counters do not explain all of the stalled download.
- Command medians were around 2 ms on the server and 7 ms on the phone. The median of the most recent interactive APPEND times was 104.8 ms on the server and 129.3 ms on the phone. These are different operations. Near the download stall the receipt RTT climbed into seconds and the outstanding allowance was around 0.5–0.6 MB. At one second a 512 KiB allowance implies about 4.19 Mbps before overhead. The cap and delay interact. The trace cannot establish which rose first within every two-second window.
- At eight writers and a 110 ms effective serialized turn, eight full 261,504-byte publications give about 152 Mbps before retries and idle time. Reaching 200 Mbps at that turn length needs 343,750 useful bytes per writer per turn or overlapping service. This is a sensitivity estimate. Multiple outstanding tags and streaming FETCH can change it. With 96 ms before visibility on each of two legs, expected service alone consumes 192 ms before access latency, discovery, fetching, queueing or egress. That split is a model choice. The tagged completion time alone does not establish it.
- A 40 Hz small stream has a 25 ms gap. At 66 bytes including the datagram length, the old 4 KiB burst budget ran out after roughly 1.55 seconds with no 32 ms quiet gap. The following 250 ms cooldown could persist for the rest of the flow. A second copy of every small send could also consume 80 publication opportunities per second in one direction. The Speedtest packet sizes and individual flows are unknown.

## Historical and development checks

The last pre-MultiDNS source is [1.7.0 RC22](https://github.com/Septonious/itom/commit/090fb630109210afe59cd354824d28586420042c), preceding RC23 changes at d9a2f468. The [archived field note](https://github.com/Septonious/itom/blob/090fb630109210afe59cd354824d28586420042c/docs/field-1.7.0-rc22.md) attributes 100/170 Mbps and a 137.1 ms idle median to RC19 Wi-Fi. Its download median/p95 were 167.0/313.6 ms and upload median 142.3 ms, with 320 successful probes. Other percentiles were unavailable in that summary. The earlier 199/173 screenshot has no immutable source identity.

On Go 1.27.1, the unmodified RC22 mailstream suite failed three tests and repeated each failure twice in a focused rerun. TestClientDownloadAmortizesDelayedFetchWithoutWaitingForBatch timed out, TestMeasuredBulkBurstLeavesInteractivePublicationImmediate exceeded the slow-path burst allowance and TestRC7ManagedClientNeverCreatesSharedControlFolders timed out on control ownership. These are local results. The [common provider comparison](https://github.com/Septonious/itom/actions/runs/49164894111) used original workers and a common 500 Mbps provider with the same eight-account request. The historical workers' reported list alone does not independently establish eight active grants. The two fixtures also differ in exit and literal settings. RC22 lost to RC4 for home throughput and beat it for pressure throughput, with a 752.4 ms pressure download maximum. This evidence supports reusing specific behavior and retaining modern recovery checks.

| Source | Change and outcome |
|---|---|
| ee78bee8 | Add the [archived comparison](../../scripts/stage2/compare_rc22.py). No modification of the historical worker. |
| 4cd7783a | Batch base. Add the opening waves and slower mailbox comparison on the unmodified RC4 transport. |
| 3f57482d | Batch v1. Bound the slower feedback interval by an absolute deadline up to 32 ms. Feedback timing on its own gave mixed or worse results. |
| add2acfc | Batch vp. Add the UDP train and frozen RC4 harness control. One exploratory local run lost 11 datagrams. |
| ca075c60 | Keep sparse small writes interactive, reduce redundant work on slow writers and attach compatible feedback to urgent messages. A later local run had no lost UDP replies. A concurrent local experiment reached only 8.9/14.2 Mbps with eight UDP losses. Shared two-CPU results are diagnostic only. |
| 67541a85 | Batch tcp. Restore the pre-QUIC TCP relay implementation from f4f84db6 with negotiated datagrams. Retain the newer management and tracing fixes. |
| 43bc30cf | Batch r5. Selector, name preservation for TCP and UDP, atomic GeoData, CLI and packaging. One of four home trials passed a full policy. |
| 0f4de5c5 | Batch final. Wait for the existing tag slot before draining queued compatible work. The new blocked-writer fixture failed with two APPENDs before the change, then used one for four records with exact charges and attribution. No new batching timer. |

## Validation and reproduction

The RC5 build uses one IMAP data plane. Direct DNS and the Android route decision precede server forwarding. The rate tests run direct and forced encrypted fixtures. Selective forwarding is tested separately with synthetic destinations, the live public datasets and a loopback TLS pairing. No live mailbox, production ingress, exit or phone was used for these tests.

- The verified [release](https://github.com/runetfreedom/russia-v2ray-rules-dat/tree/8a94e8b64aa27971b05606ed7db268c80c393a12) contains GeoIP SHA-256 `dcc2fcb4b1311f7ff90d752669e1c2f06f85a1a7418c7209e40fe76bc51fae1d` and GeoSite `57052dba6851f6fd7e8ee25abfd8a12b131c16e4b3613af6b937cc65ba89cd96`. The real Go updater fetched the pair. Telegram, Facebook, Instagram, WhatsApp, Meta, ChatGPT, Claude, Gemini, Grok, Mistral, Perplexity and DeepSeek matched in sample checks. An unrelated example.org stayed direct. This does not establish universal service coverage.
- CLI smoke verified the pairing export, an authenticated exit echo with the UDP port occupied, shutdown, route preview, two manual rules, disable and re-enable on the compiled Linux binary. An older local smoke script initially failed because it still asserted QUIC and reserved TCP. The corrected test reserves UDP instead. The loopback test checked both protocols through TLS, same-address/different-name selection and no direct retry of a selected failure. The updater tests cover a broken digest, a missing category, reuse, corruption and reload.
- The full core and native Go suites passed from a clean Git export. The native run included RC20 routing assets. Focused race repetitions covered the tag wait, writer boundaries, feedback folding, provisioning, manual rules and selective relay. Reproduction requires the pinned Go 1.27.1 dependencies. Set ITOM_RC20_DATA_DIR to the extracted Android data and ITOM_EXIT_GEO_TEST to a directory with the two matching upstream files for the optional data tests.

```sh
export GOWORK=off GOTOOLCHAIN=local
(cd src/core && go test -mod=readonly -count=1 ./...)
(cd src/core && go test -race -mod=readonly -count=3 ./relay ./exitpolicy ./manager ./tunnel -run 'SelectiveRoute|AtomicRelease|ExitMenu|ExitHints|ManualList|WatchMode')
(cd src/native && go test -mod=readonly -count=1 ./...)
(cd src/mailstream && go test -race -mod=readonly -count=8 -run 'TestInteractiveCoalesceAcrossTagWait|TestRC5Urgent|TestRC5FeedbackBatch|TestFoldFeedback' .)
(cd src/qualification && go test -mod=readonly ./...)
out=$(mktemp -d)
python3 src/qualification/stage2_screen.py "$out/home" --expected-revision itom-2-0-rc5 --encrypted-exit
python3 src/qualification/replay_home.py "$out/packets" --revision itom-2-0-rc5 --packets
```

The [CI replay matrix](https://github.com/Septonious/itom/blob/0f4de5c59bedcacafe55b4c805c21a45ff14e9bc/.github/workflows/itom-2-mail-replay.yml) uses 15 available accounts, an eight-account ceiling except in the dynamic trial and two 15-second transfers. The RC3 model uses LITERAL- and a 64 ms service parameter plus 4 ms tag delay. The RC4 sensitivity model uses LITERAL+, a 96 ms service parameter and 6 ms tag delay. Both have bounded jitter and an additional 6 ms DATA cost. The opening workload has four waves. Each packet train uses one generated 64-byte UDP flow at 40 or 20 packets per second, with symmetric replies and a three-second deadline. Rate, flow shape, visibility split and the timing of the 32 extra connections are approximations. The [native workflow](https://github.com/Septonious/itom/blob/0f4de5c59bedcacafe55b4c805c21a45ff14e9bc/.github/workflows/itom-2-native-home.yml) also runs the idle and light steps, two cycles with 100 kbps, 500 kbps, 2 Mbps and 5 Mbps. Retain the recovery period and both policy checks.

Next isolate the late post-load outliers by recording writer queue, tag occupancy, maintenance, mailbox visibility and FETCH timing for the same probe identifier. The pinned sample counts in this interval are small. Test staggered optional maintenance against unchanged mandatory cleanup and delivery accounting. Do not waive late replies or promote an average from separate trials.

## Build and verification

The [shared qualification](https://github.com/Septonious/itom/actions/runs/49168754601) passed all 19 checks with 402 tests and eight fuzz seeds. See the [standalone report](results/0f4de5c59bed.md) and [manifest](results/0f4de5c59bed.json). Independent demand was not rerun. The Android JVM and packaging job passed, and the packaged client passed the Android 15 emulator launch check with ARM translation. This is separate from handset and live network validation.

[Download the paired ZIP](https://github.com/Septonious/itom/actions/runs/49168754672/artifacts/16699391023) · [Build and launch checks](https://github.com/Septonious/itom/actions/runs/49168754672) · [Server setup and routing guide](exit-routing.md)

| File | SHA-256 |
|---|---|
| Paired GitHub Actions ZIP | `bf0425fd6fa2409e5fc8ed10e65b94a1e3e00141838b5a91935fde30c0c017f1` |
| itom-2.0-rc5-linux-amd64.bin | `4ebc31efec78cda8483ad6383da74ce7007d921e9cc242229daa83baad3b135f` |
| itom-2.0-rc5-arm64.apk | `4f966cbe96921842933922ee17e24488e389171054909bce7160e311a1451056` |

Both assets come from commit `0f4de5c59bedcacafe55b4c805c21a45ff14e9bc`. The archive matched the Actions SHA-256 and the internal checksum manifest. The Linux executable was byte-identical to the local clean build. The non-debuggable APK contains only arm64-v8a native libraries, the matching engine revision and the bundled Android routing data. CI signature verification reported certificate SHA-256 `b2f288560787d68d3153c2ef97f2b92a5ba9b902751e3c312f7cc602b2dcddff`. Keep the prior APK and Linux pair for comparison. Back up state privately before switching.

### All final home observations

Pooled samples across the four native trials, in milliseconds. Use the per-run records below for qualification. The light row includes bursts and the idle steps between them. The 1,382 application probes and 4,039 path probes did not lose replies. The four path observations above 200 ms occurred in recovery.

| Scope | Replies | Min | Median | p95 | Max | Over 200 |
|---|---:|---:|---:|---:|---:|---:|
| Application idle | 96 | 49.1 | 73.5 | 100.2 | 111.1 | 0 |
| Application light cycles | 671 | 38.0 | 71.8 | 102.6 | 126.6 | 0 |
| Application download | 263 | 47.8 | 79.5 | 106.4 | 132.7 | 0 |
| Application upload | 256 | 42.5 | 76.5 | 101.4 | 132.3 | 0 |
| Application recovery | 96 | 44.7 | 70.9 | 99.8 | 117.5 | 0 |
| Adaptive path | 1,563 | 39.1 | 81.9 | 114.4 | 210.3 | 2 |
| Pinned account | 2,476 | 40.4 | 82.2 | 114.4 | 221.5 | 2 |

## Phone observations

Windows are seconds from the first phone startup event. Boundaries are inferred from the transfer counters. Measurements belong to the window in which the request started. The application probe in the phone log measures ingress. Speedtest uses its own remote endpoint. Pinned checks run opportunistically, so their small counts under load cannot establish a full per-account latency distribution. Times are milliseconds. Coarse clocks and the two-second snapshot interval preclude precise one-way attribution.

| Window | Scope | Replies / attempted | Min / median / p95 / max | Above 200 ms |
|---|---|---:|---:|---:|
| Opening 0–16 | adaptive exit | 37 / 37 | 227.3 / 319.6 / 593.0 / 984.3 | 37 |
| Opening 0–16 | pinned | 8 / 8 | 194.3 / 263.5 / 297.0 / 297.0 | 7 |
| Opening 0–16 | ingress | 2 / 2 | 228.9 / 266.2 / 303.5 / 303.5 | 2 |
| Light 16–24 | adaptive exit | 31 / 31 | 201.2 / 245.0 / 506.9 / 520.9 | 31 |
| Light 16–24 | pinned | 29 / 29 | 217.1 / 304.0 / 444.1 / 449.3 | 29 |
| Light 16–24 | ingress | 2 / 2 | 203.2 / 206.2 / 209.3 / 209.3 | 2 |
| Download 24–44 | adaptive exit | 62 / 80 | 211.7 / 347.2 / 1243.7 / 1649.9 | 62 |
| Download 24–44 | pinned | 19 / 20 | 216.2 / 450.4 / 1497.3 / 1497.3 | 19 |
| Download 24–44 | ingress | 3 / 3 | 231.8 / 307.2 / 537.7 / 537.7 | 3 |
| Upload 44–62 | adaptive exit | 71 / 71 | 253.4 / 370.8 / 645.2 / 796.6 | 71 |
| Upload 44–62 | pinned | 4 / 4 | 218.7 / 288.4 / 413.3 / 413.3 | 4 |
| Upload 44–62 | ingress | 3 / 3 | 283.3 / 357.4 / 394.8 / 394.8 | 3 |
| Recovery 62–78 | adaptive exit | 42 / 42 | 200.8 / 297.8 / 562.4 / 769.4 | 42 |
| Recovery 62–78 | pinned | 56 / 56 | 206.0 / 307.6 / 705.4 / 761.0 | 56 |
| Recovery 62–78 | ingress | 2 / 2 | 217.2 / 324.2 / 431.2 / 431.2 | 2 |
| Whole 0–78 | adaptive exit | 243 / 261 | 200.8 / 336.0 / 714.9 / 1649.9 | 243 |
| Whole 0–78 | pinned | 116 / 117 | 194.3 / 302.8 / 761.0 / 1497.3 | 115 |
| Whole 0–78 | ingress | 12 / 12 | 203.2 / 293.4 / 537.7 / 537.7 | 12 |

### Sender and receiver snapshots

Each cell gives min / median / p95 / max in ms across ready, allocated line observations. Absent and zero values are excluded here. A last observation or moving average may persist across adjacent snapshots. These observations can overlap in time. Adding the columns would double-count some delays. Server times use reported UTC relative to the phone without attempting a clock correction.

| Window | Endpoint | IMAP command | Mean CONTROL publication | Last interactive queue | Last interactive APPEND |
|---|---|---:|---:|---:|---:|
| Opening | Phone | 5.0 / 7.0 / 52.0 / 90.0 | 90.8 / 132.4 / 171.1 / 200.1 | 0.0 / 0.0 / 638.3 / 1097.2 | 80.1 / 113.7 / 202.2 / 225.6 |
| Opening | Server | 2.0 / 2.0 / 4.0 / 5.0 | 80.9 / 126.0 / 220.4 / 233.4 | 0.0 / 2.4 / 358.6 / 832.8 | 72.6 / 117.7 / 415.6 / 423.8 |
| Light | Phone | 6.0 / 7.5 / 72.0 / 73.0 | 89.9 / 118.0 / 176.0 / 194.9 | 0.0 / 0.1 / 15.1 / 96.6 | 83.3 / 111.2 / 284.2 / 288.4 |
| Light | Server | 2.0 / 2.0 / 4.0 / 4.0 | 84.2 / 109.2 / 225.9 / 246.0 | 0.0 / 0.0 / 131.1 / 134.6 | 76.5 / 106.6 / 167.1 / 412.4 |
| Download | Phone | 5.0 / 7.0 / 78.0 / 111.0 | 109.1 / 156.7 / 230.2 / 275.3 | 0.0 / 0.0 / 12.5 / 246.0 | 89.8 / 153.2 / 240.9 / 363.7 |
| Download | Server | 2.0 / 2.0 / 4.0 / 6.0 | 78.7 / 111.7 / 237.0 / 295.1 | 0.0 / 2.8 / 164.9 / 788.9 | 74.5 / 99.8 / 271.9 / 756.3 |
| Upload | Phone | 5.0 / 7.0 / 100.0 / 123.0 | 110.7 / 157.3 / 238.1 / 262.0 | 0.0 / 0.0 / 1382.2 / 1608.9 | 83.8 / 160.6 / 284.4 / 343.9 |
| Upload | Server | 2.0 / 2.0 / 4.0 / 4.0 | 87.4 / 119.6 / 306.6 / 367.4 | 0.0 / 12.1 / 1262.6 / 1617.4 | 74.7 / 113.2 / 380.7 / 423.6 |
| Recovery | Phone | 5.0 / 7.0 / 82.0 / 104.0 | 85.1 / 119.4 / 222.3 / 243.0 | 0.0 / 0.1 / 12.0 / 176.0 | 78.3 / 100.6 / 230.2 / 263.6 |
| Recovery | Server | 2.0 / 2.0 / 3.0 / 6.0 | 81.6 / 112.6 / 229.1 / 235.9 | 0.0 / 0.0 / 12.5 / 170.3 | 71.4 / 99.0 / 258.7 / 314.7 |
| Whole | Phone | 5.0 / 7.0 / 81.0 / 123.0 | 85.1 / 144.5 / 227.5 / 275.3 | 0.0 / 0.0 / 483.2 / 1608.9 | 78.3 / 129.3 / 258.1 / 363.7 |
| Whole | Server | 2.0 / 2.0 / 4.0 / 6.0 | 78.7 / 115.6 / 237.0 / 367.4 | 0.0 / 2.1 / 541.2 / 1617.4 | 71.4 / 104.8 / 372.6 / 756.3 |

### Pinned observations by account

Anonymous slots are numbered in sorted trace order. A dash means no replies. Counts for each phase are included before each distribution. The post-transfer interval accounts for most observations.

| Slot | Whole session | Download | Upload |
|---|---:|---:|---:|
| 01 | 13 · 261.5 / 502.7 / 1046.7 / 1046.7 | 2 · 502.7 / 774.7 / 1046.7 / 1046.7 | 0 · — |
| 02 | 13 · 279.7 / 301.9 / 670.4 / 670.4 | 3 · 301.9 / 368.6 / 670.4 / 670.4 | 0 · — |
| 03 | 16 · 194.3 / 221.8 / 450.4 / 450.4 | 2 · 216.2 / 333.3 / 450.4 / 450.4 | 1 · 218.7 / 218.7 / 218.7 / 218.7 |
| 04 | 16 · 242.5 / 280.4 / 1497.3 / 1497.3 | 2 · 286.9 / 892.1 / 1497.3 / 1497.3 | 1 · 279.7 / 279.7 / 279.7 / 279.7 |
| 05 | 17 · 256.3 / 386.8 / 1463.9 / 1463.9 | 3 · 439.5 / 552.7 / 1463.9 / 1463.9 | 0 · — |
| 06 | 15 · 237.3 / 281.0 / 368.8 / 368.8 | 2 · 249.2 / 275.6 / 302.0 / 302.0 | 0 · — |
| 07 | 14 · 221.4 / 270.3 / 913.3 / 913.3 | 3 · 228.1 / 309.9 / 913.3 / 913.3 | 1 · 297.0 / 297.0 / 297.0 / 297.0 |
| 08 | 12 · 223.8 / 423.9 / 1269.8 / 1269.8 | 2 · 506.8 / 888.3 / 1269.8 / 1269.8 | 1 · 413.3 / 413.3 / 413.3 / 413.3 |

## Trial register

All RTT cells show min / median / p95 / max in milliseconds, followed by replies / attempts. Rates use verified application bytes per elapsed second in decimal Mbps. Each row represents a whole run or a named phase from one run. A late successful reply remains in the distribution. No run is dropped for a missed target. Historical and sensitivity results are separate from acceptance.

### RC22 and RC4 common fixture


| Worker | Fixture | Down / up | Idle | Download | Upload | Recovery |
|---|---|---|---|---|---|---|
| 090fb630 | home | 184.3 / 191.5 | 44.0 / 75.0 / 96.7 / 101.1 (24/24) | 52.0 / 72.1 / 111.7 / 118.3 (33/33) | 50.9 / 76.4 / 99.9 / 107.4 (31/31) | 53.8 / 77.2 / 91.6 / 92.3 (24/24) |
| 090fb630 | pressure | 54.0 / 58.9 | 163.4 / 220.1 / 341.2 / 435.0 (24/24) | 159.6 / 256.4 / 338.1 / 752.4 (40/40) | 163.8 / 224.3 / 274.3 / 274.3 (37/37) | 155.5 / 220.7 / 305.1 / 389.6 (24/24) |
| b0f82f39 | home | 211.8 / 209.5 | 46.8 / 69.3 / 96.3 / 116.6 (24/24) | 46.5 / 74.2 / 106.6 / 122.5 (65/65) | 46.2 / 78.7 / 108.8 / 235.1 (63/63) | 49.1 / 67.9 / 92.3 / 95.8 (24/24) |
| b0f82f39 | pressure | 46.6 / 48.8 | 161.2 / 205.8 / 279.7 / 309.9 (24/24) | 163.0 / 256.5 / 367.3 / 404.0 (80/80) | 174.1 / 274.6 / 390.9 / 479.9 (61/61) | 171.7 / 206.3 / 266.8 / 272.9 (24/24) |

### Delayed mailbox and concurrent opening waves

Trials 1 and 2 use the RC3 service model. Trial 3 uses dynamic allocation. Trials 4 and 5 add RC4 pressure and 32 TLS connections. Trials 6 and 7 also add the UDP workload. Trials 8 and 9 repeat the UDP test on RC4 with only the measuring harness overlaid. Each paired control is recorded against its own CI batch.

| Batch / trial | Source | Down / up | TCP download | TCP upload | UDP download | UDP upload | Path failures |
|---|---|---|---|---|---|---|---|
| base-1 | 4cd7783a | 181.2 / 173.5 | 113.2 / 157.0 / 191.9 / 236.7 (66/66) | 116.3 / 152.4 / 187.4 / 214.2 (64/64) | — | — | 0 |
| base-2 | 4cd7783a | 177.9 / 159.7 | 111.0 / 148.6 / 187.6 / 222.5 (67/67) | 111.6 / 153.8 / 208.6 / 340.7 (64/64) | — | — | 0 |
| base-3 | 4cd7783a | 224.7 / 224.1 | 123.4 / 156.5 / 188.3 / 231.0 (66/66) | 127.8 / 161.5 / 200.7 / 209.2 (63/63) | — | — | 0 |
| base-4 | 4cd7783a | 105.6 / 111.7 | 162.8 / 222.1 / 347.8 / 404.2 (71/71) | 157.0 / 223.7 / 327.2 / 610.8 (66/66) | — | — | 0 |
| base-5 | 4cd7783a | 110.0 / 116.0 | 157.6 / 211.8 / 299.0 / 341.2 (69/69) | 156.0 / 233.1 / 344.7 / 620.0 (63/63) | — | — | 0 |
| v1-1 | 3f57482d | 167.1 / 190.4 | 109.0 / 148.4 / 194.0 / 253.7 (67/67) | 114.8 / 152.9 / 184.4 / 197.1 (64/64) | — | — | 0 |
| v1-2 | 3f57482d | 182.8 / 164.1 | 113.9 / 155.6 / 196.9 / 228.7 (67/67) | 114.9 / 149.9 / 220.3 / 241.5 (64/64) | — | — | 0 |
| v1-3 | 3f57482d | 189.2 / 179.7 | 115.4 / 154.6 / 187.2 / 272.4 (67/67) | 114.6 / 151.3 / 185.9 / 218.8 (63/63) | — | — | 0 |
| v1-4 | 3f57482d | 88.8 / 76.5 | 160.7 / 200.4 / 261.2 / 300.1 (71/71) | 157.8 / 206.8 / 307.4 / 659.8 (67/67) | — | — | 0 |
| v1-5 | 3f57482d | 120.2 / 84.7 | 156.6 / 205.2 / 288.4 / 335.4 (71/71) | 156.2 / 209.1 / 258.7 / 540.4 (69/69) | — | — | 0 |
| vp-6 | add2acfc | 53.7 / 28.0 | 155.1 / 272.3 / 374.4 / 463.6 (68/68) | 157.1 / 279.3 / 393.9 / 647.1 (58/58) | 327.9 / 453.7 / 552.4 / 676.2 (600/600) | 168.3 / 269.5 / 869.0 / 1371.9 (300/300) | 0 |
| vp-7 | add2acfc | 68.0 / 37.1 | 150.6 / 248.6 / 387.2 / 654.8 (65/65) | 164.9 / 266.2 / 401.0 / 720.4 (60/60) | 315.0 / 461.5 / 554.2 / 696.6 (600/600) | 161.6 / 278.6 / 662.8 / 1048.9 (300/300) | 0 |
| vp-8 | b0f82f39 | 68.6 / 53.4 | 164.4 / 253.2 / 429.3 / 537.4 (67/67) | 162.3 / 304.4 / 494.6 / 620.3 (55/55) | 277.7 / 455.8 / 575.4 / 679.1 (600/600) | 179.0 / 326.6 / 927.3 / 1354.6 (300/300) | 0 |
| vp-9 | b0f82f39 | 59.4 / 50.3 | 172.3 / 267.3 / 370.7 / 437.9 (64/64) | 156.6 / 305.6 / 468.3 / 667.4 (53/53) | 309.7 / 460.8 / 555.9 / 666.6 (600/600) | 173.7 / 320.6 / 598.2 / 936.9 (300/300) | 0 |
| tcp-4 | 67541a85 | 118.9 / 112.5 | 156.0 / 196.2 / 265.3 / 322.8 (71/71) | 152.4 / 207.5 / 322.1 / 608.1 (62/62) | — | — | 0 |
| tcp-5 | 67541a85 | 119.4 / 57.7 | 155.0 / 197.3 / 255.7 / 288.8 (70/70) | 150.9 / 202.7 / 302.8 / 466.1 (66/66) | — | — | 0 |
| tcp-6 | 67541a85 | 54.7 / 42.5 | 157.9 / 218.4 / 347.9 / 370.6 (72/72) | 156.2 / 232.2 / 389.8 / 507.0 (62/62) | 224.0 / 390.3 / 481.6 / 540.9 (600/600) | 167.1 / 241.5 / 516.6 / 1012.7 (300/300) | 0 |
| tcp-7 | 67541a85 | 74.6 / 67.6 | 155.5 / 220.5 / 320.0 / 513.8 (72/72) | 156.1 / 223.7 / 400.7 / 714.4 (63/63) | 242.4 / 390.6 / 491.3 / 593.4 (600/600) | 157.1 / 241.2 / 444.0 / 964.6 (300/300) | 0 |
| tcp-8 | b0f82f39 | 63.5 / 44.4 | 168.5 / 276.4 / 435.8 / 543.8 (63/63) | 176.2 / 277.5 / 427.9 / 714.0 (59/59) | 327.9 / 461.0 / 672.5 / 806.4 (600/600) | 172.6 / 295.2 / 735.6 / 1223.0 (300/300) | 0 |
| tcp-9 | b0f82f39 | 57.6 / 32.3 | 162.7 / 260.3 / 422.1 / 505.4 (64/64) | 160.3 / 271.2 / 468.5 / 630.8 (61/61) | 331.8 / 465.4 / 553.7 / 653.6 (600/600) | 177.0 / 303.7 / 843.4 / 1279.6 (300/300) | 0 |
| r5-1 | 43bc30cf | 174.0 / 159.5 | 112.7 / 148.5 / 190.5 / 492.0 (66/66) | 115.2 / 149.0 / 181.9 / 437.5 (64/64) | — | — | 0 |
| r5-2 | 43bc30cf | 158.1 / 182.0 | 113.4 / 146.0 / 179.5 / 351.3 (67/67) | 113.9 / 152.8 / 178.6 / 208.4 (64/64) | — | — | 0 |
| r5-3 | 43bc30cf | 204.6 / 198.1 | 115.0 / 153.7 / 191.1 / 212.4 (66/66) | 120.5 / 163.1 / 208.4 / 227.5 (63/63) | — | — | 0 |
| r5-4 | 43bc30cf | 98.9 / 70.2 | 157.5 / 196.7 / 244.5 / 260.9 (70/70) | 153.1 / 206.0 / 264.3 / 510.8 (63/63) | — | — | 0 |
| r5-5 | 43bc30cf | 111.2 / 84.2 | 157.8 / 207.5 / 258.7 / 280.1 (70/70) | 153.8 / 210.1 / 275.2 / 726.1 (67/67) | — | — | 0 |
| r5-6 | 43bc30cf | 63.6 / 48.5 | 157.1 / 223.6 / 389.1 / 460.3 (72/72) | 159.2 / 233.8 / 439.9 / 688.5 (61/61) | 210.1 / 401.5 / 531.5 / 659.1 (600/600) | 151.4 / 239.7 / 531.3 / 778.0 (300/300) | 0 |
| r5-7 | 43bc30cf | 77.9 / 48.8 | 157.8 / 218.9 / 353.3 / 517.1 (71/71) | 161.7 / 240.4 / 368.7 / 715.5 (61/61) | 244.4 / 398.8 / 500.0 / 760.7 (600/600) | 160.3 / 248.6 / 763.0 / 1387.8 (300/300) | 0 |
| r5-8 | b0f82f39 | 70.9 / 48.3 | 161.2 / 253.1 / 431.9 / 518.7 (66/66) | 153.3 / 283.0 / 463.4 / 687.1 (57/57) | 335.7 / 456.6 / 565.7 / 682.5 (600/600) | 181.8 / 318.5 / 584.6 / 1084.3 (300/300) | 0 |
| r5-9 | b0f82f39 | 63.1 / 53.8 | 156.6 / 255.3 / 403.4 / 500.3 (69/69) | 158.5 / 283.9 / 449.4 / 473.4 (57/57) | 335.6 / 465.3 / 558.3 / 689.6 (600/600) | 155.3 / 306.3 / 545.9 / 1001.2 (300/300) | 0 |
| final-1 | 0f4de5c5 | 189.8 / 155.5 | 123.5 / 150.0 / 175.0 / 194.8 (67/67) | 114.4 / 151.4 / 190.3 / 209.0 (64/64) | — | — | 0 |
| final-2 | 0f4de5c5 | 185.1 / 179.7 | 114.3 / 150.8 / 188.9 / 213.5 (69/69) | 116.6 / 152.9 / 179.2 / 203.3 (64/64) | — | — | 0 |
| final-3 | 0f4de5c5 | 208.3 / 208.3 | 111.2 / 148.1 / 185.9 / 199.3 (65/65) | 122.3 / 154.1 / 198.0 / 352.8 (63/63) | — | — | 0 |
| final-4 | 0f4de5c5 | 119.4 / 65.8 | 152.0 / 195.6 / 250.2 / 271.7 (70/70) | 162.3 / 217.3 / 251.5 / 395.1 (65/65) | — | — | 0 |
| final-5 | 0f4de5c5 | 102.9 / 72.2 | 154.8 / 211.9 / 279.6 / 398.3 (70/70) | 154.3 / 208.9 / 276.8 / 377.1 (68/68) | — | — | 0 |
| final-6 | 0f4de5c5 | 73.4 / 54.9 | 155.3 / 219.6 / 330.6 / 595.1 (71/71) | 176.2 / 255.3 / 356.0 / 480.0 (64/64) | 246.1 / 388.1 / 473.8 / 580.3 (600/600) | 155.0 / 252.1 / 398.4 / 780.8 (300/300) | 0 |
| final-7 | 0f4de5c5 | 62.9 / 62.3 | 156.0 / 223.3 / 327.9 / 397.9 (69/69) | 158.0 / 224.5 / 328.9 / 391.5 (67/67) | 221.7 / 399.0 / 489.3 / 610.5 (600/600) | 160.0 / 238.4 / 408.1 / 781.1 (300/300) | 0 |
| final-8 | b0f82f39 | 60.8 / 50.4 | 159.3 / 241.8 / 420.3 / 496.9 (66/66) | 162.3 / 291.5 / 394.4 / 652.7 (56/56) | 334.2 / 453.1 / 635.5 / 1069.8 (600/600) | 187.5 / 313.5 / 593.5 / 1137.5 (300/300) | 0 |
| final-9 | b0f82f39 | 80.7 / 39.2 | 161.6 / 300.7 / 411.7 / 681.4 (59/59) | 173.7 / 268.0 / 483.3 / 643.9 (58/58) | 288.8 / 469.5 / 626.8 / 748.5 (600/600) | 186.7 / 319.6 / 709.9 / 1168.3 (300/300) | 0 |

### Fixed eight native home screen

Trials 1 and 2 use direct egress. Trials 3 and 4 use the encrypted exit. The two numbers in the last column count failed assertions in the strict and lower-rate policies respectively. Zero in either column passes that run. See all checks below for the packaged source.

| Source / trial | Route | Down / up | Weakest 10 s | Idle | Download | Upload | After load | Misses |
|---|---|---|---|---|---|---|---|---|
| 4cd7783a / 1 | direct | 223.7 / 228.3 | 239.0 / 254.9 | 51.3 / 75.9 / 94.4 / 96.2 (24/24) | 54.9 / 76.8 / 104.2 / 112.1 (65/65) | 47.8 / 71.3 / 110.8 / 115.2 (64/64) | 47.9 / 74.6 / 99.4 / 100.1 (24/24) | 3 / 5 |
| 4cd7783a / 2 | direct | 217.6 / 201.7 | 251.6 / 212.0 | 44.6 / 73.4 / 105.7 / 106.0 (24/24) | 40.1 / 75.9 / 113.4 / 131.9 (66/66) | 44.9 / 80.2 / 139.2 / 193.3 (64/64) | 45.0 / 75.0 / 92.4 / 99.0 (24/24) | 4 / 6 |
| 4cd7783a / 3 | paired | 222.7 / 217.3 | 251.4 / 241.4 | 51.0 / 69.7 / 87.3 / 94.3 (24/24) | 51.2 / 77.5 / 110.7 / 111.1 (65/65) | 46.4 / 77.4 / 110.1 / 128.7 (63/63) | 47.8 / 73.8 / 101.7 / 103.5 (24/24) | 3 / 3 |
| 4cd7783a / 4 | paired | 234.6 / 231.4 | 250.9 / 252.1 | 45.8 / 71.4 / 100.1 / 101.0 (24/24) | 49.2 / 80.0 / 106.7 / 118.6 (66/66) | 48.6 / 79.9 / 113.2 / 132.0 (64/64) | 47.2 / 68.8 / 88.1 / 92.6 (24/24) | 0 / 1 |
| 67541a85 / 1 | direct | 229.0 / 223.8 | 245.6 / 250.8 | 49.7 / 72.0 / 90.2 / 97.6 (24/24) | 45.9 / 75.4 / 114.9 / 130.4 (65/65) | 55.1 / 79.6 / 111.5 / 132.4 (63/63) | 50.2 / 73.4 / 89.6 / 90.3 (24/24) | 2 / 1 |
| 67541a85 / 2 | direct | 223.5 / 231.8 | 250.8 / 254.5 | 54.2 / 69.2 / 88.3 / 104.1 (24/24) | 41.4 / 76.4 / 103.8 / 120.2 (65/65) | 49.8 / 73.6 / 105.3 / 113.8 (63/63) | 48.4 / 69.5 / 108.6 / 108.8 (24/24) | 3 / 3 |
| 67541a85 / 3 | paired | 217.3 / 190.9 | 236.2 / 222.3 | 43.5 / 70.2 / 99.5 / 106.2 (24/24) | 49.9 / 76.4 / 118.1 / 212.8 (66/66) | 49.9 / 74.2 / 96.3 / 200.1 (64/64) | 50.2 / 69.8 / 90.7 / 97.5 (24/24) | 6 / 8 |
| 67541a85 / 4 | paired | 230.0 / 220.7 | 250.0 / 247.8 | 53.3 / 69.2 / 93.0 / 99.2 (24/24) | 47.4 / 77.7 / 102.3 / 112.5 (66/66) | 47.2 / 77.7 / 108.6 / 116.5 (63/63) | 51.6 / 65.9 / 94.1 / 101.0 (24/24) | 3 / 3 |
| 43bc30cf / 1 | direct | 233.0 / 229.2 | 247.2 / 253.8 | 52.8 / 72.8 / 94.2 / 102.8 (24/24) | 45.7 / 79.5 / 106.6 / 114.7 (65/65) | 48.7 / 77.7 / 103.1 / 139.3 (64/64) | 42.9 / 71.6 / 84.9 / 88.7 (24/24) | 1 / 3 |
| 43bc30cf / 2 | direct | 209.4 / 225.3 | 228.5 / 251.0 | 42.6 / 72.8 / 88.9 / 99.0 (24/24) | 53.4 / 74.7 / 103.4 / 128.5 (65/65) | 47.7 / 77.0 / 102.8 / 113.0 (64/64) | 50.2 / 74.5 / 99.8 / 101.8 (24/24) | 3 / 4 |
| 43bc30cf / 3 | paired | 234.1 / 218.1 | 253.0 / 250.8 | 52.5 / 74.9 / 99.5 / 104.2 (24/24) | 48.3 / 78.3 / 103.5 / 113.5 (66/66) | 48.6 / 77.6 / 109.5 / 127.6 (64/64) | 47.7 / 75.9 / 93.8 / 108.3 (24/24) | 1 / 0 |
| 43bc30cf / 4 | paired | 230.4 / 221.1 | 251.2 / 251.5 | 53.9 / 72.8 / 98.9 / 99.8 (24/24) | 51.8 / 77.2 / 108.1 / 137.9 (66/66) | 53.1 / 73.8 / 104.6 / 120.8 (63/63) | 44.2 / 69.3 / 94.8 / 100.1 (24/24) | 2 / 2 |
| 0f4de5c5 / 1 | direct | 227.1 / 224.3 | 250.6 / 254.4 | 49.1 / 74.6 / 98.0 / 100.2 (24/24) | 53.6 / 79.0 / 107.9 / 111.2 (66/66) | 50.0 / 72.9 / 99.8 / 106.4 (64/64) | 54.4 / 73.2 / 102.6 / 111.9 (24/24) | 3 / 5 |
| 0f4de5c5 / 2 | direct | 228.8 / 236.1 | 247.9 / 252.9 | 51.5 / 74.2 / 88.4 / 103.0 (24/24) | 50.4 / 81.1 / 108.5 / 132.7 (65/65) | 53.1 / 75.8 / 96.7 / 131.4 (64/64) | 49.8 / 68.9 / 95.9 / 104.1 (24/24) | 2 / 6 |
| 0f4de5c5 / 3 | paired | 230.4 / 215.1 | 252.1 / 254.1 | 53.8 / 72.1 / 108.1 / 111.1 (24/24) | 47.8 / 80.0 / 105.3 / 116.8 (66/66) | 51.0 / 76.6 / 106.8 / 116.0 (64/64) | 44.7 / 70.6 / 87.9 / 117.5 (24/24) | 2 / 3 |
| 0f4de5c5 / 4 | paired | 228.9 / 235.7 | 249.7 / 254.4 | 50.6 / 78.0 / 97.6 / 103.0 (24/24) | 50.6 / 79.2 / 103.8 / 108.2 (66/66) | 42.5 / 82.7 / 103.3 / 132.3 (64/64) | 52.6 / 71.3 / 99.1 / 99.8 (24/24) | 5 / 8 |

#### Final trial 1

- **strict** post_load a01 max 205.936 ms > 200 · post_load a01 p95 205.936 ms > 150 · post_load a08 p95 150.016 ms > 150
- **latency** download a03 p95 171.028 ms > 150 · post_load a01 max 205.936 ms > 200 · post_load a01 p95 205.936 ms > 150 · post_load a08 median 100.634 ms > 100 · post_load a08 p95 150.016 ms > 150

8 accounts. Startup 4359 ms. Mail path failures 0.

The two repetitions of each light step have separate application rows. The path columns pool repetitions by step. The pinned column shows the full distribution for the slot with the highest p95.

| Phase | Application | Adaptive path | Largest pinned p95 and its slot |
|---|---|---|---|
| idle | 49.1 / 74.6 / 98.0 / 100.2 (24/24) | 51.7 / 81.9 / 114.3 / 120.9 (30/30) | a08 56.8 / 74.5 / 123.6 / 123.6 (8/8) |
| 1_burst_100k | 55.1 / 81.8 / 109.2 / 109.2 (10/10) | 39.1 / 79.1 / 121.2 / 139.1 (26/26) | a05 71.3 / 88.9 / 124.5 / 124.5 (3/3) |
| 2_idle_after_100k | 55.9 / 76.0 / 101.6 / 101.6 (10/10) | 50.3 / 78.3 / 107.5 / 114.8 (25/25) | a01 50.9 / 89.9 / 115.2 / 115.2 (6/6) |
| 3_burst_500k | 52.6 / 70.2 / 97.9 / 97.9 (11/11) | 52.2 / 82.3 / 117.0 / 121.4 (27/27) | a07 45.9 / 88.3 / 127.6 / 127.6 (6/6) |
| 4_idle_after_500k | 53.9 / 67.3 / 97.4 / 97.4 (10/10) | 52.7 / 80.0 / 100.7 / 107.7 (23/23) | a04 62.3 / 75.6 / 120.0 / 120.0 (4/4) |
| 5_burst_2000k | 56.2 / 67.1 / 106.2 / 106.2 (11/11) | 47.4 / 81.0 / 108.9 / 116.3 (27/27) | a04 68.3 / 82.4 / 114.2 / 114.2 (3/3) |
| 6_idle_after_2000k | 58.2 / 77.8 / 126.6 / 126.6 (10/10) | 50.1 / 79.0 / 115.7 / 123.0 (24/24) | a07 57.3 / 82.7 / 130.3 / 130.3 (6/6) |
| 7_burst_5000k | 47.6 / 72.7 / 106.4 / 106.4 (11/11) | 52.2 / 77.6 / 103.5 / 110.5 (26/26) | a04 57.0 / 63.5 / 112.8 / 112.8 (3/3) |
| 8_idle_after_5000k | 51.3 / 69.0 / 106.7 / 106.7 (10/10) | 47.2 / 77.0 / 108.9 / 118.2 (22/22) | a07 54.6 / 72.6 / 126.0 / 126.0 (6/6) |
| 9_burst_100k | 47.7 / 69.9 / 124.9 / 124.9 (11/11) | 39.1 / 79.1 / 121.2 / 139.1 (26/26) | a05 71.3 / 88.9 / 124.5 / 124.5 (3/3) |
| 10_idle_after_100k | 57.2 / 84.5 / 109.2 / 109.2 (10/10) | 50.3 / 78.3 / 107.5 / 114.8 (25/25) | a01 50.9 / 89.9 / 115.2 / 115.2 (6/6) |
| 11_burst_500k | 60.9 / 77.6 / 95.2 / 95.2 (11/11) | 52.2 / 82.3 / 117.0 / 121.4 (27/27) | a07 45.9 / 88.3 / 127.6 / 127.6 (6/6) |
| 12_idle_after_500k | 49.6 / 67.7 / 94.7 / 94.7 (10/10) | 52.7 / 80.0 / 100.7 / 107.7 (23/23) | a04 62.3 / 75.6 / 120.0 / 120.0 (4/4) |
| 13_burst_2000k | 46.3 / 74.2 / 96.8 / 96.8 (11/11) | 47.4 / 81.0 / 108.9 / 116.3 (27/27) | a04 68.3 / 82.4 / 114.2 / 114.2 (3/3) |
| 14_idle_after_2000k | 43.4 / 80.2 / 93.5 / 93.5 (10/10) | 50.1 / 79.0 / 115.7 / 123.0 (24/24) | a07 57.3 / 82.7 / 130.3 / 130.3 (6/6) |
| 15_burst_5000k | 40.4 / 68.7 / 100.9 / 100.9 (11/11) | 52.2 / 77.6 / 103.5 / 110.5 (26/26) | a04 57.0 / 63.5 / 112.8 / 112.8 (3/3) |
| 16_idle_after_5000k | 45.0 / 62.9 / 96.6 / 96.6 (10/10) | 47.2 / 77.0 / 108.9 / 118.2 (22/22) | a07 54.6 / 72.6 / 126.0 / 126.0 (6/6) |
| download | 53.6 / 79.0 / 107.9 / 111.2 (66/66) | 50.5 / 83.7 / 116.2 / 127.7 (65/65) | a03 45.5 / 87.4 / 171.0 / 171.0 (8/8) |
| upload | 50.0 / 72.9 / 99.8 / 106.4 (64/64) | 46.0 / 86.2 / 119.4 / 137.0 (62/62) | a05 54.0 / 88.8 / 144.2 / 144.2 (13/13) |
| post_load | 54.4 / 73.2 / 102.6 / 111.9 (24/24) | 48.7 / 77.2 / 104.9 / 105.5 (31/31) | a01 48.8 / 76.3 / 205.9 / 205.9 (7/7) |

#### Final trial 2

- **strict** post_load adaptive mail-to-exit max 202.017 ms > 200 · post_load a01 p95 190.287 ms > 150
- **latency** download a03 p95 189.458 ms > 150 · download a08 median 101.026 ms > 100 · post_load adaptive mail-to-exit max 202.017 ms > 200 · post_load a01 p95 190.287 ms > 150 · burst_500k a08 median 101.949 ms > 100 · idle_after_5000k a03 median 111.527 ms > 100

8 accounts. Startup 3957 ms. Mail path failures 0.

The two repetitions of each light step have separate application rows. The path columns pool repetitions by step. The pinned column shows the full distribution for the slot with the highest p95.

| Phase | Application | Adaptive path | Largest pinned p95 and its slot |
|---|---|---|---|
| idle | 51.5 / 74.2 / 88.4 / 103.0 (24/24) | 48.6 / 84.6 / 110.6 / 111.4 (31/31) | a02 48.6 / 84.5 / 117.3 / 117.3 (8/8) |
| 1_burst_100k | 45.3 / 69.2 / 103.2 / 103.2 (11/11) | 52.6 / 82.3 / 115.9 / 132.2 (27/27) | a01 58.5 / 69.2 / 136.1 / 136.1 (5/5) |
| 2_idle_after_100k | 54.4 / 78.5 / 100.5 / 100.5 (10/10) | 58.3 / 76.0 / 115.3 / 115.4 (24/24) | a08 63.0 / 72.8 / 122.5 / 122.5 (5/5) |
| 3_burst_500k | 47.3 / 79.8 / 106.9 / 106.9 (11/11) | 53.3 / 85.3 / 110.9 / 118.5 (27/27) | a05 67.7 / 84.6 / 133.6 / 133.6 (5/5) |
| 4_idle_after_500k | 49.2 / 72.3 / 108.3 / 108.3 (10/10) | 50.4 / 74.4 / 108.4 / 112.3 (24/24) | a01 68.5 / 76.6 / 113.5 / 113.5 (6/6) |
| 5_burst_2000k | 62.2 / 70.9 / 95.6 / 95.6 (11/11) | 46.6 / 77.6 / 109.8 / 125.4 (27/27) | a03 70.3 / 87.0 / 108.7 / 108.7 (4/4) |
| 6_idle_after_2000k | 59.4 / 70.2 / 102.7 / 102.7 (10/10) | 44.3 / 75.9 / 118.3 / 125.6 (24/24) | a07 64.9 / 92.6 / 135.0 / 135.0 (5/5) |
| 7_burst_5000k | 43.5 / 74.3 / 102.6 / 102.6 (11/11) | 46.2 / 75.7 / 105.5 / 112.6 (28/28) | a01 57.2 / 96.3 / 135.4 / 135.4 (2/2) |
| 8_idle_after_5000k | 45.3 / 75.2 / 104.7 / 104.7 (10/10) | 41.5 / 76.6 / 121.3 / 129.8 (23/23) | a03 43.6 / 111.5 / 129.8 / 129.8 (5/5) |
| 9_burst_100k | 51.5 / 62.5 / 108.0 / 108.0 (11/11) | 52.6 / 82.3 / 115.9 / 132.2 (27/27) | a01 58.5 / 69.2 / 136.1 / 136.1 (5/5) |
| 10_idle_after_100k | 56.1 / 70.0 / 100.7 / 100.7 (10/10) | 58.3 / 76.0 / 115.3 / 115.4 (24/24) | a08 63.0 / 72.8 / 122.5 / 122.5 (5/5) |
| 11_burst_500k | 59.4 / 66.2 / 99.0 / 99.0 (11/11) | 53.3 / 85.3 / 110.9 / 118.5 (27/27) | a05 67.7 / 84.6 / 133.6 / 133.6 (5/5) |
| 12_idle_after_500k | 53.1 / 72.6 / 98.9 / 98.9 (10/10) | 50.4 / 74.4 / 108.4 / 112.3 (24/24) | a01 68.5 / 76.6 / 113.5 / 113.5 (6/6) |
| 13_burst_2000k | 46.1 / 83.2 / 109.9 / 109.9 (11/11) | 46.6 / 77.6 / 109.8 / 125.4 (27/27) | a03 70.3 / 87.0 / 108.7 / 108.7 (4/4) |
| 14_idle_after_2000k | 38.0 / 71.8 / 95.8 / 95.8 (10/10) | 44.3 / 75.9 / 118.3 / 125.6 (24/24) | a07 64.9 / 92.6 / 135.0 / 135.0 (5/5) |
| 15_burst_5000k | 50.2 / 68.7 / 87.3 / 87.3 (11/11) | 46.2 / 75.7 / 105.5 / 112.6 (28/28) | a01 57.2 / 96.3 / 135.4 / 135.4 (2/2) |
| 16_idle_after_5000k | 47.4 / 74.6 / 109.4 / 109.4 (10/10) | 41.5 / 76.6 / 121.3 / 129.8 (23/23) | a03 43.6 / 111.5 / 129.8 / 129.8 (5/5) |
| download | 50.4 / 81.1 / 108.5 / 132.7 (65/65) | 54.6 / 87.3 / 115.5 / 127.7 (64/64) | a03 62.0 / 80.7 / 189.5 / 189.5 (11/11) |
| upload | 53.1 / 75.8 / 96.7 / 131.4 (64/64) | 52.2 / 85.5 / 113.2 / 131.2 (62/62) | a01 68.2 / 91.7 / 128.1 / 128.1 (11/11) |
| post_load | 49.8 / 68.9 / 95.9 / 104.1 (24/24) | 42.8 / 75.5 / 106.5 / 202.0 (30/30) | a01 70.7 / 92.2 / 190.3 / 190.3 (6/6) |

#### Final trial 3

- **strict** upload failed sustained 200 Mbps ramp within 5s (observed 6.0) · idle_after_100k a05 p95 152.143 ms > 150
- **latency** idle_after_100k a05 p95 152.143 ms > 150 · burst_500k a11 median 103.330 ms > 100 · burst_2000k a04 median 100.652 ms > 100

8 accounts. Startup 3528 ms. Mail path failures 0.

The two repetitions of each light step have separate application rows. The path columns pool repetitions by step. The pinned column shows the full distribution for the slot with the highest p95.

| Phase | Application | Adaptive path | Largest pinned p95 and its slot |
|---|---|---|---|
| idle | 53.8 / 72.1 / 108.1 / 111.1 (24/24) | 49.1 / 87.2 / 123.6 / 123.7 (31/31) | a09 50.5 / 87.3 / 116.7 / 116.7 (7/7) |
| 1_burst_100k | 54.0 / 81.2 / 117.7 / 117.7 (11/11) | 45.4 / 78.2 / 105.2 / 153.7 (27/27) | a02 46.3 / 88.9 / 146.5 / 146.5 (5/5) |
| 2_idle_after_100k | 47.6 / 77.8 / 104.3 / 104.3 (10/10) | 54.4 / 83.5 / 109.3 / 118.3 (23/23) | a05 72.9 / 77.8 / 152.1 / 152.1 (5/5) |
| 3_burst_500k | 47.7 / 67.6 / 115.1 / 115.1 (11/11) | 45.4 / 82.8 / 107.4 / 110.5 (25/25) | a11 82.1 / 103.3 / 129.2 / 129.2 (5/5) |
| 4_idle_after_500k | 48.8 / 72.0 / 94.8 / 94.8 (10/10) | 60.0 / 80.1 / 108.4 / 111.7 (23/23) | a04 65.4 / 80.0 / 126.6 / 126.6 (6/6) |
| 5_burst_2000k | 57.9 / 69.1 / 95.5 / 95.5 (11/11) | 51.8 / 76.1 / 98.7 / 104.7 (27/27) | a09 51.9 / 66.5 / 121.6 / 121.6 (4/4) |
| 6_idle_after_2000k | 60.1 / 69.2 / 89.0 / 89.0 (10/10) | 46.2 / 82.9 / 95.6 / 109.5 (23/23) | a09 44.2 / 82.7 / 114.2 / 114.2 (6/6) |
| 7_burst_5000k | 49.6 / 67.6 / 97.2 / 97.2 (11/11) | 47.6 / 78.5 / 112.1 / 116.0 (27/27) | a05 63.3 / 81.3 / 134.3 / 134.3 (6/6) |
| 8_idle_after_5000k | 54.2 / 70.5 / 111.1 / 111.1 (10/10) | 43.0 / 67.1 / 125.3 / 146.8 (24/24) | a04 58.5 / 86.3 / 130.5 / 130.5 (6/6) |
| 9_burst_100k | 51.7 / 68.9 / 107.4 / 107.4 (11/11) | 45.4 / 78.2 / 105.2 / 153.7 (27/27) | a02 46.3 / 88.9 / 146.5 / 146.5 (5/5) |
| 10_idle_after_100k | 50.5 / 73.7 / 104.2 / 104.2 (10/10) | 54.4 / 83.5 / 109.3 / 118.3 (23/23) | a05 72.9 / 77.8 / 152.1 / 152.1 (5/5) |
| 11_burst_500k | 51.4 / 79.9 / 97.9 / 97.9 (11/11) | 45.4 / 82.8 / 107.4 / 110.5 (25/25) | a11 82.1 / 103.3 / 129.2 / 129.2 (5/5) |
| 12_idle_after_500k | 57.8 / 65.3 / 96.2 / 96.2 (10/10) | 60.0 / 80.1 / 108.4 / 111.7 (23/23) | a04 65.4 / 80.0 / 126.6 / 126.6 (6/6) |
| 13_burst_2000k | 48.8 / 73.0 / 102.6 / 102.6 (11/11) | 51.8 / 76.1 / 98.7 / 104.7 (27/27) | a09 51.9 / 66.5 / 121.6 / 121.6 (4/4) |
| 14_idle_after_2000k | 49.2 / 69.6 / 120.6 / 120.6 (10/10) | 46.2 / 82.9 / 95.6 / 109.5 (23/23) | a09 44.2 / 82.7 / 114.2 / 114.2 (6/6) |
| 15_burst_5000k | 41.0 / 71.6 / 101.5 / 101.5 (11/11) | 47.6 / 78.5 / 112.1 / 116.0 (27/27) | a05 63.3 / 81.3 / 134.3 / 134.3 (6/6) |
| 16_idle_after_5000k | 49.7 / 72.4 / 102.3 / 102.3 (10/10) | 43.0 / 67.1 / 125.3 / 146.8 (24/24) | a04 58.5 / 86.3 / 130.5 / 130.5 (6/6) |
| download | 47.8 / 80.0 / 105.3 / 116.8 (66/66) | 42.0 / 89.5 / 120.5 / 144.6 (65/65) | a10 65.4 / 98.9 / 127.4 / 127.4 (10/10) |
| upload | 51.0 / 76.6 / 106.8 / 116.0 (64/64) | 55.9 / 85.4 / 115.9 / 125.7 (64/64) | a09 63.2 / 82.1 / 130.2 / 130.2 (12/12) |
| post_load | 44.7 / 70.6 / 87.9 / 117.5 (24/24) | 49.1 / 77.5 / 119.5 / 150.7 (31/31) | a09 63.5 / 85.4 / 123.2 / 123.2 (8/8) |

#### Final trial 4

- **strict** post_load adaptive mail-to-exit max 210.307 ms > 200 · post_load adaptive mail-to-exit p95 189.059 ms > 150 · post_load a01 max 221.451 ms > 200 · post_load a01 p95 221.451 ms > 150 · post_load a06 p95 181.166 ms > 150
- **latency** download a05 p95 152.950 ms > 150 · post_load adaptive mail-to-exit max 210.307 ms > 200 · post_load adaptive mail-to-exit p95 189.059 ms > 150 · post_load a01 max 221.451 ms > 200 · post_load a01 p95 221.451 ms > 150 · post_load a06 p95 181.166 ms > 150 · idle_after_100k a02 median 100.764 ms > 100 · idle_after_5000k a05 median 111.761 ms > 100

8 accounts. Startup 4219 ms. Mail path failures 0.

The two repetitions of each light step have separate application rows. The path columns pool repetitions by step. The pinned column shows the full distribution for the slot with the highest p95.

| Phase | Application | Adaptive path | Largest pinned p95 and its slot |
|---|---|---|---|
| idle | 50.6 / 78.0 / 97.6 / 103.0 (24/24) | 48.5 / 84.2 / 112.4 / 122.4 (31/31) | a08 49.4 / 81.4 / 110.7 / 110.7 (8/8) |
| 1_burst_100k | 48.9 / 69.7 / 118.1 / 118.1 (11/11) | 46.3 / 78.8 / 98.0 / 111.4 (26/26) | a02 50.9 / 84.3 / 127.0 / 127.0 (5/5) |
| 2_idle_after_100k | 38.6 / 72.8 / 110.0 / 110.0 (10/10) | 52.1 / 83.0 / 115.2 / 129.4 (24/24) | a08 50.0 / 74.1 / 120.7 / 120.7 (6/6) |
| 3_burst_500k | 38.5 / 88.8 / 117.4 / 117.4 (11/11) | 52.9 / 76.9 / 110.1 / 113.2 (27/27) | a06 42.5 / 84.9 / 106.1 / 106.1 (6/6) |
| 4_idle_after_500k | 44.0 / 69.0 / 95.0 / 95.0 (10/10) | 54.1 / 82.5 / 96.7 / 115.1 (24/24) | a07 68.1 / 79.8 / 110.2 / 110.2 (4/4) |
| 5_burst_2000k | 60.9 / 69.9 / 85.5 / 85.5 (11/11) | 53.0 / 75.4 / 109.0 / 111.8 (28/28) | a08 66.7 / 84.7 / 111.8 / 111.8 (6/6) |
| 6_idle_after_2000k | 54.3 / 73.1 / 92.0 / 92.0 (10/10) | 48.7 / 83.4 / 110.3 / 113.8 (24/24) | a06 69.4 / 95.6 / 127.0 / 127.0 (6/6) |
| 7_burst_5000k | 49.4 / 64.8 / 97.5 / 97.5 (11/11) | 44.0 / 73.6 / 110.4 / 124.5 (27/27) | a07 65.1 / 73.6 / 111.7 / 111.7 (3/3) |
| 8_idle_after_5000k | 45.9 / 67.6 / 113.0 / 113.0 (10/10) | 45.9 / 76.9 / 119.8 / 120.6 (24/24) | a05 47.2 / 111.8 / 121.7 / 121.7 (3/3) |
| 9_burst_100k | 52.2 / 75.7 / 92.2 / 92.2 (11/11) | 46.3 / 78.8 / 98.0 / 111.4 (26/26) | a02 50.9 / 84.3 / 127.0 / 127.0 (5/5) |
| 10_idle_after_100k | 62.1 / 77.6 / 116.7 / 116.7 (10/10) | 52.1 / 83.0 / 115.2 / 129.4 (24/24) | a08 50.0 / 74.1 / 120.7 / 120.7 (6/6) |
| 11_burst_500k | 52.4 / 73.0 / 109.2 / 109.2 (11/11) | 52.9 / 76.9 / 110.1 / 113.2 (27/27) | a06 42.5 / 84.9 / 106.1 / 106.1 (6/6) |
| 12_idle_after_500k | 50.3 / 80.2 / 99.4 / 99.4 (10/10) | 54.1 / 82.5 / 96.7 / 115.1 (24/24) | a07 68.1 / 79.8 / 110.2 / 110.2 (4/4) |
| 13_burst_2000k | 51.0 / 70.9 / 94.5 / 94.5 (11/11) | 53.0 / 75.4 / 109.0 / 111.8 (28/28) | a08 66.7 / 84.7 / 111.8 / 111.8 (6/6) |
| 14_idle_after_2000k | 59.6 / 77.0 / 94.9 / 94.9 (10/10) | 48.7 / 83.4 / 110.3 / 113.8 (24/24) | a06 69.4 / 95.6 / 127.0 / 127.0 (6/6) |
| 15_burst_5000k | 44.8 / 69.6 / 100.1 / 100.1 (11/11) | 44.0 / 73.6 / 110.4 / 124.5 (27/27) | a07 65.1 / 73.6 / 111.7 / 111.7 (3/3) |
| 16_idle_after_5000k | 49.6 / 67.1 / 104.8 / 104.8 (10/10) | 45.9 / 76.9 / 119.8 / 120.6 (24/24) | a05 47.2 / 111.8 / 121.7 / 121.7 (3/3) |
| download | 50.6 / 79.2 / 103.8 / 108.2 (66/66) | 58.0 / 86.9 / 116.9 / 152.8 (65/65) | a05 62.2 / 79.8 / 152.9 / 152.9 (11/11) |
| upload | 42.5 / 82.7 / 103.3 / 132.3 (64/64) | 54.4 / 84.0 / 109.9 / 115.7 (63/63) | a04 62.7 / 84.9 / 134.1 / 134.1 (8/8) |
| post_load | 52.6 / 71.3 / 99.1 / 99.8 (24/24) | 51.3 / 78.7 / 189.1 / 210.3 (31/31) | a01 42.9 / 74.3 / 221.5 / 221.5 (7/7) |
