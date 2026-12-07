# ITOM 1.7.0 RC22 — diagnostic candidate

Source baseline: RC21 7865be76c73e8605ec9ecb0413bc41d42cf8f82d; UI baseline RC20 4c1e218f891851768eb8c3dde9fd9d8ec0add05e. Main f4e5c7108b904414e914ccdcd19f42d1d58c2de0 is a separate Field 4 research line. No merge of that line.

## Evidence

RC19 real Wi-Fi: Speedtest 100/170 Mbps, idle application median 137.1 ms, download median/P95 167.0/313.6 ms, upload median 142.3 ms. No failed probes (320 total). No matched RC21 real-network capture. RC21 native synthetic run 47902783024 completed all nine comparison jobs. 60s home 220.82/237.81 Mbps, loaded medians 78.67/82.13 ms and P95 116.70/107.69 ms. The independent 15s home screen failed with 198.46/154.63 Mbps and ramp 12.5s/not reached. Grant/ownership assertions still fail; do not weaken that gate. Short mobile average 53/34: 27.84/21.045 Mbps (DL/UL P95 337.34/364.07 ms), 97/57: 48.32/33.105 Mbps (DL/UL P95 290.28/332.60 ms). Longer 53/34: 28.11/19.74 Mbps, 97/57: 47.715/35.16 Mbps. These are receiver goodput and arithmetic means of per-run percentiles, not pooled percentiles. Historical RC19 short home 220.74/207.79 Mbps and 60s 230.39/204.96 Mbps. The RC21 trade-off is mixed.

## Changes

- Apply the new-epoch flight allowance before publication, not only after first send. Cold/unvalidated epoch remains at 512 KiB before fresh receipt; warm starts at up to 2 MiB / 16 MB/s only with the existing fresh healthy feedback conditions. Do not copy previous measured rate or probe ceiling into the new estimator.
- Do not cancel a live queue/control guard when a drained flight becomes idle. Guard recovery and moderate discovery gain require an unambiguous new DATA RTT observation, not a retransmitted packet acknowledgement (Karn ambiguity). The existing guarded pacing and queue entry rules remain.
- Preserve RC21 earlier discovery pacing, protected namespace and account ownership. No unconditional account expansion, no disabled safety limits.
- Add a separate fixed configured-account diagnostic matrix for 8/10/12/15 accounts on the mobile fixtures; actual allocated count must match or the diagnostic is invalid. Do not equate this with a production grant override.
- Retain RC20 UI, connected-only accents, gray inactive state and red failure, no purple or decorative dot spacers. Matched RC22 binaries required.

## Qualification

Use exact RC21 and RC22 source/build identities. Run race suites, strict home gate unchanged, repeated native mobile tests, 60s home diagnostics and separate fixed-account tests. Target stable median <125ms, reduced P95, >=200 Mbps home ultimate, sustained ramp <=5s. Treat successful diagnostic execution as different from qualification. Preserve all raw evidence. The verified offline Go 1.27.1 bundle is available; Android SDK/NDK are not part of that archive.
