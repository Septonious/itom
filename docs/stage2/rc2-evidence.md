# ITOM 2.0 RC2 verification record

## Decision · 13 December 2026

**Package [445fe5cc](https://github.com/Septonious/itom/commit/445fe5ccaaf4e0d96d1425fe4ec9c214c38516fd) for controlled field testing at the owner’s request. Formal qualification remains open.** This is the first of five RC2 checkpoints whose four short home trials all stayed below the 200 ms ceiling and exceeded 200 Mbps in both directions. None of its four trials passed a complete policy. Three had slow individual account replies during quiet periods. One missed the strict download ramp and the alternative loaded p95. The independent historical demand gate also remains open.

[Configuration](rc2.md) · [UDP exit](quic-exit.md) · [Full trial register](#native-trial-register) · [Independent replay](results/445fe5ccaaf4-demand.json)

### Why this checkpoint

Each source ran twice with primary egress and twice with the paired UDP exit. Rates are the median of four verified phase rates, download / upload in Mbps. Path RTT pools all successful adaptive and pinned replies in milliseconds, using nearest-rank p95. Pass counts are out of four for each policy. The policies evaluate individual series.

| Revision | Strict / latency passes | Down / up | Replies | Min / median / p95 / max | Above 200 | Failed |
|---|---:|---:|---:|---:|---:|---:|
| [4c7836c7 · RC1](https://github.com/Septonious/itom/actions/runs/49134766343) | 0 / 0 | 219.71 / 210.27 | 4,145 | 40.00 / 81.01 / 116.32 / 230.28 | 4 | 1 |
| [ecb31dce](https://github.com/Septonious/itom/actions/runs/49137403239) | 0 / 1 | 209.88 / 213.90 | 4133 | 41.27 / 81.22 / 114.14 / 220.64 | 1 | 0 |
| [148d5fae](https://github.com/Septonious/itom/actions/runs/49138055046) | 0 / 0 | 218.80 / 215.70 | 4081 | 40.46 / 81.34 / 115.43 / 247.34 | 1 | 0 |
| [72b97b85](https://github.com/Septonious/itom/actions/runs/49138651227) | 1 / 1 | 228.67 / 219.39 | 4073 | 39.63 / 81.06 / 115.65 / 245.79 | 2 | 0 |
| [5f89062c](https://github.com/Septonious/itom/actions/runs/49139240607) | 1 / 1 | 229.92 / 227.07 | 4059 | 39.15 / 80.92 / 114.27 / 249.45 | 1 | 0 |
| [445fe5cc](https://github.com/Septonious/itom/actions/runs/49139984338) | 0 / 0 | 225.06 / 231.83 | 4060 | 37.08 / 81.22 / 113.76 / 187.47 | 0 | 0 |

Two earlier builds earned isolated passes but exceeded the hard ceiling in other trials. We selected the only revision that respected that ceiling in all four trials. The worst path reply was 42.818 ms lower than [RC1](native-home-progress.md). Typical path latency changed by only 0.209 ms and the worst application sample was 2.049 ms higher. These are small, independent samples on different CI machines. They cannot establish that the last change caused the improvement.

Of 4,060 recorded path replies, 8 exceeded 150 ms (0.197%) and none exceeded 200 ms. All 1,380 application replies stayed below 150 ms. The owner accepts rare excursions for deciding whether to package a field trial. The measurement limits and automated verdicts are unchanged.

Capture dropped zero records. The scheduler skipped 27 adaptive and 568 pinned opportunities on the selected source, versus 13 and 542 on RC1. Skips have no RTT. They are excluded from both the failure and reply counts. The observed ceiling applies only to recorded samples. The pinned sample set and the eight negotiated accounts can vary between trials.

### Selected application timings

Across four runs, in ms. The total includes both cycles of light bursts and the idle intervals between them. The application measures the echo at the destination. A pinned sample follows one granted account. Adaptive probes use ordinary scheduling. Their scope ends at the primary for direct runs and at the paired exit for encrypted runs.

| Phase | Replies | Min | Median | p95 | Max |
|---|---:|---:|---:|---:|---:|
| Initial idle | 96 | 47.275 | 71.780 | 99.039 | 105.072 |
| Download | 261 | 45.799 | 76.266 | 104.240 | 133.813 |
| Upload | 255 | 45.500 | 76.850 | 107.783 | 129.328 |
| Final idle | 96 | 47.653 | 71.740 | 95.314 | 113.360 |
| All application samples | 1,380 | 39.606 | 72.954 | 102.410 | 133.813 |
| All successful path probes | 4,060 | 37.083 | 81.221 | 113.760 | 187.466 |

### Exact remaining native misses

For 5–13 replies nearest-rank p95 equals the maximum. All five misses remain in the record. The slowest reading came in a quiet interval following a 500 kbps burst. The post-load spikes occurred at different offsets, from the first few hundred milliseconds to several seconds later. There is no consistent single transition time.

| Trial | Series | Replies | Min / median / p95 / max (ms) | Consequence |
|---|---|---:|---:|---|
| 1 direct | post-load a05 | 7 | 81.789 / 85.446 / 165.520 / 165.520 | Both policies |
| 2 direct | after 500 kbps a04 | 5 | 66.572 / 81.918 / 187.466 / 187.466 | Both policies |
| 2 direct | post-load a11 | 8 | 55.170 / 82.864 / 183.750 / 183.750 | Both policies |
| 3 UDP exit | download a03 | 13 | 66.035 / 80.736 / 150.393 / 150.393 | Latency policy. Strict missed the 5 s download ramp at 5.5 s. |
| 4 UDP exit | post-load a02 | 7 | 79.318 / 97.770 / 172.247 / 172.247 | Both policies |

On trial 3, 186.65 Mbps in the seventh half-second bucket delayed the first four consecutive buckets over 200 Mbps until seconds 3.5–5.5. The same run verified 214.185 Mbps over the full download. A phase average hides this startup miss.

## What changed

1. [ecb31dce](https://github.com/Septonious/itom/commit/ecb31dce435c6eff092ba83be9c891b012b1ed50) drains issued exit challenges before planned connection rotation. The server stops admitting work three seconds before the 60 s lifetime. The two-second deadline still runs from the original request. A broken stream cancels outstanding work. There is no replay, hedge or estimated RTT. Explicit failure records keep the token, trial time, observed scope and a bounded error code. The older failure near 65 s had no recorded reason, so its cause remains unknown.
2. The same checkpoint allows the first pacing increase after two corroborated intervals near the current cap. Both the acknowledged bytes per interval and a rate bounded by the sending and delivery clocks must reach 75% of the pacing cap for the fast path. Two independent control observations are required. The ceiling stays at 32 MB/s and flight is calculated from measured delivery. The RC2 application ID and engine label are distinct from RC1.
3. [148d5fae](https://github.com/Septonious/itom/commit/148d5faed8fd7d1765f1684edce1818bec00e66c) prefers available independent writers for small requests and the first publication of a feedback burst. A deterministic test initially picked a writer with housekeeping in progress while another was free. The first pass now checks both actor and publisher occupancy. Subsequent admissions retain the burst placement and normal capacity fallback. Pinned requests stay pinned. This revision also retains application sample arrays for every phase.
4. [72b97b85](https://github.com/Septonious/itom/commit/72b97b856e65c066dac22a0e004b2741a77d6e9c) caps optional live control cleanup at 64 messages per turn with the original inventory, UID and post-mutation proof requirements. The larger historical and pressure limits and lower retry ceilings still apply. The test removes 64, 64 and 2 consumed records and verifies 20 later records survive. Smaller batches can require more commands. No evidence identifies a single provider operation as the cause of the earlier spikes.
5. That checkpoint also tests a narrow exception for an unusually quick setup sample. At 85% of the cap and with fresh independent rate evidence, the ordinary step can tolerate a control time up to 110 ms and at most 60 ms above baseline. The current and smoothed full-body times must both be within 75 ms of baseline. The strongest step still requires the tighter two-round conditions. An inflated queue, slow delivery, an old rate peak alone or duplicate control evidence cannot trigger that exception.
6. [5f89062c](https://github.com/Septonious/itom/commit/5f89062c90bd45d7ad99d388a1cb4f110c04361e) keeps feedback on the bounded publisher when a committed adaptive session goes quiet. Previously a gap above 300 ms could put the next acknowledgment behind a storage operation. The regression test failed before the change and passed four repetitions afterward. Bootstrap, changing allocations and non-adaptive peers keep the previous rules. Feedback still cannot use the reserved interactive queue.
7. [445fe5cc](https://github.com/Septonious/itom/commit/445fe5ccaaf4e0d96d1425fe4ec9c214c38516fd) tests whether the separate publisher can prevent redundant 30 s writer keepalives. The main actor had no record of successful writes from that publisher. Only a successful tagged completion on the same physical pipe counts. A submission, another connection's activity or a timestamp in the future cannot suppress the check. The preceding run's outlier near 60 s motivated the experiment. Its timing alone cannot establish cause.

## Measurement rules

The [native workload](../../src/qualification/stage2_screen.py) runs the Go client, native TUN path and server against a loopback TLS mailbox fixture. The same provider source was used for every comparison. The simulated home link is 500 Mbps each way with a 1 Gbps server path, LITERAL−, eight active accounts out of 15, and eight concurrent TCP streams per transfer. Each job runs idle, two cycles of 100 kbps, 500 kbps, 2 Mbps and 5 Mbps bursts with intervening idle, 15 seconds of download, 15 seconds of upload, then idle. The speed figures are sequential. The encrypted-exit trial adds QUIC over UDP between the servers.

The [unchanged gate](../../src/qualification/home_gate.py) requires a complete, verified run and valid samples for each series. Every successful RTT must be at most 200 ms. Strict acceptance requires over 200 Mbps each way, every series median below 125 ms and quiet or light p95 at most 150 ms. The alternative requires at least 150 Mbps each way, every median at most 100 ms and every p95 at most 150 ms. The rate must hold for four consecutive half-second buckets by second five, the full phase and every eligible post-ramp ten-second window. A pass in one direction or one series cannot offset a miss elsewhere. A single short pass cannot authorize promotion.


## Build and verification

[Download the paired ZIP from GitHub Actions](https://github.com/Septonious/itom/actions/runs/49139984303/artifacts/16687442023) while retained. Sign in with repository access. Check the digest before extraction, then follow the [installation and migration guide](rc2.md). The selected archive comes from revision `445fe5ccaaf4e0d96d1425fe4ec9c214c38516fd`. Other jobs use the same filenames and test version. Do not mix builds.

| Item | SHA-256 |
|---|---|
| ZIP · 23,552,259 bytes | `79d4b393da7b4e97d15f63cfedbfd786bbb6aeec8787db94cbe9dfee8a5ea01c` |
| ARM64 APK | `18902c687acd4c4af2ddc9c176a800cff34db165800f0719ddb7c2dae6c263eb` |
| CI signing certificate | `e35a4e8c898fbea96a470389a30f3b276032a934934782c3a79e6e9b4a12c689` |
| Linux amd64 executable | `e70d94ae13daa33bb4495a6d18f5d6649cc057c387bbad6f13f5e0156a3eb17d` |
| Standalone validation bundle | `75a131b3a7f0c58526a2769e16190ffe0bcfbbc5b93ebfce0d8d486f1d6a8332` |

The [integrated job](https://github.com/Septonious/itom/actions/runs/49139984303) ran JVM tests and lint, checked the APK signature and verified embedded routing data against the RC20 reference. The downloaded ZIP matched the Actions digest. Its manifest, source, APK metadata, native library label and single ABI were verified again locally. The app is the non-debuggable test package `org.itom.client.rc2` at version code 20022. The [Android 15 launch test](https://github.com/Septonious/itom/actions/runs/49139984303/job/151164505798) passed with ARM translation. It checked the native engine, UI navigation, both direct DNS defaults and fallback text, VPN settings, SOCKS authentication controls and diagnostics.

A local Linux build from the exact selected Git archive was byte-identical to the packaged executable. Loopback testing exercised CLI setup, pairing export, the authenticated echo target and shutdown with the matching TCP port occupied by a separate local listener. No connection reached that listener. The primary-to-exit link uses QUIC over UDP only, including for proxied TCP streams. No external test mailbox, live provider, production exit, handset or system installation was used.

### Coverage and limits

* Go 1.27.1 with separate modules and the pinned dependency set. All five [shared reports](results/README.md) passed 19 of 19 checks, 402 tests and eight fuzz seed suites. The offline job assesses the standalone engine, fork and fixtures. It does not evaluate the integrated gates.
* The [selected regression job](https://github.com/Septonious/itom/actions/runs/49139984338/job/151162409671) passed three shuffled race runs covering writer selection, pacing, path probes, cleanup, accounting and recovery, the qualification packages, two shuffled relay race runs and the video keepalive timeout recovery test. The four sibling native jobs each failed both full policies. Their exit codes were preserved.
* Local application validation used `go vet -mod=readonly ./...` and uncached `go test -mod=readonly -count=1 -timeout=18m ./...` per module. The first and third checkpoints passed all four modules. The fourth passed the mailstream suite in 583.723 s. The selected source passed vet and uncached tests across mailstream (482.164s), core, native and qualification. All 12 Python boundary tests passed locally and in the native jobs. The archive verifier rejected test copies with changed digests, altered path samples, inconsistent byte totals and missing application samples. Supplementary paired-exit and process-replacement race repeats passed while the next checkpoint was being prepared. Their subprocess build could include in-progress changes, so they are excluded from the selected build's evidence.
* A preliminary local build ran after newer edits and was discarded. The first isolated export omitted a local module. Rebuilding with `src/multidns` restored the dependency. Its presence does not enable a DNS carrier. Fresh archives of the third through fifth checkpoints passed the local CLI check.
* The independent [demand replay](results/445fe5ccaaf4-demand.json) used the unchanged engine, studies and parser across every RC2 candidate. The fixed, additional, alternating and owner cases missed 6/84, 0/24, 4/24 and 137/288 respectively. The initial owner command was interrupted by the outer 420 s timeout. The complete retry used a 30 minute Go test timeout and returned failure after 490.575 s. Across 19,305,376 attempts, 602,391 were late with zero lost. All four CSVs matched the archived [fixed](results/07e3c38c5df6-fixed.csv), [additional](results/07e3c38c5df6-additional.csv), [alternating](results/07e3c38c5df6-alternating.csv) and [owner](results/07e3c38c5df6-owners.csv) data byte for byte. These 147 failures out of 420 block standalone promotion.
* The separate [standalone simulation](results/445fe5ccaaf4.md) measured 123,279 home replies on the 60 s / 1 ms grid. Min / median / p95 / max were 118 / 151 / 175 / 186 ms. Minimum duplex throughput was 242.221 Mbps each way. The original cellular ready-to-receipt case measured 171 / 263 / 714 / 3,565 ms up with 3,947 losses and 176 / 263 / 703 / 3,565 ms down with 3,808 losses. These are modeled engine timings. They cannot establish real cellular stability for this app.

### Reproduce the comparison

Use a clean checkout of the exact source for each native run. Follow the [workflow](https://github.com/Septonious/itom/blob/445fe5ccaaf4e0d96d1425fe4ec9c214c38516fd/.github/workflows/itom-2-native-home.yml) with two separate direct jobs and two paired jobs. Use a unique new directory for every trial. The native harness writes its evidence before returning a nonzero result when both policies fail.

```sh
export GOWORK=off PYTHONDONTWRITEBYTECODE=1 GOMEMLIMIT=768MiB
(cd src/qualification && python3 -m unittest test_home_gate test_stage2_gate && go mod download)
export GOPROXY=off
out=$(mktemp -d)
python3 src/qualification/stage2_screen.py "$out/direct-1" --expected-revision itom-2-0-rc2
python3 src/qualification/stage2_screen.py "$out/paired-1" --expected-revision itom-2-0-rc2 --encrypted-exit
```

From the documentation checkpoint, run `python3 docs/stage2/results/native-home/verify_rc2.py` to validate the 20 archived summaries. The verifier reconstructs each original screen digest, checks the tested source and route, recalculates 2,160 path distributions and 320 application distributions, and checks all 40 direction totals and ten-second windows. Application sample arrays were first saved at the second checkpoint. The verifier summarizes the recorded policy results. It cannot regenerate worker-only admission and lifecycle evidence. The provider source tree remained `17342cfdfa1fba52600de074d8d82bc6efc516e1`. Each screen includes its exact provider and worker executable hashes.

### Further qualification

Correlate the slowest quiet replies with control publication, mail visibility, receipt, maintenance and scheduling using monotonic timestamps. The current traces locate the slow intervals but cannot assign the extra delay to one operation. Keep every observed spike and count every skipped opportunity. Repeat both routes with longer sustained traffic, rapid network changes, and cellular recovery. Preserve the existing gates, including the independent demand decision. An emulator launch cannot establish VPN routing, Android lockdown or provider behavior on a phone.

## Native trial register

Each source link opens the complete screen record with the exact source SHA, executable hashes and both failure lists. The route links open the corresponding workflow. Trial numbers identify separate jobs. Rates are decimal Mbps in download / upload order. The 10 s window covers seconds 5–15. Ramp times are seconds to the end of four consecutive qualifying half-second buckets. A dash means no such interval. Zero misses means the short trial passed that policy.

| Source and trial | Route | Full phase | 10 s | Ramp 200 | Ramp 150 | Misses strict / latency |
|---|---|---:|---:|---:|---:|---:|
| [ecb31dce-1](results/native-home/ecb31dce-1.json) | [Direct](https://github.com/Septonious/itom/actions/runs/49137403239) | 215.089 / 214.782 | 246.3 / 250.6 | 6.5 / 5.5 | 5.5 / 5.0 | 2 / 2 |
| [ecb31dce-2](results/native-home/ecb31dce-2.json) | [Direct](https://github.com/Septonious/itom/actions/runs/49137403239) | 190.886 / 217.079 | 230.5 / 242.1 | 8.5 / 9.5 | 7.5 / 4.5 | 5 / 4 |
| [ecb31dce-3](results/native-home/ecb31dce-3.json) | [UDP exit](https://github.com/Septonious/itom/actions/runs/49137403239) | 228.037 / 213.013 | 248.5 / 234.7 | 4.5 / 9.0 | 3.5 / 3.5 | 1 / 0 |
| [ecb31dce-4](results/native-home/ecb31dce-4.json) | [UDP exit](https://github.com/Septonious/itom/actions/runs/49137403239) | 204.664 / 197.672 | 241.0 / 228.8 | 7.5 / 9.5 | 6.5 / 8.0 | 6 / 5 |
| [148d5fae-1](results/native-home/148d5fae-1.json) | [Direct](https://github.com/Septonious/itom/actions/runs/49138055046) | 224.039 / 224.642 | 243.3 / 247.5 | 4.5 / 5.5 | 3.5 / 3.5 | 5 / 4 |
| [148d5fae-2](results/native-home/148d5fae-2.json) | [Direct](https://github.com/Septonious/itom/actions/runs/49138055046) | 213.565 / 210.121 | 236.1 / 239.7 | 5.5 / 6.5 | 4.5 / 5.0 | 4 / 4 |
| [148d5fae-3](results/native-home/148d5fae-3.json) | [UDP exit](https://github.com/Septonious/itom/actions/runs/49138055046) | 208.754 / 212.545 | 244.7 / 250.3 | 8.0 / 5.5 | 6.5 / 5.5 | 2 / 3 |
| [148d5fae-4](results/native-home/148d5fae-4.json) | [UDP exit](https://github.com/Septonious/itom/actions/runs/49138055046) | 229.671 / 218.851 | 246.8 / 239.5 | 4.5 / 4.5 | 3.0 / 4.0 | 4 / 9 |
| [72b97b85-1](results/native-home/72b97b85-1.json) | [Direct](https://github.com/Septonious/itom/actions/runs/49138651227) | 226.252 / 218.707 | 243.8 / 247.5 | 4.5 / 5.0 | 3.0 / 4.5 | 0 / 0 |
| [72b97b85-2](results/native-home/72b97b85-2.json) | [Direct](https://github.com/Septonious/itom/actions/runs/49138651227) | 216.891 / 204.937 | 248.5 / 220.0 | 5.5 / 4.5 | 5.0 / 4.0 | 4 / 6 |
| [72b97b85-3](results/native-home/72b97b85-3.json) | [UDP exit](https://github.com/Septonious/itom/actions/runs/49138651227) | 231.085 / 225.161 | 250.0 / 248.7 | 4.5 / 4.5 | 3.0 / 3.5 | 5 / 8 |
| [72b97b85-4](results/native-home/72b97b85-4.json) | [UDP exit](https://github.com/Septonious/itom/actions/runs/49138651227) | 233.056 / 220.070 | 245.9 / 246.7 | 4.0 / 5.5 | 3.0 / 5.0 | 1 / 2 |
| [5f89062c-1](results/native-home/5f89062c-1.json) | [Direct](https://github.com/Septonious/itom/actions/runs/49139240607) | 227.737 / 228.485 | 244.7 / 250.0 | 4.5 / 4.0 | 3.5 / 3.5 | 2 / 2 |
| [5f89062c-2](results/native-home/5f89062c-2.json) | [Direct](https://github.com/Septonious/itom/actions/runs/49139240607) | 232.215 / 228.819 | 248.0 / 251.4 | 3.5 / 5.0 | 3.5 / 3.5 | 2 / 4 |
| [5f89062c-3](results/native-home/5f89062c-3.json) | [UDP exit](https://github.com/Septonious/itom/actions/runs/49139240607) | 232.094 / 225.663 | 247.4 / 251.8 | 4.5 / 5.0 | 2.5 / 4.0 | 0 / 0 |
| [5f89062c-4](results/native-home/5f89062c-4.json) | [UDP exit](https://github.com/Septonious/itom/actions/runs/49139240607) | 223.001 / 222.035 | 240.1 / 244.6 | 6.5 / 5.0 | 3.5 / 3.5 | 1 / 3 |
| [445fe5cc-1](results/native-home/445fe5cc-1.json) | [Direct](https://github.com/Septonious/itom/actions/runs/49139984338) | 223.574 / 230.111 | 237.8 / 250.6 | 4.5 / 4.5 | 3.5 / 3.5 | 1 / 1 |
| [445fe5cc-2](results/native-home/445fe5cc-2.json) | [Direct](https://github.com/Septonious/itom/actions/runs/49139984338) | 228.444 / 231.643 | 246.0 / 252.6 | 4.0 / 5.0 | 3.0 / 3.5 | 2 / 2 |
| [445fe5cc-3](results/native-home/445fe5cc-3.json) | [UDP exit](https://github.com/Septonious/itom/actions/runs/49139984338) | 214.185 / 234.304 | 238.1 / 254.3 | 5.5 / 4.5 | 4.5 / 3.5 | 1 / 1 |
| [445fe5cc-4](results/native-home/445fe5cc-4.json) | [UDP exit](https://github.com/Septonious/itom/actions/runs/49139984338) | 226.538 / 232.024 | 249.3 / 243.3 | 4.5 / 3.5 | 4.0 / 3.5 | 1 / 1 |

## Application RTT

All times are milliseconds. Min / median / p95 / p99 / max use successful samples. The per-trial JSON also contains the two full sets of burst and idle measurements. Counts are replies / attempts.

| Trial | Phase | Count | Min / median / p95 / p99 / max | Above 200 |
|---|---|---:|---:|---:|
| ecb31dce-1 | idle | 24/24 | 50.7 / 71.94 / 98.87 / 99.56 / 99.56 | 0 |
| ecb31dce-1 | download | 65/65 | 52.6 / 80.37 / 102.2 / 112.74 / 112.74 | 0 |
| ecb31dce-1 | upload | 64/64 | 42.09 / 80.07 / 106.15 / 126.08 / 126.08 | 0 |
| ecb31dce-1 | post_load | 24/24 | 47.48 / 68.91 / 91.62 / 94.84 / 94.84 | 0 |
| ecb31dce-2 | idle | 24/24 | 45.59 / 76.34 / 87.96 / 92.99 / 92.99 | 0 |
| ecb31dce-2 | download | 65/65 | 46.52 / 75.64 / 105.05 / 130.92 / 130.92 | 0 |
| ecb31dce-2 | upload | 64/64 | 47.02 / 77.62 / 109.0 / 116.53 / 116.53 | 0 |
| ecb31dce-2 | post_load | 24/24 | 42.17 / 72.03 / 96.95 / 99.46 / 99.46 | 0 |
| ecb31dce-3 | idle | 24/24 | 42.15 / 68.23 / 99.69 / 100.11 / 100.11 | 0 |
| ecb31dce-3 | download | 66/66 | 45.87 / 75.46 / 98.45 / 105.28 / 105.28 | 0 |
| ecb31dce-3 | upload | 63/63 | 49.32 / 74.46 / 106.64 / 129.21 / 129.21 | 0 |
| ecb31dce-3 | post_load | 24/24 | 51.44 / 77.43 / 96.98 / 107.79 / 107.79 | 0 |
| ecb31dce-4 | idle | 24/24 | 48.26 / 77.62 / 100.36 / 101.72 / 101.72 | 0 |
| ecb31dce-4 | download | 65/65 | 44.86 / 78.53 / 105.01 / 125.34 / 125.34 | 0 |
| ecb31dce-4 | upload | 64/64 | 44.36 / 76.36 / 102.62 / 139.37 / 139.37 | 0 |
| ecb31dce-4 | post_load | 24/24 | 51.37 / 69.11 / 97.63 / 105.31 / 105.31 | 0 |
| 148d5fae-1 | idle | 24/24 | 49.95 / 71.17 / 99.92 / 105.38 / 105.38 | 0 |
| 148d5fae-1 | download | 65/65 | 45.0 / 77.01 / 100.83 / 105.42 / 105.42 | 0 |
| 148d5fae-1 | upload | 63/63 | 55.29 / 75.43 / 110.07 / 116.48 / 116.48 | 0 |
| 148d5fae-1 | post_load | 24/24 | 45.28 / 70.64 / 104.99 / 114.61 / 114.61 | 0 |
| 148d5fae-2 | idle | 24/24 | 47.47 / 77.57 / 98.36 / 99.83 / 99.83 | 0 |
| 148d5fae-2 | download | 65/65 | 49.91 / 76.57 / 107.59 / 124.25 / 124.25 | 0 |
| 148d5fae-2 | upload | 63/63 | 52.05 / 76.1 / 101.36 / 132.98 / 132.98 | 0 |
| 148d5fae-2 | post_load | 24/24 | 47.2 / 77.1 / 104.75 / 105.09 / 105.09 | 0 |
| 148d5fae-3 | idle | 24/24 | 45.75 / 71.41 / 89.34 / 98.2 / 98.2 | 0 |
| 148d5fae-3 | download | 66/66 | 39.72 / 74.3 / 101.42 / 113.39 / 113.39 | 0 |
| 148d5fae-3 | upload | 63/63 | 47.51 / 82.1 / 107.14 / 111.82 / 111.82 | 0 |
| 148d5fae-3 | post_load | 24/24 | 52.01 / 70.86 / 96.44 / 98.38 / 98.38 | 0 |
| 148d5fae-4 | idle | 24/24 | 50.43 / 71.67 / 92.38 / 102.75 / 102.75 | 0 |
| 148d5fae-4 | download | 66/66 | 45.47 / 77.63 / 109.78 / 115.11 / 115.11 | 0 |
| 148d5fae-4 | upload | 63/63 | 47.62 / 79.48 / 104.37 / 123.9 / 123.9 | 0 |
| 148d5fae-4 | post_load | 24/24 | 41.58 / 73.34 / 95.88 / 100.31 / 100.31 | 0 |
| 72b97b85-1 | idle | 24/24 | 43.46 / 73.81 / 88.14 / 94.22 / 94.22 | 0 |
| 72b97b85-1 | download | 65/65 | 53.52 / 80.95 / 106.59 / 113.89 / 113.89 | 0 |
| 72b97b85-1 | upload | 63/63 | 47.47 / 75.37 / 101.83 / 127.88 / 127.88 | 0 |
| 72b97b85-1 | post_load | 24/24 | 47.23 / 68.64 / 98.52 / 102.17 / 102.17 | 0 |
| 72b97b85-2 | idle | 24/24 | 43.44 / 69.27 / 86.88 / 95.65 / 95.65 | 0 |
| 72b97b85-2 | download | 65/65 | 46.44 / 79.32 / 105.26 / 121.25 / 121.25 | 0 |
| 72b97b85-2 | upload | 63/63 | 46.46 / 73.04 / 103.87 / 109.91 / 109.91 | 0 |
| 72b97b85-2 | post_load | 24/24 | 42.9 / 66.92 / 94.57 / 110.73 / 110.73 | 0 |
| 72b97b85-3 | idle | 24/24 | 46.12 / 70.98 / 97.36 / 107.41 / 107.41 | 0 |
| 72b97b85-3 | download | 66/66 | 46.39 / 76.3 / 118.17 / 124.47 / 124.47 | 0 |
| 72b97b85-3 | upload | 63/63 | 50.18 / 75.33 / 101.23 / 110.33 / 110.33 | 0 |
| 72b97b85-3 | post_load | 24/24 | 52.62 / 70.94 / 99.01 / 109.55 / 109.55 | 0 |
| 72b97b85-4 | idle | 24/24 | 47.81 / 70.96 / 93.67 / 102.98 / 102.98 | 0 |
| 72b97b85-4 | download | 66/66 | 55.52 / 74.95 / 108.41 / 114.91 / 114.91 | 0 |
| 72b97b85-4 | upload | 63/63 | 55.14 / 75.96 / 105.33 / 110.27 / 110.27 | 0 |
| 72b97b85-4 | post_load | 24/24 | 48.5 / 70.53 / 85.73 / 86.92 / 86.92 | 0 |
| 5f89062c-1 | idle | 24/24 | 49.05 / 67.65 / 101.3 / 103.64 / 103.64 | 0 |
| 5f89062c-1 | download | 65/65 | 43.71 / 74.36 / 101.21 / 121.91 / 121.91 | 0 |
| 5f89062c-1 | upload | 64/64 | 48.16 / 79.42 / 104.02 / 122.8 / 122.8 | 0 |
| 5f89062c-1 | post_load | 24/24 | 43.47 / 69.13 / 107.96 / 109.93 / 109.93 | 0 |
| 5f89062c-2 | idle | 24/24 | 43.78 / 71.19 / 92.02 / 92.19 / 92.19 | 0 |
| 5f89062c-2 | download | 65/65 | 48.76 / 74.92 / 105.8 / 126.65 / 126.65 | 0 |
| 5f89062c-2 | upload | 63/63 | 45.86 / 78.91 / 107.72 / 117.95 / 117.95 | 0 |
| 5f89062c-2 | post_load | 24/24 | 52.89 / 73.67 / 97.72 / 104.97 / 104.97 | 0 |
| 5f89062c-3 | idle | 24/24 | 53.22 / 72.17 / 87.45 / 93.06 / 93.06 | 0 |
| 5f89062c-3 | download | 66/66 | 51.23 / 81.83 / 111.91 / 121.39 / 121.39 | 0 |
| 5f89062c-3 | upload | 64/64 | 47.21 / 74.22 / 107.93 / 134.07 / 134.07 | 0 |
| 5f89062c-3 | post_load | 24/24 | 45.11 / 74.07 / 94.65 / 96.02 / 96.02 | 0 |
| 5f89062c-4 | idle | 24/24 | 47.95 / 73.37 / 84.78 / 87.61 / 87.61 | 0 |
| 5f89062c-4 | download | 66/66 | 46.61 / 78.03 / 110.97 / 121.61 / 121.61 | 0 |
| 5f89062c-4 | upload | 63/63 | 46.64 / 79.25 / 104.86 / 109.82 / 109.82 | 0 |
| 5f89062c-4 | post_load | 24/24 | 52.64 / 70.97 / 90.61 / 97.11 / 97.11 | 0 |
| 445fe5cc-1 | idle | 24/24 | 47.27 / 71.78 / 103.28 / 105.07 / 105.07 | 0 |
| 445fe5cc-1 | download | 65/65 | 45.8 / 75.88 / 98.57 / 106.14 / 106.14 | 0 |
| 445fe5cc-1 | upload | 64/64 | 45.5 / 78.84 / 109.11 / 119.16 / 119.16 | 0 |
| 445fe5cc-1 | post_load | 24/24 | 54.14 / 72.49 / 90.93 / 113.36 / 113.36 | 0 |
| 445fe5cc-2 | idle | 24/24 | 47.62 / 71.55 / 97.87 / 102.63 / 102.63 | 0 |
| 445fe5cc-2 | download | 65/65 | 48.39 / 78.6 / 108.0 / 114.02 / 114.02 | 0 |
| 445fe5cc-2 | upload | 64/64 | 46.57 / 77.12 / 110.97 / 129.33 / 129.33 | 0 |
| 445fe5cc-2 | post_load | 24/24 | 47.65 / 76.22 / 88.28 / 106.75 / 106.75 | 0 |
| 445fe5cc-3 | idle | 24/24 | 51.01 / 73.51 / 94.47 / 99.04 / 99.04 | 0 |
| 445fe5cc-3 | download | 66/66 | 48.23 / 74.69 / 98.41 / 110.83 / 110.83 | 0 |
| 445fe5cc-3 | upload | 64/64 | 50.34 / 76.39 / 98.19 / 113.52 / 113.52 | 0 |
| 445fe5cc-3 | post_load | 24/24 | 49.17 / 74.48 / 95.98 / 96.71 / 96.71 | 0 |
| 445fe5cc-4 | idle | 24/24 | 52.24 / 67.55 / 84.64 / 88.41 / 88.41 | 0 |
| 445fe5cc-4 | download | 65/65 | 47.96 / 76.38 / 103.7 / 133.81 / 133.81 | 0 |
| 445fe5cc-4 | upload | 63/63 | 51.79 / 74.4 / 99.68 / 121.13 / 121.13 | 0 |
| 445fe5cc-4 | post_load | 24/24 | 51.57 / 68.75 / 92.33 / 92.44 / 92.44 | 0 |

## Mail-to-exit RTT

Each series has its own gate. For the revised paired trials these are the adaptive samples during bulk transfer.

| Trial | Phase | Replies | Min / median / p95 / p99 / max (ms) |
|---|---|---:|---:|
| ecb31dce-3 | download | 66 | 57.04 / 88.2 / 113.8 / 140.05 / 140.05 |
| ecb31dce-3 | upload | 64 | 52.79 / 82.46 / 109.93 / 124.42 / 124.42 |
| ecb31dce-4 | download | 66 | 44.77 / 83.23 / 121.37 / 133.29 / 133.29 |
| ecb31dce-4 | upload | 63 | 49.67 / 82.51 / 119.81 / 145.49 / 145.49 |
| 148d5fae-3 | download | 65 | 54.01 / 82.67 / 115.13 / 122.46 / 122.46 |
| 148d5fae-3 | upload | 63 | 48.71 / 84.47 / 128.17 / 144.59 / 144.59 |
| 148d5fae-4 | download | 66 | 53.88 / 83.88 / 116.87 / 125.67 / 125.67 |
| 148d5fae-4 | upload | 63 | 47.67 / 83.45 / 118.44 / 150.16 / 150.16 |
| 72b97b85-3 | download | 67 | 54.9 / 84.23 / 117.04 / 124.87 / 124.87 |
| 72b97b85-3 | upload | 62 | 55.08 / 88.5 / 127.13 / 133.33 / 133.33 |
| 72b97b85-4 | download | 64 | 46.95 / 87.15 / 109.15 / 118.52 / 118.52 |
| 72b97b85-4 | upload | 64 | 58.14 / 85.97 / 114.73 / 121.68 / 121.68 |
| 5f89062c-3 | download | 65 | 42.18 / 87.34 / 121.33 / 130.06 / 130.06 |
| 5f89062c-3 | upload | 61 | 48.15 / 85.86 / 113.4 / 131.81 / 131.81 |
| 5f89062c-4 | download | 64 | 48.42 / 84.62 / 118.1 / 180.65 / 180.65 |
| 5f89062c-4 | upload | 64 | 48.49 / 85.31 / 121.2 / 130.71 / 130.71 |
| 445fe5cc-3 | download | 65 | 52.8 / 84.33 / 111.87 / 157.34 / 157.34 |
| 445fe5cc-3 | upload | 63 | 51.27 / 87.43 / 125.29 / 127.84 / 127.84 |
| 445fe5cc-4 | download | 65 | 55.76 / 89.15 / 110.12 / 132.25 / 132.25 |
| 445fe5cc-4 | upload | 62 | 47.22 / 90.04 / 110.5 / 119.95 / 119.95 |

For every trial, the following table shows total replies / attempts over all measured paths, opportunities skipped by the live scheduler, capture drops, and the complete distribution of the series with the highest successful RTT. The last two columns describe that one series. Small series can have p95 equal to their maximum. A skipped opportunity never counts as a successful reply. Missing responses fail the run even when the remaining RTT distribution looks good.

| Trial | All paths | Skipped adaptive / pinned | Capture drops | Highest peak on | Replies | Min / median / p95 / p99 / max (ms) |
|---|---:|---:|---:|---|---:|---:|
| ecb31dce-1 | 1025/1025 | 6 / 136 | 0 | burst_2000k/adaptive | 27 | 52.23 / 79.23 / 119.42 / 182.48 / 182.48 |
| ecb31dce-2 | 1023/1023 | 2 / 140 | 0 | post_load/a01 | 6 | 50.42 / 76.57 / 220.64 / 220.64 / 220.64 |
| ecb31dce-3 | 1041/1041 | 4 / 125 | 0 | post_load/a01 | 8 | 57.28 / 99.19 / 149.56 / 149.56 / 149.56 |
| ecb31dce-4 | 1044/1044 | 2 / 123 | 0 | post_load/adaptive | 31 | 55.29 / 76.76 / 177.43 / 188.27 / 188.27 |
| 148d5fae-1 | 1000/1000 | 7 / 149 | 0 | post_load/a04 | 7 | 70.6 / 99.65 / 174.81 / 174.81 / 174.81 |
| 148d5fae-2 | 1023/1023 | 7 / 128 | 0 | post_load/a01 | 7 | 65.05 / 75.42 / 247.34 / 247.34 / 247.34 |
| 148d5fae-3 | 1020/1020 | 6 / 142 | 0 | post_load/a11 | 7 | 52.61 / 102.16 / 145.93 / 145.93 / 145.93 |
| 148d5fae-4 | 1038/1038 | 6 / 121 | 0 | post_load/a09 | 8 | 87.98 / 94.8 / 181.62 / 181.62 / 181.62 |
| 72b97b85-1 | 1040/1040 | 1 / 120 | 0 | upload/adaptive | 64 | 53.48 / 82.55 / 118.78 / 149.81 / 149.81 |
| 72b97b85-2 | 999/999 | 6 / 156 | 0 | post_load/a01 | 4 | 64.86 / 77.26 / 176.02 / 176.02 / 176.02 |
| 72b97b85-3 | 1020/1020 | 8 / 138 | 0 | post_load/a04 | 8 | 65.29 / 80.61 / 245.79 / 245.79 / 245.79 |
| 72b97b85-4 | 1014/1014 | 2 / 158 | 0 | burst_5000k/a05 | 4 | 54.46 / 67.86 / 139.16 / 139.16 / 139.16 |
| 5f89062c-1 | 1030/1030 | 6 / 125 | 0 | idle_after_5000k/a05 | 6 | 60.16 / 86.52 / 249.45 / 249.45 / 249.45 |
| 5f89062c-2 | 987/987 | 5 / 175 | 0 | post_load/a04 | 7 | 47.26 / 91.27 / 160.92 / 160.92 / 160.92 |
| 5f89062c-3 | 1030/1030 | 8 / 131 | 0 | post_load/a08 | 7 | 61.59 / 74.8 / 137.83 / 137.83 / 137.83 |
| 5f89062c-4 | 1012/1012 | 5 / 141 | 0 | download/adaptive | 64 | 48.42 / 84.62 / 118.1 / 180.65 / 180.65 |
| 445fe5cc-1 | 1041/1041 | 6 / 112 | 0 | post_load/a05 | 7 | 81.79 / 85.45 / 165.52 / 165.52 / 165.52 |
| 445fe5cc-2 | 1011/1011 | 4 / 155 | 0 | idle_after_500k/a04 | 5 | 66.57 / 81.92 / 187.47 / 187.47 / 187.47 |
| 445fe5cc-3 | 1007/1007 | 5 / 165 | 0 | download/adaptive | 65 | 52.8 / 84.33 / 111.87 / 157.34 / 157.34 |
| 445fe5cc-4 | 1001/1001 | 12 / 136 | 0 | post_load/a02 | 7 | 79.32 / 97.77 / 172.25 / 172.25 / 172.25 |
