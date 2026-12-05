# RC3 continuation checkpoint — 2026-12-05

## Decision and restart point
The missed-notification CONTROL reader correction is retained, not reverted. The preferred continuation point is experimental commit `c055f4cfc6ae282d7dbd31c35c697376a373c9bc`, default-disabled src tree `56ee3c7e97c881143631d08b1c1c2d0894b1e24a`. The active benchmark overlay has src tree `79edb7cfaf61c767eab5e528ce84ab715c2832fb`. Resume from isolation-enabled-source.zip for reproducing the measured candidate, or isolation-source.zip for the default-disabled production-development experiment. The latest experimental branch HEAD `b15610166a4c1145970c6a94c4447f54172a0e9f` contains later rejected policies; do not promote it just because it is newer. Main remains `f4e5c7108b904414e914ccdcd19f42d1d58c2de0`. RC3 development src remains `de03eafa09d6575cf86bde603d2485f7f5ad949f` at `63a154faed40105144e2eb212eb68a420a13e30b` before this report. Source retains the RC2 version label. No full local qualification, packaging or new field evidence.

## Notification fix verification
Original audited reader commit `4ef1ff0b79152ece012714a4118841f55fb4c38c`. Both preferred and latest experimental commits retain identical Git blobs for compact_mailbox.go (`deb601ce109cdce7de1d8dc4d6cf79dde0fdcec5`) and compact_audited_idle_test.go (`ec900802a40bbb894443cddc02e262b7f830f299`). Ten repeated TLS IMAP race-enabled matched missed-EXISTS tests passed. Mean committed-message discovery delay 122.72 -> 1.70 ms (98.6% lower). The active isolation benchmark enables the audited quiet CONTROL notification policy. No claim that this is a 121 ms end-to-end RTT improvement or that it is enabled on main. The later DATA-reader notification extension failed two rotation tests and is excluded from preferred checkpoint.

## Completed sustained late-visibility sequential pair
Same provider binary, modeled 500/500 Mbps link, 15 accounts ordered grant a01–a08, native-TUN, TLS IMAP LITERAL-, encrypted exit modeled 20 ms, 8 streams, 60s offered per direction, at least 30s idle observation, 250 ms pinned schedule, 12 post-load probes. One run per arm, no failed or invalid probes. Sink goodput includes ramp and drain. No completed duplex pair; batch stopped at user checkpoint request. Model not real field provider. Previous two-repeat short-screen comparisons and later 60s pair are distinct; do not pool.

| Metric | Baseline | Isolation | Delta |
|---|---:|---:|---:|
| Idle application median (ms) |180.770|170.905|-9.865|
| Idle application P95 (ms) |267.864|193.392|-74.472|
| Download application median (ms) |208.923|200.700|-8.223|
| Download application P95 (ms) |297.830|281.943|-15.887|
| Upload application median (ms) |199.511|202.818|+3.307|
| Upload application P95 (ms) |307.187|301.708|-5.479|
| Download Mbps |200.595|201.29|+0.70|
| Upload Mbps |191.31|193.55|+2.24|
| Pinned idle P95 (ms) |271.076|266.337|-4.739|
| Pinned download P95 (ms) |321.308|353.744|+32.436|
| Pinned upload P95 (ms) |340.089|348.242|+8.153|
| Download max receiver gap after ramp (ms) |126.137|121.592|-4.545|
| Upload max receiver gap after ramp (ms) |286.475|154.511|-131.964|

**Promotion gate remains failed**: idle median gain <25 ms, upload median and loaded pinned P95 regressed; upload still <200 Mbps. One sustained matched pair is useful but not proof of repeatability. Idle P95 reduction and throughput recovery are significant. Do not mix with the previous short experiment's -26.34 ms median figure.

## New local experiment evidence
27 completed native/TLS IMAP runs (25 short screens and 2 sustained), 8,363 successful application/account samples, zero failed or invalid samples in reported phase distributions. See continuation-results.csv for every run. Matched late short baseline mean of two runs: idle median/P95 188.25/269.84, DL/UL application P95 287.90/296.25, pinned idle P95 228.49ms, goodput 190.02/176.40Mbps. Isolation mean: 168.37/190.05, 298.45/290.97, pinned idle 251.02ms, goodput 193.28/189.18Mbps. Earlier candidate best late single screen is contextual, not a paired repetition.

- `4ef1ff0`: audited notification entry and watchdog. 10 matched missed-notification passes, active carrier tests passed.
- `023b99d`: idempotent receipt pipeline lets pinned publication take independent second tag, not urgent slot ACK. Active suite 25 passes; earlier cleanup failure retained.
- `c055f4c`: correct physical-account protection for cross-role hedge, not a DATA lane index alias. Active suite 18 passes, no failures.
- `b9b48ea`: soft receipt reservation, 21 active passes. Reject performance: late download/upload P95 342.84/351.99ms vs 287.90/296.25 control.
- `b156101`: single quiet DATA-primary instead of duplicate publication, 24 active passes. Reject performance: slow idle improvement and severe pinned upload outlier in early model.
- Unpushed DATA IDLE extension: 16 passes and 2 failures in targeted group (MAILSTREAM_CLOSED during rotation). Preserve as rejected source snapshot, not release work.

## Next steps
Continue from isolation, keep audited CONTROL correction intact. Analyze loaded pinned tails by physical-account publication/receipt pressure, distinguish provider commit/visibility and local wait. Retest any isolated correction locally, then five paired 60s sequential and duplex repeats on both visibility models, slow-link, mobile, rotation and ambiguous dual-tag recovery. Require sustained >=25 ms median reduction with no regression in loaded latency, pinned tails, throughput, integrity, stalls or failed probes. Run all local Go race suites and Python qualification before Actions; no full suite in CI. Do not change acceptance thresholds or assume synthetic results establish field improvement.

## Reproduction files
Archive contains 14 exact src snapshots (including default-disabled and active benchmark overlays, and rejected DATA extension), identity manifest, runner scripts, source export script, local test logs, completed per-run manifests/status/results, endpoint traces (including rotated .1 files), and per-file SHA256 manifest. The best-source.zip local tree is an overlay and not verified identical to the referenced older commit. Binary digests are retained in run manifests; compiled binaries, offline toolchain, provider config/credentials/state and databases are omitted. Use archived Go1.27.1 offline bundle. Restore runner paths if extraction location changes. No background job remains running.