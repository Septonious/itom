# ITOM 2.0 RC9 · eight-account Wi-Fi retest

14 December 2026 · [Source 2de02514](https://github.com/Septonious/itom/commit/2de02514baad5377d38746062f72e299a44be49e) · [Build and launch](https://github.com/Septonious/itom/actions/runs/49356060947) · [RC8 control](rc8.md)

**For field measurement. Both home policies remain open.** RC8 delivered 136 Mbps down and 230 Mbps up on direct Wi-Fi while expanding to 14 accounts. Download missed even the 150 Mbps alternative. The pair cannot qualify as an eight-account measurement. RC9 enforces that budget on the signed-in user and records the peak on both machines. No RC9 field measurements are available yet.

## Install the matched pair

[Both files and checksums](https://github.com/Septonious/itom/actions/runs/49356060947/artifacts/16793485467) · [Android ARM64](https://github.com/Septonious/itom/actions/runs/49356060947/artifacts/16793260871) · [Linux amd64](https://github.com/Septonious/itom/actions/runs/49356060947/artifacts/16793430440)

Sign in to GitHub with repository access. Unzip the matched archive in a new private directory. Compare SOURCE.txt with the source above and run `sha256sum -c SHA256SUMS`. These hashes apply to the individual extracted files.

~~~text
939d3f2cf033cce105248b3fa83814ea965c24ff3990798b977282d75570a1f0  itom-2.0-rc9-arm64.apk
3da99a6787107df1aa9472dec4f31bfb9061327971906985103019f7e166e40c  itom-2.0-rc9-linux-amd64.bin
~~~

1. Keep independent access to the primary. Disconnect the old app. Stop the old primary in its manager with 8. Save the stopped state, service unit and binaries for rollback. Use a single running primary with the existing accounts. Place the verified binary in /tmp.
2. On the primary run the following command.

~~~sh
cd /tmp && chmod 700 itom-2.0-rc9-linux-amd64.bin && sudo ./itom-2.0-rc9-linux-amd64.bin install && sudo /usr/local/bin/itom
~~~

3. Enable logging and tracing with 14 before starting with 7. Check 1 and verify the route under 19 → 2. Keep the same direct route for comparison if disclosing the primary IP to destinations is acceptable. For a separate exit test follow [the existing manager procedure](rc8.md#downloads-and-installation) using the RC9 binary on the exit host.
4. Install the side-by-side APK (org.itom.client.rc9, 2.0.0-rc9, code 20029). Import the existing profile or use a fresh private invitation from 5. Leave spare accounts enabled and use **Automatic limit**. A lower explicit profile limit still applies. Recheck Android VPN permission, app routing, DNS and any always-on assignment.
5. Turn on **Settings → Diagnostics → Logs and tracing**. Connect on the same Wi-Fi and allow 30 seconds idle. Run one Speedtest on the same destination, note the phase changes and let the connection recover for 15 seconds. Save the result. **Before disconnecting**, export the app ZIP and use 13 on the primary. Both captures roll at five minutes and reset on session changes. Keep each run separate and private.

## What changed

- [Account grants](https://github.com/Septonious/itom/commit/df5357eca32857b978b6b09259da0fd5e6e9ddc9) use the existing authenticated v4 negotiation. The testing APK derives its request from the application ID on startup and rebind. A primary compiled with an RC revision independently clamps each user's grant before admission and live reallocation. The existing two-account minimum remains. Excess inventory stays in the profile for substitution. At capacity RC9 retires outgoing accounts and waits for acknowledgement before filling vacancies. Even a disjoint switch retains two paths.
- Eight is the maximum active grant per user, equivalent to 32 steady client IMAP roles. It is not a global count of TCP sockets. Initial discovery can open one CONTROL reader per configured account. The primary also keeps standing listeners. With the standard ITOM application ID and a non-RC primary the extra limit disappears. A mixed pair still negotiates the lower request or server limit. Test replacements with matched versions.
- [Field records](https://github.com/Septonious/itom/commit/2337457daaacbc07d62b470124cd546ba80f22db) contain the negotiated ceiling, committed width, the union including prepared replacements and a session high-water mark that survives a rollback between snapshots. They also report the saturated DATA baseline and active home pacing ceiling in bytes/s. The importer accepts historical RC8 pairs, checks revision and grant evidence for RC9, and rejects unsuitable fixed-eight exports. The Android limit editor and startup counts follow the package budget.
- The client uses existing authenticated same-account samples to rank small ordinary records after a quiet interval. It needs five eligible readings from the current generation, at most five seconds old. Differences within 15 ms of the median have no influence. Beyond that band the cost adjustment is one third of the difference, bounded to ±15 ms. This leaves pinned probes, bulk striping, loaded scheduling and receipt batches alone. No extra probes.
- The home sender can take its usual 25% pacing step when delivery is uneven but independently confirmed. The added condition requires a limited 250–500 ms interval, a new full DATA sample, a recent CONTROL observation within 45 ms of baseline and at most 180 ms, and DATA within 100 ms of the saturated baseline. Delivery rate, the paired-clock estimate and ACK bytes over the window must each support at least 75% of the current pacing ceiling. Existing repeat confirmation, slow-link and queue guards remain. A deterministic test raises 25 to 31.25 MB/s on two qualifying observations and keeps the flight ceiling at 6,650,000 bytes. It makes no claim about delivered speed.

## RC8 field evidence

All distributions below give **min / median / nearest-rank p95 / max in ms (sample count)**. The screenshot's 173 idle, 184 download, 177 upload and 11 jitter are Speedtest summary values. The phone's adaptive delivery probes measure a separate round trip. Phase boundaries are inferred from the transfer load on the phone's clock.

| Adaptive sample | RTT |
|---|---|
| Entire recording | 122.32 / 159.55 / 219.86 / 870.13 (375) |
| Idle, 6–32 s | 129.44 / 157.53 / 204.91 / 302.99 (103) |
| Download, 32–48.5 s | 130.98 / 165.57 / 347.22 / 870.13 (56) |
| Upload, 49–57.5 s | 122.32 / 166.45 / 218.22 / 415.77 (31) |
| Recovery, 59–94 s | 123.79 / 153.29 / 211.05 / 474.40 (140) |

The two files contained 390 phone and 421 primary windows, 108,412 and 138,547 recorded commands, zero command failures or recorder drops and 6 and 14 missing delivery snapshots respectively. 858 of 861 admitted probes matched across the pair. Three lacked an outcome at capture. Zero recorded timeouts or late returns. Another 175 offers were declined, 159 for a reserved tag. Probe conclusions apply to admitted work. The server clock lead was bounded to 1.332–1.443 seconds. Cross-host comparisons use the midpoint with about 56 ms uncertainty.

The phone went from 32 to 40, 48 and 56 roles. The initial set was slots 1–6, 9 and 10. Probe eligibility reached 10 around 34.89 s, 12 at 46.91 s and 14 at 55.94 s. Eligibility can fall independently of the grant. Accounts outside the initial set contributed 19.49% of 324,566,424 downlink DATA APPEND MIME bytes and 32.81% of 194,231,036 uplink bytes in those intervals. These fractions do not convert the Speedtest into eight-account goodput.

The slowest adaptive offer began at 45.036 s. Its return on slot 10 at 45.906 s followed a CONTROL FETCH on that reader lasting 1,036.5 ms from 44.788 s and another fetch returning nine messages in about 82 ms. The primary handled the challenge in microseconds. The overlap points to delayed reading. The traces cannot attribute the stall to a specific ISP hop or provider backend.

For snapshots with more than 2 MB outstanding, 39/50 on the primary during download were limited, compared with 3/24 on the phone during upload. Smoothed bulk RTT was 233.91 / 342.34 / 507.65 / 634.95 (50) and 195.02 / 254.78 / 293.55 / 300.02 (24), respectively. At 200 Mbps and 342.34 ms, the no-overhead flight estimate is 200,000,000 × 0.34234 / 8 = 8.56 MB. The median downlink allowance was 6.60 MB. This suggests flight pressure. Increasing it without a queue bound could worsen the observed tails.

To check the quiet-path hypothesis, group each pinned outcome by the latest completed reading available **before** its offer, using the same five-reading requirement and 15 ms band. The faster and slower groups during idle produced 116.85 / 154.22 / 225.29 / 303.33 (22) and 137.00 / 181.27 / 247.97 / 248.64 (24). During recovery the groups produced 122.94 / 164.05 / 228.28 / 398.97 (79) and 139.19 / 197.23 / 303.89 / 577.64 (70). Download reversed the ordering on just seven and four observations. This supports a bounded idle-only experiment. It does not prove a causal improvement.

## Projected Wi-Fi timings in Go

The unmodified importer rejected the expanded RC8 capture for a fixed-eight CSV. For an exploratory comparison only, a temporary local extraction selected slots 1–6, 9 and 10 from that capture. Each phase had to contain all eight together. Other slots could also be active. This retains service timings under expansion. It cannot establish eight-account field performance.

Each 250 ms bin uses median empty CONTROL FETCH and tagged CONTROL APPEND by slot and endpoint. Unobserved cells keep the base fixture. Timing boundaries in phone seconds were 6,32,32,48.5,49,57.5,59,94. The fixture varies CONTROL service. It does not impose the recorded DATA rates or predict the carrier's response to a different workload. The raw archives and private projection stay off GitHub.

The table reports application RTT from the offline client, primary and provider. All listed application phases completed with zero lost application replies. Separate probe checks still apply.

| Run | Mbps ↓ / ↑ | Idle RTT | Download RTT | Upload RTT | Recovery RTT |
|---|---|---|---|---|---|
| RC8 | 122.70 / 117.72 | 107.69 / 132.12 / 194.33 / 244.00 (67) | 123.02 / 148.41 / 253.28 / 355.90 (71) | 121.12 / 192.03 / 279.19 / 442.07 (65) | 126.53 / 174.00 / 216.09 / 218.15 (24) |
| Cap | 120.87 / 110.20 | 110.10 / 134.94 / 205.17 / 302.43 (66) | 118.97 / 149.28 / 214.46 / 228.75 (69) | 127.99 / 181.77 / 272.14 / 431.68 (67) | 109.67 / 179.38 / 244.71 / 257.14 (24) |
| Step, exploratory | 122.41 / 121.66 | 109.40 / 135.00 / 183.28 / 206.99 (67) | 111.09 / 142.36 / 210.54 / 251.16 (70) | 128.52 / 199.54 / 276.68 / 327.59 (65) | 114.56 / 165.52 / 234.57 / 236.00 (24) |
| Combined, exploratory | 123.00 / 119.47 | 110.94 / 131.90 / 183.45 / 199.92 (67) | 124.11 / 149.45 / 224.76 / 370.55 (70) | 122.53 / 196.40 / 271.82 / 301.91 (65) | 109.41 / 172.92 / 217.54 / 232.73 (24) |
| RC9 A | 125.94 / 119.12 | 111.49 / 132.27 / 199.53 / 246.59 (67) | 122.46 / 145.69 / 233.14 / 348.34 (71) | 103.87 / 192.34 / 279.67 / 327.22 (65) | 110.45 / 174.60 / 214.77 / 215.66 (24) |
| RC9 B | 122.50 / 117.69 | 112.72 / 132.08 / 191.75 / 244.02 (67) | 111.83 / 144.65 / 232.62 / 364.23 (70) | 110.68 / 183.21 / 286.88 / 365.00 (65) | 100.07 / 156.69 / 236.96 / 239.84 (24) |
| RC9 C | 128.60 / 123.90 | 108.18 / 130.12 / 207.87 / 276.73 (66) | 115.89 / 143.86 / 224.55 / 292.93 (70) | 119.33 / 193.68 / 286.41 / 299.22 (65) | 112.29 / 166.36 / 243.18 / 260.88 (24) |

The RC9 median rates across three repetitions were 125.94 / 119.12 Mbps. Download p95 moved in a favorable direction against one RC8 run. Upload p95 was flat to worse. These are small, unpaired samples. No evidence yet of a repeatable field gain. All three RC9 runs cleared the 400 ms median screen on this projection and missed the throughput targets.

- Baseline e17d87ad224ee724b8d5a5130008a9131d985f7a used the RC8 runtime. Cap was df5357eca32857b978b6b09259da0fd5e6e9ddc9. Step was a dirty pacing-only trial on the latter. Combined was a dirty ranking and pacing trial on 2337457daaacbc07d62b470124cd546ba80f22db before the nonnegative cost clamp. Treat those two trials as development notes.
- A–C ran from the clean packaged commit with Go 1.27.1, GOMAXPROCS=2. Provider SHA-256 `946221e4a572eac5cfe6a5a853a38eb8fd7ce88ad3a28cdba4888ca6020b3b05`, worker `7e9fa0e50fe0ed6d39a7e109d513a02f61ece950e6f8e22bf18b6f0c71e89050`, projected input `2ffc309a2a0c597471c18826dac97de53f44ede382862f3c4a4725ba15b1342b`.
- In A, B and C both peers recorded a ceiling, peak committed width and peak union of eight. The primary was limited on 45/66, 44/58 and 55/66 samples above 2 MB outstanding. This merits investigation before another rate increase.
- Reimporting the two rotated logs from A gave 293 client and 297 primary grant observations, zero command or probe drops, 538 matches from 540 admissions and two outcomes missing at capture. Adaptive RTT was 108.23 / 157.28 / 265.02 / 446.49 (291). A strict export using the example elapsed times below yielded 472 rows with SHA-256 `fd8fd5dd3e15cc38a49c2760c55329eca953671ca33e227fe27e8b9ede58cd42`.

### Reproduce an RC9 field capture

From src/qualification at the packaged source, put each pair in its own private working directory. Use paths to the original files. Use the actual idle, download, upload and recovery intervals from the measured load in place of these example values. Use fresh output names on each run.

~~~sh
go run ./fieldcapture phone.zip server.zip > summary.json
go run ./fieldcapture -windows 6,26,27,44,45,60,63,70 -out timing.csv phone.zip server.zip > phases.json
GOMAXPROCS=2 python3 replay_home.py /tmp/itom-rc9-trial --revision itom-2-0-rc9 --field-mix direct --field-tail --tail-source rc8-home --field-profile timing.csv
~~~

The rc8-home option names the paired timing format. Check Ceiling, PeakCommitted and PeakUnion on both peers. A rotation within eight concurrent accounts can still involve more than eight distinct slots over time. Such a session is useful for grant analysis but unsuitable for static slot replay. Retain the summary even if CSV conversion refuses the capture.

## Comparative checks and regressions

| [Native tests](https://github.com/Septonious/itom/actions/runs/49356060843) | [RC8 Mbps ↓ / ↑](https://github.com/Septonious/itom/actions/runs/49345459997) | RC9 Mbps ↓ / ↑ | RC9 download RTT | RC9 upload RTT |
|---|---|---|---|---|
| [home 1](https://github.com/Septonious/itom/actions/runs/49356060843/job/151890066335) | 230.31 / 233.17 | 227.58 / 223.87 | 48.66 / 78.34 / 99.97 / 140.22 (66) | 52.55 / 75.01 / 107.18 / 127.36 (63) |
| [home 2](https://github.com/Septonious/itom/actions/runs/49356060843/job/151890066261) | 226.37 / 222.38 | 227.45 / 222.93 | 48.45 / 74.38 / 105.63 / 118.25 (65) | 45.10 / 75.47 / 104.03 / 117.22 (63) |
| [home 3](https://github.com/Septonious/itom/actions/runs/49356060843/job/151890066166) | 225.36 / 175.57 | 215.80 / 230.88 | 46.74 / 76.80 / 105.12 / 137.14 (66) | 43.33 / 77.01 / 107.99 / 118.44 (64) |
| [home 4](https://github.com/Septonious/itom/actions/runs/49356060843/job/151890066402) | 227.98 / 213.62 | 220.28 / 237.14 | 45.98 / 74.41 / 98.83 / 117.09 (66) | 50.13 / 75.03 / 105.39 / 133.22 (64) |
| [drain](https://github.com/Septonious/itom/actions/runs/49356060843/job/151890066617) | 2.81 / — | 2.79 / — | 66.69 / 297.36 / 482.79 / 722.85 (146) | incomplete |
| [fast-exit](https://github.com/Septonious/itom/actions/runs/49356060843/job/151890066412) | 43.56 / 47.99 | 43.88 / 52.90 | 74.41 / 158.81 / 265.38 / 331.15 (60) | 83.78 / 209.04 / 318.05 / 372.20 (67) |
| [file](https://github.com/Septonious/itom/actions/runs/49356060843/job/151890066404) | 2.90 / 2.30 | 2.92 / 2.95 | 133.40 / 302.59 / 731.13 / 956.97 (33) | 104.26 / 305.18 / 659.44 / 958.74 (33) |
| [moderate](https://github.com/Septonious/itom/actions/runs/49356060843/job/151890066231) | 11.23 / 5.25 | 10.66 / 5.13 | 95.70 / 199.53 / 425.33 / 690.13 (56) | 87.00 / 214.42 / 373.85 / 485.08 (117) |
| [moderate-exit](https://github.com/Septonious/itom/actions/runs/49356060843/job/151890066295) | 11.15 / 5.70 | 11.07 / 5.33 | 111.05 / 258.51 / 479.05 / 525.11 (51) | 96.94 / 234.77 / 395.06 / 574.51 (111) |
| [slow](https://github.com/Septonious/itom/actions/runs/49356060843/job/151890066497) | 2.80 / 2.55 | 2.74 / 2.83 | 94.45 / 305.70 / 577.77 / 984.49 (46) | 100.77 / 308.41 / 535.67 / 872.56 (120) |

The first two home trials were direct and the last two used the encrypted exit. Four of four reached 200 Mbps each way, up from three of four on RC8. **Zero of four passed either complete home policy.** Trial 1 missed recovery p95 on a07. Trial 2 missed the adaptive download and pinned a11 upload maxima. Both exit downloads needed 6.5 seconds to sustain 200 Mbps against the five-second requirement. Trial 4 also missed recovery on a01 and a10. The alternative still requires at least 150 Mbps each way alongside much stronger latency and the other checks. These are separate hosted workers with variable timing.

Mobile screens fell from two of six to zero of six. Fast exit missed two idle pinned samples. Moderate exit missed two samples and exceeded the 400 ms median veto on download a01. File, slow and moderate missed individual medians and samples. Drain did not finish, also observed on RC8. Never count the missing upload as a pass. These failures warrant investigation before promotion. The [field sensitivity run](https://github.com/Septonious/itom/actions/runs/49356061240) also failed, including [opening waves](https://github.com/Septonious/itom/actions/runs/49356061240/job/151890075287) and [the RC16-B account a01 tail](https://github.com/Septonious/itom/actions/runs/49356061240/job/151890075613).

### Additional controls on the clean RC9 commit

- Removing the test harness ceiling with `--field-mix direct --field-tail --tail-source direct --dynamic` and 15 configured accounts yielded 243 phone and 246 primary grant samples. Peak committed and union widths were eight on each side. This adverse service case delivered 23.50 / 121.23 Mbps. Application download RTT was 166.28 / 309.36 / 530.77 / 774.73 (59), upload 153.34 / 231.32 / 300.80 / 319.42 (65). UDP download reached 233.22 / 408.80 / 906.98 / 1297.81 (1350) and opening waves 312.50 / 624.65 / 814.11 / 1000.42 (32). Both failed the 400 ms veto.
- The RC22 home fixture correctly rejected combining observed fixed-slot service with dynamic allocation. Using `--field-mix direct --field-tail --tail-source rc22-home` at fixed eight produced 99.53 / 124.65 Mbps. Application download RTT was 118.50 / 189.13 / 353.31 / 497.35 (69), upload 107.87 / 153.28 / 240.78 / 279.50 (65). Pinned a05 failed again during download at 239.05 / 432.07 / 481.42 / 481.42 (4).

### Rejected experiment

After packaging, a temporary Go overlay on 2de02514 reduced the home flight horizon by 25 ms when the home budget was active, a positive control baseline existed, CONTROL exceeded both 180 ms and baseline + 45 ms, and smoothed DATA exceeded the saturated baseline by 50 ms. Overlay file SHA-256 `70569135e1ee32254a840bbc5539f5cb98d68b3e03d1474fda1082845132415a`. Worker SHA-256 `bbdda1da3bba9d87c5208771544a137c84d0de9b76981a282dbdbbdb47425464`. The provider and inputs were the same as the corresponding RC9 runs. This variant was never packaged.

| Scenario | Mbps ↓ / ↑ | Download RTT | Upload RTT |
|---|---|---|---|
| Projected Wi-Fi | 127.66 / 126.10 | 113.66 / 145.03 / 208.68 / 442.76 (70) | 97.27 / 215.79 / 293.42 / 341.49 (66) |
| RC22 home | 108.21 / 125.67 | 108.50 / 180.13 / 390.98 / 502.93 (70) | 99.53 / 160.30 / 252.45 / 305.10 (65) |

Wi-Fi download p95 fell while the maximum and upload median rose. On RC22 home, a05 barely cleared the median veto at 335.70 / 399.82 / 557.27 / 557.27 (4). Both application p95s increased on that fixture. One observation per fixture and inconsistent tails give insufficient support for this change.

## Verification and next decision

The [shared standalone run](https://github.com/Septonious/itom/actions/runs/49356060700) passed all 19 checks including race, persistence, lifecycle and fuzz runs. The separate independent demand study was not rerun. The native regression job passed. The [integrated job](https://github.com/Septonious/itom/actions/runs/49356060947/job/151890065492) passed Go builds, JVM tests, lint, signature, non-debuggable and ARM64 packaging checks, and populated offline diagnostics. The locally built linux/amd64 binary matched the Actions SHA-256. The [packaged launch](https://github.com/Septonious/itom/actions/runs/49356060947/job/151896929150) verified the matched checksums and exercised navigation, direct DNS defaults and the native engine on Android 15 with ARM translation. Physical phone operation remains untested.

Local targeted checks ran at clean 2de02514 with GOMAXPROCS=2. Top-level Go pass counts were 40 mailstream with shuffle seed 3849, 16 race executions over two rounds with seed 1569, 29 core across accountpolicy, tunnel, servercfg and manager, 14 native, and 19 qualification. All 24 Python tests and qualification vet passed. The shared Go runner and standalone evidence are separate from transport integration and physical-device acceptance.

The TLS mailbox test requested all 15 accounts. Both peers rejected a nine-account grant. It rotated 1–8 → 2–9 → 8–15 → 1–8 with a live ping after each step, checking client role counts and server union width. Separate package tests cover the standard ITOM limit policy. No production build was distributed. During development the ranking test initially expected the wrong order for tied buckets and evaluated a future sample against the wrong reference time. A swapped archive fixture also assumed chronological entry order. Corrected the fixtures and reran the checks.

Focused reproduction commands from the repository root

~~~sh
(cd src/mailstream && go test -mod=readonly -race -count=2 -shuffle=1569 -run 'Test(FieldAccountLimit|FieldGrantPeak|QuietWriter|HomeStep|FieldTraceGeneration|ReceiptBurst|BootstrapReply)' .)
(cd src/core && go test -mod=readonly -count=1 -run 'Test.*(Admission|Distribution|Ceiling|Grant|StorageReplacement|Trace|Policy|Adaptive|Baseline|Account|Handoff|Probe|Controller|Restore)' ./accountpolicy ./tunnel ./servercfg ./manager)
(cd src/qualification && go test -mod=readonly -count=1 ./... && go vet -mod=readonly ./... && python3 -m unittest discover)
python3 scripts/stage2/qualify.py
~~~

For the next decision, use an unexpanded physical run to compare empty FETCH delays, account-specific stalls, pacing ceiling, allowance and saturated DATA baseline on the same clock. Split upload from download and keep missing samples visible. Investigate mobile drain and the pinned tail before considering any larger flight budget. Keep the two home policies, the 400 ms veto, the floor of two active accounts and the Stage III hold.
