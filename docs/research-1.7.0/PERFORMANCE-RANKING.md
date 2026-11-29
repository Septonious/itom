# Performance rankings — field versus synthetic

No release is accepted as a 1.7.0 implementation base. Rankings describe recovered evidence, not release recommendations. This is a retrospective calculation; no new tests were run.

## 1. Field ranking (evidence tiers, not a controlled league table)

A = strongest documented lifetime field throughput/stability references; B = connected load captures or substantial traffic, ranked qualitatively by usefulness, balance, latency and completeness; C = idle only; D = severe degradation; E = documented hard failure; U = insufficient or ambiguous evidence. Within B, order is an editorial judgment, not a calibrated score: native peak counters cannot be equated to verified sink throughput. Historical tests span different provider infrastructure, networks, exits, workloads and metrics. Different captures may overlap. No field group establishes today's simultaneous gates. Values are sampled P95 unless explicitly labeled raw; peaks are not sustained throughput.

| Rank/tier | Revision | Field evidence | Caveat |
| --- | --- | --- | --- |
| A1 | 1.1.5 | Reported field acceptance; 290/340 Mbps peaks, ~200 ms loaded; no line disconnects in reported use. | Strongest historical stability evidence, fails current latency objective. No comparable common screen. |
| A2 | 1.1.7 RC2 FIX3 | Reported 355/359 Mbps speedtest, 202 ms idle and 224/220 loaded; storage pressure associated with worse P95. | High-throughput reference; poor latency; overlapping captures and uncertain exact field identity. |
| B1 | 1.5.1 RC16 | Observed peaks 314/197 and 249/221 Mbps in two substantial sampled sessions; P95 166.6/170.0 ms; another 8-sample session 333.6 ms. | Useful but asymmetric and inconsistent; native rates not verified exit goodput. |
| B2 | 1.5.1 RC7 | Historical native peaks 263/250, sampled P95 179.2 ms; latest matched-exit speedtest 101/128 Mbps, P95 189.5, max 206, survived. | Retest rejects prior base decision; earlier apparent 490/539 native peaks excluded as tunnel goodput. |
| B3 | 1.5.1 RC17 | Observed peaks 222/220 Mbps, P95 255.2 ms. | Throughput evidence stronger than idle-only cases; loaded tails fail. |
| B4 | 1.1.7 RC3 | Sampled P95 219.8–236.2 ms in five nonempty segments; native peaks up to 379/385. | Different tests, overlapping segments; detached-collector fix local only. |
| B5 | 1.2.5 RC3 (reported ID) | P95 207/217 ms; native peaks up to 243/275. | Exact DEV11 build unknown. |
| B6 | 1.5.1 RC1 | P95 214 ms; native peaks 382/177. | Asymmetric, native peak only. |
| B7 | 1.5.1 RC2 | P95 209.1 ms; native peaks 329/172. | Asymmetric; one empty segment. |
| B8 | 1.6.0 RC4 | P95 247.6 ms; native peaks 210/176. | Connected, misses current gates. |
| B9 | 1.6.0 RC3 | P95 219 ms; native peaks 196/163. | Connected, misses current gates. |
| B10 | 1.6.0 RC2 | P95 258.7 ms; native peaks 195/163. | Connected, misses current gates. |
| B11 | 1.5.1 RC3 | P95 201.85 ms; native peaks 103/234. | Asymmetric; network conditions differ. |
| B12 | 1.5.1 RC14 | P95 368.5 ms; native peaks 174/155. | Unstable. |
| C1 | 1.6.0 RC1 | P95 149.35 ms; no meaningful load. | Idle evidence only, cannot rank with load tests. |
| C2 | 1.6.0 RC10 | Successful startup 3.07 s; steady-state P95 188.75 ms; full capture 209.3 ms. | Idle only, misses latency gate. |
| D1 | 1.5.1 RC15 | P95 218.4 ms in prior whole-capture filter; native peaks 46/0.23. | Throughput collapse; synthetic exact deployed source missing. |
| D2 | 1.5.1 RC9 | P95 566.45 ms; native peaks 13/59. | Major degradation. |
| D3 | 1.5.1 RC13 | P95 608.8 ms; native rates below 0.1 Mbps in positive connected samples. | Sparse usable samples. |
| D4 | 1.5.1 RC11 | P95 975.6 ms (whole-capture filter), 981.8 in 17-sample segment; ~0.25/0.23 Mbps. | Severe degradation. |
| D5 | 1.5.1 RC12 | P95 4208 ms; error INVALID_METRICS. | Failed. |
| E1 (tie) | 1.6.0 RC5–9 | Startup failures (NOISE/PATH); no connected samples. | No field performance rank within tie. |
| E1 (tie) | 1.6.0 RC11 | Terminated before load; raw successful probes P95 226.14 ms; sampled whole capture 236 ms. | Hard reliability failure. |
| U | 1.5.1 RC6 | No positive connected samples in recovered segments. | Insufficient evidence; do not infer a specific failure. |
| U | 1.5.1 RC20/21/23 | Revision aliasing and missing raw evidence; RC23 field collapse summarized in archive. | Not independently rankable. |
| U | 1.5.0 RC8, 1.0.0 RC2, other older field references | Historical field-usable designation or relative preference, not comparable numeric measurements. | Retain evidence; no global ordinal. |

