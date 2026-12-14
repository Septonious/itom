# ITOM 2.0 RC7 field investigation

This is an engineering build for a controlled retest. Stage II remains open. The screen for medians over 400 ms vetoes unusable phases. Clearing it alone cannot satisfy either home policy.

## Field package

[Download the RC7 APK and Linux executable together](https://github.com/Septonious/itom/actions/runs/49193012286/artifacts/16709755510) · [GitHub build](https://github.com/Septonious/itom/actions/runs/49193012286) · [Source](https://github.com/Septonious/itom/commit/2fc9068ffbf837d871091ba593abcd3730d416c6) · [Trial register](rc7-register.md)

This pair tests a change in **which ready mailboxes can carry the first messages**. The RC6 session had elevated RTT before the transfer. Disabling path probes in the reproduction did not remove the delay. The new schedule reduces routine diagnostic work while preserving the adaptive sampling rate. With the recorded startup ledger and fixed service by line, independent application idle median moved from 197.0 to 121.1 ms in one paired replay. One account still failed during upload. When each line cycled through the full range of service times, the advantage shrank to about 5 ms (221.1 to 216.0 ms). These results warrant a controlled retest. They do not predict a 121 ms phone RTT.

Sign in to GitHub for Actions artifacts. The full ZIP has SHA-256 `e88598284f94007a31878a46d99e39a37b0818d0e1d88892016768c20a376742`. Extract into an empty private directory, check `SOURCE.txt` against `2fc9068ffbf837d871091ba593abcd3730d416c6` and run `sha256sum -c SHA256SUMS` there. Use both files from this archive.

1. Disconnect older clients. Keep independent access to the hosts. Stop the primary with manager option 8 and an optional exit with exit option 3. Back up the executables, units and stopped state under `/var/lib/itom` or `/var/lib/itom-exit`. Copy the verified executable to `/tmp` on each relevant Ubuntu amd64 host.
2. On the **optional separate exit host** use the first command below. Retain the working TCP pairing and start with exit option 2. On the **primary** use the second command. Do not initialize the existing profile again or run two primary services on the same accounts.
3. Enable server tracing with 14 and export the private client profile with 5 if needed. To match the RC6 session choose direct routing with 19 → 8 only if exposing the primary address to destinations is acceptable. For forced exit use 19 → 7 and check 19 → 2. Start the primary with 7 and check 1.
4. Install `itom-2.0-rc7-arm64.apk` on arm64-v8a. Version 2.0.0-rc7 (20027) uses `org.itom.client.rc7` alongside RC6. Import the profile, recheck VPN permission, app routing, DNS and Android always-on or lockdown assignment. Keep the same network and Speedtest destination. Use the [short field protocol](rc6-field.md#short-test-protocol) with RC7. Save both exports **before disconnecting**, including primary option 13. Only the last five minutes survive until stop.

Optional exit host only

```sh
cd /tmp && chmod 700 itom-2.0-rc7-linux-amd64.bin && sudo ./itom-2.0-rc7-linux-amd64.bin install-exit && sudo /usr/local/bin/itom-exit
```

Primary host only

```sh
cd /tmp && chmod 700 itom-2.0-rc7-linux-amd64.bin && sudo ./itom-2.0-rc7-linux-amd64.bin install && sudo /usr/local/bin/itom
```

## What failed in RC6

The phone measured 107 / 79.1 Mbps and 249 / 319 / 305 ms idle / downloading / uploading in Speedtest, with 11 ms jitter. The server recorded direct routing. All 383 completed adaptive and 435 completed same-account samples had direct scope. The 17 separate ingress probes also succeeded. The numbers below are tunnel measurements. Speedtest uses its own endpoint.

All RTT distributions use **minimum / median / p95 / maximum in milliseconds**, followed by the sample count. The field table uses launch time relative to the first phone runtime record. Approximate transfer boundaries follow delivered byte counters on both sides. Gaps omit transitions. A single pinned observation at 1,386 ms is real even though every request in that series returned.

| Interval in seconds | Adaptive mail echo | Same-account echo, pooled | Ingress only |
|---|---|---|---|
| Before transfer, 0–36 | 206.7 / 247.3 / 310.1 / 396.4 (141) | 207.4 / 282.8 / 372.9 / 440.7 (176) | 204.7 / 235.6 / 272.7 / 272.7 (6) |
| Download, 36–52 | 160.6 / 275.8 / 376.9 / 454.5 (57) | 224.1 / 349.4 / 448.2 / 453.4 (27) | 236.4 / 272.3 / 280.7 / 280.7 (3) |
| Upload, 54–72 | 216.0 / 273.7 / 491.9 / 584.1 (71) | 232.8 / 334.9 / 578.0 / 1386.1 (40) | 254.1 / 256.3 / 299.2 / 299.2 (3) |
| Recovery, 74–98 | 215.0 / 235.4 / 295.8 / 407.5 (95) | 215.0 / 277.2 / 345.8 / 514.4 (170) | 214.2 / 241.4 / 258.2 / 258.2 (4) |

The phone and server recorded 50 and 55 runtime snapshots, respectively. Across allocated lines, the phone's sampled empty command times were 5 / 7 / 10 / 56 ms (403) and the server's were 2 / 2 / 8 / 29 ms (444). The respective interactive APPEND times were 62.2 / 123.2 / 166.3 / 525.1 ms (404) and 57.6 / 116.8 / 148.3 / 889.3 ms (444). These are last observations sampled at two-second intervals. They can repeat and miss short peaks. Adding the two APPEND medians gives 240 ms, close to the observed idle echo scale. It is **not a lower bound**. Readers can observe mail before a tagged response and the two medians come from different transactions. No time was subtracted from any recorded RTT.

There was little evidence for a failed route. The client and server ended with nine and one retransmissions respectively. Direct DNS recorded 11 primary and 14 backup wins and eight lookup failures by 20 seconds. The failure count stayed flat through both transfers. There was no IMAP fallback. A DNS lookup delay cannot explain the steady RTT on an already-open application stream.

### Why the mailbox matters

Across the eight original lines, the rank correlation between **idle pinned RTT** and the **sum of phone and server median idle APPEND durations** was 0.905 (Spearman). Both summaries use the same nominal 0–36 second window. The phone and server clocks are independent. This is a descriptive comparison across eight lines, with no causal inference or one-way time estimate. Line 2 had the slowest idle publications and the highest idle RTT. Under load, line 2 in download and line 5 in upload exceeded the 400 ms median limit. Line 8 produced the largest isolated spike. The pooled median hides both failures.

| Line | Sum of idle APPEND medians, ms | Pinned idle | Pinned download | Pinned upload | Pinned recovery |
|---|---|---|---|---|---|
| 1 | 203.0 | 212.2 / 233.1 / 310.8 / 315.3 (21) | 224.1 / 227.3 / 270.9 / 270.9 (5) | 268.9 / 318.0 / 327.2 / 327.2 (3) | 225.9 / 248.2 / 333.2 / 514.4 (21) |
| 2 | 281.2 | 291.9 / 323.9 / 421.6 / 432.0 (24) | 328.9 / 433.8 / 453.4 / 453.4 (4) | 305.6 / 357.9 / 578.0 / 578.0 (6) | 310.5 / 328.0 / 362.2 / 392.3 (21) |
| 3 | 195.7 | 207.4 / 234.3 / 334.1 / 375.8 (24) | 245.7 / 278.7 / 382.4 / 382.4 (3) | 245.1 / 272.9 / 300.8 / 300.8 (2) | 215.0 / 231.5 / 283.2 / 341.0 (20) |
| 4 | 257.1 | 263.5 / 290.3 / 351.2 / 404.0 (25) | 281.1 / 371.2 / 448.2 / 448.2 (3) | 260.6 / 337.6 / 465.8 / 465.8 (6) | 271.8 / 293.8 / 322.6 / 327.7 (22) |
| 5 | 241.3 | 252.3 / 294.7 / 386.2 / 386.2 (18) | 308.7 / 349.4 / 373.7 / 373.7 (3) | 264.1 / 459.4 / 593.7 / 593.7 (6) | 255.9 / 277.7 / 317.2 / 345.8 (22) |
| 6 | 247.4 | 267.2 / 287.4 / 369.9 / 369.9 (16) | 369.7 / 396.4 / 423.0 / 423.0 (2) | 285.4 / 356.5 / 432.8 / 432.8 (5) | 258.7 / 288.5 / 355.5 / 386.1 (22) |
| 7 | 241.1 | 250.8 / 279.6 / 397.5 / 440.7 (26) | 297.8 / 354.0 / 412.4 / 412.4 (4) | 266.6 / 355.9 / 434.2 / 434.2 (7) | 240.4 / 267.9 / 321.6 / 337.5 (22) |
| 8 | 204.7 | 224.2 / 239.1 / 319.2 / 361.5 (22) | 228.8 / 371.6 / 380.7 / 380.7 (3) | 232.8 / 278.5 / 1386.1 / 1386.1 (5) | 220.3 / 233.4 / 268.2 / 295.6 (20) |

The last observed interactive queue wait across allocated-line snapshots was 0.0 / 0.1 / 32.2 / 235.8 ms on the phone and 0.0 / 0.0 / 30.5 / 203.4 ms on the server. Tag waits were 0.0 / 0.0 / 11.7 / 265.6 ms and 0.0 / 0.0 / 20.3 / 169.9 ms, respectively. These last-value counters can retain an earlier event. Long waits can compound a spike. The typical observed wait is too small to account for the entire idle delay.

### Did the DNS-era probe change matter?

The [RC22 account sampler](https://github.com/Septonious/itom/blob/090fb630109210afe59cd354824d28586420042c/src/core/tunnel/account_probe.go) used a one-second timer in [090fb630](https://github.com/Septonious/itom/commit/090fb630109210afe59cd354824d28586420042c). [RC32](https://github.com/Septonious/itom/commit/ee5c9b2d52b0076be3a1cce6f7ecd6b3c5e13f59) pinned latency payloads to mail. [RC33](https://github.com/Septonious/itom/commit/a078526f7b543a4f8d84d2d06bde90c1298c5cae) introduced the shared exit echo path. The initial scheduler in [64a5577b](https://github.com/Septonious/itom/commit/64a5577b876378292de6c424b3ae9e4ea7e9a963) used a 100 ms adaptive timer alongside rotating 250 ms groups. [RC34](https://github.com/Septonious/itom/commit/c5b453d555aa466f71ddbf53142715938beef7eb) changed the adaptive timer to 250 ms. With eight accounts, the latter could submit one adaptive and two pinned echoes together every 250 ms, up to 12 requests and 12 replies per second before skips. The separate low-rate ingress check is additional. This history supports a change in measurement scope and diagnostic load. We have no simultaneous field control that isolates the DNS integration from the scope change.

The scheduler and mail probe code were unchanged between 2.0 RC3 and RC6. In the previous RC3 phone capture the adaptive RTT was 135.4 / 173.2 / 281.6 / 903.2 ms (467) and sampled phone APPEND was 46.8 / 72.9 / 128.8 / 324.3 ms (680). This historical comparison is observational. Network and server conditions differed.

### Reproducing the delay

The [Go provider](../../src/qualification/provider/rc6_service.go) uses eight two-second bins per phase per endpoint, from the nearest samples to seconds 2–16, 38–52, 56–70 and 76–90. It applies the observed costs only to CONTROL and retains the original DATA model. To avoid double-counting, the fixture deducts nominal command RTT and the configured tag delay once. It leaves service outside the bins to the standard fixture. Two visibility assumptions hold total modeled occupancy constant. One applies service before publication. The other moves half behind publication. The real split remains unknown.

The rank replay rotates cost ranks across accounts. In the two ten-account bins it samples the eight octile midpoints. The [line replay](../../src/qualification/provider/rc6_lines.go) preserves the paired slot order of the first eight accounts. Only two snapshots exist for each of two temporary accounts. Repeating those two points outside their original interval is a favorable sensitivity assumption. The adverse arm adds 100 ms to both standby slots at both endpoints. Unobserved slots use the ordinary fixture. In particular, s25 assigns line 11, which had no observed active service in the field run. No account IDs or timing tables from these fixtures are used as production selection rules.

| Local rank replay on unchanged RC6 | Independent idle TLS | TLS during download | TLS during upload | Recovery TLS |
|---|---|---|---|---|
| Full sampler | 192.0 / 216.2 / 252.0 / 295.7 | 132.6 / 242.5 / 309.1 / 428.0 | 198.9 / 257.3 / 348.5 / 419.4 | 198.6 / 224.3 / 260.5 / 268.4 |
| Sampler disabled for diagnosis | 195.1 / 221.8 / 245.9 / 268.1 | 136.0 / 245.1 / 375.4 / 513.1 | 193.1 / 237.6 / 315.5 / 525.7 | 196.2 / 222.8 / 240.0 / 241.4 |

Disabling only the path scheduler left the high idle delay in place. The disabled run necessarily failed the path-evidence check. The enabled run had an incomplete upload sample on one account. Neither qualifies. Sparse adaptive sampling at 500 ms gave idle 191.0 / 223.6 / 312.6 / 414.6. Staggering with the old group size gave 186.4 / 225.5 / 300.7 / 321.1 and missed one account during download. An experimental six-millisecond coalescing window on the older RC5 tail gave first echoes of 305.9 / 403.7 / 706.4 / 795.2 and was discarded. These local runs were diagnostic builds with Go overlays on the unchanged RC6 product. Some variants shared the two-CPU runner. Use the independent CI runs for throughput comparisons.

### The account change

The server tried ten accounts at 40.77 s, entered learning at 43.77 s and requested a resource rollback at 44.77 s. The phone reported peer storage pressure on the ninth line at 44.00 and 46.00 s. Its startup ledger held 17,783,416 recovered bytes, above the 16 MiB recovery trigger, even though 48,801,160 bytes of bulk headroom remained. The capacity trial checked peer pressure and headroom but missed **local** storage pressure before borrowing. The controller correctly restored the prior membership. This explains the short-lived expansion. It cannot explain the high latency before the transfer.

During those two snapshots the ninth line took 70.7 and 68.9 ms on the phone and 65.5 and 67.7 ms on the server. The tenth took 62.2 and 62.7 ms on the phone and 57.6 and 61.4 ms on the server. No conclusion about a stable provider preference or a particular IP follows from two samples.

## Changes and safeguards

- The [grant planner](../../src/core/tunnel/adaptive_accounts.go) admits up to a quarter of the starting entitlement from additional ready readers. For eight, that is at most two. It keeps the bootstrap prefix, skips pressured alternatives and uses recent publication service when both candidates have observations. This is bounded exploration and depends on which readers have become ready. The admission controller still decides the authorized grant, overlap, two-account minimum and ceiling. No new sockets are required. No optional expansion borrows a line reporting local or remote storage pressure, control backpressure or writer recovery.
- The [probe scheduler](../../src/core/tunnel/path_probe_scheduler.go) alternates adaptive and pinned slots, spaced 125 ms apart. At eight accounts it retains four adaptive requests per second and rotates four pinned opportunities per second. A healthy sweep takes about two seconds. A refused admission can use one spare opportunity at the next pinned turn for six to eight accounts. It cannot retransmit an accepted probe or retry a retired member. Declined submissions remain distinct from accepted probes that time out. Even-sized account windows now average the middle pair, rounded to the nearest millisecond. Changing the display does not change application measurements.
- The [regression tests](../../src/core/tunnel/rc7_latency_test.go) cover two to twenty accounts, decline and grant rotation, scope and sharing, pressure recovery, stale service handling and the two-sample display. The retention replay restores generated reservations before startup and checks the actual server trace. Old message contents were unavailable. The harness previously seeded an obsolete namespace for recovery tests and the wrong directory for native clients. Normal clean runs never requested that seeding.
- No changes to packet authentication, storage ownership, cleanup fences, exit routing, the two direct DNS settings or the wire format. No provider actions were run. These experiments do not establish that the real provider will publish earlier or sustain faster standby service.

## Paired observations

These are native application measurements using the real Go client, server and a controlled local IMAP service. All rows in the next table use the same mixed traffic with 32 TLS openings and short writes, six UDP streams and separate measured transfers. A first echo measures 64 bytes after dialing. The eight-account cap isolates initial assignment. The dynamic case and `TestRC7ReplaysRC6StorageRollback` exercise separate parts of the capacity decision. The capped trial cannot show what a live ten-account attempt would have done.

| Build and case | Mbps ↓ / ↑ | Idle RTT | Download RTT | Upload RTT | Recovery RTT | First echo |
|---|---|---|---|---|---|---|
| RC6 restored s26 | 121.7 / 130.0 | 186.6 / 197.0 / 219.8 / 227.2 | 165.7 / 237.4 / 298.7 / 340.8 | 180.2 / 234.2 / 319.7 / 336.0 | 188.3 / 201.8 / 223.8 / 228.1 | 217.0 / 266.5 / 480.6 / 480.9 |
| RC7 restored s25 | 112.5 / 118.2 | 113.9 / 121.1 / 179.5 / 224.1 | 123.3 / 205.6 / 292.2 / 345.9 | 121.5 / 191.5 / 322.4 / 1303.5 | 115.9 / 121.4 / 185.9 / 196.7 | 166.5 / 192.6 / 254.8 / 282.5 |
| RC6 empty s23 | 126.8 / 123.1 | 181.1 / 194.3 / 219.5 / 245.3 | 166.6 / 230.4 / 307.9 / 379.6 | 158.7 / 226.1 / 357.9 / 535.0 | 185.6 / 203.5 / 223.4 / 243.8 | 213.1 / 244.1 / 394.2 / 496.3 |
| RC7 empty s22 | 124.2 / 126.4 | 112.4 / 124.9 / 156.4 / 169.3 | 122.4 / 187.8 / 261.1 / 319.5 | 119.8 / 191.1 / 270.1 / 302.4 | 116.3 / 122.9 / 136.3 / 139.7 | 144.8 / 211.0 / 324.8 / 324.8 |
| RC7 adverse spare s24 | 119.6 / 116.0 | 184.0 / 200.1 / 231.4 / 259.1 | 147.3 / 254.5 / 341.4 / 577.0 | 168.2 / 254.6 / 311.3 / 425.9 | 194.0 / 206.5 / 220.4 / 220.9 | 232.8 / 298.4 / 395.9 / 396.0 |
| RC7 rotating ranks s20 | 128.7 / 118.1 | 185.3 / 216.0 / 250.5 / 258.9 | 141.2 / 241.1 / 288.5 / 356.7 | 177.4 / 234.2 / 289.0 / 366.6 | 188.2 / 217.3 / 258.0 / 269.1 | 191.2 / 274.9 / 434.2 / 434.2 |
| RC7 ranks, early visibility s21 | 126.5 / 119.9 | 97.6 / 117.7 / 131.4 / 146.1 | 77.0 / 127.0 / 160.2 / 308.9 | 91.4 / 133.0 / 164.3 / 273.4 | 104.4 / 117.2 / 143.9 / 190.1 | 106.2 / 137.6 / 274.2 / 399.1 |

The two restored runs began with identical byte reservations. Only line 9 was under startup pressure. RC6 chose lines 1–8. RC7 chose 1–6, 10 and 11. The adaptive mail echo on RC6 was 180.4 / 205.4 / 253.8 / 276.6 ms at idle and 194.8 / 237.8 / 304.8 / 382.8 ms during upload. On RC7 it was 110.4 / 125.6 / 219.1 / 220.4 ms and 121.9 / 222.5 / 331.3 / 567.0 ms. Both returned all measured adaptive and pinned replies in their sampled phases. RC7 skipped one adaptive and 143 pinned admissions. RC6 skipped four and 168. The different request budgets make simple skip counts unsuitable as success rates.

The restored RC7 run saved 75.9 ms of median idle application time and 31.8 / 42.7 ms under load. It lost 9.2 / 11.8 Mbps and the upload maximum rose to 1,303.5 ms. The second account measured 291.0 / 472.4 / 521.0 / 521.0 ms on five pinned upload replies. That **fails** the usability check. On uncorrelated ranks one pinned upload timed out. The five successful replies there measured 215.6 / 301.8 / 329.8 / 329.8 ms. A time-varying advantage requires actual fresh evidence about a line. The unchanged RC6 path on rotating ranks in 3d285ae6 recorded 185.4 / 221.1 / 254.7 / 278.4 ms at idle. The optimistic early-visibility row is a sensitivity test, outside the client's control.

### Separate the two changes

The local two-by-two comparison uses the same fixed-line ledger case in sequence with one Go worker and provider at a time. The baseline uses the RC7 measurement harness and version string with both `adaptive_accounts.go` and `path_probe_scheduler.go` restored from `fda57290` using Go overlays. The two middle rows each restore just one file. Each is one run. Compare direction and scale only.

| Build and case | Mbps ↓ / ↑ | Idle RTT | Download RTT | Upload RTT | Recovery RTT | First echo |
|---|---|---|---|---|---|---|
| RC6 behavior | 121.3 / 106.7 | 190.8 / 205.2 / 246.7 / 269.0 | 143.6 / 242.6 / 335.7 / 395.2 | 193.0 / 241.1 / 331.9 / 550.1 | 196.9 / 207.3 / 227.4 / 235.9 | 208.8 / 237.4 / 484.2 / 523.7 |
| New scheduler only | 117.5 / 117.7 | 187.9 / 206.4 / 323.5 / 328.4 | 169.7 / 243.7 / 348.2 / 494.6 | 184.9 / 236.1 / 337.6 / 1066.6 | 186.6 / 203.4 / 220.9 / 226.4 | 208.0 / 260.9 / 440.6 / 441.6 |
| New grant only | 94.5 / 116.6 | 115.5 / 124.5 / 217.8 / 243.6 | 120.2 / 203.6 / 334.4 / 512.1 | 128.2 / 227.2 / 314.1 / 363.8 | 114.2 / 121.7 / 161.5 / 195.7 | 169.0 / 216.0 / 385.1 / 385.4 |
| Both changes | 91.1 / 116.7 | 115.2 / 159.9 / 237.4 / 289.5 | 122.1 / 211.5 / 356.0 / 480.6 | 119.1 / 212.4 / 287.9 / 298.6 | 116.9 / 121.8 / 172.0 / 212.7 | 143.6 / 240.0 / 440.3 / 449.5 |

Changing the timer alone moved idle median by +1.2 ms. Changing the grant alone moved it by −80.7 ms. Both runs with the new grant assigned the same eight accounts as s25. With both changes enabled, idle median fell by 45.3 ms locally. Download rate also fell from 121.3 to 91.1 Mbps. Local pinned upload on line 2 went from 139.9 / 500.7 / 702.8 / 702.8 ms (12 replies) to 224.0 / 302.1 / 492.9 / 492.9 ms (3 replies). The higher median on GitHub and the small samples preclude a reliability claim. The main explanation in this model is access to faster ready mailboxes. Two field observations on a spare line cannot establish a lasting benefit. A provider whose service cost depends on total request volume might also respond differently to a lighter sampler. The model fixes service time and does not infer a provider throttling rule.

A separate local experiment moved slower publishers to the back of the first batch of feedback when most writers had recent service evidence. The second account measured 282.3 / 476.6 / 566.4 / 566.4 ms and 287.8 / 321.0 / 578.4 / 578.4 ms under upload. Independent download RTT was 122.4 / 206.7 / 310.4 / 356.1 ms and 121.6 / 209.6 / 361.8 / 438.0 ms. One veto remained and the first echo p95 reached 644.9 ms in the other trial. The change was discarded. An experiment on the RC5 tail with the new grant and spaced probes still missed the UDP download check at 227.7 / 402.1 / 843.8 / 1193.3 ms. An early grant experiment that drew from two artificially slower alternatives lost download throughput to 55.7 Mbps with 143.7 / 273.6 / 412.3 / 435.5 ms RTT. That is a reason to keep the adverse sensitivity case. No evidence supports treating an unanswered probe as zero or changing the requested account on a pinned measurement.

## Qualification decision

- The [shared offline checks](results/2fc9068ffbf8.md) on the [clean source](results/2fc9068ffbf8.json) passed 19/19, including 402 tests and eight fuzz seed suites. Independent demand was not rerun. The earlier 147/420 misses remain open. The Android workflow checks the APK signature, package and native revision, ABI, embedded routing assets and checksums, runs JVM tests and exercises a separate populated diagnostics layout. Both integrated jobs passed, including the packaged ARM64 launch on Android 15 using ARM translation. Neither Android job uses the provider.
- The [ordinary home workload](https://github.com/Septonious/itom/actions/runs/49193012277) exceeded 200 Mbps each way in all ten base runs. Mean rates were 232.3 / 230.9 Mbps. Pooling individual application observations by phase gives idle 43.7 / 71.7 / 97.2 / 123.4, download 43.1 / 76.6 / 104.5 / 131.9, upload 39.2 / 75.9 / 107.0 / 137.1 and recovery 41.5 / 70.4 / 94.7 / 112.6 ms. These values exclude both delayed holdouts and cannot replace the per-account checks. **Only h2 and h5 passed strict. No trial passed the low-latency alternative.** Seven ordinary runs missed the five-second ramp, h7 missed the minimum sustained window and h9 had a 207.2 ms maximum after a burst. Misses overlap. Both holdouts missed both policies.
- The [replay matrix](https://github.com/Septonious/itom/actions/runs/49193012278) cleared 17/20 current cases. Six archived controls are separate. The remaining three failures were the s19 crossed RC5 tail with a 305.8 / 479.8 / 696.3 / 737.3 ms first echo, the s20 pinned timeout and the s25 pinned upload median. The shorter historical driver saw a regression to 19.1 Mbps down in the old direct-tail case, versus 43.3 on the unchanged RC6 path. Both completed. [Earlier RC22](rc6-results.md) stopped after 14.9 Mbps with an incomplete first-echo set. A blind rollback has no demonstrated advantage under that load.
- One of six mobile cases cleared the veto. At 170/88 Mbps with a paired exit, verified throughput was 47.9 / 51.9 Mbps. Timed 5/5, the fixed file and both 20/10 cases finished with at least one pinned median over 400 ms. The unlimited origin at 5/5 exhausted the drain deadline. Its upload and recovery remain unverified. The [full register](rc7-register.md) retains the measured distributions, failures and archived controls.
- The local first candidate ran all core, native and mailstream package tests. Six experimental mailstream cases were skipped. The final patch reran the affected tunnel and native suites, vet and race checks on the Go replay tools, the scheduler, grant and admission regression subset under repeated shuffled race testing and the Python gate tests. A final 25 shuffled race repetitions of the RC7 tunnel tests and the service, visibility and phase tests passed on the packaged code. The standalone Go engine was unchanged. The independent recheck of CI summaries recomputed sample counts, losses, min, median, nearest-rank p95 and max for each available application, mail path, UDP and first-echo distribution. It verified rates with recorded byte totals and elapsed time where available. Across the baseline, first candidate and final pair that covered 52,781, 68,577 and 75,651 observation slots respectively, including missing events. The twelve additional short comparisons were checked separately.

### Reproduce

Use the exact packaged commit in a clean checkout with the pinned Go toolchain and dependencies. Keep output outside the checkout. The pressure case intentionally exits unsuccessfully if the pinned median or any other veto recurs.

```sh
python3 scripts/stage2/qualify.py
cd src/core
go test -count=1 -race -shuffle=on -mod=readonly ./tunnel -run 'RC7|RC33|Probe|RTT|Grant|Admission'
cd ../qualification
go test -count=1 -race -mod=readonly ./provider ./worker
out=$(mktemp -d)
python3 replay_home.py "$out/retained" --revision itom-2-0-rc7 --field-mix direct --field-tail --tail-source rc6-lines --rc6-retention
```

For clean fixed lines remove the retention flag. For the adverse or rotating cases also change the tail source to `rc6-adverse` or `rc6` and use a fresh output directory. Apply `--early-visible` only for the visibility sensitivity. Qualification always keeps the unmodified home policies.

### What would change the decision

Pair fresh direct and exit captures on the same connection and compare the actual grant, sustained APPEND service on new lines, duration of publisher occupancy, per-account sample coverage and the independent application latency. A pinned median over 400 ms still fails even when the application is fast. If slower accounts persist, measure time spent waiting for the writer separately from submission to first reader visibility before changing the service model. Keep the pressure guard, two-line floor, recovery path and budgets in all comparisons. Field acceptance and production integration remain open. Stage III stays deferred.
