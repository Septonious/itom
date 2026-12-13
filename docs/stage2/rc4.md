# ITOM 2.0 RC4 · home network investigation

**Stage II remains open.** The RC3 phone test failed. The RC4 package is a diagnostic build. No RC4 phone or live mailbox results are available. The [candidate](https://github.com/Septonious/itom/commit/b0f82f3935de785d56661790671a66c5b54dc7c4) uses the existing authenticated IMAP data plane, direct application DNS and optional encrypted UDP exit. No wire change or gate change.

[Field measurements](#phone-observations) · [Changes](#changes-and-counterexamples) · [Reproduction](#reproduction) · [Packaging](#field-package) · [Replay data](#delayed-publication-replay-register) · [Original screen](#native-trial-register)

**Export the phone and server diagnostics while connected.** Live traces now clear on session start and stop. Each export contains at most the last five minutes of the active session.

## What failed at home

The mobile app reached READY 3.73 seconds after its first startup event. The server recorded session readiness at approximately +2.58 seconds on the phone timeline. The connection survived Speedtest. The worst problem was downstream queueing. During download **50 of 67 exit observations exceeded 200 ms**. During upload it was 7 of 43. The 30-second app display after the run showed 117 replies, zero timeouts and 135.4 / 162.3 / 198.8 / 235.8 ms min / median / p95 / max. That short display misses the load episode almost entirely.

The phone archive contains 1,471 RC3 events. Of 543 server events, **335 are RC2**. The RC3 calculations use just 208 server rows, including 77 runtime snapshots and 129 controller reports. There was one RC3 session-ready event. At the final phone sample, 89 of 90 opens established, one closed, 44 application TCP retransmissions, zero TCP timeouts and zero TUN drops were recorded. Direct DNS had 25 primary and 19 backup wins, two failed lookups and no IMAP fallback. A TCP retransmission is not a measured IMAP loss rate. No probe failed among the 467 adaptive, 873 pinned and 21 ingress observations. A successful response can still arrive far too late.

### Historical context

The speed figures come from screenshots in this conversation. Only the current capture is matched here to the RC3 diagnostics. Earlier screenshots have no independently verified build hash, negotiated grant or matching endpoint. A field minimum near 140 ms is credible. The current exit minimum was 135.4 ms. A floor, a median, a Speedtest ping and an IMAP command sample describe different things.

| Source | Mbps down / up | Speedtest idle / download / upload ms | Jitter ms |
|---|---:|---:|---:|
| Earlier home A | 176 / 204 | 184 / 231 / 256 | 44 |
| Earlier home B | 182 / 229 | 208 / 231 / 266 | 22 |
| Earlier home C | 182 / 297 | 188 / 218 / 233 | 24 |
| Earlier 1.7 series | 199 / 173 | 181 / 329 / 409 | 14 |
| 2.0 RC2 on 5G | 3.14 / 23.6 | 298 / 570 / 572 | 96 |
| 2.0 RC3 at home | 113 / 147 | 178 / 235 / 168 | 27 |

RC3 gave up 69 Mbps down and 150 Mbps up relative to C. Its upload ping improved by 65 ms while download ping rose by 17 ms. None of those screenshots establishes a complete eight-account pass. Different access links rule out a direct RC2-to-RC3 speed inference. VLESS reference values are excluded from ITOM results.

### Mechanism and limits of inference

1. **Fast IMAP commands coexist with expensive publication.** The median sampled command was 6 ms on the phone and 2 ms on the server. The corresponding medians for the last independent interactive APPEND were 72.9 and 69.0 ms. APPEND completion can follow visibility. Independent writes can overlap. Adding their medians would not estimate a propagation floor.
2. **The queue grew before the long stall.** At +40.84 s the server reported 21.92 MB/s of estimated DATA delivery, a 325 ms saturated round, 11.52 MB in flight and a 25.21 MB allowance. At +42.84 s outstanding DATA was 21.86 MB. Smoothed DATA receipt time had risen from 399 to 975 ms. The allowance was already down to 6.53 MB. A smaller allowance limits subsequent calls and cannot recover bytes already sent. At 21.92 MB/s, the observed 21.86 MB represents about one second of delivery. These are aggregate unacknowledged bytes and may include provider work, receiver delay and pending feedback.
3. **Multiple probes returned together.** Probes started at +42.736, +42.986 and +43.237 s and finished at +43.639, +43.633 and +43.633 s. Three starts spanning 501 ms produced replies within 6 ms. That is consistent with a shared wait. There is no cross-host per-message timestamp chain to distinguish radio scheduling, mailbox visibility, FETCH, Android scheduling or the exit. Sampled interactive queue p95 rose to 125.2 ms on the phone and 95.3 ms on the server during download. The evidence warrants limiting queue growth without assigning the whole stall to one component.
4. **The grant changed during measurement.** Controller targets moved from 8 to 10 near +34 s, 12 near +44 s and 14 near +53 s, then returned to 12 near +65 s following trial rollback. The observed client socket count climbed from 32 to 56. This field run cannot be scored as a fixed eight-account trial. Fewer pinned observations under load also make a per-account comparison sensitive to selection.
5. **Communication overhead matters most when publications are small.** Across selected two-second server intervals from +33 to +41 s, mean DATA MIME size was about 152–158 KiB. Several phone upload intervals were 151–174 KiB. At 200 Mbps, eight senders each making one effective publication per 75 ms need 234,375 useful bytes per turn. Eight 32,688-byte reads give 261,504 useful bytes. At full occupancy the simplified model gives 223.15 Mbps at 75 ms and 167.36 Mbps at 100 ms. This is a sensitivity calculation using one effective serialized publication per account. The implementation can pipeline tags. The calculation excludes startup, body framing, retries, parallelism and application backpressure.

## Qualification decision

**Keep this as a diagnostic checkpoint.** Both delayed-mailbox runs improved on the two RC3 transfers. A faster typical reply under download does not solve the worst case. The primary evidence against promotion is that both fixed delayed-mailbox downloads exceeded 300 ms, and both encrypted native trials still missed the per-account criteria. Neither a large aggregate sample nor an isolated direct pass can qualify the encrypted route.

### Like-for-like comparison

The first four rows use **two fixed-eight trials per source**. Mbps is the arithmetic mean of the two verified phase rates. RTT samples are pooled by phase. The last two rows pool all four original native screens for the candidate. Their rates are shown as ranges. Nearest-rank p95 and the conventional even-sample median are used throughout.

| Fixture and source | Direction | Mbps | Application min / median / p95 / max ms | Above 200 ms |
|---|---|---:|---:|---:|
| Delayed · RC3 c5af8909 | Download | 109.5 | 116.3 / 154.6 / 218.6 / 251.5 | 18 / 142 |
| Delayed · RC4 b0f82f39 | Download | 180.0 | 111.8 / 151.6 / 194.1 / 332.8 | 5 / 133 |
| Delayed · RC3 c5af8909 | Upload | 113.1 | 115.5 / 150.4 / 204.1 / 276.8 | 7 / 130 |
| Delayed · RC4 b0f82f39 | Upload | 177.6 | 114.0 / 151.3 / 183.4 / 231.6 | 1 / 128 |
| Original · RC4 b0f82f39 | Download | 228.3–231.3 | 45.0 / 77.1 / 108.5 / 134.1 | 0 / 262 |
| Original · RC4 b0f82f39 | Upload | 217.9–235.9 | 46.1 / 77.3 / 105.5 / 121.8 | 0 / 254 |

The delayed model improved by about **64% down and 57% up**. Loaded application replies above 200 ms fell from 25/272 (9.2%) to 6/261 (2.3%). The new download maximum worsened by 81.3 ms. In trial 1 the second download observation took 318.4 ms. In trial 2 the first took 332.8 ms. Both are included. Pooled idle also regressed from 114.5 / 144.9 / 165.5 / 184.9 to 112.7 / 146.2 / 175.1 / 186.1 ms. Two runs per revision cannot establish statistical repeatability across providers or devices.

The delayed synthetic application TCP endpoint recorded 523 and 574 retransmissions versus 111 and 80 before, while timeouts fell from 62 and 62 to 37 and 38. Those totals cover different delivered byte counts. They also differ markedly from the phone's 44 retransmissions and zero timeouts. Avoid treating this model as a calibrated Android TCP stack. In the separate dynamic run the server peaked at 14 accounts and delivered 158.8 / 207.7 Mbps. That result cannot substitute for either eight-account test.

| Path probes pooled across all phases | Replies | Min / median / p95 / max ms | Above 200 ms |
|---|---:|---:|---:|
| Original RC3 · four runs | 4,092 | 38.9 / 81.8 / 114.3 / 214.5 | 3 |
| Original RC4 · four runs | 4,071 | 38.6 / 80.8 / 113.6 / 266.4 | 2 |
| Delayed RC3 · fixed pair | 876 | 109.3 / 166.3 / 242.3 / 393.5 | 162 |
| Delayed RC4 · fixed pair | 930 | 110.4 / 169.0 / 237.5 / 300.2 | 161 |

The original RC4 application workload produced 1,380 replies at 40.8 / 73.6 / 103.6 / 134.1 ms. Across the four original trials the two path readings over 200 ms occurred on pinned accounts after bulk or light traffic. The delayed model still produced 161 late path observations. Pinned checks, normal adaptive scheduling and application traffic are scored separately. Their mix and scheduling opportunities change with load.

### Policy outcomes

The [unchanged checker](../../src/qualification/home_gate.py) requires one policy to pass on a whole trial. Both directions must meet the phase and weakest post-ramp ten-second rates, with four consecutive half-second receiver buckets at the target by five seconds. The strict policy requires over 200 Mbps, median below 125 ms and quiet/light p95 at most 150 ms. The alternative requires at least 150 Mbps, median at most 100 ms and p95 at most 150 ms throughout. Both retain the 200 ms maximum, complete evidence, account and integrity checks.

| Native trial | Strict | Latency policy | Limiting observation |
|---|---|---|---|
| Direct 1 | Fail | Fail | Upload sustained the strict target at 5.5 seconds. Two light or recovery medians exceeded 100 ms. |
| Direct 2 | Pass | Fail | The 100 kbps burst on a02 had a 106.2 ms median. |
| Encrypted exit 3 | Fail | Fail | a01 reached 266.4 ms after bulk. Two burst or recovery p95 limits also failed. |
| Encrypted exit 4 | Fail | Fail | a03 reached 227.4 ms after 2 Mbps. a01 post-load p95 reached 186.3 ms. |

The [native workflow](https://github.com/Septonious/itom/actions/runs/49153861927) failed overall. Its regression job passed. The [delayed workflow](https://github.com/Septonious/itom/actions/runs/49153861962) completed all three runs. Completion only validates execution and evidence. The [shared suite](https://github.com/Septonious/itom/actions/runs/49153861973) passed 19/19 checks with 402 tests and eight fuzz seed suites. See its [report](results/b0f82f3935de.md) and [manifest](results/b0f82f3935de.json). The independent demand study was not repeated. Standalone promotion, production integration and field acceptance remain separate decisions.

### Remaining work

1. Measure the first few downloads separately while keeping them in the verdict. Match stream opening, DATA dispatch, provider readability, receipt and application delivery on the fixture's monotonic clock. The current two-second snapshots cannot assign a 300 ms stall to a stage.
2. Partition the per-account tail after a burst by writer occupancy and FETCH wake time. Count skipped probes and timeouts alongside successful ones. Preserve the existing sample cadence and keep busy accounts visible.
3. Test the same traffic with the same total tagged APPEND cost but several visibility splits. Recheck the cold ramp, mixed callbacks, slow mobile recovery, and both home paths before accepting any timing change. Measure the deployed build independently.

## Phone observations

Windows are seconds from the first phone startup event. Boundaries are inferred from the transfer counters. Measurements belong to the window in which the request started. The application probe in the phone log measures ingress. Speedtest uses its own remote endpoint. Pinned checks run opportunistically, so their small counts under load cannot establish a full per-account latency distribution. Times are milliseconds. Coarse clocks and the two-second snapshot interval preclude precise one-way attribution.

| Window | Scope | Replies / attempted | Min / median / p95 / max | Above 200 ms |
|---|---|---:|---:|---:|
| Early 0–18 | adaptive exit | 56 / 56 | 160.8 / 182.7 / 219.5 / 240.5 | 9 |
| Early 0–18 | pinned | 100 / 100 | 154.5 / 192.9 / 248.4 / 271.8 | 43 |
| Early 0–18 | ingress | 3 / 3 | 157.5 / 161.1 / 163.8 / 163.8 | 0 |
| Opening 18–27 | adaptive exit | 36 / 36 | 168.3 / 201.2 / 281.6 / 308.0 | 20 |
| Opening 18–27 | pinned | 34 / 34 | 178.8 / 208.9 / 285.4 / 292.1 | 23 |
| Opening 18–27 | ingress | 1 / 1 | 162.3 / 162.3 / 162.3 / 162.3 | 0 |
| Download 27–45 | adaptive exit | 67 / 67 | 161.4 / 228.8 / 647.7 / 903.2 | 50 |
| Download 27–45 | pinned | 12 / 12 | 146.4 / 197.4 / 248.4 / 248.4 | 5 |
| Download 27–45 | ingress | 3 / 3 | 170.1 / 185.7 / 245.0 / 245.0 | 1 |
| Upload 45–57 | adaptive exit | 43 / 43 | 140.8 / 179.1 / 226.2 / 227.7 | 7 |
| Upload 45–57 | pinned | 48 / 48 | 147.4 / 208.7 / 294.6 / 351.6 | 32 |
| Upload 45–57 | ingress | 2 / 2 | 147.6 / 149.5 / 151.4 / 151.4 | 0 |
| Recovery 57–126 | adaptive exit | 265 / 265 | 135.4 / 162.1 / 201.8 / 287.9 | 15 |
| Recovery 57–126 | pinned | 679 / 679 | 135.0 / 192.9 / 261.2 / 633.2 | 268 |
| Recovery 57–126 | ingress | 12 / 12 | 119.6 / 132.9 / 156.9 / 156.9 | 0 |
| Whole 0–126 | adaptive exit | 467 / 467 | 135.4 / 173.2 / 281.6 / 903.2 | 101 |
| Whole 0–126 | pinned | 873 / 873 | 135.0 / 194.4 / 261.8 / 633.2 | 371 |
| Whole 0–126 | ingress | 21 / 21 | 119.6 / 146.8 / 185.7 / 245.0 | 1 |

### Sender and receiver snapshots

Each cell gives min / median / p95 / max in ms across ready, allocated line observations. Absent and zero values are excluded here. A last observation or moving average may persist across adjacent snapshots. These are associated conditions, not independent samples or additive timing components. Server times use reported UTC relative to the phone without attempting a clock correction.

| Window | Endpoint | IMAP command | Mean CONTROL publication | Last interactive queue | Last interactive APPEND |
|---|---|---:|---:|---:|---:|
| Early | Phone | 6.0 / 7.0 / 8.0 / 9.0 | 63.8 / 79.1 / 94.9 / 115.5 | 0.0 / 0.0 / 2.5 / 75.4 | 57.9 / 73.5 / 129.4 / 140.3 |
| Early | Server | 2.0 / 2.0 / 3.0 / 4.0 | 61.8 / 72.9 / 89.7 / 146.7 | 0.0 / 0.0 / 2.7 / 82.5 | 54.4 / 69.7 / 130.9 / 146.7 |
| Opening | Phone | 5.0 / 6.0 / 8.0 / 8.0 | 69.9 / 86.1 / 97.8 / 99.4 | 0.0 / 0.1 / 2.9 / 3.0 | 59.0 / 78.0 / 120.8 / 134.6 |
| Opening | Server | 2.0 / 2.0 / 3.0 / 4.0 | 65.3 / 79.0 / 93.3 / 95.8 | 0.0 / 0.1 / 61.6 / 234.1 | 60.8 / 72.0 / 120.0 / 155.9 |
| Download | Phone | 5.0 / 7.0 / 8.0 / 13.0 | 62.7 / 89.6 / 110.6 / 118.6 | 0.0 / 0.0 / 125.2 / 238.3 | 53.9 / 83.0 / 153.4 / 233.6 |
| Download | Server | 2.0 / 2.0 / 4.0 / 7.0 | 57.6 / 74.2 / 98.5 / 131.1 | 0.0 / 2.2 / 95.3 / 127.0 | 52.7 / 69.6 / 126.7 / 186.4 |
| Upload | Phone | 5.0 / 6.0 / 7.0 / 8.0 | 51.0 / 73.5 / 98.2 / 109.6 | 0.0 / 0.1 / 81.6 / 283.7 | 46.8 / 72.3 / 130.3 / 283.1 |
| Upload | Server | 2.0 / 2.0 / 3.0 / 4.0 | 46.0 / 68.8 / 83.5 / 96.3 | 0.0 / 2.1 / 78.1 / 138.6 | 44.4 / 65.7 / 101.2 / 132.4 |
| Recovery | Phone | 5.0 / 6.0 / 7.0 / 9.0 | 51.6 / 74.4 / 92.6 / 121.6 | 0.0 / 0.1 / 2.7 / 283.6 | 47.6 / 71.9 / 105.4 / 324.3 |
| Recovery | Server | 2.0 / 2.0 / 3.0 / 4.0 | 45.7 / 71.6 / 86.4 / 98.4 | 0.0 / 0.0 / 2.5 / 71.7 | 43.5 / 69.0 / 113.8 / 284.0 |
| Whole | Phone | 5.0 / 6.0 / 8.0 / 13.0 | 51.0 / 76.9 / 97.3 / 121.6 | 0.0 / 0.1 / 58.0 / 283.7 | 46.8 / 72.9 / 128.8 / 324.3 |
| Whole | Server | 2.0 / 2.0 / 3.0 / 7.0 | 45.7 / 72.2 / 88.0 / 146.7 | 0.0 / 0.0 / 65.5 / 234.1 | 43.5 / 69.0 / 117.1 / 284.0 |

### Pinned observations by account

Anonymous slots are numbered in sorted trace order. A dash means no replies. Counts for each phase are included before each distribution. The post-transfer interval accounts for most observations.

| Slot | Whole session | Download | Upload |
|---|---:|---:|---:|
| 01 | 77 · 160.1 / 188.3 / 269.4 / 392.5 | 1 · 198.6 / 198.6 / 198.6 / 198.6 | 4 · 192.6 / 245.5 / 311.2 / 311.2 |
| 02 | 81 · 205.7 / 226.8 / 279.0 / 323.8 | 1 · 215.2 / 215.2 / 215.2 / 215.2 | 6 · 212.5 / 243.6 / 252.6 / 252.6 |
| 03 | 80 · 156.1 / 179.5 / 219.8 / 376.0 | 2 · 177.7 / 179.6 / 181.5 / 181.5 | 5 · 167.1 / 180.8 / 224.3 / 224.3 |
| 04 | 78 · 189.2 / 207.8 / 276.8 / 319.8 | 2 · 191.7 / 202.4 / 213.0 / 213.0 | 3 · 200.8 / 202.6 / 246.6 / 246.6 |
| 05 | 70 · 173.3 / 202.0 / 288.4 / 617.0 | 2 · 196.1 / 216.7 / 237.3 / 237.3 | 5 · 197.6 / 207.5 / 288.4 / 288.4 |
| 06 | 72 · 173.1 / 191.4 / 252.0 / 281.3 | 0 · — | 4 · 190.3 / 209.6 / 281.3 / 281.3 |
| 07 | 82 · 172.6 / 198.4 / 290.7 / 351.6 | 1 · 248.4 / 248.4 / 248.4 / 248.4 | 5 · 209.8 / 248.0 / 351.6 / 351.6 |
| 08 | 79 · 154.5 / 183.4 / 271.4 / 633.2 | 1 · 208.4 / 208.4 / 208.4 / 208.4 | 3 · 168.2 / 183.3 / 201.6 / 201.6 |
| 09 | 61 · 157.5 / 179.0 / 242.4 / 376.0 | 1 · 166.2 / 166.2 / 166.2 / 166.2 | 3 · 164.6 / 193.6 / 206.9 / 206.9 |
| 10 | 60 · 140.3 / 160.3 / 252.5 / 340.3 | 1 · 146.4 / 146.4 / 146.4 / 146.4 | 3 · 147.4 / 159.8 / 189.9 / 189.9 |
| 11 | 57 · 135.0 / 156.2 / 221.6 / 265.6 | 0 · — | 1 · 147.8 / 147.8 / 147.8 / 147.8 |
| 12 | 61 · 165.3 / 195.4 / 251.3 / 299.6 | 0 · — | 4 · 178.2 / 238.8 / 240.1 / 240.1 |
| 13 | 7 · 184.0 / 199.4 / 261.8 / 261.8 | 0 · — | 1 · 252.3 / 252.3 / 252.3 / 252.3 |
| 14 | 8 · 177.0 / 186.8 / 231.5 / 231.5 | 0 · — | 1 · 193.9 / 193.9 / 193.9 / 193.9 |

## Changes and counterexamples

All checkpoints are on the development branch. The test fixture and parameter changes are isolated from the default home qualification. Numbered trials in the appendices point to raw **synthetic** samples and exact source IDs. Private traces, profile links and server credentials are excluded.

| Checkpoint | Observation and decision |
|---|---|
| 8f89040a | RC3 control for the native screen. Four high-throughput tests still missed the full policy. |
| 41b93788 / c5af8909 | Added the opt-in delayed publication model and runner. The production paths still use the RC3 implementation. The fixed eight-account trials averaged 109.5/113.1 Mbps. |
| a19b941f | Keep a feedback deadline tied to arrival. Use up to one 12 ms window only during recent bulk traffic with a fresh slow publisher. Urgent work preempts this wait. Stop reusing partial DATA turns after the actor's coalescing deadline. |
| cd36b965 | Bound excessive flight on long saturated rounds, close partial DATA turns on pacing deferral, and separate authenticated inbound bulk activity from the outbound turn clock. The initial bound was too broad. See below. |
| bb7a843c | Match copy size to sealed message geometry. Preserve the existing pacing quantum on a late wake. The two fixed trials averaged 186.4/174.7 Mbps. A dynamic 208.7/203.4 Mbps trial reached 15 accounts. |
| dfe1e38e | Tried wider ramp steps when the CONTROL sample preceded a measurement interval. Both fixed downloads were slower than at bb7a843c. Reverted. |
| 228ca58a | Tried attaching already waiting feedback to an urgent publication. Download maxima reached 240.4 and 310.8 ms. No consistent gain. Reverted. |
| a90ee403 | Session isolation, export and recovery tests. A local variable conflicted with the existing probe capture variable in the qualification worker. The workflow failed at compile time. No measurements count for this checkpoint. |
| aa3427e3 | Fixed that name collision. Publish nearly full DATA immediately after draining ready work. This avoids an unnecessary 2–8 ms wait. One of four native trials passed the strict policy. The broader suite found two regressions. |
| 93febce3 | A rate drop through 10 MB/s previously reopened the limit from 4,675,000 to 12,649,999 bytes in the state test. Retain the bound for the burst. Decline an optional duplicate on a busy writer. Keep ordinary primary, negotiation, repair and urgent work eligible. |
| b0f82f39 | For adaptive transfers with a saturated baseline over 300 ms and a measured rate of at least 10 MB/s, require a fresh independent CONTROL increase above the baseline by more than the greater of 45 ms and one third of baseline before engaging the new long-round limit. Remove invalidated temporary admin downloads at the same session boundary. |

### Why these changes

The previous copy loop could hand the encoder eight 32 KiB records. With long offsets and authenticated framing this needed 262,654 bytes, exceeding the hard 262,144-byte container by 510 bytes. The revised 32,688-byte copy quantum produces a 262,014-byte bundle under the same test. The regression test builds real sealed frames. The mobile upload path and server download path now use the same quantum. A late pacer wake previously restarted byte accounting within a partial burst, which could create another short publication. The test exercises 200 successive intervals per rate. There is no enlargement of a storage segment, tag limit, plaintext limit, grant or cryptographic envelope.

The old 300 ms saturated-round cutoff disabled both the faster rate probe and the queue ceiling together. At 325 ms it could allow 2 × 325 + 500 = 1,150 ms of outstanding work. In the revised protected state the allowance is bounded by the current measured rate times the sum of 100 ms and the larger of the bulk and saturated baselines, subject to the 512 KiB starting floor and any tighter existing bound. This never grants a speed increase. The bound ends with the delivery epoch. It does not erase outstanding obligations.

The nine observed server states below are independently injected into the real Go allowance calculation. The published limits are counterfactual. Later observed flight values still belong to RC3. Five of nine states failed the initial regression test before the fix.

| Time s | Observed flight B | RC3 limit B | Revised upper limit B |
|---:|---:|---:|---:|
| 28.84 | 640859 | 641685 | 641685 |
| 30.84 | 886328 | 1672968 | 1672968 |
| 32.84 | 1870505 | 8449798 | 8449798 |
| 34.84 | 1294943 | 524288 | 524288 |
| 36.84 | 4023075 | 5409820 | 4598347 |
| 38.84 | 5640996 | 17472522 | 6457236 |
| 40.84 | 11520320 | 25209722 | 9316636 |
| 42.84 | 21863741 | 6525206 | 5546425 |
| 44.84 | 0 | 9666455 | 8216486 |

The wide first cut failed the existing 80 Mbps mixed-callback test at 61.4 Mbps and the 300 Mbps cold-ramp test with 184 Mbps in the first sustained half-second bucket. Healthy independent control replies are now sufficient to avoid engaging that extra guard. With the original assertions intact the mixed case recovered to 78.5 Mbps and the cold bucket to 299 Mbps. These deterministic test rates exercise a byte-delivery model. Their DATA acknowledgement delays can exceed the exit RTT objective and must not be interpreted as measured application RTT.

## Diagnostic lifecycle

- The app clears traces on start, automatic replacement, failed startup and stop. A stopped app has no historical trace to export. The status panel identifies the five-minute limit. A picker opened in one generation cannot export its successor's data. The old persisted startup report is no longer loaded.
- The server clears a user’s traces and latest runtime snapshot at authenticated connection, replacement and retirement. A stale completion is ignored. The two supported user slots have separate files and share the old aggregate byte budget. A combined admin export is invalidated on a change in either session. The server can detect abrupt phone loss only after a delay. The server acts when the session is replaced or retired.
- Each slice is at most 50 seconds. Whole slices expire when their first event reaches 300 seconds. This keeps at most five minutes and usually about 250–300 seconds of active history. The byte limit can shorten it further. Both exporters filter individual timestamps, rejecting malformed, future and expired rows. Cleanup can run while no writes arrive. After an unclean process death the next startup clears residual files. A previously saved external ZIP remains user-owned.
- Cleanup excludes credential stores, retention proofs and provider folders. The native process test now snapshots evidence while connected, verifies SIGKILL recovery against the durable ledger, and checks that a normal close left no phone trace. The fixture copies its own logs before closing endpoints to keep that test reproducible.

## Reproduction

Run in a clean checkout of `b0f82f3935de785d56661790671a66c5b54dc7c4` using Go 1.27.1. Use distinct output paths for each run. The native and delayed runners build the Go worker and a local TLS IMAP provider from the checkout. All accounts, certificates and destinations are fixtures. The historical qualification and diagnostic workflows remain independent.

```sh
export GOWORK=off GOMEMLIMIT=768MiB PYTHONDONTWRITEBYTECODE=1
python3 scripts/stage2/qualify.py
for module in core mailstream native qualification
do
  (cd "src/$module" && go test -mod=readonly -count=1 -timeout=18m ./...) || exit 1
done
(cd src/core && go test -race -count=3 -shuffle=on -run Trace ./tunnel ./manager ./adminserver)
(cd src/mailstream && go test -race -count=3 -shuffle=on -run 'Home|Pacing|Delivery|Probe|Feedback|Interactive|PublicationTurn|Quantum' .)
dest=$(mktemp -d)
python3 src/qualification/replay_home.py "$dest/fixed" --revision itom-2-0-rc4
python3 src/qualification/replay_home.py "$dest/dynamic" --revision itom-2-0-rc4 --dynamic
python3 src/qualification/stage2_screen.py "$dest/direct" --expected-revision itom-2-0-rc4
python3 src/qualification/stage2_screen.py "$dest/paired" --expected-revision itom-2-0-rc4 --encrypted-exit
```

A failing screen returns nonzero and keeps the evidence. Run the two screen commands independently if the shell stops on failure. The [timer test](results/rc4-idle-test.go.txt) was additionally run ten times under the race detector against the exact package using a Go test overlay. It advances a virtual clock with real files. The writer is replaced at second 299. The original timer does not delete the replacement at second 300. After 300 seconds without a write the new trace file expires. It then verifies resumed recording and close. To repeat from a checkout containing this evidence, run the following in a fresh shell from the repository root.

```sh
proof=$(mktemp -d)
cp docs/stage2/results/rc4-idle-test.go.txt "$proof/idle_test.go"
python3 - "$proof" <<'PY'
import json, sys
from pathlib import Path
d = Path(sys.argv[1]).resolve()
v = Path.cwd() / 'src/core/tunnel/rc4_idle_test.go'
(d/'check.json').write_text(json.dumps({'Replace': {str(v): str(d/'idle_test.go')}}))
PY
(cd src/core && GOWORK=off go test -race -overlay="$proof/check.json" -count=10 -run '^TestRC4IdleTimerAndReplacement$' ./tunnel)
```

### Fidelity and uncertainty

Both runners use a 500 Mbps symmetric client link shared by all sockets, a 1 Gbps service-side model, real TUN packet processing, Go client and server, a fixture TLS endpoint, 15 configured accounts and eight parallel transfer streams. The encrypted case includes the deployed QUIC code on loopback. It omits the physical exit hop. Each starts with 24 idle application echoes, sends for 15 seconds per direction with download first, and ends with 24 post-load echoes. Receiver goodput includes elapsed setup and drain. The app echo and the adaptive and pinned mail-to-exit probes have different paths. They each keep their own clocks and sample counts.

- **Original screen** alternates client RTT between 15 and 30 ms, server RTT between 20 and 40 ms, with no added mailbox publication time. It includes two cycles of 100 kbps, 500 kbps, 2 Mbps and 5 Mbps traffic, respectively using 1, 4, 8 and 4 streams with application idle between bursts. Two direct and two paired jobs use the same gate.
- **RC3 sensitivity** uses the [field-derived command schedule](../../src/qualification/provider/home_trace.go) of 5–8 ms client and 2–3 ms server. A 64 ms mean service time varies from 42.67 to 85.33 ms over five phases before visibility. DATA adds 6 ms. Tagged completion adds 4 ms after visibility. It runs with the encrypted exit, first at eight and separately with real account scaling. There are no light cycles, so this workload alone can never qualify. The provider tree stayed at `78dcc8c6fa75f4ece8b2a5a18d94369b2695885e` across the delayed series.
- **Transport caveats** include the fixture's LITERAL- synchronization above 4096 bytes. Earlier Rambler diagnostics advertised LITERAL+. The fixture has no handset power management, real mailbox storage contention, remote exit propagation, unrelated provider traffic or captured packet-loss process. The two-second observations do not identify per-message service or its correlation across accounts. There is no injected 903 ms event. An observed latency trace is an output and injecting it as a delay would count some transport work twice.
- **Host sensitivity** was substantial. Two exploratory local baseline transfers limited to two Go processors yielded 32.4/38.8 and 25.5/31.1 Mbps. Their download application min / median / p95 / max were 120.6 / 238.8 / 552.5 / 842.0 and 141.7 / 443.5 / 849.6 / 901.9 ms. Upload was 147.1 / 284.3 / 522.2 / 544.4 and 135.7 / 317.2 / 659.8 / 759.5 ms. These development runs lack the clean CI source manifest. Comparisons in the decision table use only matched GitHub jobs.

### What the tag cannot tell us

Consider two serialized, independent publications with equiprobable phases. For mean pre-visibility service S and phase indices i and j from −2 to +2, the sum is S × (2 + (i + j) / 6). Enumerating all 25 combinations gives this sensitivity table. Mean total service to each tag is held at 68 ms. This calculation includes only the two waits. No provider measurements were made here.

| Mean before visibility / after visibility ms | Two visibility waits, min / median / p95 / max ms | Over 125 ms |
|---|---:|---:|
| 32 / 36 | 42.7 / 64.0 / 80.0 / 85.3 | 0 / 25 |
| 48 / 20 | 64.0 / 96.0 / 120.0 / 128.0 | 1 / 25 |
| 64 / 4 | 85.3 / 128.0 / 160.0 / 170.7 | 15 / 25 |

The last row alone exceeds both median targets under these simplifying assumptions. Same-account phase correlation and competing publications can change the distribution. A tagged response cannot establish a physical 128 ms floor on Rambler. Reducing the fixture's service time just to turn a gate green would conceal the uncertainty.

### Evidence checks

All four Go module suites passed locally. The full mailstream suite ran for 432.68 seconds. The Linux smoke covered CLI setup, pairing, UDP exit while the TCP port was occupied, a controlled internal connection and shutdown. The local trace, manager, admin and selected transport tests ran under the race detector. No live accounts were used.

The registers below retain 40 native trials and 27 delayed trials. Recalculation from raw observations checked counts, percentiles and maxima, including 800 application series and 4,320 path series in the native set. The delayed reports also checked receiver totals against verified bytes. Trial JSON includes the original workflow and evidence digest. A checkpoint with no parsable evidence is excluded from numeric comparisons. Verdicts use whole trials. Skipped opportunities are reported separately from failed probes.

## Field package

[Download the paired ZIP](https://github.com/Septonious/itom/actions/runs/49153861998/artifacts/16692572931) from the [integrated build](https://github.com/Septonious/itom/actions/runs/49153861998) while retained. A GitHub sign-in may be necessary. The source file, ZIP integrity, SHA-256 manifest, native library ABI and embedded engine marker were checked locally. A clean Linux rebuild matched the packaged binary byte for byte. The Android 15 emulator ran the packaged ARM64 app using translation, visited the settings screens and verified the engine and direct DNS defaults. It did not measure radio performance or establish a real VPN. This package is suitable for diagnostics only.

| File | SHA-256 |
|---|---|
| ZIP | `bfb17965c345014b98b7ad3979e71093178d78ad22b8cf533c26610885669ddc` |
| itom-2.0-rc4-arm64.apk | `4a51bfee1f90aded4ed070c104d5434272d53118255c78d7a11a7692aa9de6e3` |
| itom-2.0-rc4-linux-amd64.bin | `3cb3ea30d5256dfc9e448e59100850918bc69b7fc33dc1cae1d0e39ca26d44fc` |

**Save both diagnostics before disconnecting.** The app and server erase their own trace histories at a session boundary. Personal ZIP files already exported remain under the user's control. Use matching RC4 binaries on the primary and paired exit. Treat profile invitations as secrets.

Keep a rollback copy of the previous binaries and private state. This upgrade interrupts active sessions. Stop RC3 on Android. Extract the verified ZIP in a private directory. On Ubuntu amd64, run the following in that directory.

```sh
sha256sum -c SHA256SUMS
cat SOURCE.txt
chmod 0755 ./itom-2.0-rc4-linux-amd64.bin
./itom-2.0-rc4-linux-amd64.bin version
```

On an **existing paired exit host** only, install and restart the UDP exit. This preserves the existing pairing. No port change is needed.

```sh
sudo ./itom-2.0-rc4-linux-amd64.bin install-exit
sudo systemctl restart itom-exit.service
sudo systemctl is-active itom-exit.service
```

On the **primary** only, install and open the manager. The installer restarts a previously active service. Keep the existing mailboxes and exit settings. For a fresh host use the [RC2 setup procedure](rc2.md#primary-server) with this binary and the new export choice.

```sh
sudo ./itom-2.0-rc4-linux-amd64.bin install
sudo /usr/local/bin/itom
```

1. On the primary, check the service and exit status. Choose **5 → client → 1** or press Enter at the last prompt for a one-tap link. Option **2** generates a separately keyed E2 invitation.
2. Install the ARM64 APK. It uses `org.itom.client.rc4`, version code 20024, and separate app storage. Review the VPN permission, selected apps, routing and Android lockdown settings. Import the private E3 link directly. Old separate-key links still require their original key.
3. For a controlled comparison, keep the same device, radio location, exit, account set and test endpoint. Compare first connection, light browsing, the download and upload phases, then recovery. Save phone diagnostics while connected and use primary manager item 13 for the corresponding trace. Do not send profile links or pairing JSON.

## Delayed publication replay register

Trial 1 and 2 have an eight-account ceiling. Trial 3 uses the production grant controller. Peak is the highest sampled server allocation. The initial workflow recorded only the starting grant. Dashes indicate missing peak evidence. MIME is mean encoded KiB per DATA publication. All rates are verified decimal Mbps in download / upload order. Each JSON includes the exact revision and raw synthetic observations.

| Trial | Run | Mode · peak | Full phase | Seconds 5–15 | MIME | CONTROL publications |
|---|---|---|---:|---:|---:|---:|
| [c5af8909-1](results/rc3-home/c5af8909-1.json) | [#49149745681](https://github.com/Septonious/itom/actions/runs/49149745681) | fixed · — | 115.0 / 127.7 | 126.9 / 143.3 | 183.8 / 198.4 | 5754 |
| [c5af8909-2](results/rc3-home/c5af8909-2.json) | [#49149745681](https://github.com/Septonious/itom/actions/runs/49149745681) | fixed · — | 103.9 / 98.5 | 104.4 / 99.1 | 174.5 / 161.6 | 5569 |
| [c5af8909-3](results/rc3-home/c5af8909-3.json) | [#49149745681](https://github.com/Septonious/itom/actions/runs/49149745681) | dynamic · — | 136.0 / 126.3 | 145.1 / 124.4 | 175.9 / 168.2 | 6134 |
| [a19b941f-1](results/rc3-home/a19b941f-1.json) | [#49150179498](https://github.com/Septonious/itom/actions/runs/49150179498) | fixed · 8 | 127.1 / 123.4 | 141.3 / 134.1 | 207.0 / 203.5 | 4934 |
| [a19b941f-2](results/rc3-home/a19b941f-2.json) | [#49150179498](https://github.com/Septonious/itom/actions/runs/49150179498) | fixed · 8 | 140.3 / 134.3 | 156.0 / 138.9 | 217.0 / 210.8 | 4934 |
| [a19b941f-3](results/rc3-home/a19b941f-3.json) | [#49150179498](https://github.com/Septonious/itom/actions/runs/49150179498) | dynamic · 12 | 176.5 / 173.3 | 196.1 / 196.2 | 223.4 / 224.9 | 5229 |
| [cd36b965-1](results/rc3-home/cd36b965-1.json) | [#49150660473](https://github.com/Septonious/itom/actions/runs/49150660473) | fixed · 8 | 131.2 / 136.8 | 143.9 / 142.6 | 215.2 / 216.6 | 4974 |
| [cd36b965-2](results/rc3-home/cd36b965-2.json) | [#49150660473](https://github.com/Septonious/itom/actions/runs/49150660473) | fixed · 8 | 129.8 / 121.7 | 135.8 / 135.2 | 201.0 / 209.6 | 4890 |
| [cd36b965-3](results/rc3-home/cd36b965-3.json) | [#49150660473](https://github.com/Septonious/itom/actions/runs/49150660473) | dynamic · 12 | 177.5 / 145.4 | 210.0 / 147.0 | 234.0 / 200.7 | 5066 |
| [bb7a843c-1](results/rc3-home/bb7a843c-1.json) | [#49151073081](https://github.com/Septonious/itom/actions/runs/49151073081) | fixed · 8 | 187.0 / 171.2 | 200.7 / 184.5 | 297.9 / 299.0 | 5012 |
| [bb7a843c-2](results/rc3-home/bb7a843c-2.json) | [#49151073081](https://github.com/Septonious/itom/actions/runs/49151073081) | fixed · 8 | 185.7 / 178.2 | 203.5 / 201.4 | 296.9 / 304.3 | 4962 |
| [bb7a843c-3](results/rc3-home/bb7a843c-3.json) | [#49151073081](https://github.com/Septonious/itom/actions/runs/49151073081) | dynamic · 15 | 208.7 / 203.4 | 234.0 / 234.3 | 300.0 / 304.2 | 5227 |
| [dfe1e38e-1](results/rc3-home/dfe1e38e-1.json) | [#49151259878](https://github.com/Septonious/itom/actions/runs/49151259878) | fixed · 8 | 176.4 / 168.8 | 197.0 / 194.0 | 294.6 / 306.9 | 4939 |
| [dfe1e38e-2](results/rc3-home/dfe1e38e-2.json) | [#49151259878](https://github.com/Septonious/itom/actions/runs/49151259878) | fixed · 8 | 176.2 / 170.0 | 201.9 / 200.5 | 301.3 / 307.3 | 4975 |
| [dfe1e38e-3](results/rc3-home/dfe1e38e-3.json) | [#49151259878](https://github.com/Septonious/itom/actions/runs/49151259878) | dynamic · 12 | 205.6 / 186.7 | 241.7 / 222.0 | 306.3 / 310.6 | 5042 |
| [228ca58a-1](results/rc3-home/228ca58a-1.json) | [#49151807204](https://github.com/Septonious/itom/actions/runs/49151807204) | fixed · 8 | 182.4 / 184.8 | 201.9 / 202.2 | 301.2 / 304.4 | 4856 |
| [228ca58a-2](results/rc3-home/228ca58a-2.json) | [#49151807204](https://github.com/Septonious/itom/actions/runs/49151807204) | fixed · 8 | 168.1 / 164.1 | 181.8 / 183.6 | 301.5 / 304.7 | 4728 |
| [228ca58a-3](results/rc3-home/228ca58a-3.json) | [#49151807204](https://github.com/Septonious/itom/actions/runs/49151807204) | dynamic · 15 | 220.9 / 194.8 | 255.7 / 226.4 | 306.4 / 307.2 | 5078 |
| [aa3427e3-1](results/rc3-home/aa3427e3-1.json) | [#49152758977](https://github.com/Septonious/itom/actions/runs/49152758977) | fixed · 8 | 168.7 / 155.7 | 199.0 / 173.4 | 300.0 / 301.0 | 4933 |
| [aa3427e3-2](results/rc3-home/aa3427e3-2.json) | [#49152758977](https://github.com/Septonious/itom/actions/runs/49152758977) | fixed · 8 | 186.1 / 168.4 | 204.7 / 190.4 | 299.4 / 304.8 | 5007 |
| [aa3427e3-3](results/rc3-home/aa3427e3-3.json) | [#49152758977](https://github.com/Septonious/itom/actions/runs/49152758977) | dynamic · 12 | 199.4 / 206.0 | 238.6 / 233.9 | 306.7 / 311.0 | 5004 |
| [93febce3-1](results/rc3-home/93febce3-1.json) | [#49153266263](https://github.com/Septonious/itom/actions/runs/49153266263) | fixed · 8 | 188.4 / 171.1 | 205.9 / 190.0 | 299.3 / 305.7 | 4957 |
| [93febce3-2](results/rc3-home/93febce3-2.json) | [#49153266263](https://github.com/Septonious/itom/actions/runs/49153266263) | fixed · 8 | 190.0 / 160.9 | 205.2 / 193.5 | 300.4 / 306.6 | 4860 |
| [93febce3-3](results/rc3-home/93febce3-3.json) | [#49153266263](https://github.com/Septonious/itom/actions/runs/49153266263) | dynamic · 14 | 187.3 / 211.4 | 202.2 / 246.9 | 304.3 / 304.4 | 5290 |
| [b0f82f39-1](results/rc3-home/b0f82f39-1.json) | [#49153861962](https://github.com/Septonious/itom/actions/runs/49153861962) | fixed · 8 | 186.6 / 175.0 | 201.7 / 199.9 | 297.1 / 303.4 | 4950 |
| [b0f82f39-2](results/rc3-home/b0f82f39-2.json) | [#49153861962](https://github.com/Septonious/itom/actions/runs/49153861962) | fixed · 8 | 173.5 / 180.1 | 186.3 / 201.0 | 297.7 / 304.2 | 4986 |
| [b0f82f39-3](results/rc3-home/b0f82f39-3.json) | [#49153861962](https://github.com/Septonious/itom/actions/runs/49153861962) | dynamic · 14 | 158.8 / 207.7 | 174.1 / 238.9 | 301.7 / 306.4 | 5120 |

### All replay RTT samples by phase

Each cell gives attempts followed by min / median / p95 / p99 / max in ms for successful observations. All paths include pinned accounts. Short runs include many scheduled opportunities where the sender was busy, so the skip columns matter.

| Trial | Phase | Application | Adaptive path |
|---|---|---:|---:|
| c5af8909-1 | idle | 24 · 114.5 / 142.3 / 164.9 / 167.4 / 167.4 | 38 · 116.6 / 158.2 / 199.6 / 200.0 / 200.0 |
| c5af8909-1 | download | 72 · 116.3 / 158.0 / 226.2 / 242.3 / 242.3 | 72 · 122.7 / 164.8 / 252.1 / 309.6 / 309.6 |
| c5af8909-1 | upload | 65 · 115.5 / 151.0 / 184.9 / 226.8 / 226.8 | 66 · 118.6 / 174.7 / 241.9 / 276.2 / 276.2 |
| c5af8909-1 | post_load | 24 · 121.6 / 151.7 / 172.0 / 178.9 / 178.9 | 39 · 125.1 / 158.8 / 192.6 / 202.0 / 202.0 |
| c5af8909-2 | idle | 24 · 115.5 / 148.0 / 165.5 / 184.9 / 184.9 | 38 · 124.2 / 162.8 / 203.5 / 207.6 / 207.6 |
| c5af8909-2 | download | 70 · 116.5 / 152.5 / 208.9 / 251.5 / 251.5 | 70 · 112.9 / 160.5 / 212.6 / 326.4 / 326.4 |
| c5af8909-2 | upload | 65 · 116.4 / 148.2 / 226.7 / 276.8 / 276.8 | 66 · 118.3 / 172.3 / 253.7 / 393.5 / 393.5 |
| c5af8909-2 | post_load | 24 · 112.4 / 140.3 / 163.8 / 168.3 / 168.3 | 38 · 126.6 / 166.6 / 202.8 / 203.7 / 203.7 |
| c5af8909-3 | idle | 24 · 116.8 / 143.2 / 184.7 / 186.0 / 186.0 | 38 · 119.9 / 168.8 / 190.3 / 190.8 / 190.8 |
| c5af8909-3 | download | 66 · 118.9 / 151.5 / 187.5 / 260.9 / 260.9 | 62 · 117.5 / 166.6 / 198.5 / 203.3 / 203.3 |
| c5af8909-3 | upload | 65 · 115.3 / 154.3 / 191.6 / 231.1 / 231.1 | 65 · 123.0 / 173.5 / 208.4 / 255.8 / 255.8 |
| c5af8909-3 | post_load | 24 · 116.2 / 150.4 / 171.3 / 187.5 / 187.5 | 39 · 127.2 / 171.3 / 197.4 / 204.1 / 204.1 |
| a19b941f-1 | idle | 24 · 113.4 / 148.2 / 159.9 / 162.3 / 162.3 | 36 · 118.3 / 158.9 / 199.5 / 205.8 / 205.8 |
| a19b941f-1 | download | 69 · 117.7 / 151.5 / 183.0 / 271.6 / 271.6 | 69 · 115.5 / 161.8 / 210.4 / 257.4 / 257.4 |
| a19b941f-1 | upload | 65 · 111.7 / 145.4 / 184.6 / 212.1 / 212.1 | 65 · 118.3 / 166.3 / 212.0 / 468.6 / 468.6 |
| a19b941f-1 | post_load | 24 · 121.1 / 150.0 / 178.7 / 190.3 / 190.3 | 38 · 131.4 / 174.1 / 199.4 / 208.2 / 208.2 |
| a19b941f-2 | idle | 24 · 120.6 / 143.5 / 171.7 / 173.1 / 173.1 | 38 · 112.6 / 174.5 / 196.0 / 196.7 / 196.7 |
| a19b941f-2 | download | 69 · 115.2 / 146.1 / 187.3 / 254.6 / 254.6 | 69 · 126.7 / 167.6 / 232.1 / 262.3 / 262.3 |
| a19b941f-2 | upload | 65 · 114.0 / 150.1 / 180.1 / 190.5 / 190.5 | 66 · 116.5 / 160.9 / 199.1 / 271.3 / 271.3 |
| a19b941f-2 | post_load | 24 · 117.5 / 146.5 / 177.0 / 180.1 / 180.1 | 39 · 123.0 / 159.4 / 196.3 / 196.5 / 196.5 |
| a19b941f-3 | idle | 24 · 109.5 / 145.5 / 181.5 / 183.7 / 183.7 | 38 · 113.5 / 168.3 / 205.4 / 207.4 / 207.4 |
| a19b941f-3 | download | 67 · 118.0 / 152.2 / 188.1 / 279.4 / 279.4 | 64 · 120.6 / 165.4 / 204.3 / 219.0 / 219.0 |
| a19b941f-3 | upload | 64 · 116.5 / 150.0 / 187.0 / 194.7 / 194.7 | 64 · 127.0 / 163.9 / 189.5 / 215.4 / 215.4 |
| a19b941f-3 | post_load | 24 · 116.1 / 140.4 / 178.2 / 186.5 / 186.5 | 39 · 118.6 / 166.4 / 204.6 / 206.1 / 206.1 |
| cd36b965-1 | idle | 24 · 113.4 / 142.1 / 175.8 / 192.2 / 192.2 | 36 · 133.2 / 166.8 / 196.2 / 203.4 / 203.4 |
| cd36b965-1 | download | 68 · 116.6 / 150.9 / 203.3 / 437.8 / 437.8 | 68 · 119.1 / 171.0 / 223.3 / 387.4 / 387.4 |
| cd36b965-1 | upload | 65 · 113.2 / 147.9 / 179.4 / 215.6 / 215.6 | 65 · 122.9 / 167.5 / 220.9 / 233.2 / 233.2 |
| cd36b965-1 | post_load | 24 · 112.2 / 147.0 / 169.4 / 182.7 / 182.7 | 38 · 130.6 / 167.4 / 205.5 / 210.3 / 210.3 |
| cd36b965-2 | idle | 24 · 118.8 / 138.0 / 166.6 / 181.2 / 181.2 | 38 · 127.1 / 171.4 / 201.3 / 202.5 / 202.5 |
| cd36b965-2 | download | 69 · 115.0 / 146.4 / 192.6 / 231.0 / 231.0 | 67 · 114.4 / 161.0 / 193.7 / 235.1 / 235.1 |
| cd36b965-2 | upload | 65 · 117.4 / 146.9 / 178.8 / 208.1 / 208.1 | 63 · 117.5 / 163.7 / 201.8 / 305.6 / 305.6 |
| cd36b965-2 | post_load | 24 · 115.8 / 144.2 / 171.6 / 185.0 / 185.0 | 39 · 130.2 / 165.0 / 190.6 / 201.3 / 201.3 |
| cd36b965-3 | idle | 24 · 113.6 / 141.6 / 170.2 / 193.0 / 193.0 | 36 · 111.7 / 159.1 / 200.5 / 204.9 / 204.9 |
| cd36b965-3 | download | 67 · 117.0 / 153.2 / 188.5 / 300.8 / 300.8 | 65 · 113.7 / 169.9 / 205.8 / 218.8 / 218.8 |
| cd36b965-3 | upload | 64 · 115.9 / 149.9 / 181.3 / 202.6 / 202.6 | 63 · 116.6 / 166.9 / 199.6 / 202.2 / 202.2 |
| cd36b965-3 | post_load | 24 · 109.2 / 153.0 / 167.9 / 189.8 / 189.8 | 39 · 124.6 / 170.4 / 203.3 / 203.4 / 203.4 |
| bb7a843c-1 | idle | 24 · 118.2 / 150.7 / 174.2 / 182.9 / 182.9 | 37 · 123.8 / 167.7 / 200.6 / 206.2 / 206.2 |
| bb7a843c-1 | download | 66 · 117.8 / 154.1 / 188.6 / 193.6 / 193.6 | 67 · 121.9 / 170.8 / 209.6 / 263.3 / 263.3 |
| bb7a843c-1 | upload | 64 · 113.5 / 154.2 / 188.2 / 223.1 / 223.1 | 63 · 136.1 / 173.0 / 210.0 / 330.8 / 330.8 |
| bb7a843c-1 | post_load | 24 · 112.1 / 159.9 / 184.2 / 190.2 / 190.2 | 36 · 114.9 / 167.8 / 193.4 / 196.3 / 196.3 |
| bb7a843c-2 | idle | 24 · 110.3 / 146.5 / 169.1 / 175.7 / 175.7 | 38 · 122.2 / 166.1 / 195.5 / 206.6 / 206.6 |
| bb7a843c-2 | download | 67 · 112.5 / 147.5 / 188.3 / 195.1 / 195.1 | 67 · 127.4 / 168.5 / 193.4 / 286.9 / 286.9 |
| bb7a843c-2 | upload | 64 · 112.6 / 150.5 / 179.7 / 201.2 / 201.2 | 65 · 122.2 / 166.6 / 203.5 / 262.4 / 262.4 |
| bb7a843c-2 | post_load | 24 · 111.1 / 157.9 / 177.6 / 182.1 / 182.1 | 38 · 118.4 / 169.2 / 192.3 / 193.4 / 193.4 |
| bb7a843c-3 | idle | 24 · 118.6 / 148.4 / 168.7 / 181.1 / 181.1 | 37 · 117.0 / 171.2 / 197.4 / 199.6 / 199.6 |
| bb7a843c-3 | download | 66 · 115.0 / 153.1 / 191.6 / 399.1 / 399.1 | 62 · 125.0 / 162.4 / 203.4 / 264.7 / 264.7 |
| bb7a843c-3 | upload | 63 · 123.8 / 162.8 / 205.3 / 218.2 / 218.2 | 57 · 131.4 / 177.2 / 218.5 / 252.0 / 252.0 |
| bb7a843c-3 | post_load | 24 · 128.0 / 160.0 / 183.4 / 187.2 / 187.2 | 39 · 137.5 / 176.0 / 199.7 / 204.1 / 204.1 |
| dfe1e38e-1 | idle | 24 · 123.4 / 146.9 / 173.4 / 180.2 / 180.2 | 39 · 123.2 / 166.7 / 190.9 / 199.1 / 199.1 |
| dfe1e38e-1 | download | 66 · 119.1 / 140.0 / 179.0 / 189.5 / 189.5 | 67 · 118.7 / 166.1 / 217.5 / 264.4 / 264.4 |
| dfe1e38e-1 | upload | 64 · 114.4 / 153.1 / 189.2 / 314.5 / 314.5 | 64 · 124.5 / 167.3 / 216.3 / 388.2 / 388.2 |
| dfe1e38e-1 | post_load | 24 · 111.3 / 146.1 / 169.8 / 177.9 / 177.9 | 39 · 117.7 / 164.3 / 190.4 / 194.0 / 194.0 |
| dfe1e38e-2 | idle | 24 · 114.3 / 147.1 / 174.5 / 197.2 / 197.2 | 38 · 118.3 / 161.5 / 201.1 / 205.3 / 205.3 |
| dfe1e38e-2 | download | 67 · 111.4 / 147.1 / 178.3 / 207.2 / 207.2 | 67 · 119.4 / 160.3 / 203.4 / 260.3 / 260.3 |
| dfe1e38e-2 | upload | 64 · 117.4 / 150.8 / 203.3 / 236.5 / 236.5 | 63 · 117.1 / 167.2 / 208.5 / 228.9 / 228.9 |
| dfe1e38e-2 | post_load | 24 · 123.6 / 142.6 / 178.4 / 200.7 / 200.7 | 39 · 112.4 / 165.4 / 196.3 / 201.3 / 201.3 |
| dfe1e38e-3 | idle | 24 · 110.8 / 142.3 / 172.8 / 189.2 / 189.2 | 38 · 121.0 / 166.1 / 201.9 / 205.3 / 205.3 |
| dfe1e38e-3 | download | 65 · 121.9 / 151.9 / 179.4 / 213.9 / 213.9 | 62 · 118.7 / 174.6 / 205.4 / 243.7 / 243.7 |
| dfe1e38e-3 | upload | 63 · 115.3 / 147.1 / 184.7 / 198.3 / 198.3 | 63 · 123.1 / 169.1 / 208.1 / 237.2 / 237.2 |
| dfe1e38e-3 | post_load | 24 · 124.7 / 145.8 / 167.5 / 178.7 / 178.7 | 39 · 131.5 / 165.6 / 191.9 / 194.7 / 194.7 |
| 228ca58a-1 | idle | 24 · 123.5 / 144.5 / 160.7 / 167.9 / 167.9 | 38 · 127.2 / 166.6 / 194.1 / 196.5 / 196.5 |
| 228ca58a-1 | download | 67 · 117.6 / 149.1 / 199.9 / 240.4 / 240.4 | 67 · 115.4 / 168.8 / 201.8 / 236.1 / 236.1 |
| 228ca58a-1 | upload | 64 · 115.8 / 150.0 / 185.4 / 198.2 / 198.2 | 65 · 113.7 / 167.9 / 204.6 / 211.3 / 211.3 |
| 228ca58a-1 | post_load | 24 · 123.6 / 142.8 / 161.7 / 168.9 / 168.9 | 39 · 115.0 / 164.4 / 196.6 / 230.5 / 230.5 |
| 228ca58a-2 | idle | 24 · 113.8 / 140.8 / 172.4 / 186.9 / 186.9 | 38 · 122.8 / 166.3 / 200.3 / 205.5 / 205.5 |
| 228ca58a-2 | download | 66 · 114.1 / 147.3 / 189.4 / 310.8 / 310.8 | 66 · 110.2 / 165.4 / 202.4 / 265.3 / 265.3 |
| 228ca58a-2 | upload | 64 · 118.7 / 151.6 / 177.4 / 190.4 / 190.4 | 64 · 121.1 / 157.2 / 203.4 / 233.5 / 233.5 |
| 228ca58a-2 | post_load | 24 · 112.5 / 147.9 / 174.5 / 180.8 / 180.8 | 39 · 119.7 / 165.4 / 195.6 / 200.3 / 200.3 |
| 228ca58a-3 | idle | 24 · 115.4 / 140.9 / 170.5 / 173.5 / 173.5 | 37 · 126.1 / 166.9 / 195.7 / 197.7 / 197.7 |
| 228ca58a-3 | download | 65 · 118.9 / 154.2 / 185.7 / 191.2 / 191.2 | 62 · 129.3 / 171.7 / 206.9 / 245.7 / 245.7 |
| 228ca58a-3 | upload | 64 · 114.2 / 157.1 / 198.2 / 222.0 / 222.0 | 63 · 124.3 / 178.3 / 216.5 / 309.8 / 309.8 |
| 228ca58a-3 | post_load | 24 · 114.3 / 141.1 / 163.9 / 175.2 / 175.2 | 39 · 115.9 / 168.1 / 202.1 / 205.0 / 205.0 |
| aa3427e3-1 | idle | 24 · 120.3 / 136.4 / 176.5 / 176.6 / 176.6 | 38 · 116.8 / 162.4 / 198.3 / 202.9 / 202.9 |
| aa3427e3-1 | download | 67 · 116.0 / 147.9 / 202.9 / 270.3 / 270.3 | 68 · 113.6 / 169.3 / 238.9 / 262.4 / 262.4 |
| aa3427e3-1 | upload | 64 · 116.6 / 149.7 / 177.9 / 183.2 / 183.2 | 63 · 119.8 / 167.4 / 203.5 / 279.8 / 279.8 |
| aa3427e3-1 | post_load | 24 · 109.7 / 148.4 / 181.1 / 182.6 / 182.6 | 40 · 127.5 / 165.9 / 185.8 / 195.9 / 195.9 |
| aa3427e3-2 | idle | 24 · 122.4 / 145.8 / 190.2 / 200.5 / 200.5 | 39 · 114.0 / 161.9 / 186.9 / 193.1 / 193.1 |
| aa3427e3-2 | download | 67 · 116.7 / 153.3 / 181.5 / 199.4 / 199.4 | 66 · 114.9 / 174.1 / 213.8 / 257.5 / 257.5 |
| aa3427e3-2 | upload | 65 · 112.0 / 154.0 / 197.5 / 212.4 / 212.4 | 63 · 133.5 / 167.1 / 208.3 / 293.5 / 293.5 |
| aa3427e3-2 | post_load | 24 · 125.6 / 151.5 / 167.7 / 170.6 / 170.6 | 39 · 119.3 / 162.5 / 194.5 / 202.6 / 202.6 |
| aa3427e3-3 | idle | 24 · 112.3 / 145.1 / 159.2 / 172.8 / 172.8 | 37 · 112.7 / 165.1 / 202.5 / 204.2 / 204.2 |
| aa3427e3-3 | download | 65 · 111.9 / 151.4 / 181.6 / 215.4 / 215.4 | 62 · 115.4 / 158.2 / 196.6 / 249.8 / 249.8 |
| aa3427e3-3 | upload | 63 · 119.7 / 151.1 / 184.8 / 199.7 / 199.7 | 62 · 122.2 / 171.4 / 207.9 / 221.9 / 221.9 |
| aa3427e3-3 | post_load | 24 · 120.5 / 149.2 / 173.8 / 177.3 / 177.3 | 38 · 125.6 / 163.5 / 194.5 / 196.9 / 196.9 |
| 93febce3-1 | idle | 24 · 124.4 / 147.4 / 174.8 / 187.2 / 187.2 | 37 · 122.6 / 168.1 / 192.4 / 192.6 / 192.6 |
| 93febce3-1 | download | 66 · 115.1 / 149.1 / 185.5 / 229.7 / 229.7 | 66 · 122.3 / 172.2 / 225.4 / 278.5 / 278.5 |
| 93febce3-1 | upload | 65 · 117.2 / 152.5 / 185.1 / 243.4 / 243.4 | 65 · 126.6 / 162.9 / 214.0 / 248.5 / 248.5 |
| 93febce3-1 | post_load | 24 · 110.6 / 153.5 / 178.3 / 188.0 / 188.0 | 39 · 113.2 / 164.2 / 190.2 / 196.5 / 196.5 |
| 93febce3-2 | idle | 24 · 123.5 / 154.1 / 178.0 / 201.8 / 201.8 | 40 · 114.6 / 164.1 / 190.4 / 206.7 / 206.7 |
| 93febce3-2 | download | 66 · 116.6 / 149.1 / 182.5 / 207.0 / 207.0 | 67 · 136.9 / 168.1 / 207.9 / 268.5 / 268.5 |
| 93febce3-2 | upload | 64 · 110.8 / 155.8 / 222.5 / 236.3 / 236.3 | 63 · 129.3 / 165.9 / 220.3 / 263.2 / 263.2 |
| 93febce3-2 | post_load | 24 · 117.4 / 144.4 / 174.2 / 176.8 / 176.8 | 39 · 124.1 / 162.5 / 201.3 / 202.1 / 202.1 |
| 93febce3-3 | idle | 24 · 114.1 / 144.2 / 176.9 / 181.1 / 181.1 | 36 · 120.9 / 164.8 / 200.8 / 201.2 / 201.2 |
| 93febce3-3 | download | 67 · 109.7 / 153.8 / 196.0 / 359.1 / 359.1 | 63 · 120.6 / 169.1 / 221.8 / 346.9 / 346.9 |
| 93febce3-3 | upload | 63 · 122.2 / 159.4 / 194.6 / 252.7 / 252.7 | 58 · 113.3 / 176.0 / 223.8 / 239.7 / 239.7 |
| 93febce3-3 | post_load | 24 · 111.2 / 145.7 / 168.3 / 170.7 / 170.7 | 38 · 111.7 / 167.6 / 200.5 / 202.1 / 202.1 |
| b0f82f39-1 | idle | 24 · 112.7 / 139.6 / 170.9 / 186.1 / 186.1 | 37 · 122.0 / 168.2 / 201.2 / 245.6 / 245.6 |
| b0f82f39-1 | download | 66 · 111.8 / 151.8 / 195.4 / 318.4 / 318.4 | 67 · 119.3 / 163.6 / 233.2 / 273.1 / 273.1 |
| b0f82f39-1 | upload | 64 · 115.5 / 150.1 / 177.6 / 231.6 / 231.6 | 64 · 132.1 / 168.7 / 204.0 / 267.8 / 267.8 |
| b0f82f39-1 | post_load | 24 · 124.5 / 154.1 / 179.5 / 184.4 / 184.4 | 38 · 110.4 / 160.4 / 185.3 / 198.1 / 198.1 |
| b0f82f39-2 | idle | 24 · 120.7 / 148.8 / 175.1 / 177.4 / 177.4 | 38 · 119.9 / 165.3 / 202.5 / 207.1 / 207.1 |
| b0f82f39-2 | download | 67 · 114.4 / 151.3 / 191.6 / 332.8 / 332.8 | 68 · 121.3 / 170.5 / 237.4 / 261.9 / 261.9 |
| b0f82f39-2 | upload | 64 · 114.0 / 152.9 / 184.7 / 194.9 / 194.9 | 65 · 118.1 / 168.8 / 210.3 / 264.9 / 264.9 |
| b0f82f39-2 | post_load | 24 · 116.7 / 151.7 / 171.0 / 181.8 / 181.8 | 39 · 121.8 / 167.2 / 194.6 / 202.5 / 202.5 |
| b0f82f39-3 | idle | 24 · 112.1 / 146.1 / 170.5 / 171.8 / 171.8 | 38 · 123.2 / 165.7 / 195.3 / 200.4 / 200.4 |
| b0f82f39-3 | download | 66 · 117.3 / 153.3 / 196.1 / 279.7 / 279.7 | 63 · 121.8 / 171.5 / 245.2 / 298.6 / 298.6 |
| b0f82f39-3 | upload | 63 · 115.8 / 157.2 / 189.2 / 203.8 / 203.8 | 57 · 122.5 / 177.9 / 220.1 / 292.4 / 292.4 |
| b0f82f39-3 | post_load | 24 · 123.9 / 149.2 / 185.5 / 198.8 / 198.8 | 40 · 114.7 / 168.1 / 194.4 / 199.4 / 199.4 |

| Trial | Replies / attempts | Skipped adaptive / pinned | Capture drops | >200 ms | All paths |
|---|---:|---:|---:|---:|---:|
| c5af8909-1 | 436 / 436 | 1 / 210 | 0 | 81 | 109.3 / 166.6 / 245.0 / 276.8 / 309.6 |
| c5af8909-2 | 440 / 440 | 1 / 199 | 0 | 81 | 111.9 / 166.0 / 240.4 / 281.0 / 393.5 |
| c5af8909-3 | 464 / 464 | 6 / 173 | 0 | 74 | 112.0 / 170.4 / 241.3 / 275.3 / 298.9 |
| a19b941f-1 | 487 / 487 | 5 / 135 | 0 | 72 | 111.6 / 167.7 / 240.7 / 283.6 / 468.6 |
| a19b941f-2 | 418 / 418 | 2 / 223 | 0 | 69 | 112.6 / 166.3 / 239.8 / 262.4 / 303.7 |
| a19b941f-3 | 491 / 491 | 5 / 138 | 0 | 78 | 113.5 / 165.9 / 232.9 / 271.8 / 303.7 |
| cd36b965-1 | 486 / 486 | 4 / 136 | 0 | 103 | 109.5 / 170.7 / 250.3 / 288.1 / 387.4 |
| cd36b965-2 | 466 / 466 | 6 / 150 | 0 | 79 | 110.6 / 167.4 / 243.8 / 281.9 / 305.6 |
| cd36b965-3 | 462 / 462 | 8 / 159 | 0 | 54 | 111.4 / 166.8 / 219.8 / 265.3 / 281.1 |
| bb7a843c-1 | 442 / 442 | 7 / 169 | 0 | 67 | 109.6 / 169.6 / 238.6 / 279.2 / 330.8 |
| bb7a843c-2 | 455 / 455 | 3 / 167 | 0 | 62 | 112.9 / 166.6 / 228.8 / 262.4 / 296.9 |
| bb7a843c-3 | 554 / 554 | 14 / 144 | 0 | 90 | 110.8 / 171.2 / 248.9 / 278.7 / 306.4 |
| dfe1e38e-1 | 455 / 455 | 1 / 172 | 0 | 63 | 110.3 / 167.4 / 236.1 / 262.5 / 388.2 |
| dfe1e38e-2 | 453 / 453 | 3 / 168 | 0 | 61 | 112.4 / 163.0 / 233.9 / 260.3 / 280.7 |
| dfe1e38e-3 | 466 / 466 | 5 / 158 | 0 | 74 | 108.8 / 169.2 / 235.2 / 268.0 / 295.8 |
| 228ca58a-1 | 445 / 445 | 1 / 179 | 0 | 62 | 112.7 / 168.9 / 230.5 / 262.5 / 315.5 |
| 228ca58a-2 | 445 / 445 | 2 / 174 | 0 | 68 | 110.2 / 166.4 / 230.5 / 259.5 / 314.7 |
| 228ca58a-3 | 492 / 492 | 8 / 124 | 0 | 80 | 114.5 / 169.6 / 233.0 / 281.7 / 407.9 |
| aa3427e3-1 | 439 / 439 | 2 / 184 | 0 | 70 | 113.3 / 167.5 / 241.9 / 271.6 / 318.4 |
| aa3427e3-2 | 447 / 447 | 4 / 174 | 0 | 66 | 110.9 / 168.4 / 231.8 / 278.0 / 321.9 |
| aa3427e3-3 | 449 / 449 | 8 / 170 | 0 | 77 | 112.7 / 167.5 / 235.1 / 265.0 / 333.2 |
| 93febce3-1 | 490 / 490 | 5 / 131 | 0 | 69 | 112.3 / 166.9 / 238.5 / 264.4 / 290.4 |
| 93febce3-2 | 481 / 481 | 2 / 145 | 0 | 78 | 110.0 / 167.8 / 231.4 / 268.5 / 337.7 |
| 93febce3-3 | 549 / 549 | 14 / 134 | 0 | 101 | 111.7 / 169.6 / 247.9 / 291.6 / 554.7 |
| b0f82f39-1 | 457 / 457 | 3 / 160 | 0 | 74 | 110.4 / 168.3 / 235.7 / 267.8 / 273.1 |
| b0f82f39-2 | 473 / 473 | 1 / 156 | 0 | 87 | 112.3 / 169.8 / 246.4 / 279.1 / 300.2 |
| b0f82f39-3 | 551 / 551 | 12 / 122 | 0 | 101 | 108.8 / 168.0 / 236.6 / 292.4 / 373.3 |

## Native trial register

Each source link opens the complete screen record with the exact source SHA, executable hashes and both failure lists. The route links open the corresponding workflow. Trial numbers identify separate jobs. Rates are decimal Mbps in download / upload order. The 10 s window covers seconds 5–15. Ramp times are seconds to the end of four consecutive qualifying half-second buckets. A dash means no such interval. Zero misses means the short trial passed that policy.

| Source and trial | Route | Full phase | 10 s | Ramp 200 | Ramp 150 | Misses strict / latency |
|---|---|---:|---:|---:|---:|---:|
| [8f89040a-1](results/native-home/8f89040a-1.json) | [Direct](https://github.com/Septonious/itom/actions/runs/49145911390) | 223.283 / 229.459 | 245.8 / 253.0 | 5.5 / 5.0 | 3.5 / 3.5 | 1 / 1 |
| [8f89040a-2](results/native-home/8f89040a-2.json) | [Direct](https://github.com/Septonious/itom/actions/runs/49145911390) | 219.409 / 226.822 | 246.7 / 251.6 | 5.5 / 5.0 | 4.5 / 3.5 | 5 / 5 |
| [8f89040a-3](results/native-home/8f89040a-3.json) | [UDP exit](https://github.com/Septonious/itom/actions/runs/49145911390) | 220.522 / 222.752 | 238.4 / 243.2 | 5.5 / 6.5 | 3.0 / 3.5 | 2 / 2 |
| [8f89040a-4](results/native-home/8f89040a-4.json) | [UDP exit](https://github.com/Septonious/itom/actions/runs/49145911390) | 220.376 / 226.417 | 235.7 / 241.7 | 5.0 / 4.5 | 3.5 / 3.5 | 2 / 3 |
| [41b93788-1](results/native-home/41b93788-1.json) | [Direct](https://github.com/Septonious/itom/actions/runs/49149675676) | 219.553 / 204.337 | 234.9 / 228.6 | 5.0 / 9.5 | 3.0 / 4.0 | 6 / 11 |
| [41b93788-2](results/native-home/41b93788-2.json) | [Direct](https://github.com/Septonious/itom/actions/runs/49149675676) | 232.657 / 216.410 | 246.7 / 225.5 | 4.5 / 4.0 | 3.5 / 3.5 | 1 / 1 |
| [41b93788-3](results/native-home/41b93788-3.json) | [UDP exit](https://github.com/Septonious/itom/actions/runs/49149675676) | 224.541 / 233.071 | 248.7 / 252.2 | 5.0 / 4.0 | 4.0 / 3.5 | 1 / 2 |
| [41b93788-4](results/native-home/41b93788-4.json) | [UDP exit](https://github.com/Septonious/itom/actions/runs/49149675676) | 228.784 / 214.618 | 249.0 / 240.3 | 5.0 / 5.5 | 3.5 / 4.5 | 1 / 0 |
| [a19b941f-1](results/native-home/a19b941f-1.json) | [Direct](https://github.com/Septonious/itom/actions/runs/49150179637) | 213.505 / 231.946 | 249.2 / 253.2 | 5.5 / 4.5 | 4.5 / 4.0 | 2 / 3 |
| [a19b941f-2](results/native-home/a19b941f-2.json) | [Direct](https://github.com/Septonious/itom/actions/runs/49150179637) | 216.405 / 215.588 | 246.8 / 249.1 | 6.5 / 5.5 | 5.5 / 5.5 | 5 / 6 |
| [a19b941f-3](results/native-home/a19b941f-3.json) | [UDP exit](https://github.com/Septonious/itom/actions/runs/49150179637) | 220.613 / 225.898 | 240.6 / 247.6 | 5.5 / 4.5 | 3.5 / 3.5 | 2 / 2 |
| [a19b941f-4](results/native-home/a19b941f-4.json) | [UDP exit](https://github.com/Septonious/itom/actions/runs/49150179637) | 215.075 / 205.952 | 243.6 / 240.0 | 6.5 / 6.0 | 4.0 / 5.5 | 2 / 1 |
| [cd36b965-1](results/native-home/cd36b965-1.json) | [Direct](https://github.com/Septonious/itom/actions/runs/49150660500) | 230.279 / 224.470 | 242.8 / 249.5 | 5.5 / 4.5 | 3.5 / 4.0 | 2 / 3 |
| [cd36b965-2](results/native-home/cd36b965-2.json) | [Direct](https://github.com/Septonious/itom/actions/runs/49150660500) | 220.525 / 209.584 | 245.5 / 249.1 | 5.5 / 5.5 | 4.0 / 5.5 | 2 / 1 |
| [cd36b965-3](results/native-home/cd36b965-3.json) | [UDP exit](https://github.com/Septonious/itom/actions/runs/49150660500) | 206.609 / 230.618 | 246.0 / 250.1 | 6.5 / 4.5 | 5.5 / 3.5 | 2 / 4 |
| [cd36b965-4](results/native-home/cd36b965-4.json) | [UDP exit](https://github.com/Septonious/itom/actions/runs/49150660500) | 215.297 / 219.203 | 246.3 / 239.7 | 5.5 / 5.0 | 5.0 / 4.0 | 3 / 3 |
| [bb7a843c-1](results/native-home/bb7a843c-1.json) | [Direct](https://github.com/Septonious/itom/actions/runs/49151073157) | 195.967 / 214.969 | 205.7 / 239.2 | 12.5 / 5.0 | 4.0 / 3.5 | 4 / 5 |
| [bb7a843c-2](results/native-home/bb7a843c-2.json) | [Direct](https://github.com/Septonious/itom/actions/runs/49151073157) | 220.348 / 229.652 | 250.9 / 253.4 | 6.5 / 5.0 | 4.5 / 3.5 | 3 / 2 |
| [bb7a843c-3](results/native-home/bb7a843c-3.json) | [UDP exit](https://github.com/Septonious/itom/actions/runs/49151073157) | 217.957 / 230.580 | 251.6 / 254.3 | 6.5 / 5.0 | 5.0 / 4.0 | 4 / 5 |
| [bb7a843c-4](results/native-home/bb7a843c-4.json) | [UDP exit](https://github.com/Septonious/itom/actions/runs/49151073157) | 222.110 / 209.466 | 251.3 / 253.1 | 6.0 / 6.5 | 4.5 / 5.5 | 2 / 4 |
| [dfe1e38e-1](results/native-home/dfe1e38e-1.json) | [Direct](https://github.com/Septonious/itom/actions/runs/49151259885) | 225.109 / 223.699 | 250.7 / 249.9 | 4.5 / 5.0 | 4.5 / 3.5 | 2 / 4 |
| [dfe1e38e-2](results/native-home/dfe1e38e-2.json) | [Direct](https://github.com/Septonious/itom/actions/runs/49151259885) | 218.388 / 216.681 | 251.7 / 240.3 | 6.0 / 5.5 | 4.5 / 4.0 | 4 / 2 |
| [dfe1e38e-3](results/native-home/dfe1e38e-3.json) | [UDP exit](https://github.com/Septonious/itom/actions/runs/49151259885) | 232.676 / 212.069 | 253.2 / 254.4 | 4.5 / 6.0 | 3.0 / 5.5 | 3 / 3 |
| [dfe1e38e-4](results/native-home/dfe1e38e-4.json) | [UDP exit](https://github.com/Septonious/itom/actions/runs/49151259885) | 216.067 / 221.949 | 237.9 / 242.1 | 5.0 / 5.0 | 4.5 / 4.0 | 6 / 10 |
| [228ca58a-1](results/native-home/228ca58a-1.json) | [Direct](https://github.com/Septonious/itom/actions/runs/49151807203) | 228.507 / 234.081 | 246.9 / 251.5 | 4.5 / 3.5 | 3.5 / 3.5 | 2 / 2 |
| [228ca58a-2](results/native-home/228ca58a-2.json) | [Direct](https://github.com/Septonious/itom/actions/runs/49151807203) | 224.143 / 222.601 | 247.9 / 240.8 | 5.5 / 4.5 | 4.5 / 3.5 | 2 / 2 |
| [228ca58a-3](results/native-home/228ca58a-3.json) | [UDP exit](https://github.com/Septonious/itom/actions/runs/49151807203) | 226.059 / 216.138 | 249.8 / 251.1 | 5.0 / 5.5 | 3.5 / 5.5 | 2 / 2 |
| [228ca58a-4](results/native-home/228ca58a-4.json) | [UDP exit](https://github.com/Septonious/itom/actions/runs/49151807203) | 186.938 / 193.283 | 189.7 / 238.7 | 5.0 / 8.5 | 4.0 / 6.5 | 8 / 11 |
| [aa3427e3-1](results/native-home/aa3427e3-1.json) | [Direct](https://github.com/Septonious/itom/actions/runs/49152758952) | 225.144 / 234.421 | 250.3 / 252.8 | 5.0 / 4.0 | 3.5 / 3.5 | 2 / 4 |
| [aa3427e3-2](results/native-home/aa3427e3-2.json) | [Direct](https://github.com/Septonious/itom/actions/runs/49152758952) | 223.387 / 221.987 | 252.4 / 243.1 | 5.0 / 5.0 | 4.5 / 3.5 | 3 / 3 |
| [aa3427e3-3](results/native-home/aa3427e3-3.json) | [UDP exit](https://github.com/Septonious/itom/actions/runs/49152758952) | 228.360 / 220.455 | 246.2 / 243.5 | 4.5 / 5.0 | 3.5 / 4.0 | 3 / 6 |
| [aa3427e3-4](results/native-home/aa3427e3-4.json) | [UDP exit](https://github.com/Septonious/itom/actions/runs/49152758952) | 221.359 / 233.726 | 244.3 / 253.8 | 4.5 / 4.0 | 3.5 / 3.5 | 0 / 1 |
| [93febce3-1](results/native-home/93febce3-1.json) | [Direct](https://github.com/Septonious/itom/actions/runs/49153266269) | 231.423 / 236.241 | 251.3 / 254.8 | 4.5 / 3.5 | 3.5 / 3.5 | 1 / 2 |
| [93febce3-2](results/native-home/93febce3-2.json) | [Direct](https://github.com/Septonious/itom/actions/runs/49153266269) | 220.418 / 227.571 | 251.0 / 246.3 | 6.5 / 4.0 | 5.0 / 3.5 | 5 / 5 |
| [93febce3-3](results/native-home/93febce3-3.json) | [UDP exit](https://github.com/Septonious/itom/actions/runs/49153266269) | 226.349 / 231.365 | 250.2 / 251.8 | 5.0 / 4.5 | 3.5 / 4.0 | 2 / 4 |
| [93febce3-4](results/native-home/93febce3-4.json) | [UDP exit](https://github.com/Septonious/itom/actions/runs/49153266269) | 218.576 / 222.445 | 245.8 / 253.6 | 6.5 / 6.0 | 5.0 / 4.5 | 3 / 2 |
| [b0f82f39-1](results/native-home/b0f82f39-1.json) | [Direct](https://github.com/Septonious/itom/actions/runs/49153861927) | 228.291 / 217.853 | 247.5 / 242.3 | 4.5 / 5.5 | 3.5 / 4.5 | 1 / 2 |
| [b0f82f39-2](results/native-home/b0f82f39-2.json) | [Direct](https://github.com/Septonious/itom/actions/runs/49153861927) | 228.621 / 229.973 | 251.1 / 254.1 | 4.5 / 4.5 | 3.5 / 3.5 | 0 / 1 |
| [b0f82f39-3](results/native-home/b0f82f39-3.json) | [UDP exit](https://github.com/Septonious/itom/actions/runs/49153861927) | 231.241 / 231.041 | 251.3 / 252.8 | 4.5 / 4.0 | 3.5 / 4.0 | 4 / 5 |
| [b0f82f39-4](results/native-home/b0f82f39-4.json) | [UDP exit](https://github.com/Septonious/itom/actions/runs/49153861927) | 231.314 / 235.944 | 253.2 / 254.1 | 5.0 / 3.5 | 4.0 / 3.5 | 3 / 4 |

## Application RTT

All times are milliseconds. Min / median / p95 / p99 / max use successful samples. The per-trial JSON also contains the two full sets of burst and idle measurements. Counts are replies / attempts.

| Trial | Phase | Count | Min / median / p95 / p99 / max | Above 200 |
|---|---|---:|---:|---:|
| 8f89040a-1 | idle | 24/24 | 42.06 / 66.56 / 99.98 / 112.31 / 112.31 | 0 |
| 8f89040a-1 | download | 65/65 | 45.15 / 75.54 / 96.19 / 114.64 / 114.64 | 0 |
| 8f89040a-1 | upload | 64/64 | 57.24 / 76.47 / 101.69 / 109.77 / 109.77 | 0 |
| 8f89040a-1 | post_load | 24/24 | 43.98 / 74.8 / 91.73 / 97.42 / 97.42 | 0 |
| 8f89040a-2 | idle | 24/24 | 49.09 / 72.54 / 105.63 / 119.75 / 119.75 | 0 |
| 8f89040a-2 | download | 64/64 | 47.94 / 78.27 / 98.61 / 118.8 / 118.8 | 0 |
| 8f89040a-2 | upload | 63/63 | 45.41 / 77.82 / 117.49 / 128.27 / 128.27 | 0 |
| 8f89040a-2 | post_load | 24/24 | 49.74 / 77.07 / 96.85 / 97.24 / 97.24 | 0 |
| 8f89040a-3 | idle | 24/24 | 54.01 / 71.59 / 97.28 / 97.49 / 97.49 | 0 |
| 8f89040a-3 | download | 66/66 | 51.1 / 78.24 / 113.04 / 124.95 / 124.95 | 0 |
| 8f89040a-3 | upload | 64/64 | 47.18 / 78.19 / 114.19 / 121.33 / 121.33 | 0 |
| 8f89040a-3 | post_load | 24/24 | 42.92 / 67.84 / 85.89 / 94.39 / 94.39 | 0 |
| 8f89040a-4 | idle | 24/24 | 47.76 / 71.82 / 95.08 / 96.9 / 96.9 | 0 |
| 8f89040a-4 | download | 66/66 | 46.73 / 80.54 / 109.59 / 125.21 / 125.21 | 0 |
| 8f89040a-4 | upload | 63/63 | 54.56 / 78.92 / 102.98 / 117.74 / 117.74 | 0 |
| 8f89040a-4 | post_load | 24/24 | 55.39 / 72.34 / 88.76 / 93.34 / 93.34 | 0 |
| 41b93788-1 | idle | 24/24 | 45.57 / 75.44 / 93.32 / 94.94 / 94.94 | 0 |
| 41b93788-1 | download | 66/66 | 48.62 / 76.06 / 105.45 / 118.05 / 118.05 | 0 |
| 41b93788-1 | upload | 65/65 | 42.12 / 75.79 / 109.42 / 193.19 / 193.19 | 0 |
| 41b93788-1 | post_load | 24/24 | 47.16 / 68.19 / 91.92 / 98.56 / 98.56 | 0 |
| 41b93788-2 | idle | 24/24 | 44.03 / 72.46 / 98.14 / 105.56 / 105.56 | 0 |
| 41b93788-2 | download | 65/65 | 50.07 / 77.2 / 105.62 / 111.29 / 111.29 | 0 |
| 41b93788-2 | upload | 63/63 | 47.43 / 76.19 / 104.46 / 120.43 / 120.43 | 0 |
| 41b93788-2 | post_load | 24/24 | 47.23 / 68.42 / 94.59 / 103.17 / 103.17 | 0 |
| 41b93788-3 | idle | 24/24 | 53.53 / 71.33 / 98.34 / 104.16 / 104.16 | 0 |
| 41b93788-3 | download | 66/66 | 46.21 / 77.65 / 104.12 / 122.51 / 122.51 | 0 |
| 41b93788-3 | upload | 63/63 | 44.91 / 77.68 / 111.39 / 116.3 / 116.3 | 0 |
| 41b93788-3 | post_load | 24/24 | 43.57 / 73.96 / 93.16 / 102.67 / 102.67 | 0 |
| 41b93788-4 | idle | 24/24 | 47.65 / 72.95 / 93.1 / 94.35 / 94.35 | 0 |
| 41b93788-4 | download | 66/66 | 41.67 / 80.44 / 107.81 / 128.11 / 128.11 | 0 |
| 41b93788-4 | upload | 63/63 | 42.2 / 77.61 / 109.66 / 116.24 / 116.24 | 0 |
| 41b93788-4 | post_load | 24/24 | 50.42 / 73.46 / 85.91 / 88.58 / 88.58 | 0 |
| a19b941f-1 | idle | 24/24 | 46.4 / 70.86 / 94.77 / 112.03 / 112.03 | 0 |
| a19b941f-1 | download | 66/66 | 40.44 / 75.73 / 100.39 / 113.17 / 113.17 | 0 |
| a19b941f-1 | upload | 63/63 | 47.83 / 76.79 / 97.84 / 118.82 / 118.82 | 0 |
| a19b941f-1 | post_load | 24/24 | 43.7 / 69.95 / 98.64 / 100.09 / 100.09 | 0 |
| a19b941f-2 | idle | 24/24 | 54.98 / 72.79 / 89.25 / 91.49 / 91.49 | 0 |
| a19b941f-2 | download | 65/65 | 53.85 / 75.53 / 112.6 / 123.33 / 123.33 | 0 |
| a19b941f-2 | upload | 63/63 | 43.67 / 74.23 / 100.59 / 113.56 / 113.56 | 0 |
| a19b941f-2 | post_load | 24/24 | 40.32 / 68.28 / 90.22 / 106.34 / 106.34 | 0 |
| a19b941f-3 | idle | 24/24 | 51.4 / 74.86 / 87.87 / 112.18 / 112.18 | 0 |
| a19b941f-3 | download | 65/65 | 46.69 / 80.66 / 101.99 / 111.7 / 111.7 | 0 |
| a19b941f-3 | upload | 63/63 | 51.77 / 76.51 / 108.79 / 118.94 / 118.94 | 0 |
| a19b941f-3 | post_load | 24/24 | 53.11 / 71.9 / 101.94 / 103.11 / 103.11 | 0 |
| a19b941f-4 | idle | 24/24 | 43.21 / 66.32 / 86.67 / 98.78 / 98.78 | 0 |
| a19b941f-4 | download | 66/66 | 49.42 / 74.36 / 102.41 / 119.34 / 119.34 | 0 |
| a19b941f-4 | upload | 63/63 | 47.19 / 76.33 / 104.3 / 122.58 / 122.58 | 0 |
| a19b941f-4 | post_load | 24/24 | 52.96 / 71.31 / 82.91 / 86.19 / 86.19 | 0 |
| cd36b965-1 | idle | 24/24 | 46.47 / 69.51 / 94.89 / 106.15 / 106.15 | 0 |
| cd36b965-1 | download | 65/65 | 47.55 / 73.91 / 107.73 / 133.73 / 133.73 | 0 |
| cd36b965-1 | upload | 64/64 | 50.2 / 74.91 / 100.03 / 116.3 / 116.3 | 0 |
| cd36b965-1 | post_load | 24/24 | 53.72 / 70.18 / 96.67 / 99.41 / 99.41 | 0 |
| cd36b965-2 | idle | 24/24 | 46.86 / 71.58 / 91.84 / 94.74 / 94.74 | 0 |
| cd36b965-2 | download | 65/65 | 50.12 / 74.53 / 102.51 / 122.23 / 122.23 | 0 |
| cd36b965-2 | upload | 63/63 | 45.96 / 72.74 / 107.35 / 117.59 / 117.59 | 0 |
| cd36b965-2 | post_load | 24/24 | 53.11 / 72.38 / 95.98 / 104.89 / 104.89 | 0 |
| cd36b965-3 | idle | 24/24 | 54.59 / 76.7 / 102.32 / 108.22 / 108.22 | 0 |
| cd36b965-3 | download | 66/66 | 50.47 / 75.14 / 110.38 / 126.36 / 126.36 | 0 |
| cd36b965-3 | upload | 64/64 | 46.84 / 77.59 / 108.49 / 141.27 / 141.27 | 0 |
| cd36b965-3 | post_load | 24/24 | 43.25 / 69.37 / 93.31 / 93.54 / 93.54 | 0 |
| cd36b965-4 | idle | 24/24 | 47.16 / 67.93 / 85.61 / 92.09 / 92.09 | 0 |
| cd36b965-4 | download | 66/66 | 47.03 / 72.85 / 101.94 / 108.68 / 108.68 | 0 |
| cd36b965-4 | upload | 64/64 | 48.29 / 76.83 / 105.24 / 111.46 / 111.46 | 0 |
| cd36b965-4 | post_load | 24/24 | 47.32 / 70.9 / 101.39 / 112.54 / 112.54 | 0 |
| bb7a843c-1 | idle | 24/24 | 55.29 / 74.01 / 102.37 / 105.64 / 105.64 | 0 |
| bb7a843c-1 | download | 65/65 | 49.17 / 77.2 / 103.33 / 115.86 / 115.86 | 0 |
| bb7a843c-1 | upload | 63/63 | 41.34 / 74.06 / 108.17 / 109.61 / 109.61 | 0 |
| bb7a843c-1 | post_load | 24/24 | 49.43 / 69.07 / 97.9 / 100.06 / 100.06 | 0 |
| bb7a843c-2 | idle | 24/24 | 50.23 / 70.58 / 100.92 / 101.31 / 101.31 | 0 |
| bb7a843c-2 | download | 66/66 | 52.41 / 74.61 / 109.01 / 115.59 / 115.59 | 0 |
| bb7a843c-2 | upload | 63/63 | 48.97 / 76.02 / 103.43 / 108.7 / 108.7 | 0 |
| bb7a843c-2 | post_load | 24/24 | 49.29 / 69.84 / 97.98 / 106.29 / 106.29 | 0 |
| bb7a843c-3 | idle | 24/24 | 48.52 / 69.57 / 91.06 / 95.7 / 95.7 | 0 |
| bb7a843c-3 | download | 66/66 | 47.54 / 76.87 / 106.14 / 114.01 / 114.01 | 0 |
| bb7a843c-3 | upload | 63/63 | 44.02 / 78.15 / 97.45 / 118.86 / 118.86 | 0 |
| bb7a843c-3 | post_load | 24/24 | 48.95 / 67.81 / 95.02 / 99.0 / 99.0 | 0 |
| bb7a843c-4 | idle | 24/24 | 43.31 / 77.55 / 102.62 / 109.22 / 109.22 | 0 |
| bb7a843c-4 | download | 66/66 | 47.44 / 77.12 / 108.29 / 112.36 / 112.36 | 0 |
| bb7a843c-4 | upload | 64/64 | 49.43 / 74.52 / 106.8 / 108.76 / 108.76 | 0 |
| bb7a843c-4 | post_load | 24/24 | 45.11 / 70.65 / 98.31 / 106.22 / 106.22 | 0 |
| dfe1e38e-1 | idle | 24/24 | 48.96 / 71.48 / 91.7 / 100.13 / 100.13 | 0 |
| dfe1e38e-1 | download | 66/66 | 49.6 / 74.79 / 99.74 / 139.13 / 139.13 | 0 |
| dfe1e38e-1 | upload | 64/64 | 45.71 / 78.07 / 101.0 / 121.71 / 121.71 | 0 |
| dfe1e38e-1 | post_load | 24/24 | 49.18 / 71.71 / 96.2 / 96.37 / 96.37 | 0 |
| dfe1e38e-2 | idle | 24/24 | 55.17 / 74.27 / 87.27 / 90.91 / 90.91 | 0 |
| dfe1e38e-2 | download | 65/65 | 46.48 / 73.31 / 106.06 / 111.0 / 111.0 | 0 |
| dfe1e38e-2 | upload | 63/63 | 45.05 / 76.12 / 103.74 / 106.53 / 106.53 | 0 |
| dfe1e38e-2 | post_load | 24/24 | 48.04 / 69.42 / 96.89 / 105.4 / 105.4 | 0 |
| dfe1e38e-3 | idle | 24/24 | 40.82 / 71.12 / 98.57 / 101.21 / 101.21 | 0 |
| dfe1e38e-3 | download | 66/66 | 44.35 / 78.64 / 106.03 / 129.93 / 129.93 | 0 |
| dfe1e38e-3 | upload | 64/64 | 47.55 / 80.16 / 106.12 / 113.72 / 113.72 | 0 |
| dfe1e38e-3 | post_load | 24/24 | 53.08 / 73.36 / 92.38 / 101.66 / 101.66 | 0 |
| dfe1e38e-4 | idle | 24/24 | 44.62 / 71.45 / 97.22 / 105.68 / 105.68 | 0 |
| dfe1e38e-4 | download | 66/66 | 47.51 / 80.89 / 110.5 / 156.3 / 156.3 | 0 |
| dfe1e38e-4 | upload | 63/63 | 48.77 / 72.68 / 105.39 / 125.15 / 125.15 | 0 |
| dfe1e38e-4 | post_load | 24/24 | 48.29 / 67.51 / 94.37 / 98.59 / 98.59 | 0 |
| 228ca58a-1 | idle | 24/24 | 48.18 / 76.32 / 99.96 / 101.06 / 101.06 | 0 |
| 228ca58a-1 | download | 66/66 | 48.45 / 78.78 / 105.86 / 122.36 / 122.36 | 0 |
| 228ca58a-1 | upload | 64/64 | 43.5 / 77.96 / 107.43 / 115.14 / 115.14 | 0 |
| 228ca58a-1 | post_load | 24/24 | 46.4 / 69.83 / 100.01 / 100.4 / 100.4 | 0 |
| 228ca58a-2 | idle | 24/24 | 43.17 / 71.09 / 92.06 / 97.73 / 97.73 | 0 |
| 228ca58a-2 | download | 65/65 | 43.92 / 75.26 / 102.7 / 110.36 / 110.36 | 0 |
| 228ca58a-2 | upload | 63/63 | 43.87 / 77.25 / 106.05 / 112.73 / 112.73 | 0 |
| 228ca58a-2 | post_load | 24/24 | 52.59 / 71.34 / 94.28 / 97.17 / 97.17 | 0 |
| 228ca58a-3 | idle | 24/24 | 44 / 73.15 / 87.05 / 103.97 / 103.97 | 0 |
| 228ca58a-3 | download | 65/65 | 44.53 / 75.59 / 108.4 / 116.07 / 116.07 | 0 |
| 228ca58a-3 | upload | 63/63 | 45.19 / 77.46 / 95.45 / 126.1 / 126.1 | 0 |
| 228ca58a-3 | post_load | 24/24 | 51.18 / 68.08 / 97.31 / 103.64 / 103.64 | 0 |
| 228ca58a-4 | idle | 24/24 | 45.37 / 71.39 / 93.81 / 96.49 / 96.49 | 0 |
| 228ca58a-4 | download | 66/66 | 43.17 / 75.49 / 121.44 / 334.34 / 334.34 | 2 |
| 228ca58a-4 | upload | 63/63 | 49.31 / 80.71 / 117.66 / 205.34 / 205.34 | 1 |
| 228ca58a-4 | post_load | 24/24 | 47.32 / 75.07 / 100.25 / 101.88 / 101.88 | 0 |
| aa3427e3-1 | idle | 24/24 | 44.35 / 73.0 / 105.64 / 105.69 / 105.69 | 0 |
| aa3427e3-1 | download | 65/65 | 51.38 / 72.66 / 105.36 / 125.64 / 125.64 | 0 |
| aa3427e3-1 | upload | 64/64 | 48.35 / 78.36 / 101.66 / 107.55 / 107.55 | 0 |
| aa3427e3-1 | post_load | 24/24 | 49.4 / 70.18 / 96.68 / 111.63 / 111.63 | 0 |
| aa3427e3-2 | idle | 24/24 | 49.06 / 74.87 / 99.71 / 110.01 / 110.01 | 0 |
| aa3427e3-2 | download | 66/66 | 50.25 / 75.3 / 108.37 / 131.45 / 131.45 | 0 |
| aa3427e3-2 | upload | 63/63 | 44.62 / 72.91 / 105.29 / 114.89 / 114.89 | 0 |
| aa3427e3-2 | post_load | 24/24 | 47.44 / 69.85 / 81.71 / 100.42 / 100.42 | 0 |
| aa3427e3-3 | idle | 24/24 | 56.33 / 75.01 / 104.0 / 108.48 / 108.48 | 0 |
| aa3427e3-3 | download | 66/66 | 47.73 / 76.97 / 104.73 / 135.65 / 135.65 | 0 |
| aa3427e3-3 | upload | 63/63 | 52.24 / 80.03 / 117.13 / 122.3 / 122.3 | 0 |
| aa3427e3-3 | post_load | 24/24 | 49.99 / 71.55 / 97.18 / 98.0 / 98.0 | 0 |
| aa3427e3-4 | idle | 24/24 | 48.08 / 68.25 / 99.28 / 101.88 / 101.88 | 0 |
| aa3427e3-4 | download | 65/65 | 52.13 / 78.78 / 102.71 / 116.79 / 116.79 | 0 |
| aa3427e3-4 | upload | 63/63 | 51.6 / 80.68 / 103.81 / 114.27 / 114.27 | 0 |
| aa3427e3-4 | post_load | 24/24 | 46.3 / 70.35 / 98.58 / 103.19 / 103.19 | 0 |
| 93febce3-1 | idle | 24/24 | 50.83 / 69.09 / 85.65 / 101.35 / 101.35 | 0 |
| 93febce3-1 | download | 65/65 | 49.22 / 79.81 / 98.39 / 105.2 / 105.2 | 0 |
| 93febce3-1 | upload | 63/63 | 44.45 / 75.49 / 109.01 / 116.56 / 116.56 | 0 |
| 93febce3-1 | post_load | 24/24 | 49.65 / 74.04 / 92.29 / 102.33 / 102.33 | 0 |
| 93febce3-2 | idle | 24/24 | 45.41 / 73.25 / 98.57 / 99.08 / 99.08 | 0 |
| 93febce3-2 | download | 65/65 | 48.92 / 76.92 / 115.69 / 131.59 / 131.59 | 0 |
| 93febce3-2 | upload | 63/63 | 49.48 / 76.5 / 100.6 / 119.31 / 119.31 | 0 |
| 93febce3-2 | post_load | 24/24 | 54.26 / 67.89 / 96.58 / 104.29 / 104.29 | 0 |
| 93febce3-3 | idle | 24/24 | 55.72 / 70.65 / 87.81 / 115.26 / 115.26 | 0 |
| 93febce3-3 | download | 66/66 | 49.45 / 77.74 / 106.91 / 111.79 / 111.79 | 0 |
| 93febce3-3 | upload | 64/64 | 44.34 / 77.21 / 99.7 / 108.47 / 108.47 | 0 |
| 93febce3-3 | post_load | 24/24 | 43.97 / 70.87 / 88.66 / 98.05 / 98.05 | 0 |
| 93febce3-4 | idle | 24/24 | 52.67 / 68.44 / 96.38 / 99.07 / 99.07 | 0 |
| 93febce3-4 | download | 66/66 | 45.35 / 77.31 / 99.45 / 111.94 / 111.94 | 0 |
| 93febce3-4 | upload | 64/64 | 48.17 / 75.75 / 100.33 / 119.0 / 119.0 | 0 |
| 93febce3-4 | post_load | 24/24 | 53.99 / 74.94 / 89.72 / 93.82 / 93.82 | 0 |
| b0f82f39-1 | idle | 24/24 | 48.53 / 75.1 / 96.05 / 96.19 / 96.19 | 0 |
| b0f82f39-1 | download | 65/65 | 44.96 / 76.6 / 107.56 / 115.32 / 115.32 | 0 |
| b0f82f39-1 | upload | 63/63 | 50.97 / 75.34 / 103.87 / 121.81 / 121.81 | 0 |
| b0f82f39-1 | post_load | 24/24 | 53.03 / 70.72 / 94.44 / 95.84 / 95.84 | 0 |
| b0f82f39-2 | idle | 24/24 | 42.55 / 73.09 / 92.54 / 99.95 / 99.95 | 0 |
| b0f82f39-2 | download | 65/65 | 46.76 / 75.95 / 99.4 / 105.64 / 105.64 | 0 |
| b0f82f39-2 | upload | 64/64 | 48.14 / 80.15 / 106.36 / 110.06 / 110.06 | 0 |
| b0f82f39-2 | post_load | 24/24 | 49.24 / 69.43 / 86.69 / 99.68 / 99.68 | 0 |
| b0f82f39-3 | idle | 24/24 | 51.74 / 70.61 / 98.48 / 108.68 / 108.68 | 0 |
| b0f82f39-3 | download | 66/66 | 55.96 / 75.16 / 114.63 / 134.13 / 134.13 | 0 |
| b0f82f39-3 | upload | 63/63 | 46.14 / 81.01 / 101.59 / 110.37 / 110.37 | 0 |
| b0f82f39-3 | post_load | 24/24 | 54.49 / 72.57 / 87.26 / 92.41 / 92.41 | 0 |
| b0f82f39-4 | idle | 24/24 | 57.03 / 71.43 / 104.22 / 104.55 / 104.55 | 0 |
| b0f82f39-4 | download | 66/66 | 50.2 / 83.51 / 113.34 / 119.21 / 119.21 | 0 |
| b0f82f39-4 | upload | 64/64 | 51.1 / 77.33 / 103.56 / 110.3 / 110.3 | 0 |
| b0f82f39-4 | post_load | 24/24 | 54.28 / 73.64 / 100.98 / 106.72 / 106.72 | 0 |

## Mail-to-exit RTT

Each series has its own gate. For the revised paired trials these are the adaptive samples during bulk transfer.

| Trial | Phase | Replies | Min / median / p95 / p99 / max (ms) |
|---|---|---:|---:|
| 8f89040a-3 | download | 67 | 47.81 / 82.43 / 112.72 / 136.49 / 136.49 |
| 8f89040a-3 | upload | 62 | 51.59 / 86.3 / 126.95 / 143.53 / 143.53 |
| 8f89040a-4 | download | 66 | 48.44 / 87.35 / 124.03 / 214.53 / 214.53 |
| 8f89040a-4 | upload | 63 | 52.82 / 86.47 / 119.53 / 147.85 / 147.85 |
| 41b93788-3 | download | 67 | 48.57 / 84.83 / 119.94 / 136.08 / 136.08 |
| 41b93788-3 | upload | 64 | 55.27 / 84.49 / 116.98 / 124.66 / 124.66 |
| 41b93788-4 | download | 64 | 49.42 / 88.89 / 119.0 / 122.34 / 122.34 |
| 41b93788-4 | upload | 64 | 50.52 / 86.29 / 121.9 / 136.1 / 136.1 |
| a19b941f-3 | download | 64 | 51.74 / 84.0 / 119.35 / 132.56 / 132.56 |
| a19b941f-3 | upload | 64 | 54.78 / 84.41 / 113.27 / 129.77 / 129.77 |
| a19b941f-4 | download | 67 | 53.49 / 83.18 / 115.62 / 123.78 / 123.78 |
| a19b941f-4 | upload | 62 | 44.65 / 80.91 / 114.36 / 130.17 / 130.17 |
| cd36b965-3 | download | 66 | 49.23 / 86.05 / 108.41 / 137.61 / 137.61 |
| cd36b965-3 | upload | 64 | 51.26 / 84.8 / 112.22 / 121.96 / 121.96 |
| cd36b965-4 | download | 65 | 50.83 / 85.44 / 126.61 / 130.04 / 130.04 |
| cd36b965-4 | upload | 65 | 44.43 / 82.81 / 112.41 / 144.9 / 144.9 |
| bb7a843c-3 | download | 66 | 48.25 / 85.38 / 115.94 / 125.85 / 125.85 |
| bb7a843c-3 | upload | 63 | 52.21 / 84.89 / 109.02 / 117.14 / 117.14 |
| bb7a843c-4 | download | 66 | 47.38 / 84.09 / 115.9 / 129.41 / 129.41 |
| bb7a843c-4 | upload | 65 | 41.3 / 82.4 / 116.19 / 124.29 / 124.29 |
| dfe1e38e-3 | download | 66 | 51.91 / 88.33 / 112.53 / 132.69 / 132.69 |
| dfe1e38e-3 | upload | 65 | 47.01 / 83.58 / 112.75 / 123.56 / 123.56 |
| dfe1e38e-4 | download | 67 | 54.31 / 86.97 / 122.14 / 205.43 / 205.43 |
| dfe1e38e-4 | upload | 63 | 60.08 / 86.61 / 115.58 / 126.92 / 126.92 |
| 228ca58a-3 | download | 66 | 42.31 / 87.55 / 115.84 / 127.45 / 127.45 |
| 228ca58a-3 | upload | 63 | 47.5 / 84.83 / 112.77 / 120.83 / 120.83 |
| 228ca58a-4 | download | 67 | 47.42 / 82.63 / 130.52 / 335.82 / 335.82 |
| 228ca58a-4 | upload | 64 | 44.94 / 88.13 / 143.28 / 176.13 / 176.13 |
| aa3427e3-3 | download | 67 | 53.43 / 87.12 / 112.28 / 129.1 / 129.1 |
| aa3427e3-3 | upload | 60 | 51.73 / 86.8 / 114.9 / 123.07 / 123.07 |
| aa3427e3-4 | download | 66 | 42.5 / 83.61 / 115.4 / 130.64 / 130.64 |
| aa3427e3-4 | upload | 62 | 54.25 / 85.17 / 118.99 / 130.65 / 130.65 |
| 93febce3-3 | download | 66 | 53.81 / 88.39 / 116.62 / 146.91 / 146.91 |
| 93febce3-3 | upload | 65 | 49.27 / 82.28 / 123.03 / 143.92 / 143.92 |
| 93febce3-4 | download | 66 | 55.04 / 85.69 / 118.0 / 132.88 / 132.88 |
| 93febce3-4 | upload | 65 | 47.56 / 87.88 / 115.21 / 143.28 / 143.28 |
| b0f82f39-3 | download | 65 | 56.05 / 91.2 / 120.35 / 136.61 / 136.61 |
| b0f82f39-3 | upload | 62 | 51.45 / 89.23 / 116.56 / 133.6 / 133.6 |
| b0f82f39-4 | download | 66 | 53.15 / 88.32 / 120.86 / 136.82 / 136.82 |
| b0f82f39-4 | upload | 64 | 50.36 / 85.88 / 113.96 / 124.94 / 124.94 |

For every trial, the following table shows total replies / attempts over all measured paths, opportunities skipped by the live scheduler, capture drops, and the complete distribution of the series with the highest successful RTT. The last two columns describe that one series. Small series can have p95 equal to their maximum. A skipped opportunity never counts as a successful reply. Missing responses fail the run even when the remaining RTT distribution looks good.

| Trial | All paths | Skipped adaptive / pinned | Capture drops | Highest peak on | Replies | Min / median / p95 / p99 / max (ms) |
|---|---:|---:|---:|---|---:|---:|
| 8f89040a-1 | 1004/1004 | 7 / 151 | 0 | burst_100k/a03 | 3 | 52.75 / 83.28 / 140.58 / 140.58 / 140.58 |
| 8f89040a-2 | 1040/1040 | 4 / 119 | 0 | post_load/a08 | 8 | 60.92 / 93.55 / 210.93 / 210.93 / 210.93 |
| 8f89040a-3 | 1024/1024 | 5 / 148 | 0 | upload/adaptive | 62 | 51.59 / 86.3 / 126.95 / 143.53 / 143.53 |
| 8f89040a-4 | 1024/1024 | 3 / 146 | 0 | download/a01 | 12 | 48.76 / 81.14 / 214.53 / 214.53 / 214.53 |
| 41b93788-1 | 1040/1040 | 8 / 118 | 0 | upload/adaptive | 62 | 46.41 / 88.57 / 137.76 / 223.82 / 223.82 |
| 41b93788-2 | 985/985 | 4 / 161 | 0 | post_load/adaptive | 30 | 60.25 / 75.57 / 132.38 / 168.73 / 168.73 |
| 41b93788-3 | 1032/1032 | 2 / 140 | 0 | burst_500k/a04 | 6 | 44.13 / 80.35 / 150.05 / 150.05 / 150.05 |
| 41b93788-4 | 987/987 | 8 / 172 | 0 | upload/a06 | 11 | 45.45 / 88.08 / 139.75 / 139.75 / 139.75 |
| a19b941f-1 | 997/997 | 5 / 166 | 0 | post_load/adaptive | 31 | 43.76 / 85.05 / 165.1 / 174.01 / 174.01 |
| a19b941f-2 | 1026/1026 | 6 / 134 | 0 | post_load/a01 | 8 | 43.89 / 72.55 / 218.82 / 218.82 / 218.82 |
| a19b941f-3 | 1010/1010 | 6 / 155 | 0 | idle_after_2000k/a09 | 6 | 60.98 / 77.41 / 150.65 / 150.65 / 150.65 |
| a19b941f-4 | 996/996 | 7 / 156 | 0 | burst_500k/a04 | 6 | 66.3 / 83.42 / 138.08 / 138.08 / 138.08 |
| cd36b965-1 | 994/994 | 13 / 153 | 0 | post_load/a04 | 7 | 48.85 / 67.85 / 182.24 / 182.24 / 182.24 |
| cd36b965-2 | 1004/1004 | 2 / 162 | 0 | idle_after_5000k/a03 | 6 | 51.73 / 95.14 / 145.94 / 145.94 / 145.94 |
| cd36b965-3 | 1030/1030 | 4 / 138 | 0 | download/a09 | 10 | 58.36 / 96.8 / 191.87 / 191.87 / 191.87 |
| cd36b965-4 | 983/983 | 7 / 178 | 0 | post_load/adaptive | 31 | 42.91 / 81.8 / 133.73 / 211.96 / 211.96 |
| bb7a843c-1 | 1016/1016 | 10 / 135 | 0 | download/a10 | 10 | 52.51 / 82.59 / 243.46 / 243.46 / 243.46 |
| bb7a843c-2 | 1019/1019 | 3 / 156 | 0 | post_load/a01 | 6 | 56.9 / 73.35 / 162.44 / 162.44 / 162.44 |
| bb7a843c-3 | 1013/1013 | 3 / 153 | 0 | post_load/a01 | 6 | 57.38 / 64.94 / 238.09 / 238.09 / 238.09 |
| bb7a843c-4 | 1057/1057 | 1 / 114 | 0 | idle_after_5000k/a04 | 6 | 54.1 / 70.16 / 138.03 / 138.03 / 138.03 |
| dfe1e38e-1 | 1018/1018 | 9 / 142 | 0 | post_load/adaptive | 30 | 50.95 / 80.9 / 118.34 / 202.75 / 202.75 |
| dfe1e38e-2 | 1025/1025 | 3 / 140 | 0 | post_load/a01 | 7 | 65.16 / 81.35 / 158.23 / 158.23 / 158.23 |
| dfe1e38e-3 | 1006/1006 | 7 / 156 | 0 | idle_after_5000k/a08 | 6 | 55.59 / 87.89 / 209.57 / 209.57 / 209.57 |
| dfe1e38e-4 | 1001/1001 | 6 / 166 | 0 | idle_after_5000k/a04 | 6 | 72.84 / 75.89 / 247.43 / 247.43 / 247.43 |
| 228ca58a-1 | 1019/1019 | 7 / 150 | 0 | idle_after_5000k/a02 | 6 | 68.94 / 80.68 / 152.52 / 152.52 / 152.52 |
| 228ca58a-2 | 1027/1027 | 9 / 135 | 0 | idle_after_2000k/a07 | 6 | 69.27 / 83.89 / 195.86 / 195.86 / 195.86 |
| 228ca58a-3 | 1022/1022 | 5 / 143 | 0 | post_load/a05 | 7 | 62.52 / 79.2 / 180.23 / 180.23 / 180.23 |
| 228ca58a-4 | 986/986 | 5 / 182 | 0 | download/a12 | 7 | 56.56 / 69.91 / 377.66 / 377.66 / 377.66 |
| aa3427e3-1 | 1041/1041 | 2 / 141 | 0 | post_load/a05 | 7 | 74.55 / 88.68 / 207.91 / 207.91 / 207.91 |
| aa3427e3-2 | 1040/1040 | 4 / 121 | 0 | burst_100k/adaptive | 27 | 54.7 / 73.85 / 111.31 / 209.77 / 209.77 |
| aa3427e3-3 | 1009/1009 | 6 / 151 | 0 | burst_100k/adaptive | 27 | 56.66 / 81.88 / 127.84 / 254.03 / 254.03 |
| aa3427e3-4 | 1020/1020 | 4 / 146 | 0 | post_load/a08 | 8 | 50.06 / 89.9 / 138.82 / 138.82 / 138.82 |
| 93febce3-1 | 1039/1039 | 4 / 127 | 0 | burst_100k/adaptive | 26 | 49.25 / 72.58 / 113.89 / 182.35 / 182.35 |
| 93febce3-2 | 1003/1003 | 9 / 149 | 0 | post_load/a08 | 8 | 70.81 / 81.55 / 205.13 / 205.13 / 205.13 |
| 93febce3-3 | 1036/1036 | 5 / 124 | 0 | idle_after_2000k/a09 | 4 | 71.82 / 76.78 / 200.85 / 200.85 / 200.85 |
| 93febce3-4 | 1054/1054 | 4 / 122 | 0 | idle_after_500k/a04 | 5 | 68.03 / 94.95 / 190.69 / 190.69 / 190.69 |
| b0f82f39-1 | 1041/1041 | 7 / 121 | 0 | post_load/a05 | 7 | 59.4 / 67.52 / 143.03 / 143.03 / 143.03 |
| b0f82f39-2 | 1006/1006 | 7 / 149 | 0 | burst_100k/a02 | 4 | 69.61 / 106.19 / 145.61 / 145.61 / 145.61 |
| b0f82f39-3 | 1036/1036 | 6 / 136 | 0 | post_load/a01 | 4 | 62.95 / 71.0 / 266.42 / 266.42 / 266.42 |
| b0f82f39-4 | 988/988 | 7 / 174 | 0 | idle_after_2000k/a03 | 6 | 63.02 / 82.53 / 227.44 / 227.44 / 227.44 |
