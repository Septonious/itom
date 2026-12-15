# Stage II native home screening and exit review

**Decision on 13 December 2026 — retain the UDP exit, hold RC1.** The current code is [4c7836c7761a7f058bcdaba4b7e149c94a34cc0a](https://github.com/Septonious/itom/commit/4c7836c7761a7f058bcdaba4b7e149c94a34cc0a). All 14 hosted short jobs missed at least one requirement under each policy. Both revised paired jobs kept every successful application and path sample below 200 ms. One probe failed. The direct jobs still had post-load path peaks above 200 ms. These are native local simulations on hosted workers. No physical phone, live mailbox, production exit or public speed test was used.

## Why the first QUIC design stalled

A reliable QUIC stream needs both stream and connection credit. The initial paired code at [b7acbad9](https://github.com/Septonious/itom/commit/b7acbad9) advertised 512 KiB per stream and 4 MiB per connection. Eight full unread streams could consume exactly 4,194,304 bytes. Congestion control and independent stream sequence numbers cannot unblock a ninth sender with no connection credit.

The first two paired runs had download RTT peaks of 723.838 and 831.820 ms at the application. In each, a delayed adaptive probe began about 2.25 s into download. Direct controls on that revision peaked at 129.067 and 112.592 ms during download. The [local regression test](../../src/core/relay/quic_test.go) filled eight destination streams, left them unread and opened a normal ninth TCP destination. Both initial attempts hit the one-second deadline. With 8 MiB of initial connection credit, five successive attempts passed. The ceiling remains 16 MiB and the per-stream bound remains 512 KiB. No reserved priority, special response or separate route is used for probes. Resources for more than eight blocked flows remain finite.

The revised paired jobs reached 212.359 / 224.854 and 223.239 / 197.236 Mbps. The highest application download RTT went to 129.307 and 131.764 ms, with p95 of 107.500 and 105.797 ms. See the complete distributions below. The reproduction establishes a credit starvation mechanism. The two pairs of CI jobs lack per-frame credit logs, ran on separate workers and also include changes to cancellation and overload handling. They do not prove that every spike came from that mechanism or that QUIC always beats TCP.

## What still fails

* **Paired trial 3** reached the strict sustained download rate at 6.5 s. A pinned download probe on a05 failed at run time 65,294 ms. The summary preserved the failure as a null RTT, with no error subtype. No latency is imputed. Two post-load account tails also missed the quiet limit. The sampled grant included a10.
* **Paired trial 4** reached the strict upload rate at 11 s and the conditional upload rate at 6 s. The full upload rate was below 200. Under the latency policy a02 upload p95 reached 152.828 ms and a07 had a 107.809 ms median in a 500 kbps burst. All 1,048 path observations succeeded.
* **Direct controls** exceeded 200 Mbps in both directions. Neither sustained the upload target by 5 s. The first job exceeded 200 ms on the post-load adaptive path. The second exceeded 200 ms on post-load a02 and a05. There were no capture drops. Opportunities skipped by the live scheduler are listed separately.
* **Next investigations** should retain the bounded failure code and elapsed duration on failed path samples, correlate a transition out of bulk with cleanup, receipts and open stream count, then separate time waiting on provider publication from time blocked by QUIC credit. Keep all missed samples and the actual negotiated account names. Repeat the longer and cellular workloads before proposing field use.

## Measurement contract

The [native workflow](https://github.com/Septonious/itom/blob/4c7836c7761a7f058bcdaba4b7e149c94a34cc0a/.github/workflows/itom-2-native-home.yml) runs the real Go client and server, native TUN frontend, a generated TLS mailbox service and loopback origins with Go 1.27.1. The 500 Mbps symmetric home profile uses a 1 Gbps peer. There are 15 configured accounts, eight negotiated, 32 active client lines, LITERAL−, two cycles of three-second bursts at 100 and 500 kbps and 2 and 5 Mbps with idle returns, then eight-stream download and upload phases, each with a 15-second send interval. Exit trials use a generated version 2 pairing on UDP loopback. The exit hop adds local encryption, processing and flow control. It does not model a remote exit's propagation delay. Hosted CPU scheduling, TLS, serialization, TCP recovery and drain time all matter. The earlier [77.30 Mbps result](rc1-evidence.md) on a different host cannot serve as a controlled baseline for this comparison.

Each [policy](../../src/qualification/home_gate.py) evaluates both directions in the same session. Full goodput uses verified bytes × 8 divided by elapsed phase seconds and 1,000,000. The post-ramp window must independently meet the rate. Both policies require a sustained ramp by five seconds, correct grant and physical admission, complete transfer, valid adaptive and pinned exit evidence, and no RTT above 200 ms. A marked worker failure or dirty checkout invalidates the run. The two thresholds are evaluated at full precision. For example, 199.995768 Mbps misses 200 even if a two-decimal display rounds up.

| Policy | Goodput and ramp | Median by series | p95 by series |
|---|---|---|---|
| Strict | Above 200 Mbps | Below 125 ms | At most 150 ms outside bulk |
| Conditional low latency | At least 150 Mbps | At most 100 ms | At most 150 ms throughout |

The lower rate is conditional on excellent latency. These are conservative operational interpretations. No mixing of directions, best accounts or separate trials. The one post-ramp window in each short phase cannot establish sustained 60-second performance. A pass of a short policy alone would still leave long-duration, LITERAL+, service-delay, cellular, independent demand, physical device and owner gates open.

## Checkpoints and regressions

* [80dc209c](https://github.com/Septonious/itom/commit/80dc209c) added the two-policy screen with the original historical evaluation retained. Eleven Python gate tests passed. [d6e5d1ff](https://github.com/Septonious/itom/commit/d6e5d1ff) kept the pending map authoritative while maintaining six ordered queues. Insertion and removal use constant work. Due selection scans linearly with pointer revalidation. For 960 entries and 480 due, the median of three local benchmark runs went from 123,961 ns/op for sorting to 13,333 ns/op for ordered scanning, both with zero reported allocations. Sort ranged from 99,246 to 215,674 ns/op and ordered from 10,510 to 14,957. This measures the selection loop only. Two consecutive healthy rate intervals allow a bounded 1.5× rate increase.
* [f4f84db6](https://github.com/Septonious/itom/commit/f4f84db6) tested legacy pairing and corrected final credit drain. Its listed speed job used direct egress. The owner's subsequent UDP-only decision superseded the old TCP protocol, its additional credit frames and the 1.7 interop runner. The old implementation and evidence remain in history.
* [b2dcc1d3](https://github.com/Septonious/itom/commit/b2dcc1d3) rotated equal interactive candidates over eligible grants and removed allocations during writer ranking. Earlier equal-writer expectations required correction. [418d08c3](https://github.com/Septonious/itom/commit/418d08c3) deferred optional collection under incoming traffic and allowed a bounded 1.65× first step only with corroborated healthy delivery. The second direct run missed the strict gate solely on a01 post-load p95. The first missed multiple checks. This is insufficient repeatability.
* [ae27b383](https://github.com/Septonious/itom/commit/ae27b383) added confirmed exit removal. [b7acbad9](https://github.com/Septonious/itom/commit/b7acbad9) replaced the inter-server relay with pinned QUIC over UDP and added paired jobs. During development a listener-only shutdown stranded active streams and caused timeout failures. Cancellation now reaches accepted connections and origin sockets. [4c7836c7](https://github.com/Septonious/itom/commit/4c7836c7) fixed the eight-flow credit failure, isolated busy resets, added packet counters, tested blocked UDP with a TCP listener on the same port and invalidated old routing checks. See [protocol, limits and manager](quic-exit.md).
* During development, one partial manager build failed while the CLI was being edited. Two earlier instrumented mailstream HTTPS tests hit their deadlines under contention. The isolated test on b2dcc1d3 passed under the original timeout. Three local echo values had min / median / p95 / max of 3 / 8 / 13 / 13 ms. A concurrent native burst test also timed out in an earlier run. Isolated repeats passed. These are recorded as failed attempts, without attributing them solely to host contention. The full mailstream suite passed at d6e5d1ff. Later checks of the scheduler and recovery cases are narrower.

## Verification at 4c7836c7

* [Standalone CI](https://github.com/Septonious/itom/actions/runs/49134766297) passed all 19 shared checks, 402 tests and 8 fuzz seed suites. The [report](results/4c7836c7761a.md) and [manifest](results/4c7836c7761a.json) identify the exact tree. Independent demand was outside that run. Engine `0569abfd867359de40e38df205739b0190e3f4f6` is unchanged. The earlier [independent replay](results/80f2ce2279ac-demand.json) missed 147 of 420 cases. This remains an open gate.
* [Integrated build and Android 15 launch](https://github.com/Septonious/itom/actions/runs/49134766346) passed. The test APK contains arm64-v8a native libraries only. Source and manifest checks passed locally. The Linux amd64 executable was byte-identical to an independent local build. Its exit-only menu made a fresh temporary pairing. The CLI reached the authenticated internal target on loopback with a separate TCP listener occupying the same port. No service installation, removal or field release took place.
* Local `go test -mod=readonly -count=1 -p=2 ./...` and `go vet -p=2 -mod=readonly ./...` passed from each of `src/core`, `src/native` and `src/qualification`. The [relay and VPN race commands](quic-exit.md#offline-verification) passed three and two repetitions respectively. The native child proved paired HTTPS integrity, direct DNS, SOCKS authentication and end-to-end UDP. The relay loss test dropped every 47th outgoing packet above 950 bytes on a local socket. A development run dropped 51 of 2,431 such packets while returning two byte-exact 1,500,000-byte responses with a connection replacement between them. The test also checks TCP half-close. It does not impose loss on a live provider.
* The two shuffled scheduler batches and a serialized repeat each timed out once in the initial four MiB HTTPS echo of `TestIdleWriterEOFDoesNotPermanentlyRetireAccount` with race instrumentation. These happened before either simulated EOF. The five-second HTTP deadline remains intact. Video recovery passed all three runs with 115, 104 and 109 verified segments, retaining both selected readers. The same idle-writer test alone passed three times normally and three with race instrumentation at the original deadline. The three batch failures remain unresolved. No data race was reported.

| CI build item | SHA-256 |
|---|---|
| Package | `80db41eaa44d6b1a792c0a76a3f95dd48a46542ed215488c2d11c705e1344fdc` |
| Linux amd64 | `8b7dd820d776dc225de342903deebdc4b697867301efd877fb3498baf8c7b4a1` |
| Android ARM64 test APK | `d893f324a3a189fe8ee28c1d68e1f3452deb9cc3200b4ad69bdbb5f7b2a055e8` |
| Standalone bundle | `f2b8fdb36ea9ab3f360777aa71ab0deaff341152cc0a73977c54bbae70692a66` |

### Repeat the native screen

Use a clean checkout, matching Go toolchain and separate, previously nonexistent output directories. Fetch dependencies before running with the module proxy disabled. Preserve the nonzero exit and `screen.json` after any policy miss. Run both routes twice in separate jobs. The workflow retains failed reports.

```sh
cd src/qualification
export GOWORK=off PYTHONDONTWRITEBYTECODE=1 GOMEMLIMIT=768MiB
go mod download
export GOPROXY=off
python3 -m unittest test_home_gate test_stage2_gate
out=$(mktemp -d)
python3 stage2_screen.py "$out/direct" --expected-revision itom-2-0-rc1
python3 stage2_screen.py "$out/paired" --expected-revision itom-2-0-rc1 --encrypted-exit
```

All 14 records use provider source tree `17342cfdfa1fba52600de074d8d82bc6efc516e1`. The worker tree changed from `2b714640b000b0573c1d3a8cb9105e0c420f6bc9` to `74112f26a41c7f77aaed3cb60c6aae7e34c232d3` at b7acbad9. Each archived JSON retains the complete workflow summary, reformatted, plus an `evidence` object with the run, trial and original file hash. Independently recomputed all 28 full rates and 10-second windows, cross-checked byte totals, and reconstructed 1,080 path distributions from the ten jobs containing individual samples. The four earlier jobs contained summaries only. Application samples are available as distributions in these artifacts. P95 and p99 use nearest rank.

## Native trial register

Each source link opens the complete screen record with the exact source SHA, executable hashes and both failure lists. The route links open the corresponding workflow. Trial numbers identify separate jobs. Rates are decimal Mbps in download / upload order. The 10 s window covers seconds 5–15. Ramp times are seconds to the end of four consecutive qualifying half-second buckets. A dash means no such interval. A zero in either failure column would mean a pass of that short policy.

| Source and trial | Route | Full phase | 10 s | Ramp 200 | Ramp 150 | Misses strict / latency |
|---|---|---:|---:|---:|---:|---:|
| [80dc209c-1](results/native-home/80dc209c-1.json) | [Direct](https://github.com/Septonious/itom/actions/runs/49130520371) | 211.020 / 194.689 | 242.5 / 220.7 | 6.5 / 11.0 | 4.5 / 5.5 | 3 / 1 |
| [d6e5d1ff-1](results/native-home/d6e5d1ff-1.json) | [Direct](https://github.com/Septonious/itom/actions/runs/49131088785) | 225.410 / 210.977 | 245.3 / 241.5 | 4.5 / 5.5 | 3.0 / 5.0 | 2 / 3 |
| [f4f84db6-1](results/native-home/f4f84db6-1.json) | [Direct](https://github.com/Septonious/itom/actions/runs/49131967515) | 224.104 / 219.726 | 241.9 / 250.2 | 5.0 / 5.5 | 3.0 / 5.0 | 5 / 6 |
| [b2dcc1d3-1](results/native-home/b2dcc1d3-1.json) | [Direct](https://github.com/Septonious/itom/actions/runs/49132303275) | 195.147 / 215.674 | 240.4 / 242.7 | 8.0 / 6.0 | 6.5 / 5.0 | 6 / 5 |
| [418d08c3-1](results/native-home/418d08c3-1.json) | [Direct](https://github.com/Septonious/itom/actions/runs/49132887277) | 208.940 / 207.473 | 243.8 / 234.6 | 8.0 / 5.5 | 6.0 / 5.0 | 6 / 6 |
| [418d08c3-2](results/native-home/418d08c3-2.json) | [Direct](https://github.com/Septonious/itom/actions/runs/49132887277) | 222.771 / 229.684 | 246.2 / 252.6 | 4.5 / 5.0 | 4.5 / 3.5 | 1 / 3 |
| [b7acbad9-1](results/native-home/b7acbad9-1.json) | [Direct](https://github.com/Septonious/itom/actions/runs/49134266894) | 228.384 / 208.070 | 244.8 / 249.1 | 4.0 / 8.0 | 3.0 / 6.0 | 5 / 7 |
| [b7acbad9-2](results/native-home/b7acbad9-2.json) | [Direct](https://github.com/Septonious/itom/actions/runs/49134266894) | 218.972 / 200.708 | 246.2 / 233.3 | 5.5 / 9.5 | 5.0 / 6.0 | 3 / 2 |
| [b7acbad9-3](results/native-home/b7acbad9-3.json) | [UDP exit](https://github.com/Septonious/itom/actions/runs/49134266894) | 199.996 / 137.210 | 238.3 / 143.9 | 7.0 / — | 6.5 / 5.5 | 19 / 38 |
| [b7acbad9-4](results/native-home/b7acbad9-4.json) | [UDP exit](https://github.com/Septonious/itom/actions/runs/49134266894) | 201.276 / 208.195 | 238.4 / 243.0 | 7.5 / 9.5 | 5.5 / 6.0 | 11 / 23 |
| [4c7836c7-1](results/native-home/4c7836c7-1.json) | [Direct](https://github.com/Septonious/itom/actions/runs/49134766343) | 216.186 / 219.407 | 240.7 / 241.7 | 5.5 / 9.5 | 4.0 / 3.5 | 4 / 3 |
| [4c7836c7-2](results/native-home/4c7836c7-2.json) | [Direct](https://github.com/Septonious/itom/actions/runs/49134766343) | 233.136 / 201.126 | 248.4 / 225.0 | 4.0 / 10.5 | 3.0 / 4.5 | 5 / 5 |
| [4c7836c7-3](results/native-home/4c7836c7-3.json) | [UDP exit](https://github.com/Septonious/itom/actions/runs/49134766343) | 212.359 / 224.854 | 245.6 / 245.5 | 6.5 / 3.5 | 5.5 / 3.5 | 5 / 7 |
| [4c7836c7-4](results/native-home/4c7836c7-4.json) | [UDP exit](https://github.com/Septonious/itom/actions/runs/49134766343) | 223.239 / 197.236 | 252.5 / 227.4 | 5.0 / 11.0 | 4.5 / 6.0 | 2 / 3 |

## Application RTT

All times are milliseconds. Min / median / p95 / p99 / max use successful samples. The per-trial JSON also contains the two full sets of burst and idle measurements. Counts are replies / attempts.

| Trial | Phase | Count | Min / median / p95 / p99 / max | Above 200 |
|---|---|---:|---:|---:|
| 80dc209c-1 | idle | 24/24 | 52.21 / 73.16 / 110.35 / 115.84 / 115.84 | 0 |
| 80dc209c-1 | download | 64/64 | 49.69 / 74.91 / 101.58 / 125.19 / 125.19 | 0 |
| 80dc209c-1 | upload | 63/63 | 45.38 / 74.64 / 111.01 / 134.85 / 134.85 | 0 |
| 80dc209c-1 | post_load | 24/24 | 54.35 / 71.24 / 98.12 / 100.2 / 100.2 | 0 |
| d6e5d1ff-1 | idle | 24/24 | 46.73 / 68.2 / 97.28 / 102.78 / 102.78 | 0 |
| d6e5d1ff-1 | download | 65/65 | 45.48 / 80.84 / 107.76 / 137.38 / 137.38 | 0 |
| d6e5d1ff-1 | upload | 63/63 | 44.68 / 76.97 / 100.08 / 106.45 / 106.45 | 0 |
| d6e5d1ff-1 | post_load | 24/24 | 50.0 / 72.16 / 93.26 / 95.11 / 95.11 | 0 |
| f4f84db6-1 | idle | 24/24 | 46.07 / 69.08 / 101.48 / 104.72 / 104.72 | 0 |
| f4f84db6-1 | download | 65/65 | 47.12 / 77.25 / 101.94 / 113.81 / 113.81 | 0 |
| f4f84db6-1 | upload | 64/64 | 50.96 / 76.19 / 102.97 / 105.5 / 105.5 | 0 |
| f4f84db6-1 | post_load | 24/24 | 52.42 / 72.22 / 93.99 / 98.81 / 98.81 | 0 |
| b2dcc1d3-1 | idle | 24/24 | 38.47 / 69.57 / 88.37 / 95.41 / 95.41 | 0 |
| b2dcc1d3-1 | download | 67/67 | 45.84 / 77.37 / 104.43 / 111.26 / 111.26 | 0 |
| b2dcc1d3-1 | upload | 63/63 | 42.66 / 75.33 / 107.46 / 125.97 / 125.97 | 0 |
| b2dcc1d3-1 | post_load | 24/24 | 45.05 / 71.79 / 84.84 / 91.36 / 91.36 | 0 |
| 418d08c3-1 | idle | 24/24 | 49.84 / 74.09 / 88.73 / 113.02 / 113.02 | 0 |
| 418d08c3-1 | download | 65/65 | 44.23 / 78.77 / 103.94 / 110.86 / 110.86 | 0 |
| 418d08c3-1 | upload | 63/63 | 53.77 / 79.94 / 112.0 / 126.67 / 126.67 | 0 |
| 418d08c3-1 | post_load | 24/24 | 47.12 / 69.25 / 89.69 / 103.41 / 103.41 | 0 |
| 418d08c3-2 | idle | 24/24 | 49.68 / 74.79 / 97.28 / 97.94 / 97.94 | 0 |
| 418d08c3-2 | download | 65/65 | 49.05 / 76.42 / 101.18 / 108.16 / 108.16 | 0 |
| 418d08c3-2 | upload | 63/63 | 46.08 / 74.9 / 116.8 / 118.85 / 118.85 | 0 |
| 418d08c3-2 | post_load | 24/24 | 43.29 / 71.69 / 103.18 / 106.14 / 106.14 | 0 |
| b7acbad9-1 | idle | 24/24 | 45.47 / 73.22 / 88.53 / 111.98 / 111.98 | 0 |
| b7acbad9-1 | download | 65/65 | 52.72 / 78.7 / 124.85 / 129.07 / 129.07 | 0 |
| b7acbad9-1 | upload | 63/63 | 48.27 / 76.21 / 94.62 / 101.97 / 101.97 | 0 |
| b7acbad9-1 | post_load | 24/24 | 50.7 / 68.7 / 90.89 / 101.19 / 101.19 | 0 |
| b7acbad9-2 | idle | 24/24 | 54.17 / 67.16 / 94.67 / 103.98 / 103.98 | 0 |
| b7acbad9-2 | download | 65/65 | 50.79 / 78.68 / 103.19 / 112.59 / 112.59 | 0 |
| b7acbad9-2 | upload | 63/63 | 49.32 / 77.56 / 111.32 / 129.53 / 129.53 | 0 |
| b7acbad9-2 | post_load | 24/24 | 56.01 / 64.86 / 96.24 / 105.63 / 105.63 | 0 |
| b7acbad9-3 | idle | 24/24 | 46.1 / 68.66 / 89.19 / 105.41 / 105.41 | 0 |
| b7acbad9-3 | download | 65/65 | 59.95 / 92.03 / 141.1 / 723.84 / 723.84 | 1 |
| b7acbad9-3 | upload | 64/64 | 43.59 / 73.62 / 111.59 / 305.64 / 305.64 | 1 |
| b7acbad9-3 | post_load | 24/24 | 55.64 / 72.22 / 83.67 / 89.41 / 89.41 | 0 |
| b7acbad9-4 | idle | 24/24 | 44.64 / 68.4 / 93.94 / 97.18 / 97.18 | 0 |
| b7acbad9-4 | download | 64/64 | 50.75 / 95.79 / 148.12 / 831.82 / 831.82 | 2 |
| b7acbad9-4 | upload | 63/63 | 48.14 / 75.88 / 103.89 / 115.6 / 115.6 | 0 |
| b7acbad9-4 | post_load | 24/24 | 52.69 / 70.11 / 98.1 / 101.4 / 101.4 | 0 |
| 4c7836c7-1 | idle | 24/24 | 53.06 / 67.44 / 91.65 / 107.25 / 107.25 | 0 |
| 4c7836c7-1 | download | 66/66 | 48.74 / 75.99 / 104.7 / 121.6 / 121.6 | 0 |
| 4c7836c7-1 | upload | 63/63 | 47.69 / 75.74 / 113.38 / 115.37 / 115.37 | 0 |
| 4c7836c7-1 | post_load | 24/24 | 51.87 / 72.98 / 95.34 / 99.19 / 99.19 | 0 |
| 4c7836c7-2 | idle | 24/24 | 38.79 / 69.25 / 95.76 / 107.72 / 107.72 | 0 |
| 4c7836c7-2 | download | 65/65 | 47.68 / 78.28 / 106.32 / 130.89 / 130.89 | 0 |
| 4c7836c7-2 | upload | 63/63 | 42.0 / 78.77 / 105.61 / 113.28 / 113.28 | 0 |
| 4c7836c7-2 | post_load | 24/24 | 53.93 / 74.7 / 94.39 / 94.57 / 94.57 | 0 |
| 4c7836c7-3 | idle | 24/24 | 49.9 / 71.65 / 98.74 / 100.53 / 100.53 | 0 |
| 4c7836c7-3 | download | 66/66 | 48.72 / 78.15 / 107.5 / 129.31 / 129.31 | 0 |
| 4c7836c7-3 | upload | 63/63 | 46.95 / 77.61 / 105.73 / 124.36 / 124.36 | 0 |
| 4c7836c7-3 | post_load | 24/24 | 50.64 / 73.23 / 101.22 / 108.0 / 108.0 | 0 |
| 4c7836c7-4 | idle | 24/24 | 47.34 / 75.47 / 89.68 / 106.29 / 106.29 | 0 |
| 4c7836c7-4 | download | 66/66 | 44.84 / 78.08 / 105.8 / 131.76 / 131.76 | 0 |
| 4c7836c7-4 | upload | 63/63 | 48.76 / 75.37 / 102.42 / 120.4 / 120.4 | 0 |
| 4c7836c7-4 | post_load | 24/24 | 44.55 / 72.39 / 92.78 / 100.89 / 100.89 | 0 |

## Mail-to-exit RTT

Each series has its own gate. For the revised paired trials these are the adaptive samples during bulk transfer.

| Trial | Phase | Replies | Min / median / p95 / p99 / max (ms) |
|---|---|---:|---:|
| 3 | download | 67 | 51.98 / 82.69 / 107.81 / 117.93 / 117.93 |
| 3 | upload | 63 | 54.75 / 87.88 / 116.52 / 138.56 / 138.56 |
| 4 | download | 67 | 59.05 / 82.72 / 119.56 / 125.6 / 125.6 |
| 4 | upload | 62 | 54.73 / 84.73 / 111.65 / 124.14 / 124.14 |

For every trial, the following table shows total replies / attempts over all measured paths, opportunities skipped by the live scheduler, capture drops, and the complete distribution of the series with the highest successful RTT. The last two columns describe that one series. Small series can have p95 equal to their maximum. A skipped opportunity never counts as a successful reply. Missing responses fail the run even when the remaining RTT distribution looks good.

| Trial | All paths | Skipped adaptive / pinned | Capture drops | Highest peak on | Replies | Min / median / p95 / p99 / max (ms) |
|---|---:|---:|---:|---|---:|---:|
| 80dc209c-1 | 1025/1025 | 3 / 133 | 0 | idle_after_500k/adaptive | 24 | 49.12 / 78.38 / 112.66 / 187.0 / 187.0 |
| d6e5d1ff-1 | 1039/1039 | 4 / 128 | 0 | post_load/a01 | 7 | 59.05 / 90.12 / 199.28 / 199.28 / 199.28 |
| f4f84db6-1 | 1017/1017 | 7 / 134 | 0 | post_load/a05 | 7 | 68.0 / 75.99 / 220.45 / 220.45 / 220.45 |
| b2dcc1d3-1 | 1019/1019 | 6 / 142 | 0 | post_load/adaptive | 30 | 45.75 / 83.16 / 235.21 / 259.02 / 259.02 |
| 418d08c3-1 | 1017/1017 | 6 / 135 | 0 | upload/a05 | 9 | 69.45 / 79.38 / 216.79 / 216.79 / 216.79 |
| 418d08c3-2 | 1024/1024 | 3 / 138 | 0 | post_load/adaptive | 31 | 51.14 / 79.01 / 103.73 / 161.2 / 161.2 |
| b7acbad9-1 | 1030/1030 | 5 / 129 | 0 | idle_after_100k/a05 | 6 | 54.66 / 77.95 / 249.24 / 249.24 / 249.24 |
| b7acbad9-2 | 1030/1030 | 2 / 137 | 0 | post_load/a07 | 8 | 66.06 / 80.21 / 176.53 / 176.53 / 176.53 |
| b7acbad9-3 | 1030/1030 | 7 / 130 | 0 | download/adaptive | 66 | 47.14 / 102.14 / 165.41 / 662.27 / 662.27 |
| b7acbad9-4 | 1031/1032 | 2 / 139 | 0 | download/a06 | 11 | 53.61 / 90.47 / 789.98 / 789.98 / 789.98 |
| 4c7836c7-1 | 1038/1038 | 3 / 132 | 0 | post_load/adaptive | 31 | 53.74 / 77.16 / 214.85 / 230.28 / 230.28 |
| 4c7836c7-2 | 1012/1012 | 1 / 167 | 0 | post_load/a05 | 8 | 64.94 / 77.56 / 210.14 / 210.14 / 210.14 |
| 4c7836c7-3 | 1047/1048 | 5 / 122 | 0 | post_load/a10 | 7 | 68.31 / 87.08 / 167.63 / 167.63 / 167.63 |
| 4c7836c7-4 | 1048/1048 | 4 / 121 | 0 | upload/a02 | 13 | 62.04 / 87.44 / 152.83 / 152.83 / 152.83 |

## Additional two-CPU controls

Three earlier local controls at `1647cdbd1511e9ac0a5cc8d9f2251b83973afc0b` ran without the burst sequence, with the home fixture, eight streams and a two-vCPU limit. They are outside the 14 hosted jobs. The exact optional invocation flags were not archived. The differing durations, CPU pressure and missing phases preclude a qualification verdict or a clean throughput comparison. All three used provider SHA-256 `9cade4c8e861f2dbc8d34b1f8f8d7e546736256d9063a310e8e9cdeee4432552` and worker `183f3d533f0be886ce4bff1a2764d1fd138b7dc0475600d38a4e0b1bda4b3a03`.

| Run | Send seconds | App phase | Replies | Min / median / p95 / p99 / max (ms) | Mbps |
|---|---:|---|---:|---:|---:|
| before | 9 | idle | 8/8 | 64.96 / 84.52 / 232.37 / 232.37 / 232.37 | — |
| before | 9 | download | 60/60 | 80.55 / 204.4 / 402.48 / 1188.9 / 1188.9 | 64.718 |
| before | 9 | upload | 62/62 | 68.3 / 222.21 / 516.35 / 767.35 / 767.35 | 19.689 |
| before | 9 | post_load | 8/8 | 122.83 / 146.91 / 211.18 / 211.18 / 211.18 | — |
| normal | 9 | idle | 8/8 | 75.19 / 96.81 / 812.33 / 812.33 / 812.33 | — |
| normal | 9 | download | 55/55 | 54.39 / 114.22 / 458.73 / 1241.42 / 1241.42 | 25.406 |
| normal | 9 | upload | 46/46 | 71.72 / 144.49 / 336.74 / 437.05 / 437.05 | 60.022 |
| normal | 9 | post_load | 8/8 | 75.57 / 95.18 / 241.13 / 241.13 / 241.13 | — |
| base1 | 15 | idle | 24/24 | 58.12 / 92.04 / 131.89 / 164.94 / 164.94 | — |
| base1 | 15 | download | 81/81 | 51.7 / 130.1 / 296.11 / 398.61 / 398.61 | 62.763 |
| base1 | 15 | upload | 67/67 | 57.47 / 132.0 / 411.66 / 1208.63 / 1208.63 | 46.645 |
| base1 | 15 | post_load | 24/24 | 60.88 / 87.03 / 121.69 / 189.88 / 189.88 | — |
