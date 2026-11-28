# ITOM 1.6.0 RC3 — field diagnostic candidate

## Scope and acceptance
The user accepts either consistently loaded P95 <100 ms with >100 Mbps in both directions, or a repeatable >=10 ms P95 reduction versus RC2 with >=200 Mbps in both directions. Candidate meets the latter in all three encrypted screening trials. The strict qualification matrix has NOT passed. No claim of real-provider sub-100 ms performance. Direct fallback latency is inconsistent; do not use this as evidence that an added WAN hop lowers propagation delay.

## Matched native TUN screens
Same provider binary (SHA256 `564df9002e968f97211f0c76241457a3f632c460deca592d47fd467496284dec`), 15 configured accounts, 8 initial grant, dynamic grants, eight verified streams each direction, 15 s workload each direction, 12 idle and 12 post probes. The encrypted exit adds the measured 20 ms inter-VPS RTT. Application probes are end-to-end TLS echo; no subtraction or heartbeat substitution. The fixture is still imperfect: real RC2 field throughput was 183/238 Mbps with loaded ping 202/202 ms, whereas these RC2 encrypted screens give 211–214/175–178 Mbps. Provider service distributions are modeled, not observed internals.

| Run | DL Mbps | UL Mbps | Idle P95 ms | Loaded P95 ms | DL P95 | UL P95 | Max loaded ms | Streams DL/UL | Credit | Fallback |
|---|---:|---:|---:|---:|---:|---:|---:|---|---:|---:|
| rc2-encrypted | 210.72 | 175.21 | 144.87 | 163.86 | 169.06 | 158.89 | 183.71 | 8/8 | 9 | 0 |
| rc2-encrypted-B | 213.83 | 177.54 | 118.80 | 147.59 | 147.59 | 161.07 | 375.37 | 8/8 | 9 | 0 |
| priority-encrypted-A | 230.48 | 209.36 | 145.42 | 111.76 | 120.64 | 111.76 | 147.61 | 8/8 | 9 | 0 |
| priority-encrypted-B | 229.17 | 207.27 | 120.56 | 126.09 | 195.34 | 106.95 | 220.77 | 8/8 | 9 | 0 |
| priority-encrypted-C | 230.82 | 207.26 | 103.97 | 115.35 | 130.76 | 107.87 | 141.09 | 8/8 | 9 | 0 |
| rc2-direct-A | 215.88 | 178.87 | 82.22 | 132.19 | 137.59 | 121.50 | 159.30 | 8/8 | 0 | 0 |
| rc2-direct-B | 217.35 | 179.56 | 88.75 | 129.25 | 124.58 | 145.47 | 216.87 | 8/8 | 0 | 0 |
| priority-direct-A | 217.30 | 203.73 | 123.84 | 206.07 | 245.90 | 88.93 | 254.94 | 8/8 | 0 | 0 |
| priority-direct-B | 223.45 | 212.07 | 119.21 | 89.87 | 168.38 | 83.37 | 214.03 | 8/8 | 0 | 0 |

Worst selected encrypted loaded P95 126.094 ms vs best RC2 147.6 ms: >21 ms improvement. Encrypted trial B still has a >200 ms spike and high DL-specific P95. Direct A regressed substantially, direct B improved. No general direct performance pass. All five candidate runs had 16/16 verified bulk transfers and zero unintended encrypted fallback.

## Changes retained
- Direction-aware allocation: genuine progress, conservative retry ratio and actual writer pressure, including fresh authenticated client upload report on heartbeat. Report sequence and stale data checked; no extra publication. Five-account normal negotiated multi-user floor separate from physical readiness floor.
- Earlier correlated control/bulk queue guard and publication-aware selective repair. Do not duplicate records still waiting in healthy writer queue.
- Desktop bounded 10 MiB flight / 34 MB/s authenticated-wire pacing ceiling; bounded third hedge for isolated interactive traffic during desktop DATA. Cellular policy not replaced.
- Separate bounded CONTROL/DATA receive queues, fair 8-control burst maximum with a waiting DATA record; shallow final session input and cancellation-aware merge. Physical class is scheduling hint only, authenticated decoding unchanged.
- Protected legacy folder reporting no longer claims complete purge. Compact protocol/folder ledger still foundations and fixture tests, not active session-specific carrier.
- Measured encrypted topology and field-service simulation. All latency samples retained during grant growth, not filtered by account count.
- Renamed version RC3 and updated obsolete inherited test (1024-message cleanup threshold no longer exists; actual 288). RC2 baseline independently reproduced that stale test failure. Storage limit unchanged (384 ordinary plus 128 recovery).

## Rejected/insufficient experiments
Small flight achieved ~123–125 ms loaded at ~130 Mbps, fails both criteria. 8 MiB cap failed throughput or latency. Ranking CONTROL during bulk failed repeat. Wider flight + hedging achieved ~126–130 ms but insufficient upload. Directional allocation before receive split attained B in one run, failed repeat (161 ms). All retained comparison evidence in calibration-comparison.csv and fixture/result JSON.

## Remaining limitations
The complete master-plan refactor is not finished: compact framing, session-specific folder naming, durable integrated lifecycle and same-user multi-device support remain unfinished. No claim that 20 ms provider/WAN-adjusted field latency or strict 100 ms target has been solved. Use matching RC3 client and ingress; encrypted exit protocol unchanged from RC2 (`itom-exit/1`), matching build recommended. Test on cleaned non-protected test mailboxes only. No concurrent same-user devices. Keep RC2 rollback.
