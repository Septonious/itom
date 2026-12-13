# ITOM 2.0 RC3 · 5G investigation and field procedure

**Controlled test only. Stage II remains open.** Use [1c7a2dd6](https://github.com/Septonious/itom/commit/1c7a2dd6e63edb55661674ee8c00aba6e6065194) on the development branch. Preserve RC2 for rollback. RC3 fixes a reproducible startup stall and restores the Stage I artwork. The 5G speed and RTT targets remain unverified.

[Installation](#installation) · [Mobile model](#mobile-model) · [Native trials](#native-trial-register) · [Previous measurements](rc2-evidence.md)

## RC2 field evidence · 13 December 2026

The phone and server captures identify `itom-2-0-rc2`. They contain 886 and 180 events respectively. This report omits private archives, account identifiers, destinations and invitation data. The screenshot mapping follows the test order and the matching ITOM byte counters.

| Speedtest | Down / up (Mbps) | Idle / down / up ping (ms) | Jitter (ms) |
|---|---:|---:|---:|
| ITOM RC2 over encrypted exit | 3.14 / 23.6 | 298 / 570 / 572 | 96 |
| VLESS reference | 170 / 88.3 | 78 / 506 / 185 | 4 |

ITOM delivered 1.85% of the reference download and 26.73% of its upload. The 506 ms loaded reference ping also indicates substantial queueing somewhere on that path. Sequential speed tests cannot isolate a radio, mailbox, exit or benchmark-server effect. The reference itself falls below the home upload gate.

Time starts with the first phone startup event. Probe groups use the local start time. Load windows approximate the transfer phases from byte deltas. Only successful samples enter the distributions. The median averages the two central values for even counts and p95 uses nearest rank. Missing probes are separate from skipped scheduling opportunities. Speedtest, the adaptive exit echo, a pinned mailbox round trip and the ingress ping are distinct measurements.

| Phone interval | Probe | Replies / attempts | Min / median / p95 / max (ms) |
|---|---|---:|---:|
| 0–27 s, setup and light use | Adaptive exit | 66/71 | 184.7 / 247.2 / 949.0 / 1471.8 |
| 0–27 s | Pinned | 100/102 | 173.7 / 255.0 / 331.0 / 556.5 |
| 27–57 s, opening streams | Adaptive exit | 117/117 | 204.6 / 285.0 / 453.5 / 595.0 |
| 27–57 s | Pinned | 147/147 | 208.6 / 286.9 / 435.1 / 554.1 |
| 57–76 s, download | Adaptive exit | 57/75 | 199.3 / 366.9 / 1220.8 / 1748.8 |
| 57–76 s | Pinned | 26/28 | 225.7 / 301.0 / 1387.2 / 1441.7 |
| 76–93 s, upload | Adaptive exit | 67/67 | 207.2 / 554.3 / 883.4 / 976.7 |
| 76–93 s | Pinned, limited coverage | 3/3 | 256.0 / 264.4 / 296.9 / 296.9 |
| 93 s to end | Adaptive exit | 50/50 | 201.9 / 266.7 / 414.5 / 584.8 |
| 93 s to end | Pinned | 78/78 | 205.0 / 285.7 / 397.3 / 502.6 |
| Entire capture | Adaptive exit | 357/380 | 184.7 / 295.4 / 747.7 / 1748.8 |
| Entire capture | Pinned | 354/358 | 173.7 / 276.3 / 405.6 / 1441.7 |
| Entire capture | Ingress | 17/17 | 189.6 / 260.8 / 633.3 / 633.3 |

### What the counters explain

* The phone negotiated eight of fifteen accounts. At ready it had 27 live sockets and four usable accounts. It soon reached 32 active sockets, 32 targeted and 60 maximum. The capture showed no failed mailbox. The missing maximum on Home was a presentation bug.
* Native accounting recorded 7,030,709 bytes down and 48,865,922 up, with 68 of 72 TCP opens established. The recorded native TCP retransmission and TUN drop counters were zero. Transport-level resends are separate. Server resends rose from 5 to 160 between roughly seconds 57 and 61 and reached 514 later. The client ended with 15. This does not identify loss on any particular physical hop.
* At about second 59, 43 streams left 505 packets and 1,044,080 bytes pending. Published flight was 524,274 bytes against 524,288 bytes of allowance. Outstanding application bytes include unsent work. The server's smoothed bulk receipt times reached 1.725 s. A 512 KiB flight replenished every 1.20 s permits about 3.50 Mbps before overhead, and every 1.725 s about 2.43 Mbps. This simple estimate explains the scale of the collapse. ACK timing, continuous refill and occupancy determine the actual result.
* Direct resolution also had 11 failures over 42 uncached requests. Keep the two-resolver race and investigate those separately. DNS timing alone cannot explain a stall in established transfers. No DNS carrier or automatic IMAP fallback was introduced.

## Changes and experiments

### Staged startup

The phone reached GRANT at 1.249 s, DNS at 4.359 s, ROLE_ATTACH at 4.360 s, PEER_VERIFY at 5.543 s, PATH at 5.986 s and READY at 7.040 s. The **3.110 s** interval ended when DNS settings became available. It was spent waiting for the authenticated grant.

With one client reader open, server rotation could send ACCEPT on that reader and the first READY_ACK elsewhere. The three-second emergency opening of other readers could then determine startup. [84dad681](https://github.com/Septonious/itom/commit/84dad6812921a5108520e97bf64403f57b40695f) prefers the requesting mailbox for these two pre-attach replies. It retains ordinary bounded admission, writer fallback, the timeout, grant checks and the two-path readiness proof. Receiving an unauthenticated header grants no privileges.

The deterministic test failed three routing assertions on the earlier code. The staged TLS IMAP regression used eight local accounts, with all server readers and one client reader prepared. The same test file was copied into a clean RC2 archive for comparison. Grant wait starts at GRANT and ends on the DNS settings callback. Loopback intervals exclude initial login and later path checks.

| Version | Grant waits in run order (ms) | Min / median / p95 / max (ms) | Fallback |
|---|---|---|---:|
| RC2 445fe5cc | 3089.438, 53.792, 2960.257 | 53.792 / 2960.257 / 3089.438 / 3089.438 | 2/3 |
| RC3 7e88c03b | 6.690, 13.066, 5.970 | 5.970 / 6.690 / 13.066 / 13.066 | 0/3 |

### Rejected experiment · grouping small reads in 7e88c03b

This experiment is excluded from the selected build. In the experimental build, only the authenticated QUIC TCP stream feeding a mail stream uses the new reader. The first read after a 32 ms quiet gap remains immediate. Above 4 KiB in a burst, a short read below 16 KiB can gather adjacent fragments for a single 1 ms budget into the existing copy buffer. All added reads share the same deadline. The reader clears it before returning. It preserves EOF, reset, cancellation and useful byte accounting. Datagrams, direct TCP, ordinary reads, authentication and the UDP-only exit protocol retain their previous behavior.

A deterministic data source returned 1 MiB in fragments. The copy loop needed 35 writes instead of 874 at 1,200 bytes, 34 instead of 512 at 2,048, 33 instead of 128 at 8,192, and 32 in both cases at 32,768. This measures write opportunities only. The field snapshot lacks the actual QUIC read-size distribution. New server counters `ExitGatherAttempts` and `ExitExtraReads` count attempted gathers and additional positive reads. Compare their deltas with pending packets, delivered bytes, retry count and interactive latency. A high attempt count with few extra reads would argue for reducing or removing the wait.

### App and invitations

* Home centers the status in the full width and reserves adaptive space above the cards. It omits the connected username, retaining network warnings. Profiles and administration identify the server or client by ID. The profile username still exists in the authenticated configuration. Mailbox addresses remain available for mailbox administration.
* Live counters use the negotiated grant in either a direct snapshot or a diagnostics envelope. A missing grant leaves unknown limits unset. Trace export is optional.
* The integrated APK shares the Stage I [UI9](https://github.com/Septonious/itom/commit/94b7edb21521b567ee27578bfd2293591e82299a) resources for both launcher shapes and the themed icon. The VPN notification and quick settings tile use the matching monochrome mark.
* The E3 invitation format uses a fixed random 256-bit format key, AES-GCM, distinct authenticated format data and a fresh random nonce per export. Keep the format key fixed across later RCs. A Go-generated synthetic fixture checks Kotlin decoding. The key is recoverable from any copy of the app. **Anyone with the one-tap link can recover every credential it contains and can construct a link.** Accept links only from a trusted source over a private channel. Use the separate-key E2 option when a link might be exposed. Legacy formats remain readable. E3 does not change session keys, server authentication or exit keys.

## Installation

Download the [APK and server bundle](https://github.com/Septonious/itom/actions/runs/49144048206/artifacts/16689077024) from the [field build](https://github.com/Septonious/itom/actions/runs/49144048206) while retained. Sign in to GitHub for Actions artifacts. The source is `1c7a2dd6e63edb55661674ee8c00aba6e6065194`.

| File | SHA-256 |
|---|---|
| ZIP | `13cbb17eb280b296942686cd95e0c1275aa45a8c7ee6a5254146421afde42e82` |
| itom-2.0-rc3-arm64.apk | `a4721cbe678f2675ce2730dd9533c5796d76fac951b8b9a19ffcb46e4444fbd1` |
| itom-2.0-rc3-linux-amd64.bin | `f8852e17e7646c78b944e6d202f06cad6a0bd3684cbf593cdd71ecbc7522b788` |

Keep a rollback copy of the previous binaries and private state. This upgrade interrupts active sessions. Stop RC2 on Android. Extract the verified ZIP in a private directory. On Ubuntu amd64, run the following in that directory.

```sh
sha256sum -c SHA256SUMS
cat SOURCE.txt
chmod 0755 ./itom-2.0-rc3-linux-amd64.bin
./itom-2.0-rc3-linux-amd64.bin version
```

On an **existing paired exit host** only, install and restart the UDP exit. This preserves the existing pairing. No port change is needed.

```sh
sudo ./itom-2.0-rc3-linux-amd64.bin install-exit
sudo systemctl restart itom-exit.service
sudo systemctl is-active itom-exit.service
```

On the **primary** only, install and open the manager. The installer restarts a previously active service. Keep the existing mailboxes and exit settings. For a fresh host use the [RC2 setup procedure](rc2.md#primary-server) with this binary and the new export choice.

```sh
sudo ./itom-2.0-rc3-linux-amd64.bin install
sudo /usr/local/bin/itom
```

1. On the primary, check the service and exit status. Choose **5 → client → 1** or press Enter at the last prompt for a one-tap link. Option **2** generates a separately keyed E2 invitation.
2. Install the ARM64 APK. It uses `org.itom.client.rc3`, version code 20023, and separate app storage. Review the VPN permission, selected apps, routing and Android lockdown settings. Import the private E3 link directly. Old separate-key links still require their original key.
3. For a controlled comparison, keep the same device, radio location, exit, account set and test endpoint. Compare first connection, light browsing, the download and upload phases, then recovery. Save phone diagnostics while connected and use primary manager item 13 for the corresponding trace. Do not send profile links or pairing JSON.

## Native home comparison

The [unchanged policies](../../src/qualification/home_gate.py) score each job separately. All jobs use the same provider tree `17342cfdfa1fba52600de074d8d82bc6efc516e1`, a 500 Mbps home model, 15 configured accounts and a negotiated ceiling of eight. Each row has two direct and two paired jobs. Rates are median verified phase goodput in Mbps. Startup and pooled path RTT use min / median / p95 / max in ms. The latter pools only successful pinned and adaptive samples. A single series can still fail.

| Source | Strict / latency passes | Down / up | Startup | Path replies | Path RTT | Above 200 |
|---|---:|---:|---:|---:|---:|---:|
| [445fe5cc](https://github.com/Septonious/itom/actions/runs/49139984338) | 0 / 0 | 225.06 / 231.83 | 4527.00 / 5379.50 / 6030.00 / 6030.00 | 4060/4060 | 37.08 / 81.22 / 113.76 / 187.47 | 0 |
| [50f8ada4](https://github.com/Septonious/itom/actions/runs/49143075767) | 0 / 0 | 222.76 / 224.37 | 4860.00 / 4967.50 / 6234.00 / 6234.00 | 4011/4011 | 41.47 / 80.84 / 115.48 / 234.59 | 1 |
| [55d733ad](https://github.com/Septonious/itom/actions/runs/49143291552) | 0 / 0 | 222.56 / 226.24 | 4902.00 / 5028.50 / 5050.00 / 5050.00 | 4051/4051 | 39.29 / 80.95 / 114.55 / 255.98 | 7 |
| [84dad681](https://github.com/Septonious/itom/actions/runs/49143865756) | 0 / 0 | 222.31 / 223.92 | 2623.00 / 4354.50 / 4529.00 / 4529.00 | 4054/4054 | 39.50 / 80.85 / 114.87 / 280.79 | 4 |
| [7e88c03b](https://github.com/Septonious/itom/actions/runs/49144405757) | 1 / 0 | 219.25 / 219.05 | 2884.00 / 3413.50 / 3811.00 / 3811.00 | 4076/4076 | 39.75 / 81.22 / 115.75 / 212.88 | 1 |

Across the four **7e88c03b experiment** jobs, median startup fell 1.966 s (36.5%) from the RC2 baseline. Median throughput dropped 2.6% down and 5.5% up. Pooled path p95 rose 1.99 ms and one account reached 212.88 ms. This is a startup improvement with a latency regression at the tail. Those four trials logged 4,076 replies, 18 skipped adaptive and 571 skipped pinned scheduling opportunities, with no dropped capture records. All 1,381 application replies measured 38.44 / 72.80 / 103.47 / 134.93 ms.

Only paired trial 3 on 7e88c03b passed the full strict policy. Trial 1 missed download ramp and post-load account p95. Trial 2 missed upload ramp. Paired trial 4 missed download ramp and the single-account ceiling. None passed the alternate latency policy. The complete comparison retains all 16 RC3 development trials, including earlier regressions. Independent recalculation verified 320 application series, 1,728 path distributions, full throughput totals and sustained windows.

## Mobile model

Two trials per revision used clean source archives in RC2, RC3 experiment, RC3 experiment, RC2 order, followed by two controls on a two-vCPU host. Each used a fresh provider, TUN frontend, encrypted UDP exit, eight parallel streams and automatic account selection capped at eight. The provider varies client latency from 30 to 150 ms every half second and server latency from 20 to 40 ms. Directional rates were set to 170/88 Mbps as an approximation based on the VLESS screenshot. These are exploratory runs without a home gate. They cannot reproduce actual RF conditions, Rambler load or the observed 43-stream peak.

To repeat, use the matching `src/qualification` tree for each revision and build the unmodified provider and worker with the pinned Go toolchain. From that directory, pass an unused output path and the matching revision label to the following code.

```python
from pathlib import Path
from run_home import build, run
import sys
out = Path(sys.argv[1]).resolve()
out.mkdir()
provider, worker = out / "provider", out / "worker"
print(build("provider", provider), build("worker", worker))
print(run(provider, worker, out / "trial", 15, "minus", 0, False,
          encrypted=True, profile="mobile", upload_mbps=88, download_mbps=170,
          diagnostic=True, account_ceiling=8, expected_revision=sys.argv[2]))
```

The rc2 rows use 445fe5cc. The rc3 rows use the gather experiment 7e88c03b. The control rows use 1c7a2dd6 with the startup and icon repairs and the original exit reader. Individual results include executable hashes, samples, path failures, skip counters and available server observations. Pending is the peak sampled server packet count during download. The last column shows cumulative gather attempts and additional positive reads at the last available download sample. The worker only retains trace files up to 2 MiB. A dash means unavailable.

| Trial | Outcome | Startup ms | Down / up Mbps | Pending | Gathers / extra reads |
|---|---|---:|---:|---:|---:|
| [rc2-1](results/mobile-rc3/rc2-1.json) | complete | 7493 | 39.06 / 37.25 | 1325 | — |
| [rc3-1](results/mobile-rc3/rc3-1.json) | complete | 6845 | 21.14 / 18.86 | — | — |
| [rc3-2](results/mobile-rc3/rc3-2.json) | complete | 5394 | 21.14 / 32.8 | 384 | 74 / 33 |
| [rc2-2](results/mobile-rc3/rc2-2.json) | complete | 8401 | 16.96 / 48.39 | 279 | — |
| [control-1](results/mobile-rc3/control-1.json) | complete | 4829 | 28.04 / 41.68 | 543 | — |
| [control-2](results/mobile-rc3/control-2.json) | complete | 6244 | 31.51 / 33.34 | 1027 | — |

Application RTT

| Trial | Phase | Replies | Min / median / p95 / max (ms) |
|---|---|---:|---:|
| rc2-1 | idle | 24/24 | 91.41 / 188.02 / 275.72 / 324.58 |
| rc2-1 | download | 80/80 | 92.02 / 243.13 / 457.85 / 699.37 |
| rc2-1 | upload | 72/72 | 69.43 / 203.71 / 374.01 / 460.45 |
| rc2-1 | post_load | 24/24 | 77.13 / 159.63 / 291.96 / 381.1 |
| rc3-1 | idle | 24/24 | 104.16 / 168.96 / 674.97 / 705.03 |
| rc3-1 | download | 90/90 | 93.32 / 213.81 / 609.69 / 857.42 |
| rc3-1 | upload | 91/91 | 66.91 / 192.22 / 615.8 / 1249.09 |
| rc3-1 | post_load | 24/24 | 80.31 / 138.1 / 401.14 / 536.94 |
| rc3-2 | idle | 24/24 | 71.8 / 182.25 / 727.68 / 797.73 |
| rc3-2 | download | 106/106 | 72.6 / 183.31 / 504.11 / 714.71 |
| rc3-2 | upload | 84/84 | 89.47 / 213.23 / 347.65 / 444.98 |
| rc3-2 | post_load | 24/24 | 88.52 / 126.11 / 211.36 / 260.08 |
| rc2-2 | idle | 24/24 | 62.97 / 171.06 / 884.07 / 991.35 |
| rc2-2 | download | 96/96 | 82.99 / 189.18 / 491.62 / 1175.92 |
| rc2-2 | upload | 62/62 | 131.28 / 262.2 / 447.61 / 597.06 |
| rc2-2 | post_load | 24/24 | 71.43 / 158.82 / 266.62 / 344.11 |
| control-1 | idle | 24/24 | 71.29 / 161.39 / 559.56 / 608.27 |
| control-1 | download | 102/102 | 93.48 / 185.92 / 424.37 / 515.8 |
| control-1 | upload | 72/72 | 91.3 / 198.49 / 363.39 / 480.18 |
| control-1 | post_load | 24/24 | 83.56 / 173.31 / 287.55 / 297.16 |
| control-2 | idle | 24/24 | 75.75 / 154.1 / 490.71 / 855.04 |
| control-2 | download | 85/85 | 95.73 / 228.35 / 587.98 / 1530.71 |
| control-2 | upload | 73/73 | 102.52 / 218.56 / 385.06 / 481.88 |
| control-2 | post_load | 24/24 | 81.83 / 172.22 / 265.96 / 412.39 |

Adaptive exit RTT

| Trial | Phase | Replies | Min / median / p95 / max (ms) |
|---|---|---:|---:|
| rc2-1 | idle/adaptive | 43/43 | 83.8 / 195.31 / 300.62 / 306.11 |
| rc2-1 | download/adaptive | 90/90 | 86.81 / 250.51 / 470.33 / 597.56 |
| rc2-1 | upload/adaptive | 75/75 | 89.43 / 198.9 / 373.79 / 537.12 |
| rc2-1 | post_load/adaptive | 41/41 | 93.17 / 173.96 / 290.48 / 311.82 |
| rc3-1 | idle/adaptive | 50/50 | 73.98 / 180.55 / 521.92 / 754.24 |
| rc3-1 | download/adaptive | 105/105 | 100.91 / 246.26 / 534.26 / 1109.95 |
| rc3-1 | upload/adaptive | 104/104 | 103.05 / 218.16 / 635.33 / 936.74 |
| rc3-1 | post_load/adaptive | 42/42 | 85.07 / 165.26 / 333.04 / 420.19 |
| rc3-2 | idle/adaptive | 52/52 | 83.24 / 196.06 / 698.36 / 858.7 |
| rc3-2 | download/adaptive | 115/115 | 83.22 / 197.61 / 456.92 / 698.87 |
| rc3-2 | upload/adaptive | 87/87 | 90.86 / 229.93 / 344.73 / 402.12 |
| rc3-2 | post_load/adaptive | 39/39 | 86.88 / 171.39 / 308.47 / 333.92 |
| rc2-2 | idle/adaptive | 49/49 | 72.48 / 179.68 / 907.79 / 1070.44 |
| rc2-2 | download/adaptive | 104/104 | 84.38 / 201.97 / 598.13 / 1242.6 |
| rc2-2 | upload/adaptive | 72/72 | 124.96 / 273.81 / 450.62 / 578.97 |
| rc2-2 | post_load/adaptive | 43/43 | 91.53 / 184.03 / 344.94 / 462.44 |
| control-1 | idle/adaptive | 46/46 | 76.27 / 187.2 / 586.49 / 641.74 |
| control-1 | download/adaptive | 107/107 | 89.5 / 195.13 / 458.76 / 683.92 |
| control-1 | upload/adaptive | 73/73 | 94.59 / 198.06 / 391.87 / 621.07 |
| control-1 | post_load/adaptive | 42/42 | 66.89 / 166.08 / 288.29 / 342.17 |
| control-2 | idle/adaptive | 44/44 | 79.23 / 194.51 / 689.77 / 898.49 |
| control-2 | download/adaptive | 103/103 | 83.14 / 251.49 / 633.6 / 933.72 |
| control-2 | upload/adaptive | 74/74 | 116.11 / 221.17 / 366.49 / 481.71 |
| control-2 | post_load/adaptive | 41/41 | 83.36 / 166.13 / 363.74 / 382.96 |

### Selection

Use **1c7a2dd6** for controlled diagnosis. It includes the bootstrap correction, UI9 resources, negotiated socket limits and E3 import. Keep the original encrypted exit reader. The additional read experiment reduced synthetic fragmentation but its two trials both delivered less throughput in both directions than either control trial. With only two observations per source, different selected accounts, variable latency and a fixed trial order, this is a reason to withhold the experiment. It does not isolate a causal effect. Even the slower experiment completed without a path timeout here. The real trace saw 23 adaptive timeouts.

| Mobile source | Median startup ms | Median Mbps down / up | Successful pinned and adaptive samples | Min / median / p95 / max (ms) |
|---|---:|---:|---:|---:|
| RC2 · 445fe5cc | 7947 | 28.01 / 42.82 | 1187/1187 | 67.26 / 207.45 / 432.79 / 1242.60 |
| RC3 experiment · 7e88c03b | 6119.5 | 21.14 / 25.83 | 1454/1454 | 53.53 / 202.28 / 527.55 / 1109.95 |
| RC3 selected · 1c7a2dd6 | 5536.5 | 29.78 / 37.51 | 1256/1256 | 66.89 / 203.53 / 443.06 / 933.72 |

Against RC2 the selected build started 2.41 seconds sooner in this model. Pooled path median improved by 3.92 ms, p95 worsened by 10.27 ms and upload fell 12.4%. Pooled application download RTT reached 93.48 / 204.36 / 490.33 / 1530.71 ms. The high outlier remains in the record. The selected build has **no verified cellular speed or RTT fix**. The home checks for 84dad681 cover the identical Go, native and qualification sources in 1c7a2dd6. The difference between these commits is the Android icon integration and CI path trigger. The selected transport delivered above 200 Mbps each way in all four home jobs, with no full policy pass and four path replies over 200 ms. The APK is for investigation. Keep Stage II open.

The next useful test is a cold 43-stream fan-out with independent small interactive requests during download. Record actual read-size histograms, pending age and retry class at the sender alongside the receipt window and the Android receive queue. Preserve the existing memory budget, the 3 s minimum large-body retry interval, and the two-path readiness test. Look for actual retransmission amplification before adjusting timeouts or the window.

## Verification and limitations

* [Shared checks](results/1c7a2dd6e63e.md) on Go 1.27.1 passed 19 of 19 steps, 402 tests and eight fuzz seed suites. The 60 s / 1 ms standalone simulation recorded 123,279 replies, zero late or lost, 118 / 151 / 175 / 186 ms. The engine is unchanged from RC2. The previous [independent demand replay](results/445fe5ccaaf4-demand.json) still has 147 misses in 420 cases. The new shared job excludes that replay.
* [Transport regression](https://github.com/Septonious/itom/actions/runs/49144405757/job/151176559213) passed the shuffled race suites, writer keepalive recovery, provider tests and UDP exit tests. Local vet and uncached Go tests passed in core, native and qualification at the experimental source. The complete mailstream suite ran on 84dad681 in 471.157 s. Only the staged integration test changed in that module afterward. The experimental workflow reran both bootstrap checks and the burst checks. After dropping the experiment, the working branch retained the staged regression and CI coverage. All application sources match the selected archive. Three more runs of the bootstrap tests, core vet, manager, admin, export, QUIC and paired native tests passed on the restored code.
* [Integrated build](https://github.com/Septonious/itom/actions/runs/49144048206) passed Android JVM tests, lint, APK assembly, signature verification and the Android 15 ARM translation launch and navigation check. The initial UI and invitation checkpoints failed compilation because the nested column could not access the viewport height. [9b9efb58](https://github.com/Septonious/itom/commit/9b9efb5854338a7a549f5ec1df94d41bd674c993) moved that measurement to its owning scope. [1c7a2dd6](https://github.com/Septonious/itom/commit/1c7a2dd6e63edb55661674ee8c00aba6e6065194) replaced the obsolete icon resources. The compiled APK contains all 13 foreground, three background and three monochrome vector paths from UI9 and the adaptive launcher declares all three layers. The emulator test does not establish connected layout on the reported phone.
* The downloaded ZIP matched the Actions digest, source, ABI, routing assets and every checksum. A separate clean Linux amd64 build produced an identical binary. A loopback CLI check covered pairing, authenticated UDP echo with the same TCP port occupied and shutdown. Verification used local fixtures and GitHub Actions. No live mailbox or field server was used.

## Native trial register

Each source link opens the complete screen record with the exact source SHA, executable hashes and both failure lists. The route links open the corresponding workflow. Trial numbers identify separate jobs. Rates are decimal Mbps in download / upload order. The 10 s window covers seconds 5–15. Ramp times are seconds to the end of four consecutive qualifying half-second buckets. A dash means no such interval. Zero misses means the short trial passed that policy.

| Source and trial | Route | Full phase | 10 s | Ramp 200 | Ramp 150 | Misses strict / latency |
|---|---|---:|---:|---:|---:|---:|
| [50f8ada4-1](results/native-home/50f8ada4-1.json) | [Direct](https://github.com/Septonious/itom/actions/runs/49143075767) | 215.756 / 234.625 | 249.8 / 252.4 | 6.5 / 3.5 | 5.5 / 3.5 | 2 / 4 |
| [50f8ada4-2](results/native-home/50f8ada4-2.json) | [Direct](https://github.com/Septonious/itom/actions/runs/49143075767) | 220.984 / 220.754 | 233.7 / 240.4 | 5.5 / 6.5 | 3.0 / 3.5 | 3 / 3 |
| [50f8ada4-3](results/native-home/50f8ada4-3.json) | [UDP exit](https://github.com/Septonious/itom/actions/runs/49143075767) | 224.530 / 210.469 | 240.1 / 246.2 | 4.5 / 5.5 | 3.5 / 5.0 | 2 / 3 |
| [50f8ada4-4](results/native-home/50f8ada4-4.json) | [UDP exit](https://github.com/Septonious/itom/actions/runs/49143075767) | 230.198 / 227.992 | 247.8 / 246.0 | 4.5 / 4.0 | 3.5 / 3.5 | 3 / 5 |
| [55d733ad-1](results/native-home/55d733ad-1.json) | [Direct](https://github.com/Septonious/itom/actions/runs/49143291552) | 231.668 / 229.409 | 245.3 / 245.3 | 4.5 / 3.5 | 3.5 / 3.5 | 2 / 5 |
| [55d733ad-2](results/native-home/55d733ad-2.json) | [Direct](https://github.com/Septonious/itom/actions/runs/49143291552) | 215.559 / 223.075 | 241.6 / 251.1 | 5.0 / 5.0 | 4.0 / 4.0 | 2 / 4 |
| [55d733ad-3](results/native-home/55d733ad-3.json) | [UDP exit](https://github.com/Septonious/itom/actions/runs/49143291552) | 227.529 / 232.249 | 246.8 / 251.5 | 4.5 / 4.0 | 4.0 / 3.5 | 1 / 1 |
| [55d733ad-4](results/native-home/55d733ad-4.json) | [UDP exit](https://github.com/Septonious/itom/actions/runs/49143291552) | 217.592 / 177.514 | 246.4 / 206.2 | 6.5 / 13.5 | 3.5 / 6.5 | 8 / 10 |
| [84dad681-1](results/native-home/84dad681-1.json) | [Direct](https://github.com/Septonious/itom/actions/runs/49143865756) | 220.695 / 227.675 | 244.4 / 249.2 | 5.5 / 4.5 | 3.0 / 3.5 | 2 / 1 |
| [84dad681-2](results/native-home/84dad681-2.json) | [Direct](https://github.com/Septonious/itom/actions/runs/49143865756) | 223.921 / 216.208 | 241.4 / 239.5 | 4.5 / 5.0 | 4.0 / 3.5 | 1 / 3 |
| [84dad681-3](results/native-home/84dad681-3.json) | [UDP exit](https://github.com/Septonious/itom/actions/runs/49143865756) | 227.553 / 228.828 | 249.9 / 251.2 | 5.0 / 5.0 | 4.5 / 3.5 | 2 / 5 |
| [84dad681-4](results/native-home/84dad681-4.json) | [UDP exit](https://github.com/Septonious/itom/actions/runs/49143865756) | 207.965 / 220.156 | 221.2 / 236.0 | 4.5 / 5.5 | 4.0 / 3.5 | 8 / 11 |
| [7e88c03b-1](results/native-home/7e88c03b-1.json) | [Direct](https://github.com/Septonious/itom/actions/runs/49144405757) | 215.520 / 209.319 | 250.4 / 217.5 | 5.5 / 3.5 | 5.0 / 3.5 | 3 / 4 |
| [7e88c03b-2](results/native-home/7e88c03b-2.json) | [Direct](https://github.com/Septonious/itom/actions/runs/49144405757) | 222.985 / 215.743 | 247.1 / 247.6 | 5.0 / 6.5 | 4.0 / 5.0 | 1 / 1 |
| [7e88c03b-3](results/native-home/7e88c03b-3.json) | [UDP exit](https://github.com/Septonious/itom/actions/runs/49144405757) | 223.069 / 228.568 | 238.4 / 249.1 | 4.5 / 4.5 | 3.5 / 3.5 | 0 / 2 |
| [7e88c03b-4](results/native-home/7e88c03b-4.json) | [UDP exit](https://github.com/Septonious/itom/actions/runs/49144405757) | 207.148 / 222.358 | 248.3 / 240.6 | 6.5 / 5.0 | 6.5 / 3.5 | 2 / 3 |

## Application RTT

All times are milliseconds. Min / median / p95 / p99 / max use successful samples. The per-trial JSON also contains the two full sets of burst and idle measurements. Counts are replies / attempts.

| Trial | Phase | Count | Min / median / p95 / p99 / max | Above 200 |
|---|---|---:|---:|---:|
| 50f8ada4-1 | idle | 24/24 | 54.94 / 76.32 / 91.88 / 105.12 / 105.12 | 0 |
| 50f8ada4-1 | download | 65/65 | 50.2 / 77.58 / 105.56 / 113.26 / 113.26 | 0 |
| 50f8ada4-1 | upload | 63/63 | 44.47 / 82.14 / 104.31 / 118.71 / 118.71 | 0 |
| 50f8ada4-1 | post_load | 24/24 | 43.32 / 74.02 / 94.17 / 102.74 / 102.74 | 0 |
| 50f8ada4-2 | idle | 24/24 | 47.28 / 72.53 / 87.64 / 95.47 / 95.47 | 0 |
| 50f8ada4-2 | download | 65/65 | 46.27 / 77.25 / 106.44 / 109.02 / 109.02 | 0 |
| 50f8ada4-2 | upload | 63/63 | 51.89 / 82.98 / 117.27 / 143.39 / 143.39 | 0 |
| 50f8ada4-2 | post_load | 24/24 | 52.84 / 74.24 / 91.97 / 104.22 / 104.22 | 0 |
| 50f8ada4-3 | idle | 24/24 | 46.33 / 71.2 / 88.01 / 121.91 / 121.91 | 0 |
| 50f8ada4-3 | download | 66/66 | 46.85 / 80.11 / 102.02 / 103.27 / 103.27 | 0 |
| 50f8ada4-3 | upload | 64/64 | 48.38 / 76.32 / 114.28 / 122.18 / 122.18 | 0 |
| 50f8ada4-3 | post_load | 24/24 | 48.46 / 69.91 / 92.92 / 93.21 / 93.21 | 0 |
| 50f8ada4-4 | idle | 24/24 | 49.71 / 71.27 / 97.21 / 99.02 / 99.02 | 0 |
| 50f8ada4-4 | download | 66/66 | 52.69 / 78.71 / 99.65 / 135.44 / 135.44 | 0 |
| 50f8ada4-4 | upload | 63/63 | 46.44 / 78.86 / 114.82 / 124.38 / 124.38 | 0 |
| 50f8ada4-4 | post_load | 24/24 | 43.8 / 69.35 / 98.56 / 98.7 / 98.7 | 0 |
| 55d733ad-1 | idle | 24/24 | 45.83 / 71.13 / 103.22 / 103.6 / 103.6 | 0 |
| 55d733ad-1 | download | 65/65 | 50.41 / 78.42 / 104.71 / 115.4 / 115.4 | 0 |
| 55d733ad-1 | upload | 63/63 | 45.76 / 71.52 / 102.58 / 115.71 / 115.71 | 0 |
| 55d733ad-1 | post_load | 24/24 | 52.89 / 73.96 / 90.9 / 106.61 / 106.61 | 0 |
| 55d733ad-2 | idle | 24/24 | 49.94 / 72.29 / 97.35 / 104.97 / 104.97 | 0 |
| 55d733ad-2 | download | 66/66 | 42.3 / 78.05 / 113.39 / 125.39 / 125.39 | 0 |
| 55d733ad-2 | upload | 64/64 | 47.58 / 76.21 / 103.96 / 115.24 / 115.24 | 0 |
| 55d733ad-2 | post_load | 24/24 | 52.45 / 73.76 / 95.09 / 106.63 / 106.63 | 0 |
| 55d733ad-3 | idle | 24/24 | 43.63 / 72.97 / 91.6 / 94.35 / 94.35 | 0 |
| 55d733ad-3 | download | 66/66 | 48.55 / 78.64 / 99.9 / 119.97 / 119.97 | 0 |
| 55d733ad-3 | upload | 63/63 | 48.02 / 80.7 / 110.16 / 112.75 / 112.75 | 0 |
| 55d733ad-3 | post_load | 24/24 | 40.2 / 67.26 / 97.93 / 100.68 / 100.68 | 0 |
| 55d733ad-4 | idle | 24/24 | 52.44 / 74.96 / 95.96 / 106.3 / 106.3 | 0 |
| 55d733ad-4 | download | 66/66 | 52.65 / 80.93 / 117.65 / 268.91 / 268.91 | 2 |
| 55d733ad-4 | upload | 63/63 | 52.97 / 78.64 / 118.67 / 195.95 / 195.95 | 0 |
| 55d733ad-4 | post_load | 24/24 | 52.63 / 69.69 / 105.11 / 112.32 / 112.32 | 0 |
| 84dad681-1 | idle | 24/24 | 52.25 / 71.75 / 94.95 / 95.81 / 95.81 | 0 |
| 84dad681-1 | download | 66/66 | 41.34 / 77.96 / 100.23 / 123.48 / 123.48 | 0 |
| 84dad681-1 | upload | 64/64 | 46.08 / 74.91 / 105.45 / 149.99 / 149.99 | 0 |
| 84dad681-1 | post_load | 24/24 | 54.1 / 70.77 / 96.37 / 100.54 / 100.54 | 0 |
| 84dad681-2 | idle | 24/24 | 54.94 / 70.45 / 94.65 / 105.72 / 105.72 | 0 |
| 84dad681-2 | download | 64/64 | 49.66 / 73.35 / 103.98 / 112.09 / 112.09 | 0 |
| 84dad681-2 | upload | 63/63 | 47.05 / 73.42 / 109.83 / 128.64 / 128.64 | 0 |
| 84dad681-2 | post_load | 24/24 | 48.61 / 69.34 / 92.41 / 93.14 / 93.14 | 0 |
| 84dad681-3 | idle | 24/24 | 46.63 / 67.34 / 103.9 / 107.52 / 107.52 | 0 |
| 84dad681-3 | download | 66/66 | 50.71 / 77.92 / 101.84 / 113.36 / 113.36 | 0 |
| 84dad681-3 | upload | 64/64 | 46.13 / 80.06 / 107.21 / 131.2 / 131.2 | 0 |
| 84dad681-3 | post_load | 24/24 | 52.37 / 68.09 / 102.94 / 104.78 / 104.78 | 0 |
| 84dad681-4 | idle | 24/24 | 53.64 / 74.99 / 96.03 / 112.11 / 112.11 | 0 |
| 84dad681-4 | download | 66/66 | 47.2 / 77.97 / 107.21 / 182.45 / 182.45 | 0 |
| 84dad681-4 | upload | 63/63 | 44.05 / 81.98 / 111.86 / 234.66 / 234.66 | 1 |
| 84dad681-4 | post_load | 24/24 | 54.91 / 72.89 / 97.25 / 97.73 / 97.73 | 0 |
| 7e88c03b-1 | idle | 24/24 | 49.73 / 67.48 / 102.24 / 106.78 / 106.78 | 0 |
| 7e88c03b-1 | download | 66/66 | 42.2 / 77.63 / 101.3 / 104.5 / 104.5 | 0 |
| 7e88c03b-1 | upload | 63/63 | 52.39 / 80.37 / 109.89 / 119.07 / 119.07 | 0 |
| 7e88c03b-1 | post_load | 24/24 | 44.32 / 70.77 / 108.43 / 109.33 / 109.33 | 0 |
| 7e88c03b-2 | idle | 24/24 | 45.52 / 71.73 / 100.89 / 103.35 / 103.35 | 0 |
| 7e88c03b-2 | download | 66/66 | 50.18 / 77.65 / 106.01 / 122.0 / 122.0 | 0 |
| 7e88c03b-2 | upload | 63/63 | 49.38 / 72.55 / 99.27 / 121.12 / 121.12 | 0 |
| 7e88c03b-2 | post_load | 24/24 | 47.16 / 69.12 / 101.6 / 103.47 / 103.47 | 0 |
| 7e88c03b-3 | idle | 24/24 | 55.33 / 71.51 / 96.73 / 98.03 / 98.03 | 0 |
| 7e88c03b-3 | download | 66/66 | 49.84 / 78.5 / 108.82 / 118.96 / 118.96 | 0 |
| 7e88c03b-3 | upload | 63/63 | 48.45 / 82.11 / 109.94 / 122.54 / 122.54 | 0 |
| 7e88c03b-3 | post_load | 24/24 | 48.46 / 72.07 / 99.58 / 104.09 / 104.09 | 0 |
| 7e88c03b-4 | idle | 24/24 | 46.88 / 71.38 / 96.6 / 96.85 / 96.85 | 0 |
| 7e88c03b-4 | download | 66/66 | 49.56 / 75.54 / 110.62 / 134.93 / 134.93 | 0 |
| 7e88c03b-4 | upload | 63/63 | 47.06 / 74.98 / 103.35 / 117.3 / 117.3 | 0 |
| 7e88c03b-4 | post_load | 24/24 | 53.5 / 73.58 / 97.03 / 100.86 / 100.86 | 0 |

## Mail-to-exit RTT

Each series has its own gate. For paired trials these are the adaptive samples during bulk transfer.

| Trial | Phase | Replies | Min / median / p95 / p99 / max (ms) |
|---|---|---:|---:|
| 50f8ada4-3 | download | 66 | 54.18 / 85.31 / 118.15 / 127.52 / 127.52 |
| 50f8ada4-3 | upload | 64 | 50.68 / 87.98 / 127.41 / 142.91 / 142.91 |
| 50f8ada4-4 | download | 66 | 55.51 / 86.09 / 123.74 / 136.04 / 136.04 |
| 50f8ada4-4 | upload | 61 | 46.6 / 88.68 / 123.5 / 134.59 / 134.59 |
| 55d733ad-3 | download | 66 | 46.33 / 88.11 / 113.33 / 130.28 / 130.28 |
| 55d733ad-3 | upload | 62 | 48.69 / 85.31 / 118.84 / 146.01 / 146.01 |
| 55d733ad-4 | download | 67 | 57.08 / 87.64 / 123.84 / 204.6 / 204.6 |
| 55d733ad-4 | upload | 62 | 48.98 / 83.83 / 127.17 / 208.1 / 208.1 |
| 84dad681-3 | download | 67 | 49.55 / 86.41 / 112.01 / 133.44 / 133.44 |
| 84dad681-3 | upload | 63 | 47.66 / 91.03 / 125.25 / 131.17 / 131.17 |
| 84dad681-4 | download | 65 | 48.36 / 81.86 / 114.12 / 129.26 / 129.26 |
| 84dad681-4 | upload | 64 | 52.18 / 85.45 / 127.56 / 206.88 / 206.88 |
| 7e88c03b-3 | download | 66 | 58.23 / 86.99 / 115.31 / 128.16 / 128.16 |
| 7e88c03b-3 | upload | 64 | 48.55 / 90.94 / 124.71 / 138.45 / 138.45 |
| 7e88c03b-4 | download | 64 | 52.67 / 83.13 / 115.07 / 132.17 / 132.17 |
| 7e88c03b-4 | upload | 62 | 52.91 / 84.8 / 124.52 / 136.19 / 136.19 |

For every trial, the following table shows total replies / attempts over all measured paths, opportunities skipped by the live scheduler, capture drops, and the complete distribution of the series with the highest successful RTT. The last two columns describe that one series. Small series can have p95 equal to their maximum. A skipped opportunity never counts as a successful reply. Missing responses fail the run even when the remaining RTT distribution looks good.

| Trial | All paths | Skipped adaptive / pinned | Capture drops | Highest peak on | Replies | Min / median / p95 / p99 / max (ms) |
|---|---:|---:|---:|---|---:|---:|
| 50f8ada4-1 | 1010/1010 | 4 / 147 | 0 | post_load/adaptive | 31 | 50.85 / 76.2 / 108.5 / 191.84 / 191.84 |
| 50f8ada4-2 | 1011/1011 | 5 / 139 | 0 | post_load/adaptive | 30 | 53.81 / 81.68 / 124.64 / 234.59 / 234.59 |
| 50f8ada4-3 | 1008/1008 | 4 / 152 | 0 | idle_after_500k/a06 | 5 | 58.5 / 78.39 / 159.01 / 159.01 / 159.01 |
| 50f8ada4-4 | 982/982 | 4 / 180 | 0 | post_load/a01 | 7 | 56.15 / 76.39 / 185.4 / 185.4 / 185.4 |
| 55d733ad-1 | 1019/1019 | 3 / 144 | 0 | post_load/adaptive | 31 | 48.23 / 82.31 / 117.06 / 238.88 / 238.88 |
| 55d733ad-2 | 996/996 | 5 / 166 | 0 | post_load/a04 | 7 | 54.25 / 76.25 / 255.98 / 255.98 / 255.98 |
| 55d733ad-3 | 1008/1008 | 6 / 153 | 0 | idle_after_500k/a07 | 6 | 48.22 / 94.46 / 156.82 / 156.82 / 156.82 |
| 55d733ad-4 | 1028/1028 | 5 / 134 | 0 | download/a01 | 13 | 70.13 / 78.94 / 232.17 / 232.17 / 232.17 |
| 84dad681-1 | 1020/1020 | 8 / 140 | 0 | post_load/a01 | 7 | 59.31 / 75.23 / 177.31 / 177.31 / 177.31 |
| 84dad681-2 | 1014/1014 | 5 / 136 | 0 | idle_after_100k/a06 | 6 | 61.38 / 76.68 / 150.33 / 150.33 / 150.33 |
| 84dad681-3 | 984/984 | 8 / 167 | 0 | post_load/a01 | 6 | 55.97 / 89.52 / 161.04 / 161.04 / 161.04 |
| 84dad681-4 | 1036/1036 | 6 / 127 | 0 | upload/a02 | 10 | 53.88 / 101.73 / 280.79 / 280.79 / 280.79 |
| 7e88c03b-1 | 1011/1011 | 3 / 159 | 0 | post_load/a10 | 6 | 58.89 / 70.54 / 198.97 / 198.97 / 198.97 |
| 7e88c03b-2 | 1030/1030 | 5 / 133 | 0 | idle_after_5000k/a08 | 5 | 50.55 / 68.8 / 143.47 / 143.47 / 143.47 |
| 7e88c03b-3 | 1021/1021 | 1 / 145 | 0 | upload/a08 | 14 | 46.2 / 93.5 / 158.05 / 158.05 / 158.05 |
| 7e88c03b-4 | 1014/1014 | 9 / 134 | 0 | upload/a03 | 14 | 57.85 / 85.13 / 212.88 / 212.88 / 212.88 |
