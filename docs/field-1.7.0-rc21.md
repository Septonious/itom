# ITOM 1.7.0 RC21 — diagnostic field candidate

## Source identity
RC20 UI branch 4c1e218f891851768eb8c3dde9fd9d8ec0add05e, with RC19 transport ancestry. The newest accessible matched field analysis is RC16 (43dae4919e8f6bbd7651bf3a6f859f18fb008382); RC19's native-TUN synthetic evidence is newer but not field evidence. Main f4e5c7108b904414e914ccdcd19f42d1d58c2de0 records a separate Field 4 research line and is not merged or used as an interchangeable performance baseline. No later matched RC19/20 field traces were recovered.

## Evidence and scope
RC19 home 15s verified goodput 220.74/207.79 Mbps, loaded medians 79.07/77.75 ms, P95 112.93/114.58 ms. Ramp to sustained 200 Mbps 6.5/9.0s; strict gate failed on ramp and allocation assertions. 60s goodput 230.39/204.96 Mbps, P95 108.43/110.97 ms, sustained ramp 13.5s. Cellular 53/34 link averaged 29.49/19.15 Mbps (15s) and 27.55/20.34 Mbps (60s); 97/57 link 46.54/35.13 and 46.87/35.30 Mbps. Mobile loaded P95 299.85–463.78 ms across average phase results. No early guard recovery recorded across repetitions. Peer-side command/publication latency elevated and trial/cooldown cycles present, but causation not established.

## Changes
- Session-local warm resume of previously measured fast path only. Requires recent high capacity, learned full-body baseline, fresh independent CONTROL latency, healthy prior DATA, no active guard, and no guarded pacer. At most 2 MiB initial hint, at most 16 MB/s hinted rate and 24 MB/s retained ceiling. Requires a timely healthy new bulk receipt to accept; hint expires after one second; old peak must be replaced by new delivery samples. Slow/unmeasured paths retain RC19 behavior.
- Relative queue guard requires recent DATA after activation for early recovery; it no longer requires a large current flight (which can prevent release after successful drain). Existing two separated CONTROL observations, healthy bulk RTT, hold period, entry thresholds, and smooth pacing remain.
- Expose warm restart and acceptance counts in session diagnostics. Preserve RC19 rate probing, authenticated account grants, storage reservations, namespace isolation and all security/recovery checks. No speculative scheduler activation or unconditional larger windows.
- RC20 presentation remains the baseline: silver inactive, green connected, red failed, state-gated gradient, slate/cyan/green palette and compact rules. Match Android RC21 and Linux RC21 binaries.

## Qualification
Race-test controller and safety suites, original home short screen (unchanged performance assertions), two repeats per 53/34 and 97/57 mobile 15/60s cell, home 60s comparison, exact revision and signed APK verification. Report actual sink goodput, startup, RTT p50/p95/p99/max, account errors and guard/resume counters; compare with exact RC19 source b2394311c1420133cbe18816658431655eda1adc. Do not equate fixture completion with field acceptance. Do not weaken existing strict home gate or claim that separate idle provider stalls have been solved.
