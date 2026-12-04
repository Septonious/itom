# RC1 Field 3 writer recovery and qualification

Field 2 ended its cellular session when the app was opening connections and a CONTROL writer returned a closed-socket error. The previous terminal metrics snapshot missed the final APPEND attempt. The app now waits for the carrier's final snapshot with a one-second deadline and records whether the snapshot is final. Each role keeps eight recent writer failures plus a total count. Its entries identify socket generation, command phase, record range, folder generation, reservation state, local close cause when available, and recovery outcome. Android now persists its bearer callbacks, selected network and validation changes. Probe traces include the reader's FETCH start and completion. A field run can compare actual per-account probes with ordinary session echoes.

A writer with a closed IMAP decoder reopens before retrying an unstarted APPEND. When the transport lost the APPEND reply after the operation might have started, the replacement authenticates as the same account and examines the same owned folder. Recovery requires the original UIDVALIDITY, the expected message count, a new UID and the exact encrypted body of the uncertain publication. If the evidence is absent or contradictory, the uncertain reservation stays charged and the candidate reports failure. The recovered path never sends a second APPEND for an unresolved publication.

An IMAP fault fixture exercised a closed decoder before APPEND, a committed literal followed by socket close before the tagged reply, and an unobserved write whose reservation remained charged. The loopback TCP test interrupted the CONTROL writer during eight concurrent opens, verified all eight payloads and another echo on an already-open stream, and found the recovered publication in the terminal snapshot. These tests passed twice under the race detector. The Go core, Android-native bridge, qualification, and registry suites also passed.

The following screens used the Android native frontend with an encrypted exit. The home model offered 500 Mbps independently each way, LITERAL+, eight grants out of fifteen, the Rambler named absence response and a 20 ms modeled encrypted exit. Each home run exercised light bursts and 60 seconds of duplex verified load. The cellular cycle used a separate 80 ms modeled exit and included an outage and recovery. Each RTT cell gives **minimum / median / nearest-rank p95 / maximum** in ms.

| Home trial | Whole duplex down / up Mbps | Weakest 10 s down / up Mbps | Ramp to 150 Mbps down / up | Loaded app RTT | Loaded same-account RTT |
|---|---:|---:|---:|---:|---:|
| Field 3, first run | 168.46 / 150.14 | 145.23 / 135.48 | 10.0 / 10.0 s | 144.0 / 253.8 / 410.2 / 641.3 | 87.9 / 216.0 / 376.7 / 623.1 |
| Field 2 control | 177.32 / 164.15 | 162.58 / 150.03 | 5.0 / 9.0 s | 111.7 / 246.4 / 342.8 / 456.0 | 76.3 / 206.3 / 363.7 / 506.5 |
| Field 3, repeat | 184.63 / 176.84 | 181.14 / 178.10 | 6.0 / 4.0 s | 111.8 / 225.2 / 304.4 / 383.4 | 104.2 / 197.3 / 341.4 / 392.7 |

All three runs completed eight verified streams in each direction. They logged 187, 198 and 210 successful scoped DATA slot audits respectively. The Field 3 home runs supplied reader FETCH evidence for over 600 probes per endpoint per run. Field 3 cleared the sustained throughput floor in one of two runs. Both runs missed the five-second download ramp and exceeded the 200 ms RTT ceiling. The stronger repeat and weaker first run leave the change in ordinary home throughput and RTT unresolved.

| Cellular application echo | Samples | RTT |
|---|---:|---:|
| Idle | 6 | 234.95 / 297.80 / 438.26 / 438.26 |
| Duplex across the degradation cycle | 133 | 183.10 / 406.48 / 833.67 / 3,475.25 |
| Recovery | 6 | 171.42 / 235.38 / 330.32 / 330.32 |

All 145 cellular echo attempts succeeded. Eight streams finished each way. Receiver goodput during the recovery window reached 28.07 Mbps down and 1.31 Mbps up, passing the synthetic minimum recovery check of 10 / 1 Mbps. That check measures survival across the impairment cycle. The modeled outage and live Rambler service remain distinct workloads.

Field 3 ships as a prerelease for testing writer recovery and collecting the new evidence. Home latency and consistent throughput qualification remain open. The Android testing signing certificate differs from Field 2, so an upgrade requires reinstalling the testing app and importing its invitation again. [Field 3 source](https://github.com/Septonious/itom/commit/69e5e8ecccc0f00da5b972789df4a9f81f846bbc)