Older FIELD46/48 and 0.9.2 Rev1 measured severe low-speed/high-RTT degradation; they are historical negative controls rather than comparable modern trials. Other releases without sufficient quantitative field evidence remain unranked. Do not infer success from release labels or absent failures.

## 2. Matched synthetic ranking: early visibility

Previously executed RC12 production-path screen, 3 repeats per snapshot, direct exit, same workload and local TLS IMAP fixture. The narrow per-run gate counts simultaneous > or ≥ 200 Mbps as recorded by the original gate and idle/download/upload P95 below 100 ms; it does not include every burst, max RTT, account or correctness condition. Preserve the original gate count rather than recompute it from rounded averages. Ranking policy chosen for this review: completion count descending, narrow gate pass count descending, then ascending worst ratio = max(idle/burst/DL/UL/post mean P95 divided by 100, 200/min(mean DL, mean UL)); ties by minimum directional throughput descending then name. A ratio ≤1 is only a summary of averages, not qualification. Startup is shown but not used as tie-break. All 3 trials per listed row completed. P95 values are means of individual P95s, not pooled percentiles. Exact source identities are ranked separately from intermediate snapshots.

| Rank | Revision | Identity | Narrow gate | Startup ms | Idle P95 | Burst P95 | DL P95 | UL P95 | Post P95 | DL Mbps | UL Mbps | Worst ratio |
| --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- |
| 1 | 1.6.0 RC8 | exact | 3/3 | 549.09 | 52.54 | 49.74 | 60.12 | 74.92 | 50.03 | 225.37 | 223.81 | 0.894 |
| 2 | 1.6.0 RC6 | exact | 3/3 | 545.83 | 53.80 | 52.92 | 67.61 | 73.19 | 48.72 | 223.62 | 219.00 | 0.913 |
| 3 | 1.6.0 RC10 | exact | 3/3 | 584.75 | 72.44 | 94.16 | 55.27 | 68.60 | 47.61 | 228.02 | 219.28 | 0.942 |
| 4 | 1.6.0 RC7 | exact | 2/3 | 553.00 | 51.38 | 49.30 | 61.68 | 83.04 | 48.35 | 226.25 | 221.43 | 0.903 |
| 5 | 1.6.0 RC9 | exact | 2/3 | 506.77 | 51.73 | 50.72 | 69.49 | 78.37 | 48.68 | 218.89 | 221.98 | 0.914 |
| 6 | 1.6.0 RC5 | exact | 2/3 | 529.39 | 74.38 | 49.59 | 74.71 | 72.88 | 48.06 | 213.46 | 219.17 | 0.937 |
| 7 | 1.6.0 RC11 | exact | 2/3 | 543.16 | 84.76 | 103.66 | 65.91 | 62.39 | 48.15 | 228.11 | 224.54 | 1.037 |
| 8 | 1.5.1 RC14 | exact | 0/3 | 1370.68 | 61.60 | 106.08 | 54.03 | 46.59 | 69.96 | 201.57 | 174.98 | 1.143 |
| 9 | 1.5.1 RC20 | exact | 0/3 | 1265.22 | 51.76 | 119.05 | 34.96 | 42.30 | 57.43 | 208.32 | 173.75 | 1.190 |
| 10 | 1.6.0 RC4 | exact | 0/3 | 1469.66 | 53.50 | 63.37 | 31.59 | 42.79 | 52.40 | 174.69 | 162.78 | 1.229 |
| 11 | 1.6.0 RC2 | exact | 0/3 | 1396.34 | 49.31 | 124.09 | 57.79 | 36.37 | 52.87 | 205.79 | 159.87 | 1.251 |
| 12 | 1.5.1 RC16 | exact | 0/3 | 1298.11 | 68.21 | 117.32 | 46.82 | 39.95 | 56.95 | 191.34 | 159.73 | 1.252 |
| 13 | 1.5.1 RC12 | exact | 0/3 | 1316.10 | 48.99 | 127.97 | 41.49 | 50.85 | 42.83 | 192.05 | 174.14 | 1.280 |
| 14 | 1.6.0 RC3 | exact | 0/3 | 1478.34 | 35.29 | 123.11 | 61.43 | 44.08 | 38.23 | 180.03 | 151.70 | 1.318 |
| 15 | 1.5.1 RC13 | exact | 0/3 | 1395.02 | 44.53 | 133.50 | 54.00 | 44.52 | 77.92 | 169.59 | 175.53 | 1.335 |
| 16 | 1.5.1 RC23 | exact | 0/3 | 1393.58 | 35.02 | 136.10 | 58.58 | 56.66 | 98.42 | 174.67 | 165.37 | 1.361 |
| 17 | 1.5.1 RC11 | exact | 0/3 | 1348.74 | 34.32 | 148.47 | 75.25 | 40.79 | 96.41 | 209.76 | 181.12 | 1.485 |
| 18 | 1.6.0 RC1 | exact | 0/3 | 1426.44 | 45.48 | 156.51 | 38.17 | 39.98 | 22.97 | 203.82 | 159.74 | 1.565 |
| 19 | 1.5.1 RC17 | exact | 0/3 | 1339.18 | 52.56 | 156.23 | 159.68 | 37.76 | 64.11 | 178.32 | 162.15 | 1.597 |
| 20 | 1.5.1 RC9 | exact | 0/3 | 1374.38 | 45.27 | 161.64 | 51.20 | 36.46 | 49.50 | 196.96 | 185.94 | 1.616 |
| 21 | 1.5.1 RC7 | exact | 0/3 | 1321.44 | 56.12 | 162.04 | 47.89 | 39.03 | 43.28 | 186.30 | 188.23 | 1.620 |
| 22 | 1.5.1 RC21 | exact | 0/3 | 1285.85 | 62.12 | 199.94 | 50.55 | 41.92 | 29.82 | 195.19 | 140.78 | 1.999 |

