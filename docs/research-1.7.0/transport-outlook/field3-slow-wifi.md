# RC1 Field 3 on constrained Wi-Fi

Both endpoints report Field 3 for the same session. Android reported validated Wi-Fi during the capture. The supplied VLESS screenshot measured 4.38 Mbps down, 4.75 Mbps up, 27 ms idle ping, 92 ms download ping and 27 ms upload ping, with 1 ms reported jitter. That is a reference for the access link and a different end-to-end route.

| Field 3 phone RTT | Successful / attempted | Minimum / median / nearest-rank p95 / maximum |
|---|---:|---:|
| Session echo | 46 / 46 | 151.1 / 415.6 / 1,037.6 / 1,470.2 ms |
| Same-account echo | 86 / 90 | 139.7 / 386.0 / 816.1 / 987.7 ms |

Four same-account probes timed out. The successful-only distribution excludes those failures. Thirty-five session echoes exceeded 200 ms. The earliest sustained RTT rise preceded the strongest download interval.

The controller retained eight allocated mailboxes and 32 assigned socket roles. Client metrics showed an eight-worker bulk limit. Client and ingress kept the desktop pacing rate at 27 MB/s and the delivery window at 8 MiB. The ingress flight reached 8,387,836 bytes, near that cap, and the ingress eventually reported 1,890 retransmissions with 34.14 MB of retransmitted bulk wire. The phone received 3.57 MB of total payload before the session ended. One of the strongest two-second receive intervals delivered about 3.68 Mbps.

Account 5's phone-side download reader reported a failed 15.001-second FETCH and a failed 5.001-second replacement connection. At 14:36:59.208 UTC, the final client trace recorded `compact read account=a05 direction=DD slot=0 cursor=19: MAILSTREAM_CLOSED`. The two exports show no writer recovery incidents for this session. The replacement connection trace records one aggregate deadline across TCP, TLS and login.

The prior account-limit API operates on the legacy carrier. Compact Field 3 can adjust the DATA writer concurrency separately and expand its grant. Retiring and resuming a subset of a live grant requires a coordinated protocol operation. The existing switch to constrained pacing used Android's bearer type. Validated but slow Wi-Fi therefore kept the desktop pacing budget.

## Candidate behavior

The candidate uses three consecutive session echoes at or above 350 ms to select the existing receipt-driven constrained controller, regardless of whether the phone is on cellular or Wi-Fi. Its authenticated heartbeat applies the same pacing mode at the ingress. It needs ten quiet, healthy echoes below 200 ms to return to the desktop policy. This changes in-flight volume and admission concurrency. The compact grant and its physical sockets remain open.

An isolated reader gets up to three reconnect attempts in a 12-second recovery budget, with backoff and at most two concurrent attempts across readers. Recovery still validates the selected mailbox generation and cursor. Identity and protocol conflicts remain terminal. The test recorded two transient dial failures followed by successful replacement and passed under the race detector.

## Local replays

The first pair used a 4 Mbps down / 5 Mbps up shared Wi-Fi fixture, the 20 ms encrypted exit, eight configured grants out of fifteen, the native frontend and a 45-second simultaneous workload. This models the access rate observed via VLESS. It uses a simulated provider, modeled link and local test origin. Its pinned probes ran four times per second across the grant.

| Build and probe | Successful / attempted during duplex | Minimum / median / p95 / maximum |
|---|---:|---:|
| Field 3 application | 3 / 4 | 1,693.5 / 1,943.6 / 4,087.6 / 4,087.6 ms |
| Field 3 same-account | 11 / 53 | 117.5 / 2,787.4 / 3,879.9 / 3,879.9 ms |
| Candidate application | 130 / 130 | 125.2 / 494.5 / 876.5 / 1,194.0 ms |
| Candidate same-account | 301 / 301 | 76.8 / 550.2 / 1,081.9 / 1,758.6 ms |

Field 3 stopped the workload on a failed application echo. Its observed ingress send flight peaked at 8,384,238 bytes and it recorded 300 retransmissions. The candidate selected constrained pacing on both ends and used four bulk workers while constrained. Its ingress send flight peaked at 876,940 bytes across the run and 555,791 bytes after the transition, with zero ingress retransmissions in the trace. It retained probe connectivity but the application transfer requests hit their deadlines after sending more data than the slow link drained within the timeout. The candidate recorded 26.13 MB verified down and 7.73 MB up by that point. This is a smaller queue and improved continuity, with speed-test completion still open in this duplex fixture.

