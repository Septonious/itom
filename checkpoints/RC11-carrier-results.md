# ITOM 1.6.0 RC11 — synthetic carrier checkpoint (2026-11-29)

Status: experimental only, RC10 production defaults retained. Not a release candidate accepted for deployment.

The source changes and test harness are in checkpoints/RC11-carrier-experiments.patch; git apply it at the repository root on the matching RC10 src tree e7c6189fc9704f48c41291dea59aa758a82dc68c. Patch blob 3f59142000dd6c4b87a33a9f258380ccbc742a44. The patch is not applied to this branch's source by default. No CI/build requested.

Actual Go 1.27.1 carrier runs with TLS IMAP, authenticated application traffic and verified HTTPS transfer payloads. 105 experiment subtests completed; three original baseline duplex runs also passed. Numbers below are arithmetic means of three independent repetitions, not pooled P95s. All goodput values are verified application payload Mbps.

| Fixture | Variant | Idle P95 ms | Loaded P95 ms | Goodput Mbps |
|---|---|---:|---:|---:|
| 6 accounts, 3ms, upload | RC10 | 47.17 | 56.37 | 243.33 |
| same | ledger | 47.65 | 47.90 | 244.60 |
| 6 accounts, 3ms, download | RC10 | 48.14 | 72.34 | 231.06 |
| same | ledger | 48.94 | 51.27 | 240.38 |
| 8 accounts, early visibility, 67108864 bytes upload | RC10 | 70.74 | 85.58 | 230.11 |
| same | feedback_coalesce | 69.78 | 64.29 | 235.33 |
| same fixture download | RC10 | 70.97 | 76.42 | 215.04 |
| same | feedback_coalesce | 70.27 | 84.52 | 213.22 |
| 8 accounts, late visibility, 67108864 bytes upload | RC10 | 174.72 | 191.33 | 174.81 |
| same | piggyback_coalesce | 163.05 | 176.83 | 177.89 |
| 8 accounts, early visibility, 134217728 bytes download | RC10 | 70.89 | 80.03 | 196.19 |
| same | piggyback_coalesce | 71.09 | 82.92 | 224.94 |

Early means APPEND commits before a 45ms confirmation delay; late means the delay precedes commit. Both high-delay fixtures inject 10ms FETCH and 5ms Poll delays. These do not establish real provider visibility semantics.

Do not enable ledger batching, polling backoff, parallel feedback, coalescing changes or piggyback globally based on these results. The ledger improvement regressed the higher-delay short upload; full polling backoff raised idle latency; parallel feedback + shorter coalesce regressed reverse and late visibility; piggyback + shorter coalesce is promising for throughput but remains unqualified and slightly raises mean loaded P95 in the larger download. Late-visibility upload remains below 200Mbps. No final field-performance claim.

18 existing targeted regression tests passed (6 tests x 3), and go test ./v160 passed. These are checks of the default configuration, not exhaustive race/failure coverage of experimental paths.

Reproduce in src/mailstream, with the offline Go toolchain and module cache restored:
    ITOM_RC11_PROFILE=early ITOM_RC11_MODE=upload ITOM_RC11_SIZE_MIB=64 GOMAXPROCS=2 GOFLAGS=-p=1 go test -v . -run '^TestRC11CarrierExperiment$/^(baseline|feedback_coalesce)$' -count=3

Next: isolate piggyback from the coalescing change under larger directional transfers, verify real provider publish visibility, then retest full matrix before any new field build.
