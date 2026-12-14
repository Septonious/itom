# ITOM 2.0 RC8 field test

14 December 2026 · [Packaged source](https://github.com/Septonious/itom/commit/2edb392232816b1642723a8a25eb2352b95d0b06) · [Offline importer and provider](https://github.com/Septonious/itom/commit/28c2525bb0d1e6e5bd982d5c73b573c95fc8fe33) · [Prior queue study](queue-horizon.md)

**For measuring Stage II on a real connection. Both home acceptance policies remain open.** RC8 includes the quiet DATA reader and the variable-delay sender correction. This checkpoint instruments the phone and primary. The probe rate, two-second deadline, wire protocol, controller limits and acceptance thresholds remain unchanged. Stage III stays deferred.

## Downloads and installation

[Matched ZIP](https://github.com/Septonious/itom/actions/runs/49345460107/artifacts/16787742420) · [Android ARM64 only](https://github.com/Septonious/itom/actions/runs/49345460107/artifacts/16789191838) · [Linux amd64 only](https://github.com/Septonious/itom/actions/runs/49345460107/artifacts/16788226822) · [Build and launch](https://github.com/Septonious/itom/actions/runs/49345460107)

Sign into GitHub with repository access. The links download Actions ZIPs. Extract the matched archive into an empty private directory, check SOURCE.txt against the packaged source above and run `sha256sum -c SHA256SUMS`. For the separate downloads verify the extracted files against these SHA-256 values.

~~~text
b57e0d95c9a206bd478bad6a58f23e5822b884f42b4e5d6d11329c6cb4022204  itom-2.0-rc8-arm64.apk
dad1dd9771c6fddd68023d58584fc5da9698d8f279898473818e7d892b41cdd9  itom-2.0-rc8-linux-amd64.bin
~~~

1. Keep independent access to the hosts. Disconnect the previous client. Stop the primary using manager option 8 and any separate exit using exit option 3. Preserve the executables, units and stopped state in /var/lib/itom and /var/lib/itom-exit for rollback. Keep the existing accounts and profile. Never start multiple primaries on the same accounts.
2. Place the verified binary in /tmp on each relevant server. Run the optional exit command first **only on a separate exit host**. Reuse its working TCP settings and select 2 to start.
3. On the primary use the primary command. Enable logging and tracing with 14 before starting the service with 7. Check 1. Export an Android profile with 5 if needed. Keep that invitation private. For a direct run select 19 → 8 only if destinations may see the primary IP. For an exit run select 19 → 7 and check 19 → 2. Confirm route changes before starting the next connection.
4. Install the APK on arm64-v8a. Version 2.0.0-rc8 (20028) has its own app ID org.itom.client.rc8. Import the profile, recheck VPN permission, DNS, app routing and any Android always-on or lockdown assignment. Turn on **Settings → Diagnostics → Logs and tracing** before the measured connection.

Optional separate exit host

~~~sh
cd /tmp && chmod 700 itom-2.0-rc8-linux-amd64.bin && sudo ./itom-2.0-rc8-linux-amd64.bin install-exit && sudo /usr/local/bin/itom-exit
~~~

Primary host

~~~sh
cd /tmp && chmod 700 itom-2.0-rc8-linux-amd64.bin && sudo ./itom-2.0-rc8-linux-amd64.bin install && sudo /usr/local/bin/itom
~~~

## Short field protocol

- Start on the home network with the usual eight active accounts. Wait 30 seconds after connection with no other deliberate load. Run one Speedtest and wait a further 15 seconds. Save a screenshot and the approximate start, direction changes and finish time. Include the selected test server, network type and route.
- **Before disconnecting**, save the phone ZIP using **Export diagnostics** and the primary ZIP using **13**. Wait for both to finish. Recording rolls for at most five minutes and resets at disconnect or replacement. Keep each run separate. No exit host trace is required to match the pair.
- If repeating, change one variable at a time. Use the same Speedtest server. Compare forced exit and direct on the same network or home and mobile on the same route. A failed transfer is valuable too. Export immediately if the connection is still alive.
- Turn tracing off after collecting data. Keep archives private. The original runtime records can include socket addresses, account slots and operational identifiers. Never send profiles, credentials, mail contents or exit JSON with evidence.

## What the two archives contain

The existing two-second records retain per-role socket IDs, actual endpoints, kernel TCP details where supported, storage, grant and controller state. RC8 adds a field_window_v1 JSONL row every 250 ms on each end while diagnostics are enabled. Sampling begins after startup verification on the client and admission on the primary. Startup and admission continue to have their own records.

- A per-session digest allows the offline importer to select the matching primary session, including from a two-user bundle. Command and probe records use sorted one-based account ordinals. Slot zero is the adaptive offer. Received and returned events identify the physical inbound account. Tokens match authenticated echoes without changing any frame.
- Each endpoint has a monotonic origin. WallUS anchors its window to local wall time. Sequence, ElapsedUS, CommandDrops and ProbeDrops expose missed windows and pressure. An absent Delivery object means the session lock was busy. It must never become a synthetic zero. Delivery includes pending and in-flight bytes, the current allowance, authenticated delivered bytes, rate and pacing in bytes/s, receipt and control clocks, guard state, retransmissions and deferred pacing.
- The scheduler records eligible, busy and unready account masks, admissions, declines and reasons, including protected tags, outstanding work, feedback, contention, grant changes and storage limits. The primary marks receipt, challenge dispatch, relay reply and admission of the return message. A queued return is not proof of mailbox visibility. The phone identifies returned, expired and late probes. A probe outside the captured overlap can be unresolved.
- A command tuple contains start offset in microseconds, elapsed microseconds, slot, kind, message count, MIME bytes, microseconds to first row or APPEND submission, socket ID, and APPEND lead item queue age in microseconds. A negative count identifies a recorded error. Queue age -1 means unavailable on an APPEND. Kinds 1–7 are CONTROL FETCH, DATA FETCH, CONTROL APPEND, DATA APPEND, tail selection audit, notification wake and timer wake. Fetch durations include local parsing and dispatch. APPEND durations include the local write and tagged completion. A wake duration includes the idle wait. Early cancellations and parser exits can lack completion records.
- Bounded channels accept 1,024 commands and 128 probe events. One drain takes at most 512 commands and 128 events. Producers do no JSON or file I/O. There is no additional service traffic. The active recorder consumes CPU, memory and storage. Measurements here do not quantify phone energy or prove zero overhead.

## Reproduce in Go

Use the offline importer commit or later. Run inside src/qualification. The first command only produces the report. Choose four start/end pairs in **seconds since the phone recorder started** from the observed load, the test timestamps and the delivered byte increments, with 0.25 s resolution. Primary and phone counters represent download and upload respectively. The second command illustrates the local replay below. Replace those intervals for a real capture. Keep the output CSV and new replay directory paths unused.

~~~sh
go run ./fieldcapture phone.zip server.zip > summary.json
go run ./fieldcapture -windows 6,26,27,44,45,60,63,70 -out timing.csv phone.zip server.zip > phases.json
python3 replay_home.py /tmp/itom-replay-rc8 --revision itom-2-0-rc8 --field-mix direct --field-tail --tail-source rc8-home --field-profile timing.csv
~~~

Use `--field-mix exit` for the encrypted exit fixture. Use `--tail-source rc8-cell` for the separate 40/40 Mbps sensitivity fixture with a 31 ms client base. The home base is 6 ms and the primary base is 2 ms. Neither access model measures the real ISP. The phase report assigns results to the original offer time, including replies that cross a boundary. A decline is separate from loss. Preserve all vetoes, missing paths, failed attempts and unresolved probes when evaluating results.

For each matched token the difference between server and phone monotonic origins is bounded below by server relay reply time minus phone return time, and above by server receipt time minus phone offer time. The importer intersects the bounds and uses the midpoint only to align bins. It never asserts one-way latency. A gap or reset in sequence, mismatched archives, recorder overflow, an excessive sample gap, incompatible clock bounds or unsuitable eight-account evidence prevents a timing replay. Use the summary without a timing CSV when the grant is smaller or changing.

The provider reads only the numeric CSV. In each phase it uses the per-slot median of fresh empty CONTROL FETCH and tagged CONTROL APPEND durations per quarter second, rounded to milliseconds. The grant binding stays fixed. Missing cells leave the baseline service intact. The fixture subtracts its base and configured tag budget where applicable. Queue dwell, bulk traffic, relay and application response remain independent measurements. This is a CONTROL service sensitivity experiment. It cannot infer when Rambler made a message visible or replay an arbitrary application's exact traffic pattern.

## Verification and regressions

The following measurements are generated workloads, with no live mail provider or personal account access. All RTT entries list **minimum / median / nearest-rank p95 / maximum in milliseconds (reply count)**. All application rows in the tables received every attempted application echo. Missing or late separate probes still count against their own checks.

### Build and tests

The production code under test is 2edb3922. The importer commit 28c2525b only changes src/qualification. The linux/amd64 executable built locally with Go 1.27.1, CGO disabled, trimpath and stripped symbols matched the Actions binary byte for byte by SHA-256. Actions verified APK signing, arm64-v8a as the only ABI, package identity, non-debuggable packaging, native version and routing assets. The [packaged ARM64 client](https://github.com/Septonious/itom/actions/runs/49345460107/job/151857817710) installed and launched on the offline Android 15 emulator using ARM translation. The separate populated diagnostics screen passed. The JVM tests, lint, [standalone qualification](https://github.com/Septonious/itom/actions/runs/49345463191) and [ARM smoke job](https://github.com/Septonious/itom/actions/runs/49345460005) passed.

- An early compilation caught a queue timestamp inserted in the batch consumer as well as the sender. The consumer change was removed before packaging.
- The paired TLS IMAP test matched both ordinary and pinned requests through an authenticated local session. The field-specific tests also exercise generation isolation, overflow, lock contention, expiry, reserved tags and feedback. These ran with the path and silent wake-up tests in three shuffled race repetitions before packaging. The exact commit repeated the targeted Go checks including delayed control and the fast variable path.
- The full core, mobile and mailstream Go suites passed locally. Vet passed for each module.
- The separate offline tool checks covered rotations in reverse order, a deliberate 90-second wall-clock offset, cross-boundary results, archive mix-ups, malformed input, command drops, changing grants, absent bins and millisecond conversion. The qualification Go packages, vet, three shuffled race passes on the importer and provider, and all 24 Python unit tests passed.

### Ordinary home on GitHub Actions

[Native screening](https://github.com/Septonious/itom/actions/runs/49345459997) failed overall. Three trials exceeded 200 Mbps in both directions. Zero of four passed either complete home policy. The final column describes strict misses. Individual account, ramp and burst checks remain in force even when application medians look good.

| Trial | Mbps down / up | Download RTT | Upload RTT | Strict misses |
|---|---|---|---|---|
| [1](https://github.com/Septonious/itom/actions/runs/49345459997/job/151851918431) | 230.31 / 233.17 | 48.15 / 79.10 / 104.25 / 108.32 (66) | 46.11 / 75.46 / 107.97 / 116.99 (63) | Recovery tail on a10 |
| [2](https://github.com/Septonious/itom/actions/runs/49345459997/job/151851917828) | 226.37 / 222.38 | 46.63 / 75.28 / 103.31 / 110.73 (65) | 45.19 / 77.44 / 110.97 / 134.09 (63) | Recovery tails on a13 and a04 |
| [3](https://github.com/Septonious/itom/actions/runs/49345459997/job/151851917755) | 225.36 / 175.57 | 50.45 / 75.53 / 106.97 / 121.01 (66) | 52.80 / 78.49 / 106.10 / 113.40 (64) | Upload rate, eight-second ramp and two burst tails |
| [4](https://github.com/Septonious/itom/actions/runs/49345459997/job/151851918333) | 227.98 / 213.62 | 53.57 / 76.20 / 113.53 / 126.74 (66) | 53.26 / 80.37 / 111.79 / 120.42 (64) | Upload took 6.5 seconds to sustain 200 Mbps |

### Constrained paths and paired capture

The [field sensitivity workflow](https://github.com/Septonious/itom/actions/runs/49345459983) failed overall. The two encrypted mobile trials below passed their diagnostic checks. The remaining four mobile scenarios failed, including the 5 Mbps drain. The matched RC22 cellular stress case still exceeded the 400 ms veto on upload for UDP and one pinned account.

| Case | Mbps down / up | Download RTT | Upload RTT |
|---|---|---|---|
| [170/88 encrypted](https://github.com/Septonious/itom/actions/runs/49345459997/job/151851918495) | 43.56 / 47.99 | 74.01 / 155.49 / 273.01 / 304.06 (60) | 66.43 / 185.33 / 300.13 / 328.34 (66) |
| [20/10 encrypted](https://github.com/Septonious/itom/actions/runs/49345459997/job/151851918360) | 11.15 / 5.70 | 80.97 / 235.67 / 484.76 / 588.15 (53) | 94.92 / 244.03 / 414.87 / 553.78 (103) |
| [RC22 cellular service](https://github.com/Septonious/itom/actions/runs/49345459983/job/151851917831) | 16.28 / 29.25 | 146.70 / 242.71 / 348.34 / 822.59 (133) | 188.70 / 294.83 / 527.73 / 633.43 (70) |
| RC22 home service, local | 122.42 / 125.07 | 110.95 / 182.45 / 343.85 / 386.39 (70) | 105.11 / 154.91 / 251.40 / 283.25 (65) |

For the local row, GOMAXPROCS was 2. At clean 2edb3922 the provider SHA-256 was `abfa0f84841ff443dc77b0186aad55bde6eb57a4af4ef507db3b88a1b21ad157` and worker SHA-256 was `06705e71e983a63c4df3bc04781a98116c2ee12837489b98673e3fee40c6cb41`. From src/qualification run `python3 replay_home.py /tmp/rc8-first --revision itom-2-0-rc8 --field-mix direct --field-tail --tail-source rc22-home` with an unused output path. The workload finished. Account a05 exceeded the download median veto. Idle application RTT was 98.15 / 120.02 / 171.62 / 201.61 (70), recovery 121.50 / 130.35 / 146.17 / 170.01 (24).

We placed the original client and server JSONL rotations into separate ZIPs under their normal transport-trace names. This exercises the importer with actual production recorder output. Android document export on a physical device still needs field evidence.

- There were 291 phone windows and 295 primary windows, 50,035 and 72,930 command or waiting observations respectively, no recorder drops and 5 and 2 unavailable delivery snapshots. The longest sample gaps were 268.547 and 268.190 ms. Both endpoints stayed below the 128 KiB export row ceiling.
- The scheduler admitted 523 probes. Exactly 522 had matched replies. One admission had no captured outcome. There were no recorded expirations or late replies. Of 144 declined attempts, 137 protected a tag, three deferred to feedback, two to interactive traffic, one to a grant change and one to link contention. This measures opportunity loss and does not establish a safe reason to remove the interactive reservation.
- Adaptive RTT was 95.65 / 148.45 / 302.31 / 598.74 (287). Time from server receipt to challenge dispatch was 0.002 / 0.007 / 0.097 / 2.802 (522), and challenge to reply was 0.005 / 0.013 / 0.518 / 5.165 (522). The remaining combined time on both sides was 95.63 / 166.64 / 349.09 / 760.40 (522). This direct local relay measurement cannot establish remote exit cost.
- The observed monotonic offset interval was 991.575–1,079.950 ms. Slots 1–6, 9 and 10 were held fixed. The example windows above generated 472 rows. Repeating the conversion produced the same SHA-256 `58c5243ece8247edbc98e1d93fc77288457a101bf9542297664d773f0d6a7a0c`. New local runs will have different sample timings and may need different phase boundaries.

### Second pass using the new profile

At clean 28c2525b the Go importer regenerated the example CSV from the first capture and the provider applied 1,861 phone and 2,239 primary APPEND timing adjustments, plus 23,865 phone and 31,923 primary FETCH adjustments. Counts describe replay operations, not additional field measurements. The same eight ordinals were granted. GOMAXPROCS was 2. Provider SHA-256 was `25989dbfb0e8494fdc1968651bf70b8a705a5d805be6bd99bff0e6385317c1b3`, worker `e6aa7bb872f71f1e86754a0205b2d053f9fc64c3d89fdb831b37abf1551f3f0d`.

| Phase | Verified Mbps | Application RTT | Lost |
|---|---:|---|---:|
| Idle | — | 105.56 / 135.38 / 206.57 / 213.16 (51) | 0 |
| Download | 125.30 | 116.05 / 160.29 / 415.37 / 611.84 (71) | 0 |
| Upload | 108.71 | 119.55 / 174.35 / 269.88 / 307.28 (65) | 0 |
| Recovery | — | 116.21 / 142.97 / 237.08 / 246.32 (24) | 0 |

This pass completed without diagnostic issues or a median veto. It retained long download tails but did not reproduce the original a05 veto. Of 506 admitted probes, 504 returned and 503 could be joined across both captures. Two lacked a recorded client outcome. Both recorders reported zero drops. This verifies the collection, conversion and replay path. The shift in results between runs is not evidence that the underlying degradation is fixed. Compare phase-specific per-slot declines and queue ages against the next phone and primary capture before considering a scheduling change.
