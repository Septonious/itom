# RC1 Field 2 cellular disconnect

Both endpoints report `itom-1-7-0-rc1-field2` for the matching session. The server archive also contains older Field 1 rotations. All observations below refer to Field 2. The Android trace shows cellular, eight allocated accounts and 32 selected roles.

## The disconnect

| 4 December 2026 UTC | Observation |
|---|---|
| 12:52:57.923 | Android reached READY. At 12:52:58.644 it recorded `NETWORK_CELLULAR`. That is the only network transition event in the phone export. |
| 12:54:19.925 | The last live client snapshot shows 40 native open attempts, 38 established, two previous failures, 25 live streams and two pending records. The final session ping started then and returned in 363.294 ms. |
| 12:54:21.444 | The Android session recorded `compact publish account=a03 direction=CU: use of closed network connection`. Android reached 48 native open attempts with 38 established. All eight added failures were counted as closed. The export shows `TRANSPORT_FAILED` and the VPN interface down. |
| 12:54:40.760 | The latest ingress snapshot still contains the session. Its received payload stopped advancing, with 70 pending packets and 229 retransmissions by this point. |

The failure hit account 3's client-to-ingress CONTROL publication path, during the burst of new opens. The phone had received only 4,820 additional payload bytes over its last 1.519-second snapshot interval, and its bulk-delivered counter advanced 5,013 bytes. This is compatible with opening the speed-test app and issuing connection setup, before a sustained speed test. The export never reached a measured throughput phase. It contains no contemporaneous network transition or mailbox deletion conflict. The code only reopens an application writer on a retryable socket error if no APPEND may have been started. A fatal publication goes through whole-session teardown. The captured terminal error and last metrics do not identify who closed the socket, which record was affected, or whether the provider accepted its literal before the error. The last inner metrics snapshot precedes the terminal client event by roughly 417 ms.

## RTT before the failure

Durations are in ms, using minimum / median / nearest-rank p95 / maximum.

| Measurement | Samples | RTT or duration |
|---|---:|---|
| All phone-to-ingress session echoes | 42 | 209.891 / 265.871 / 377.746 / 531.076 |
| Periodic echoes after startup | 41 | 209.891 / 265.500 / 370.755 / 397.215 |
| Phone publication queue to worker start | 42 | 0.070 / 0.255 / 0.496 / 51.474 |
| Ingress authenticated request to reply literal written | 42 | 1.110 / 1.687 / 3.460 / 4.304 |
| Combined carrier and receive path interval | 42 | 203.032 / 259.338 / 371.819 / 525.621 |

All 42 echoes completed and all exceeded 200 ms. The 531.076 ms sample is the startup echo. During periodic sampling, the largest upward step was **153.466 ms** from **209.891 to 363.357 ms**. Both request and reply used account 8 for both echoes. The sampled payload counters were unchanged across this interval. Phone queue wait changed from 0.399 to 0.412 ms and ingress reply turnaround from 1.753 to 1.913 ms. The combined carrier and receive path interval grew from 203.032 to 357.045 ms. This interval uses phone monotonic time from request literal written to authenticated reply, minus the ingress's local monotonic reply turnaround. It includes provider processing, network transit and reader observation. Separate transit times and provider-internal commit remain unobserved. The same-route comparison comes from ordinary session echoes. The dedicated same-account probe series is absent from this export.

## Development implications

The first reproduction should run steady low traffic followed by a burst of new TCP opens, then drop one phone CONTROL writer while the other routes stay up. Exercise a socket already closed before APPEND and a drop after sending the literal with confirmation outstanding. Record command phase and reservation outcome for a failed publication. Keep the uncertain APPEND charged until its outcome is verified. Measure whether unaffected traffic and established streams survive recovery. The RTT replay should include independent request and reply visibility variation even while bulk traffic is quiet. The home pacing trial is a separate workload, with the mobile controller already active in this trace.