### Intermediate snapshots (not deployed RC identities)

| Rank | Revision | Identity | Narrow gate | Startup ms | Idle P95 | Burst P95 | DL P95 | UL P95 | Post P95 | DL Mbps | UL Mbps | Worst ratio |
| --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- |
| 1 | 1.5.1 RC15 intermediate | intermediate | 0/3 | 1358.92 | 51.62 | 131.55 | 60.48 | 67.17 | 61.10 | 202.87 | 183.25 | 1.316 |
| 2 | 1.5.1 RC12 intermediate | intermediate | 0/3 | 1368.61 | 63.28 | 152.35 | 56.34 | 50.29 | 47.64 | 173.17 | 178.41 | 1.523 |
| 3 | 1.6.0 RC3 intermediate | intermediate | 0/3 | 1343.57 | 30.64 | 179.67 | 45.31 | 55.66 | 27.72 | 167.44 | 169.19 | 1.797 |
| 4 | 1.5.1 RC14 intermediate | intermediate | 0/3 | 1361.47 | 22.05 | 203.12 | 56.35 | 35.75 | 64.34 | 186.77 | 172.09 | 2.031 |

## 3. Matched late-visibility ranking

Same workload with delayed mailbox visibility; 3 trials per row. All failed the narrow gate. Same scoring; no inference about actual field service timing.