The candidate's independent 500 Mbps home screen kept desktop pacing on both endpoints. It completed all eight streams in each direction. Whole-phase goodput was 182.57 / 175.52 Mbps down/up. The weakest windows reached 174.06 / 171.08 Mbps. The 150 Mbps ramp took 6.0 / 3.5 seconds. Loaded application RTT was **121.8 / 222.6 / 313.6 / 387.4 ms** and same-account RTT was **86.4 / 194.9 / 345.0 / 584.2 ms**. The home RTT and download ramp gates remain open.

The original three-probe guard failed a separate timed download run. Only two consecutive severe echoes completed before the initial high-delay period ended. Later, the workload's first interactive timeout arrived before three fresh high samples could enable the guard. The follow-up candidate also enters constrained pacing after two consecutive echoes at or above 700 ms. The full home screen above exercised the first guard. Neither trial threshold would have triggered on those recorded home session echoes.

The guarded timed speed-test replay completed after adding the two-severe-probe trigger. Both endpoints switched modes approximately 36 seconds into observation. The download delivered 5.73 MB at 2.87 Mbps before the test canceled all eight requests at its planned 16-second deadline. All three subsequent upload streams completed with 11.99 MB verified at 3.74 Mbps. A fresh HTTPS connection and the recovery probes then succeeded.

| Timed speed-test probe | Successful / attempted | Minimum / median / p95 / maximum |
|---|---:|---:|
| Download application | 25 / 25 | 214.5 / 639.7 / 1,118.7 / 1,825.3 ms |
| Download same-account | 74 / 74 | 74.8 / 637.7 / 1,307.6 / 1,535.8 ms |
| Upload application | 46 / 46 | 122.9 / 337.4 / 1,069.2 / 1,231.0 ms |
| Upload same-account | 102 / 102 | 85.3 / 512.4 / 1,072.4 / 1,292.4 ms |

The timed run verifies continued transport and new connections following a speed-test-style cancellation. Large loaded spikes remain. The parallel 45-second workload above still serves as a separate incomplete result, since its amount of buffered data and end conditions differ from the timed workload.

The final guard also completed all sixteen home streams without changing pacing mode. Goodput was 177.11 / 165.92 Mbps, and the weakest post-ramp ten-second windows reached 153.67 / 155.77 Mbps. Ramp took 7.5 / 7.0 seconds. Loaded application RTT was **141.8 / 251.5 / 320.5 / 436.2 ms** and same-account RTT was **83.5 / 209.4 / 341.4 / 602.9 ms**. Both the ramp and RTT gates remained open in this run.

## Go regression gate

The Linux replay runs the native TUN frontend, encrypted exit, and production account grant against a local IMAP fixture. It models the measured slow Wi-Fi capacity at 4 Mbps down and 5 Mbps up. Variable access-side delay is synthetic. The test starts with idle observation, cycles 100 kbps, 500 kbps and 2 Mbps bursts back to idle, and ramps through eight timed downloads followed by three verified uploads. All eight streams must receive data before the deliberate 16-second cancellation. The test then requires all uploads to finish, recovery HTTPS probes to succeed, and both endpoints to record constrained pacing early in the download. It records application and pinned-account RTT separately and fails on missing echoes, account coverage, or session continuity.

The 500 Mbps home control uses the same eight-of-fifteen grant. It checks all sixteen duplex streams, Rambler DATA rotation, and freedom from false constrained-mode transitions, then applies the existing home release gate. The release gate includes the 200 ms RTT maximum, the 150 Mbps sustained floor in both directions, and ramp limits.

The live reader regression runs with both standalone and pooled discovery. It keeps an origin TCP stream open, closes one selected DATA reader, rejects the first two replacement dials, and checks delivery on the same stream and a fresh one. Its fixture closes the socket directly to keep the test short. The field failure was reported after a 15-second FETCH deadline.

```bash
cd src/mailstream
go test -race -v . -run '^TestRC5CompactDiscoveredEndpointSameUserDevices$' -count=5
cd ../qualification
go test -tags itom_fieldtest -timeout 10m -v . -run '^TestFieldWiFi$/^slow$' -count=2
go test -tags itom_fieldtest -timeout 7m -v . -run '^TestFieldWiFi$/^fast$' -count=1
```

Set `ITOM_FIELDTEST_OUTPUT` to an existing directory to retain the JSON and carrier traces locally. GitHub Actions retains the fixture summaries for each run.

