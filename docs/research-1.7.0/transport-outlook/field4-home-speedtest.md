# RC1 Field 4 home Wi-Fi speed test

Android and ingress reported Field 4 for one authenticated session with eight of fifteen accounts and an encrypted exit. The screenshot reports 199 Mbps down and 173 Mbps up. Speedtest ping was 181 ms idle, 329 ms during download, and 409 ms during upload, with 14 ms jitter. The Android trace continued sampling the same session through recovery.

The intervals below use client UTC timestamps and verified payload changes to identify the download and upload phases. The session echo terminates at the ingress. The same-account echo is authenticated and pinned. Speedtest also traverses the exit and its own remote endpoint.

| Android phase and echo | Replies / attempts | Minimum / median / nearest-rank p95 / maximum |
|---|---:|---:|
| Before test, session | 28 / 28 | 148.9 / 170.4 / 205.0 / 209.3 ms |
| Before test, same-account | 54 / 54 | 143.5 / 189.2 / 248.9 / 282.0 ms |
| Download, session | 6 / 6 | 154.8 / 159.3 / 399.2 / 399.2 ms |
| Download, same-account | 13 / 13 | 175.0 / 214.7 / 405.5 / 405.5 ms |
| Upload, session | 7 / 7 | 168.8 / 227.3 / 369.1 / 369.1 ms |
| Upload, same-account | 13 / 14 | 174.2 / 276.9 / 519.1 / 519.1 ms |
| After test, session | 10 / 10 | 149.0 / 167.2 / 187.7 / 187.7 ms |
| After test, same-account | 19 / 19 | 137.9 / 171.6 / 382.2 / 382.2 ms |

The failed pinned upload observation timed out after about one second. The loaded phases have few independent samples. The separate CONTROL receipt observation on the client reached 1,756 ms while smoothed DATA delivery RTT reached 1,481 ms. These receipt clocks cover publication and queueing and measure different events from the echo table. During upload, client flight held at 7.98 MiB while verified rate fell from 189.8 Mbps to 47.7 Mbps over successive two-second intervals. Both endpoints stayed at the desktop pacing limit of 27 MB/s. The trace supplies evidence of outbound queue growth and a delivery slowdown, with insufficient visibility to assign the slowdown to a particular access link or provider process.

During download, the client showed 30 of 32 sockets, then 29 of 32 just before upload. Its three unavailable roles were idle outbound DATA writers. The reader and CONTROL flags stayed healthy. All three client sockets and three ingress DATA writers were reopened on their first subsequent use. Each recovery reported a closed decoder before APPEND, with unstarted retry and zero retained reservations. No send-session retransmissions were recorded during the measured bulk phases. A closed DATA writer is now fenced and reopened in the background, with at most two background writer logins per endpoint and retries spaced after a failed attempt. Other live writers continue delivering work. The test closes two idle DATA sockets and checks replacement before new writes on the existing TCP stream.

The account cards showed an empty IMAP latency value because the compact path collected successful NOOP timings only for trace aggregates. The live snapshot now exposes the existing CONTROL reader's command RTT and freshness. A replacement socket starts with fresh measurement state. The compact transport multiplexes TCP over the grant, so the diagnostics screen presents the session stream count and the account cards show socket counts. The previous account cards always printed zero streams even under load.

Client startup progressed from IMAP to a ready eight-account grant in about 2.2 seconds. The server archive included 61 Field 3 and six Field 4 NOISE_ACCEPT identity conflicts, including entries before and during the successful Field 4 session. These entries do not identify a fault in the matched speed-test session.
