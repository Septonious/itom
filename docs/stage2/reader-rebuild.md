# Stage II IMAP transport rebuild

14 December 2026 · Development branch · Field acceptance open

[Numeric register](reader-register.md) · [Plan](../ITOM-2.0-PLAN.md) · [Earlier RC7 trials](rc7-register.md)

## Decision

**Use [97f8c976](https://github.com/Septonious/itom/commit/97f8c9762ed06356170e2c2d264d265d82911d7d) for continued development. Keep field promotion blocked.** [Current results](#current-development-checkpoint) include four ordinary synthetic trials above 200 Mbps both ways, zero full home passes and a substantial gap on the historical timing profiles. The RC22 home replay passed the narrower 400 ms veto on Actions and missed it locally. Ordinary application results hide some slow accounts.

The three revisions contribute to a single IMAP path in `src/mailstream` and `src/core`. No wire migration, second transport, new username field, extra probe or additional mail socket is required. Stage I and Stage III are unchanged. The last field build still identifies itself as RC7. The development worker retains that identifier, so use the source hash to distinguish builds. There is no new RC from these measurements.

| Source | Design retained | Limit of the transfer |
|---|---|---|
| 1.5.1 RC16 · [58da8299](https://github.com/Septonious/itom/commit/58da8299e08b2b8c65ea2d4a3b81ad6d98a5ad5c) | Use actual pressure from a blocked window or paced sends, unique delivered bytes, 250 ms measurements, a short peak and cautious recovery. | Import the measurement rule into the current window. Running another capacity controller would give two owners of the same flight. |
| 1.7.0 RC22 · [090fb630](https://github.com/Septonious/itom/commit/090fb630109210afe59cd354824d28586420042c) | Keep independent reader and writer evidence, immediate reads after progress, rotating control publication, delivery epochs, separate full DATA and small control feedback, and a queue guard. | A fixed 1 ms wait after every empty read creates the most provider work on the fastest sockets. Delayed control can hold pacing at the currently depressed rate. |
| 2.0 RC7 · [2fc9068f](https://github.com/Septonious/itom/commit/2fc9068ffbf837d871091ba593abcd3730d416c6), evidence [3fe94f47](https://github.com/Septonious/itom/commit/3fe94f4741898dde924f417d0ab551428f9f7334) | Keep the current authenticated wire, route ownership, generation checks, socket and storage budgets, admission, receiver credit, two-account minimum, protected Android dialer, and independent ordinary, adaptive and pinned measurements. | A single high P95 on a split pool is insufficient evidence to resize the entire grant. Retain the tail in diagnostics. |

### Ownership and responsibilities

1. **Connection selection.** A profile-scoped pool per mail host and port uses the platform's current DNS answers. Rotate starts across accounts and new opens within each family, preserve pins, custom dialers, TLS identity, deadlines, cancellation and family fallback. A connection failure affects ordering for 30 seconds. A slow peer must have at least two slow readers, each with two observations at least one second apart at 80 ms or worse, no contrary fresh reader, and two readers elsewhere at 30 ms or better. Samples expire after three seconds. All answers remain eligible for fallback. No speculative teardown or permanent exclusion.
2. **Control reads.** Read the next UID page immediately after progress. For consecutive empty completions keep the original floor for three commands, then target periods of 8 ms through command eight, 12 ms through fifteen and 20 ms thereafter in the quiet state. At 97f8c976 the last band runs at 13 ms for one second after progress. Deduct elapsed command time once. Preserve the 40 ms standby floor, cancellation and EXISTS wake. A single reusable timer belongs to each reader. Refresh endpoint evidence at most once per second from existing empty FETCH samples.
3. **Interactive writes.** Share one bounded selection function for idle records, loaded records and newly reserved receipt batches. Rank service plus jitter and queued turns. Use short-lived authenticated same-account returns only as a penalty for receipts within the same session. Keep ordinary writers in rotation and demote marked outliers as a group. Existing admission still owns priority, physical slots, accounting, deadlines, grant masks and fallback. Never infer the far-side reader from the sender's local FETCH.
4. **Grant policy.** Keep the original P95 output. A fully sampled pool of at least four with tail at least three times the lower median and at least 40 ms higher uses that median to judge common pressure. Mark the split ineligible for a healthy vote. Existing application delay, missing coverage, storage debt and queue pressure remain independent evidence. The coalescer counts eligible readers in each latency band in one pass.
5. **Delivery and pacing.** Session ownership remains under the existing mutex. An isolated control delay can permit a single bounded discovery step within the original two-second hold. Retain the hold, packet limits, 750 ms maximum horizon and the independent relative queue guard. Require an already paced and guarded flight below 1.7 MB/s, a measured full round, post-event marked DATA with at least 64 KiB acknowledged in a 250–750 ms interval, a send-clock bound and at least 75% of the recent rate, blocked demand, and two fresh near-baseline control receipts separated by at least 150 ms after at least 500 ms of protection. The gain is at most 5%, capped at 1.7 MB/s. A new epoch, queue growth, a severe delay, fresh inflation or stale evidence suppresses the trial. A new guard cannot reuse the old evidence. No byte credit is granted by this decision. The counter `receipt_recovery_probes` counts rate trials. They generate no packets of their own.
6. **Diagnosis.** The trace path samples current socket TCP state alongside post-login state for the same physical role. Routine publication and statistics avoid those syscalls. This permits later checks for rising socket RTT and retransmission deltas. A new socket resets the comparison. The older post-login-only snapshot cannot establish loss during a speed test.

## Field observations and what they establish

Speedtest comes from the four screenshots. For RC16 the RTT series below is the periodic positive client RTT snapshot, which can repeat the last value. For RC22 it is the successful application probe grouped by start time. Each cell gives minimum / median / nearest-rank p95 / maximum in milliseconds (n). These two sample types and Speedtest ping are separate clocks.

| Capture | Speedtest down/up Mbps | Before transfer | Download | Upload | Recovery |
|---|---|---|---|---|---|
| RC16 A | 134 / 155 | 128 / 142.5 / 451 / 488 (20) | 134 / 170.5 / 289 / 289 (10) | 155 / 193.5 / 331 / 331 (6) | 143 / 154 / 247 / 247 (19) |
| RC16 B | 108 / 66.3 | 132 / 165 / 372 / 496 (29) | 142 / 212 / 464 / 464 (10) | 165 / 205 / 416 / 416 (9) | 162 / 174.5 / 303 / 303 (8) |
| RC22 home | 5.82 / 120 | 122.1 / 154.3 / 463 / 463 (13) | 150 / 211 / 589.2 / 589.2 (11) | 125.9 / 158.1 / 201.9 / 201.9 (7) | 124.3 / 144.6 / 238.4 / 238.4 (16) |
| RC22 cellular | 18 / 26.2 | 188.7 / 236.9 / 319.9 / 319.9 (19) | 208.3 / 241.5 / 877.2 / 877.2 (10) | 205.8 / 254.4 / 498.1 / 498.1 (9) | 188.7 / 213.6 / 257 / 257 (10) |

RC22 home had eight phone control readers on the same recorded peer. Four per-reader download medians were 6–7 ms, and the others were 84, 103, 134 and 165 ms. The server had uneven readers too. Its slow lines did not always match the phone's. Fresh command samples during download were 6 / 28 / 172 / 187 ms (88) on the phone and 2 / 3 / 162 / 205 ms (80) on the server. In the cellular download the phone measured 35 / 45.5 / 57 / 66 ms (80) while the server still had 2 / 2 / 74 / 122 ms (72). The home path may contribute. This split cannot identify a single bad ISP route, a particular front-end, a provider quota or a TCP loss event.

During RC22 home download the two sides issued approximately 439 and 1,078 empty control FETCH/s across allocated accounts. That is lower than the quiet 685 and 1,507/s. A reduction in observed completions can be a consequence of stalls. No Rambler throttle threshold was measured. For scale, in the RC16 A download the counts were 568 and 1,356/s. These are counter deltas between the first and last runtime snapshot within a phase.

### Why the controller matters

At +29.39 to +43.38 s the eight RC22 home server snapshots showed a 750 ms delivery horizon and the control brake active. The reported bulk RTT was 499 / 609.5 / 962 / 962 ms (8), and cumulative pacing deferrals rose from 164 to 2,576. The pacing rate tracked delivery at 449,465 to 1,163,391 B/s, or 3.60–9.31 Mbps. At +35.38 s the arithmetic gives 736,298 × 8 / 1,000,000 = 5.890384 Mbps and 736,298 × 0.75 ≈ 552,224 bytes of window. These are internal rates. A match in magnitude with 5.82 Mbps end-to-end is evidence of a possible reinforcing limit. The initiating event is uncertain. The snapshot test conditions on the recorded active brake and the matching guarded pacing state.

The closed-loop Go model starts at the subsequent 816,914 B/s operating point. Each 64 KiB DATA item traverses a FIFO at the selected bit rate plus 470 ms return delay. Independent control observations start every 200 ms, take 160 ms plus current queue time, and receive a synthetic 815 ms minimum every 1.8 s. The controller sees them only when they return. The 815 ms value was observed. Its recurrence and the FIFO are deliberately hypothetical. This separates rate-lock sensitivity from replay of recorded services. The first prototype observed future queue time immediately and was discarded. Disabling early discovery in the same model supplies the control.

| 20 s simulation, change at 10 s | Fixed hold → final, last 5 s Mbps | Fixed hold control ms (100) | Final control ms (100) |
|---|---|---|---|
| 200 Mbps | 8.179 → 12.688 | 160 / 160 / 815 / 815 | 160 / 160 / 815 / 815 |
| 5 Mbps | 4.928 → 4.928 | 160 / 226.9 / 815 / 815 | 160 / 226.9 / 815 / 815 |
| 200 → 5 Mbps | 4.928 → 5.033 | 160 / 227.3 / 815 / 815 | 160 / 228.9 / 845.3 / 893.9 |
| 5 → 200 Mbps | 4.928 → 5.977 | 160 / 179.2 / 815 / 815 | 160 / 179.2 / 815 / 815 |

Rejected the early full release in e82b69c7 and 4f7a67d8. At a 10 s cut it produced 160 / 237.0 / 4,372.9 / 4,572.9 ms (100) despite 86.822 Mbps on the constant fast case. Limiting only the entry rate still yielded 160 / 187.3 / 2,313.7 / 2,608.9 ms (100). A local overlay varied trial gain at 5, 8, 10, 12 and 15 percent and cut time at 8, 9, 10, 11, 12 and 13 seconds. Worst maxima across the cuts were approximately 997, 1,301, 1,597, 1,618 and 1,613 ms. Chose 5% because the extra throughput of the other settings did not justify those tails. The final regression runs all six cut times and their reverse. Even the chosen policy still has higher transient queueing than the fixed hold on some cuts. This model cannot qualify application latency.

In a separate 30 s idle loop a 2 ms service cost produced 10,000 → 1,509 empty calls per reader, 7 ms produced 3,750 → 1,508, and 31, 135 and 205 ms produced unchanged counts of 938, 221 and 146 respectively. In a hypothetical service that penalizes the next second by 135 ms when offered more than 80, 100 or 120 empty calls per second, the quiet cadence reduced stalled seconds from 15 to zero at both fast service rates. The fixed-delay control retains its delay. This exercise cannot show whether the real service applies a penalty.

## Regeneration and reproduction

### Observed service

The [fixture](../../src/qualification/provider/service_observations.go) contains 416 two-second rows of eight control FETCH and eight control APPEND times. The eight source archive hashes are recorded in pairs, phone first. The originals stay private. The [offline verifier](../../src/qualification/rebuild_service_observations.py) reads only the eight matching ZIPs, requires distinct SHA-256 values and compares the complete generated Go source byte for byte. It reproduced all 832 arrays, 6,656 numeric entries. Providing the same file eight times was rejected. To verify the original captures, place just those eight ZIPs in a private directory and run the first command below. Running the tests needs only the public numeric fixture.

~~~sh
python3 src/qualification/rebuild_service_observations.py /private/paired/*.zip
export GOWORK=off GOMAXPROCS=2
(cd src/core && go test -count=1 ./netroute ./tunnel)
(cd src/mailstream && go test -count=1 -v -run 'Reader|Receipt|ControlBrake|ControlHold|RC22Home|Publication|FeedbackService' .)
(cd src/qualification && go test -count=1 ./... && python3 -m unittest discover)
~~~

The extraction clock starts at the first client runtime after the most recent server session-ready event. Keep only the corresponding client runtimes and server runtimes with a session. Use SampledAtMS, falling back to StartedAtUS divided by 1,000. These timestamps support approximate alignment only. They cannot establish one-way delay.

| Source in capture order | Start download | End download | Start upload | End upload | End of client series (s) |
|---|---:|---:|---:|---:|---:|
| rc16-a | 40 | 58.4 | 58.4 | 70.5 | 108.155 |
| rc16-b | 58 | 76.4 | 76.4 | 94.5 | 110.194 |
| rc22-home | 26 | 46.6 | 46.6 | 60.5 | 92.154 |
| rc22-cell | 38 | 56.5 | 58 | 74.5 | 94.211 |

For each side use the first eight allocated lines from its third runtime as a fixed ID order. Take the nearest runtime inside each phase to each two-second bin midpoint, with the final partial bin included. Use imap_latency_ms only when fresh, and round interactive_append_last_us to the nearest millisecond, ties to even. Zero leaves the baseline service in place. A last observation can persist through several bins, including writer delays above a second in RC16 A recovery. This is a conservative stress input. It cannot reconstruct an individual command log. The historical append_completion_ms was a smoothed mixture of control and DATA and would double count some of the injected service.

### Native runs

[Provider](../../src/qualification/provider/service_replay.go) · [Local runner](../../src/qualification/replay_home.py) · [Field matrix](https://github.com/Septonious/itom/blob/97f8c9762ed06356170e2c2d264d265d82911d7d/.github/workflows/itom-2-mail-replay.yml)

~~~sh
cd src/qualification
export GOWORK=off GOMAXPROCS=2
out=$(mktemp -d)
status=0
for capture in rc22-home rc22-cell rc16-a rc16-b
do
    python3 replay_home.py "$out/$capture" --revision itom-2-0-rc7 \
        --field-mix direct --field-tail --tail-source "$capture" || status=1
done
exit "$status"
~~~

The native runner uses generated accounts, TLS, the integrated client and server, a local TUN workload and direct routing. It grants eight out of fifteen accounts, exercises 32 extra TLS openings, and sends 1,350 and 720 UDP packets during download and upload respectively. Each bulk send phase lasts 15 seconds and the full-phase rate includes receiver drain. Each phase restarts the fixture clock. No phase extrapolates beyond its observations. Provider conditions outside the sampled bins return to the base profile.

The home pipe is set to 500/500 Mbps with the preexisting RC3 command series, nominally 6 ms and 2 ms. Cellular uses the handset flag, 31 ms and 2 ms, and a 40/40 Mbps sensitivity ceiling. Those pipe rates are assumptions. Only positive FETCH excess is added. Control APPEND subtracts the nominal command and 6 ms tag costs, with a 1 ms service minimum. Unobserved APPENDs keep 96 ms base service with ordinal variation. DATA adds 6 ms publication cost. This model does not reconstruct radio scheduling, physical loss, internal Rambler processing, DATA stalls, or the user's specific ISP path. The endpoint selector has separate tests with local listeners and synthetic addresses.

Each replay checks revision, route, actual grant, both sides of the delay injection, opened streams, UDP, independent application probes and pinned paths. A missing phase or an attempted loss fails the screen. A skipped probe is counted separately. In one exploratory run every opportunity on a05 during download was skipped, which originally disappeared from the path table. [72836f60](https://github.com/Septonious/itom/commit/72836f60) now requires coverage of every fixed path including adaptive, even in light phases. A dynamic grant can change its membership. It still checks reported observations. A diagnostic pass cannot award a throughput policy because these runs omit the light-workload cycles.

### Provenance and exclusions

Linux amd64, Go 1.27.1, two CPUs. The pinned control and candidate were built from clean trees. The worker's embedded revision string is identical in both.

| Artifact | Source | SHA-256 |
|---|---|---|
| Shared provider | 55ecda15 | `82de35b0a200001b7c3de943bf6d1cac5f422e14d9e2ef93a7ac6cbb349ab11f` |
| RC7 and fixture binding | b147ceb5 | `e11ab16cb289118c81257d6868f8aca60136d923232ec79357e592fefb9aeeb5` |
| Rebuilt transport | 55ecda15 | `68ddbafa236ace8f12b4341518905728a1579fb001bb12e26bd96d94386964ad` |

- [3ba05234](https://github.com/Septonious/itom/commit/3ba05234) initially applied the first eight configured slots. The actual grant included a09 and a10. Reject those four trials. [b147ceb5](https://github.com/Septonious/itom/commit/b147ceb5) binds the eight ordinals exactly once to the production grant and rejects duplicate or changed mappings.
- The register’s RC7 discovery runs used 3ba05234 with the grant correction in the working tree. The e82b69c7 and 4f7a67d8 discovery workers used the same corrected fixture build. These early runs overlapped other local work. They retain failed cases and cannot establish the size of an effect. The 4f7a67d8 RC16 B recovery timed out during the application read. Its partial rates are excluded.
- Run the old and new transports serially with the same provider. Each cell represents one run. The separate comparison runs repeat the home measurement in reverse order. Account selection and goroutine scheduling can differ across trials. Treat small differences as unresolved.
- The fixture verifier at 224ae0e6 and the four CI cases at e16735dd follow the measured production revision. Existing trials 1–26 remain unchanged. Cases 27–30 add the paired histories. They were verified locally and were absent from the earlier Actions run.

## Standard GitHub Actions runs at 55ecda15

[Home and mobile](https://github.com/Septonious/itom/actions/runs/49311300523) · Clean 55ecda15 · Application RTT in ms, minimum / median / p95 / maximum (replies, missed). Throughput is full-phase verified Mbps. Synthetic access rates in mobile labels refer to the downstream and upstream model. The replay register uses a different, more demanding provider model.

| Job | Down / up | Idle | Download | Upload | Recovery |
|---|---|---|---|---|---|
| [Home 1](https://github.com/Septonious/itom/actions/runs/49311300523/job/151729269012) | 231.70 / 227.28 | 49.71 / 69.25 / 90.23 / 100.77 (24, 0) | 45.83 / 75.71 / 102.73 / 122.89 (65, 0) | 44.88 / 77.86 / 102.84 / 111.93 (63, 0) | 50.63 / 71.61 / 91.02 / 103.89 (24, 0) |
| [Home 2](https://github.com/Septonious/itom/actions/runs/49311300523/job/151729269030) | 224.61 / 215.80 | 45.91 / 74.03 / 97.22 / 111.40 (24, 0) | 51.86 / 77.97 / 105.67 / 134.10 (65, 0) | 46.65 / 75.76 / 108.35 / 113.82 (63, 0) | 54.17 / 73.14 / 99.85 / 101.75 (24, 0) |
| [Home 3](https://github.com/Septonious/itom/actions/runs/49311300523/job/151729269182) | 227.74 / 204.64 | 46.35 / 69.24 / 98.76 / 99.69 (24, 0) | 48.98 / 75.51 / 102.79 / 112.34 (66, 0) | 46.77 / 76.12 / 107.44 / 136.56 (63, 0) | 48.20 / 68.87 / 99.26 / 101.02 (24, 0) |
| [Home 4](https://github.com/Septonious/itom/actions/runs/49311300523/job/151729269539) | 223.06 / 218.59 | 50.85 / 74.62 / 94.17 / 103.84 (24, 0) | 45.71 / 76.31 / 105.71 / 124.38 (66, 0) | 44.35 / 74.84 / 99.97 / 128.49 (63, 0) | 43.20 / 67.06 / 98.80 / 99.35 (24, 0) |
| [Mobile 20/10](https://github.com/Septonious/itom/actions/runs/49311300523/job/151729269019) | 11.61 / 4.27 | 70.96 / 132.87 / 249.41 / 278.22 (24, 0) | 93.97 / 248.19 / 467.24 / 523.86 (57, 0) | 74.57 / 218.62 / 425.07 / 593.78 (96, 0) | 90.56 / 129.54 / 236.53 / 281.30 (24, 0) |
| [Mobile 20/10 exit](https://github.com/Septonious/itom/actions/runs/49311300523/job/151729269260) | 11.82 / 6.28 | 71.61 / 131.77 / 226.41 / 254.31 (24, 0) | 67.73 / 229.82 / 512.11 / 700.14 (53, 0) | 113.44 / 301.76 / 483.90 / 595.74 (86, 0) | 58.47 / 126.57 / 272.69 / 275.81 (24, 0) |
| [Mobile 5/5 timed](https://github.com/Septonious/itom/actions/runs/49311300523/job/151729269202) | 2.71 / 2.53 | 69.84 / 130.56 / 244.05 / 281.70 (24, 0) | 64.47 / 278.27 / 495.07 / 975.97 (47, 0) | 76.29 / 275.80 / 547.54 / 1179.91 (110, 0) | 65.57 / 123.49 / 215.65 / 250.72 (24, 0) |
| [Mobile 5/5 file](https://github.com/Septonious/itom/actions/runs/49311300523/job/151729269313) | 2.98 / 2.33 | 71.08 / 120.25 / 222.60 / 230.78 (24, 0) | 133.87 / 335.58 / 678.59 / 681.70 (31, 0) | 71.64 / 240.81 / 530.67 / 991.58 (45, 0) | 72.94 / 122.32 / 242.31 / 256.72 (24, 0) |
| [Mobile 5/5 drain](https://github.com/Septonious/itom/actions/runs/49311300523/job/151729269024) | 2.79 / — | 73.51 / 123.84 / 229.68 / 325.82 (24, 0) | 64.59 / 292.97 / 505.22 / 1067.67 (146, 0) | — | — |
| [Mobile 170/88 exit](https://github.com/Septonious/itom/actions/runs/49311300523/job/151729269587) | 58.76 / 52.25 | 68.20 / 136.38 / 238.08 / 247.10 (24, 0) | 81.12 / 157.92 / 280.72 / 301.03 (60, 0) | 110.02 / 189.37 / 286.90 / 358.31 (66, 0) | 62.15 / 130.47 / 185.37 / 253.71 (24, 0) |

All four home runs exceeded 200 Mbps in each direction. The complete strict policy passed only on home 1. The alternative passed on none. The 400 ms veto alone cannot qualify either policy.

- Home 1 missed the alternative on three pinned medians.
- Home 2 took 6.5 s to sustain 200 Mbps upload and 5.5 s to sustain 150. A recovery adaptive sample reached 227.691 ms.
- Home 3 took 6.5 s and 5.5 s for those upload ramps. It also missed an alternative pinned limit.
- Home 4 took 5.5 s in each direction to sustain 200. One quiet pinned median was 131.672 ms. Four individual checks exceeded the alternative median.
- The 170/88 exit sensitivity completed and passed the mobile screen. The 20/10 cases and 5/5 timed and file cases missed one or more individual path medians. The drain run stopped before verifying upload and recovery. No missing sample was assigned a successful value.

### What CI established

- [Standalone suite](https://github.com/Septonious/itom/actions/runs/49311300588) passed all 19 shared checks on 55ecda15. The regression step took 80.642 s. The [CI archive](https://github.com/Septonious/itom/actions/runs/49311300588/artifacts/16766240351) has finite retention. Independent demand does not run as part of the shared gate.
- [Integrated field pair](https://github.com/Septonious/itom/actions/runs/49311300574) passed both build/integration and Android 15 launch with ARM translation. This is a smoke test, with no physical handset measurements.
- [Older sensitivity matrix](https://github.com/Septonious/itom/actions/runs/49311300504) reported 27 successful jobs and 3 failed jobs. The 20 candidate replay jobs had 17 successes. Six archived comparisons and four current worker measurement jobs are outside that denominator. Some archived failures are allowed by the workflow. [Pressure 4](https://github.com/Septonious/itom/actions/runs/49311300504/job/151729268957) missed the a09 opening wave median. [Direct 14](https://github.com/Septonious/itom/actions/runs/49311300504/job/151729269625) and [exit with direct timing 19](https://github.com/Septonious/itom/actions/runs/49311300504/job/151729270069) both missed UDP download and first echo after dial. Exposure to the same timing input matters on both routes. A route change alone is insufficient. Counts describe the checks as they ran before 72836f60.

### Local qualification

The [local shared report](results/55ecda150e0e-local.md) and [manifest](results/55ecda150e0e-local.json) retain the failed attempt. While module tests were active on this two-CPU worker, the conductor reached the 120 s timeout in TestHomeTransitions/60s/offset5/500µs. The other 18 checks passed, including the 20-repeat race suite and all seven fuzz targets. Repeating the exact regression in isolation on the same clean source passed in all 14 packages. The conductor completed in 80.957 s. No timeout or policy changed.

~~~sh
python3 scripts/stage2/qualify.py --out /tmp/itom-stage2-shared
(cd engine && go test -mod=readonly -count=1 -cover -timeout=120s -json ./... > /tmp/itom-engine.jsonl)
for module in src/mailstream src/core src/native src/qualification
do
    (cd "$module" && go test -p 1 -count=1 ./...) || exit 1
done
~~~

The four module runs passed. Mailstream recorded 367 passing test and subtest events and skipped six optional RC35 experiments. Targeted race checks and vet passed for mailstream, core netroute and tunnel, and the fixture provider. The qualification worker passed its normal suite and vet. Its targeted race filter matched no tests. The 24 Python reporting tests passed after the coverage correction.

### Tests of individual changes

On the first paired home run the baseline recorded 144,955 total FETCH commands, versus 81,948 for the rebuild, down 43.5%. Application download median rose by 21.182 ms and full-phase download fell by 15.42 Mbps. Different rates in the discovery runs made a single comparison unreliable. The next experiment changes one component at a time.

Use the same provider as the pinned runs and compile additional workers with Go overlays at e16735dd. All tracked Go files at this commit are identical to 55ecda15. Keep the rest of the code, including receipt admission, unchanged. Repeat two measurements per variant, switching order in the second block. The eight trials in chronological order are RC7, rebuild, fixed wait, rotation, rebuild, RC7, rotation, fixed wait. Reuse the pinned RC7 and rebuild executables for the repeats.

| Trial in [register](reader-register.md) | Single substitution | Worker SHA-256 |
|---|---|---|
| Fixed wait | Omit the call to cadence.afterEmpty in receiveControl. Keep the original active and standby floors. | `45e901111218a8adf3cc79faec7d699b65d1f60b7ced6f4aeaa974298bbea3ce` |
| Rotation | Skip publicationOrder only for a new steady receipt batch. Use the existing rotating reservation order. | `904beaa13b99e9244d81d5c84fa06a897941ecd174d5561485e7fc7b17fedca4` |

The cellular case exposed a different issue. In the first baseline rebuild upload the relative guard was active at every sampled point from 2.4 s through 17 s. The measured saturated DATA baseline was 250 ms throughout that interval. The minimum guarded horizon remained 500 ms. At 10.9 s the estimated 4.763 MB/s allowed 2.382 MB and the measured flight was also 2.382 MB. Allowing 350 ms at that rate would instead permit approximately 1.667 MB. The difference is 715 kB, equivalent to about 143 ms on a 40 Mbps FIFO before accounting for framing. This is a sensitivity estimate. An IMAP flight also includes bytes in service and bytes waiting for a receipt. A smaller cap may reduce throughput without saving the whole interval.

### Home comparison

Rates and medians are shown separately in measurement order within each pair. The [register](reader-register.md) gives all counts, tails and failed observations. Download rate variability is too high for a reliable throughput ranking with two trials.

| Worker | Down Mbps | Up Mbps | Idle median ms | Download median ms | Upload median ms | Total FETCH |
|---|---|---|---|---|---|---|
| RC7 | 106.43, 100.63 | 127.62, 127.62 | 116.30, 123.42 | 180.04, 176.71 | 153.93, 152.86 | 144955, 132064 |
| 55ecda15 | 91.02, 105.04 | 123.27, 118.62 | 134.01, 132.56 | 201.22, 190.14 | 161.76, 157.60 | 81948, 80775 |
| Fixed wait | 122.56, 96.35 | 117.90, 116.84 | 119.45, 120.39 | 182.37, 192.31 | 154.77, 157.15 | 137802, 131917 |
| Rotation | 99.50, 71.16 | 124.39, 119.31 | 127.42, 130.57 | 187.89, 189.37 | 150.76, 157.28 | 84577, 83689 |

Reduced polling saves considerable provider work and costs roughly 12–15 ms in idle median against the fixed-wait comparison. A 20 ms period after repeated empty commands can defer both legs. Neither fixed wait nor unranked receipt rotation improved throughput in both directions in both repeats. The first rotation trial used a11 and a12 instead of a09 and a10. The fixture mapped their ordinals correctly but this remains a possible source of variation. None of the four initial pinned replays on 55ecda15 recorded an early recovery probe. Treat the controlled 8.179 to 12.688 Mbps improvement as evidence about the feedback model only.

### Cellular limit experiment

Change only the minimum returned by relativeHorizon from 500 to 350 ms using an overlay. This leaves the measured lower bound of full DATA time plus 100 ms intact. The delivery, relative guard, epoch, cellular, pacing and recovery test subset passed. Worker SHA-256 was `31056132761329b032924ef2f1433b0563983143043a0b7b0677c57ce2abc01d`. In chronological order, the cellular transfer measurements were as follows.

| Worker | Down / up Mbps | Download RTT min / median / p95 / max ms (n) | Upload RTT min / median / p95 / max ms (n) |
|---|---|---|---|
| 55ecda15 | 18.06 / 30.37 | 150.4 / 245.0 / 376.5 / 959.6 (103) | 161.7 / 401.4 / 736.6 / 875.0 (41) |
| 350 ms trial 1 | 19.87 / 29.97 | 148.1 / 266.8 / 468.1 / 895.8 (97) | 204.3 / 419.6 / 652.6 / 758.0 (44) |
| 350 ms trial 2 | 18.16 / 30.17 | 160.5 / 267.7 / 415.3 / 823.5 (107) | 169.0 / 396.7 / 705.1 / 1023.1 (42) |
| 55ecda15 repeat | 17.46 / 29.99 | 158.4 / 249.2 / 416.1 / 862.7 (105) | 189.9 / 438.6 / 754.2 / 897.7 (40) |

Reject the lower minimum. The two trials learned saturated baselines of 375 and 425–450 ms in upload. The relative bound therefore allowed 475 and 525–550 ms when active. The second control run also learned 425 ms. The clocks vary across runs even with the same input bins. The alternate setting missed one upload median, raised both download medians and allowed an upload sample over one second. A reliable fix requires knowing how much of the first full delivery round was already queued.

### Shorter wait after activity

In a second isolated overlay, keep the same quiet schedule but cap the target period at 13 ms for one second after reading a nonempty page. Subtract the empty command wall time once. Preserve all floor delays including standby. Worker SHA-256 was `2a013649ac64cda94a2e96104b697bcfce9527b39e5d3ae99e89afed123ead92`.

One-second activity trials used 92,836 and 91,881 FETCH commands and achieved 109.62/124.09 and 117.70/102.17 Mbps. Their idle medians were 121.42 and 124.94 ms, and their download medians were 196.90 and 182.54 ms. Both had lower idle and download medians and p95s than the two comparison runs in corresponding order. Upload in the second trial regressed. Each trial missed one pinned download median. Select this compromise for the next development checkpoint because it serves recent work sooner and retains bounded, substantially lower idle command volume than RC7. The experiments do not establish a statistically significant throughput increase.

The clean implementation at [97f8c976](https://github.com/Septonious/itom/commit/97f8c9762ed06356170e2c2d264d265d82911d7d) keeps the last page time and empty count in the same reader object. Only advancing the cursor renews activity. It ignores backdated starts and makes no allowance for an empty page or a standby wake. The command period returns to 20 ms exactly one second after progress, with the original 40 ms standby delay always respected. The preceding 20 ms quiet-period implementation is the 55ecda15 checkpoint. The two workers have different identities.

## Independent standalone workloads

Clean e16735dd3fb99d26c43b0c0c455007a19860c6e9 with engine 0569abfd867359de40e38df205739b0190e3f4f6. This is the separate engine simulator. The native application uses the mailstream path described above. These workload results cannot be interpreted as production Mbps or as an improvement due to the rebuild.

The two independent reader checks passed on every repeat. The fixed, additional, alternating and owner schedules below use the original decision criteria. The separate availability study uses eleven policies including known bad controls. The CSVs provide the minima, medians, p95s, maxima and counts for application, observer and service clocks in each direction. All failing cases remain in the output. The first four schedules together missed 147 of 420 cases. The fifth is a separate study.

| Workload | Exit | Missed cases | Late writes / attempts | Lost | Worst 10 s down / up Mbps |
|---|---:|---:|---:|---:|---:|
| [Fixed](results/e16735dd3fb9-fixed.csv) | 1 | 6/84 | 40,369 / 3,717,696 | 0 | 154.98 / 154.98 |
| [Additional](results/e16735dd3fb9-additional.csv) | 0 | 0/24 | 0 / 1,100,640 | 0 | 182.03 / 182.03 |
| [Alternating](results/e16735dd3fb9-alternating.csv) | 1 | 4/24 | 6,150 / 1,152,000 | 0 | 208.46 / 208.46 |
| [Owner](results/e16735dd3fb9-owners.csv) | 1 | 137/288 | 555,872 / 13,335,040 | 0 | 153.25 / 153.25 |
| [Writer availability](results/e16735dd3fb9-writers.csv) | 1 | 333/528 | 1,071,180 / 24,268,288 | 0 | 153.30 / 153.30 |

The fixed run missed in six cases at 19 or 20 ms offer periods, with 42 or 45 ms store delays. Among 48 paired cases per writer policy, one occupied writer waiting for 73 or 107 ms missed 48 cases at either delay. Choosing another available writer reduced each to nine. When all writers stalled together, both policies missed 48/48 at either delay. Only the single-writer interruption has an available alternative. Additional sockets cannot be assumed to fix a shared delay.

~~~sh
python3 docs/stage2/studies/reader/recheck.py
python3 docs/stage2/studies/home_writes.py
python3 docs/stage2/studies/home_writes.py --additional
python3 docs/stage2/studies/home_writes.py --alternating
python3 docs/stage2/studies/home_writes.py --owners
python3 docs/stage2/studies/home_writes.py --writers
~~~

## Current development checkpoint

[97f8c976](https://github.com/Septonious/itom/commit/97f8c9762ed06356170e2c2d264d265d82911d7d) · [Native CI](https://github.com/Septonious/itom/actions/runs/49320437236) · The same policies and ordinary workload as 55ecda15, with the additional missing-path screen. Each RTT cell gives application minimum / median / p95 / maximum in milliseconds (replies, missed). Rows with incomplete transfers retain their measured phases only.

| Job | Down / up Mbps | Idle | Download | Upload | Recovery |
|---|---|---|---|---|---|
| [Home 1 direct](https://github.com/Septonious/itom/actions/runs/49320437236/job/151761883798) | 217.63 / 211.92 | 43.54 / 67.61 / 90.72 / 94.13 (24, 0) | 42.24 / 75.61 / 106.57 / 117.36 (66, 0) | 52.95 / 76.74 / 107.89 / 114.66 (64, 0) | 49.75 / 72.07 / 91.75 / 93.35 (24, 0) |
| [Home 2 direct](https://github.com/Septonious/itom/actions/runs/49320437236/job/151761883440) | 220.41 / 220.29 | 46.15 / 74.07 / 96.25 / 98.52 (24, 0) | 50.84 / 73.36 / 105.16 / 112.91 (65, 0) | 41.49 / 74.42 / 109.18 / 127.58 (65, 0) | 47.91 / 70.31 / 85.24 / 85.41 (24, 0) |
| [Home 3 exit](https://github.com/Septonious/itom/actions/runs/49320437236/job/151761883863) | 225.77 / 219.15 | 48.78 / 76.20 / 103.59 / 103.93 (24, 0) | 46.21 / 76.57 / 108.22 / 118.95 (66, 0) | 55.86 / 74.77 / 106.56 / 113.86 (64, 0) | 41.73 / 71.67 / 91.28 / 110.04 (24, 0) |
| [Home 4 exit](https://github.com/Septonious/itom/actions/runs/49320437236/job/151761884544) | 232.71 / 230.63 | 54.02 / 70.22 / 97.23 / 103.69 (24, 0) | 41.52 / 76.95 / 96.80 / 128.63 (66, 0) | 47.93 / 77.66 / 107.24 / 116.42 (63, 0) | 43.36 / 69.70 / 88.89 / 107.60 (24, 0) |
| [Mobile 5/5 drain direct](https://github.com/Septonious/itom/actions/runs/49320437236/job/151761884368) | 2.82 / — | 65.03 / 132.12 / 251.07 / 261.86 (24, 0) | 63.25 / 286.46 / 491.39 / 926.63 (143, 0) | — | — |
| [Mobile 170/88 timed exit](https://github.com/Septonious/itom/actions/runs/49320437236/job/151761884178) | 54.35 / 55.03 | 71.30 / 138.04 / 211.99 / 225.87 (24, 0) | 60.66 / 158.41 / 260.76 / 281.43 (60, 0) | 73.70 / 219.37 / 326.72 / 375.14 (64, 0) | 66.55 / 132.21 / 210.56 / 330.99 (24, 0) |
| [Mobile 5/5 file direct](https://github.com/Septonious/itom/actions/runs/49320437236/job/151761884104) | 2.90 / 3.04 | 69.72 / 135.86 / 266.57 / 279.99 (24, 0) | 116.85 / 289.86 / 706.82 / 947.13 (34, 0) | 105.64 / 322.45 / 838.73 / 972.73 (29, 0) | 67.89 / 135.10 / 239.63 / 280.67 (24, 0) |
| [Mobile 20/10 timed exit](https://github.com/Septonious/itom/actions/runs/49320437236/job/151761885190) | 11.25 / 6.79 | 70.17 / 136.87 / 246.98 / 279.95 (24, 0) | 72.96 / 241.88 / 462.36 / 474.58 (55, 0) | 135.43 / 319.47 / 540.09 / 697.97 (79, 0) | 55.63 / 129.58 / 256.42 / 274.51 (24, 0) |
| [Mobile 20/10 timed direct](https://github.com/Septonious/itom/actions/runs/49320437236/job/151761883672) | 11.84 / 6.55 | 71.20 / 126.90 / 204.37 / 216.85 (24, 0) | 79.68 / 211.01 / 408.66 / 681.53 (54, 0) | 106.32 / 282.17 / 530.67 / 788.84 (81, 0) | 76.10 / 127.06 / 232.90 / 274.88 (24, 0) |
| [Mobile 5/5 timed direct](https://github.com/Septonious/itom/actions/runs/49320437236/job/151761883791) | 2.88 / 2.74 | 71.35 / 135.06 / 204.40 / 246.08 (24, 0) | 95.88 / 315.89 / 519.62 / 995.17 (45, 0) | 76.26 / 319.61 / 623.44 / 1049.56 (113, 0) | 69.78 / 135.49 / 208.41 / 214.85 (24, 0) |

Strict home 0/4, alternative 0/4. All four full-phase rates were above 200 Mbps in both directions. The three jobs with slow ramps and the two pinned p95 failures below remain blocking even with good ordinary RTT.

- Home 1 needed 6.5 s down and 6 s up to sustain 200 Mbps.
- Home 2 needed 5.5 s down. Its a05 recovery p95 was 150.785 ms.
- Home 3 needed 5.5 s up.
- Home 4 had an a01 p95 of 151.011 ms in the 500 kbps burst.
- No mobile case passed the corrected screen. The 20/10 direct and 170/88 exit runs failed on missing paths alone. The 20/10 exit run missed two path medians. The 5/5 timed and file runs missed path checks. The independent 5/5 drain run again failed to verify upload. Do not compare the two revisions' mobile pass counts without accounting for the new coverage check.

### Paired diagnostics on Actions

[Field sensitivity](https://github.com/Septonious/itom/actions/runs/49320437041) failed overall. Exactly one of the four new paired replays cleared the 400 ms screen on Actions. These are native measurements on generated mailboxes. Individual trace slots represent ordinals in the captured grant. A label such as a01 here is a local account, with no inference about a real account name or IP.

| Observations | Down / up Mbps | Idle | Download | Upload | Recovery | 400 ms screen |
|---|---|---|---|---|---|---|
| [rc16-a](https://github.com/Septonious/itom/actions/runs/49320437041/job/151761887056) | 121.14 / 132.87 | 101.96 / 125.05 / 177.84 / 196.88 (106, 0) | 108.31 / 173.92 / 360.85 / 467.10 (71, 0) | 111.57 / 170.63 / 328.37 / 464.47 (64, 0) | 121.91 / 129.93 / 138.93 / 140.31 (24, 0) | Miss |
| [rc16-b](https://github.com/Septonious/itom/actions/runs/49320437041/job/151761887158) | 114.58 / 128.76 | 109.50 / 142.38 / 183.83 / 312.52 (146, 0) | 121.67 / 160.71 / 375.28 / 594.53 (65, 0) | 132.19 / 177.26 / 270.01 / 454.21 (66, 0) | 129.76 / 153.68 / 168.09 / 175.03 (24, 0) | Miss |
| [rc22-home](https://github.com/Septonious/itom/actions/runs/49320437041/job/151761887097) | 115.97 / 122.31 | 93.89 / 119.49 / 149.94 / 169.46 (70, 0) | 105.33 / 188.12 / 309.35 / 375.74 (70, 0) | 95.62 / 151.24 / 241.73 / 258.06 (65, 0) | 110.80 / 128.52 / 161.04 / 172.37 (24, 0) | Clear |
| [rc22-cell](https://github.com/Septonious/itom/actions/runs/49320437041/job/151761886551) | 18.81 / 30.24 | 138.42 / 171.10 / 206.05 / 331.38 (90, 0) | 155.24 / 248.57 / 460.46 / 869.34 (99, 0) | 193.41 / 387.57 / 703.50 / 722.34 (44, 0) | 154.01 / 170.22 / 201.74 / 215.20 (24, 0) | Miss |

The first RC16 slot exceeded the median limit under download, upload and recovery on both captures. For the a01 pinned download the distributions were 448.3 / 476.4 / 1312.5 / 1312.5 ms (5) and 383.5 / 523.2 / 751.1 / 751.1 ms (6). In the cellular case the application upload median was 387.57 ms. UDP, adaptive and four pinned upload medians were over the line. In other words, the application median cannot stand in for all the traffic.

The older [trial 14](https://github.com/Septonious/itom/actions/runs/49320437041/job/151761886663) missed opening and UDP timing and had a missing pinned series. [Trial 24](https://github.com/Septonious/itom/actions/runs/49320437041/job/151761887043) missed the a09 download median. The job listing exposed the first 30 jobs of this expanded matrix, so this report counts only the four paired cases visible together.

### Local verification of 97f8c976

The [integrated build and Android launch](https://github.com/Septonious/itom/actions/runs/49320437090) passed both jobs. The packaged ARM64 client ran under Android 15 with ARM translation. This confirms emulator startup only. No release was published and no production mailbox was used for these tests.

The reader, control, receipt, grant, parking, service and idle test subset passed in 91.78 s. Vet and five shuffled race repetitions of the reader, wake and service checks passed. The full mailstream module passed in 391.133 s on the clean revision, with 368 passing test and subtest events and the six preexisting optional RC35 experiments skipped. The [shared CI suite](https://github.com/Septonious/itom/actions/runs/49320437498) passed 19/19, with a [time-limited report](https://github.com/Septonious/itom/actions/runs/49320437498/artifacts/16774555774). That workflow omits the independent demand schedules. The separate results above apply to the unchanged engine tree. A final check passed all 24 Python tests, provider and worker suites, archive regeneration, the endpoint and tunnel race subset, and three shuffled race repetitions of the controller, reader and receipt regressions.


The four local CLI runs were serial and clean. Each completed both transfers, all 32 opening waves and the two UDP trains. The driver returned 1 for the latency veto on every run. The independent recheck of all four reports agreed with their exact failure lists. The Linux binaries had SHA-256 values `c7e2bc7cd4274120c2b39da0137f307f29f20780208be212d0e56d34c6eb96d6` for the provider and `43c34657aab5f98f96eafb715ca59c469e9c558b6a0df548571b30213ebb4ee7` for the worker.

| Local replay | Down / up Mbps | Idle | Download | Upload | Recovery |
|---|---|---|---|---|---|
| rc22-home | 104.25 / 124.91 | 106.00 / 126.39 / 179.51 / 225.48 (68, 0) | 111.12 / 177.06 / 354.63 / 402.22 (69, 0) | 105.17 / 152.91 / 257.09 / 297.18 (65, 0) | 110.93 / 122.08 / 147.23 / 148.54 (24, 0) |
| rc22-cell | 18.33 / 29.32 | 135.53 / 176.63 / 320.26 / 353.62 (86, 0) | 152.18 / 248.60 / 390.36 / 894.41 (106, 0) | 156.98 / 327.86 / 649.15 / 1022.27 (49, 0) | 150.12 / 172.23 / 188.00 / 197.41 (24, 0) |
| rc16-a | 119.06 / 103.67 | 97.60 / 121.70 / 228.40 / 324.30 (104, 0) | 110.54 / 175.06 / 337.82 / 366.88 (73, 0) | 111.37 / 170.50 / 342.75 / 475.08 (65, 0) | 112.67 / 128.81 / 138.69 / 139.14 (24, 0) |
| rc16-b | 104.03 / 114.09 | 113.12 / 146.77 / 324.55 / 468.85 (140, 0) | 121.45 / 177.25 / 401.13 / 449.88 (65, 0) | 136.20 / 185.24 / 334.50 / 509.65 (68, 0) | 123.85 / 157.17 / 175.30 / 188.80 (24, 0) |

With RC22 home conditions, local a05 download RTT was 220.85 / 407.13 / 744.28 / 744.28 ms (7 replies, zero losses). That one median blocked the local run. Both RC16 runs missed on the same first slot as Actions. Cellular missed on UDP upload, adaptive upload and four individual upload medians. These pressures can occur alongside acceptable ordinary medians. No final run activated the rate recovery trial in the sampled traces.

The local home run used 93,551 total FETCH commands, 29–35% fewer than the two old RC7 runs. Its idle median exceeded the earlier RC7 values by 3–10 ms. Throughput was inside the two-run RC7 download range and slightly below both prior upload results. This is a demonstrated reduction in request volume. There is no demonstrated general speed gain or proof of recovery from the catastrophic slowdown.

## Remaining causes and next decision

The original 5.82 Mbps download is consistent with the rate imposed by the recorded control hold. The native runs reproduced unequal reader service and long individual returns without reproducing the entire collapse. The separate feedback model can hold a capable link near single-digit Mbps under repeated stalls. Neither experiment identifies the initial trigger on the actual home connection. There is no basis to label the ISP or a particular IMAP address as faulty.

1. **Separate shared and local pressure.** Compare live TCP RTT, retransmission changes and byte counters at both ends using the same physical role ID. Check whether slow readers share a peer while other readers on that peer stay fast. Exclude replacement sockets from deltas. The local listener tests exercise ordering, fallback, cooldown and contrary evidence. The single-host replay cannot measure the benefit of spreading physical endpoints.
2. **Locate the initial stall.** Compare the first full DATA receipt against verified bytes, actual flight, pacing deferrals, reader stalls and the first rise in control RTT. Investigate whether the saturated baseline already includes a queue when it is first learned. An APPEND completion includes provider work and a tagged reply. It does not isolate reader visibility or the time of storage commit.
3. **Keep three separate regressions.** The home workload still misses rapid ramp and pinned tails. The cellular workload still misses UDP and individual upload paths. The slow unbounded drain still needs a verified completion. A single scalar rate or pooled latency statistic cannot settle those cases. Keep the 400 ms usability veto and both home policies unchanged.
4. **Preserve evidence before another release.** Repeat the measured transfer with the same grant, route, offered load and data volume. Keep idle, download, upload and recovery separate. A future matched phone and server field trial can verify physical path behavior. The simulated numbers here do not certify a field pair.