The original Field 3 source (`69e5e8e`) failed the matched Go replay during the download. One ordinary application echo and 37 pinned probes failed. The guarded source completed both initial local runs, reaching 2.42 / 3.19 Mbps and 1.89 / 2.61 Mbps down/up. Both runs completed all three uploads and all 12 post-load echoes. The RTT table pools their successful download and upload observations and includes failed attempts in the denominators.

| Go replay phase and probe | Replies / attempts | Minimum / median / nearest-rank p95 / maximum |
|---|---:|---:|
| Field 3 download application | 3 / 4 | 384.0 / 1,546.5 / 4,305.7 / 4,305.7 ms |
| Field 3 download same-account | 10 / 47 | 353.6 / 2,652.3 / 3,165.1 / 3,165.1 ms |
| Guarded download application | 54 / 54 | 336.8 / 518.7 / 1,181.8 / 2,445.2 ms |
| Guarded download same-account | 138 / 138 | 273.3 / 555.5 / 1,306.2 / 1,802.5 ms |
| Guarded upload application | 91 / 91 | 327.7 / 477.4 / 1,006.8 / 1,235.4 ms |
| Guarded upload same-account | 215 / 215 | 290.1 / 574.4 / 1,084.3 / 1,426.4 ms |

A third run completed the speed test and all recovery echoes with 2.33 / 3.26 Mbps. It missed one scheduled opportunity because the preceding authenticated reply on that account took more than the two-second per-account period. The slow-link replay now offers one pinned probe per 500 ms across the eight accounts, so each account has a four-second period. The home gate retains its 250 ms spacing across the eight accounts. Both preserve the same RTT deadline and report any missed opportunities.

The two updated local slow replays passed at **1.92 / 2.66** and **2.52 / 2.76 Mbps** down/up. GitHub Actions passed both slow replays and five race-detector repetitions of the live reader fault. An additional matched run against original Field 3 used the updated cadence and again stopped on an application timeout during download.

| Updated slow replay phase and probe | Replies / attempts | Minimum / median / nearest-rank p95 / maximum |
|---|---:|---:|
| Field 3 download application | 2 / 3 | 419.8 / 1,148.6 / 1,877.5 / 1,877.5 ms |
| Field 3 download same-account | 4 / 16 | 358.9 / 2,179.7 / 3,838.1 / 3,838.1 ms |
| Download application | 45 / 45 | 317.1 / 574.9 / 1,326.7 / 1,492.8 ms |
| Download same-account | 65 / 65 | 298.6 / 684.9 / 1,432.2 / 1,587.7 ms |
| Upload application | 88 / 88 | 283.6 / 491.6 / 1,079.5 / 1,595.5 ms |
| Upload same-account | 108 / 108 | 297.9 / 547.8 / 1,161.6 / 1,608.5 ms |

Two eight-account home controls sustained **154.76 / 146.60** and **178.42 / 143.63 Mbps** down/up over the full duplex phase. Both missed the upload floor and the 200 ms RTT ceiling.

| Home loaded probe | Replies / attempts | Minimum / median / nearest-rank p95 / maximum |
|---|---:|---:|
| First application | 125 / 125 | 168.2 / 284.6 / 392.4 / 624.3 ms |
| First same-account | 251 / 251 | 90.7 / 248.6 / 458.5 / 773.4 ms |
| Second application | 122 / 122 | 135.0 / 215.0 / 310.9 / 459.4 ms |
| Second same-account | 246 / 246 | 115.4 / 212.0 / 373.2 / 472.2 ms |

The second home trace recorded 91 of 119 pinned-probe waits behind an application APPEND while stream-credit work occupied the writer. Standalone feedback accounted for another 64 wait events. A worktree trial increased the desktop credit-update threshold in `Stream.Read` from 512 KiB to 768 KiB. It reached **178.66 / 162.35 Mbps**, with weakest ten-second windows at **161.59 / 151.91 Mbps** and ramp at **3.5 / 3.0 seconds**. Loaded application RTT was **122.7 / 247.9 / 342.4 / 620.6 ms**. Same-account RTT was **94.9 / 236.5 / 420.5 / 661.9 ms**. The trial cleared the speed and ramp gates. Its RTT exceeded the ceiling, and its loaded tails fell between those of the two home controls. The trial is an experimental patch.

The home trial used nearly the full two-CPU quota during a sampled eight-second loaded interval. The local fixture runs the provider, native frontend, and ingress together, so its CPU saturation can influence transfer rates. The strict release decision still uses the measured RTT and payload results.