| Rank | Revision | Identity | Narrow gate | Startup ms | Idle P95 | Burst P95 | DL P95 | UL P95 | Post P95 | DL Mbps | UL Mbps | Worst ratio |
| --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- |
| 1 | 1.6.0 RC11 | exact | 0/3 | 921.55 | 174.92 | 189.43 | 158.65 | 156.03 | 137.38 | 153.24 | 158.69 | 1.894 |
| 2 | 1.6.0 RC10 | exact | 0/3 | 1007.92 | 181.49 | 202.85 | 189.40 | 151.09 | 138.63 | 142.32 | 154.08 | 2.028 |
| 3 | 1.5.1 RC7 | exact | 0/3 | 1752.39 | 112.27 | 203.61 | 140.60 | 119.32 | 113.81 | 173.31 | 157.75 | 2.036 |
| 4 | 1.5.1 RC16 | exact | 0/3 | 1712.06 | 109.64 | 207.13 | 165.34 | 117.40 | 111.99 | 165.87 | 158.11 | 2.071 |

## 4. Other historical synthetic evidence — not numerically pooled

| Revision/experiment | Observed result | Interpretation |
| --- | --- | --- |
| 0.9.2 Rev2 | Single third tail 99 Mbps; multi timed out | Failed historical 100 Mbps gate |
| 0.9.2 Rev9 | Single UL/DL 100.987/82.623; multi 79.814/62.399 Mbps | Failed |
| 0.9.2 Rev10 | 1.088 s normal/1.233 s race correlated recovery | Correctness/recovery only |
| 1.1.5 | 181 s video fault fixture, 348 verified segments | Strong isolated stability |
| 1.5.0 RC15 | Controlled application burst max 193.947 vs 293.490 (RC8) and 337.571 (RC14) ms | Better than controls, not current latency pass |
| 1.5.0 RC19 | 350/345 Mbps sustained, control max 207.6 ms | Historical strict max gate failed |
| 1.5.0 RC20 | 345.8/343.7 Mbps sustained model; combined application max 416.1 ms | Throughput strength, severe tails |
| 1.5.1 RC1 queue experiment | 359.4/374.4 Mbps sustained; post-load account P95 173.667 ms | Failed prior 150 ms account gate |
| 1.5.1 RC16 independent-feedback | 32/32 cellular checks; repeat home latency regression | Conditional recovery success |
| 1.6.0 RC5 independent-I/O | UL 235.469 Mbps mean 74.182/P95 107.439; DL 229.537 mean 71.238/P95 101.618 | Both sustained P95 failed 100 ms |
| 1.6.0 RC11 piggyback/coalescing | Early 134.2 MB DL 224.94 Mbps, P95 82.92; late UL 177.89 Mbps/P95 176.83 | Not the same fixture as common screen; field build failed |

## 5. Cross-comparison

The early-visibility leaders RC6/8/10 each passed the narrow screen 3/3, yet RC6 and RC8 failed field startup and RC10 had high idle RTT. RC11 improved short synthetic throughput while failing the real session. The exact 1.5.1 RC7 and RC16 retained advantages in particular latency phases but failed the contemporary speed gate; their real results do not qualify either. No late-visibility row qualified. The 74.18/71.24 ms figures are RC5 synthetic mean RTTs, not historical RC7 field measurements.

Source basis: private lifetime report, CLIENT-SEGMENT-SUMMARY.csv, RC12 evidence (synthetic-averages.csv, synthetic-trials.csv, SOURCE-MANIFEST.csv, field-comparison.csv), RC11 experiment status, 1.5.0 build ledger, original speedtest and exit-counter captures. Publicly reachable provenance: [1.1.5 release](https://github.com/Septonious/itom/releases/tag/v1.1.5), [1.5.0 RC19](https://github.com/Septonious/itom/releases/tag/v1.5.0-rc19), [1.5.0 RC20](https://github.com/Septonious/itom/releases/tag/v1.5.0-rc20), [historical RC7 commit](https://github.com/Septonious/itom/commit/598a048b5addeace7ad7c08f3531688ebc8a70be), [RC10](https://github.com/Septonious/itom/tree/field/itom-v160-rc10), [RC11](https://github.com/Septonious/itom/tree/field/itom-v160-rc11). Full source identity and raw logs remain in the private archive; see HISTORY.md at repository root. No new performance claims.
