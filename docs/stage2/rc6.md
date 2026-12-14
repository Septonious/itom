# ITOM 2.0 RC6 · IMAP field candidate

**Decision for 14 December 2026** · Use for a controlled engineering test. Keep Stage II open. No promotion, production rollout or live Rambler result is claimed. The previous [release hold](rc6-investigation.md) records the decision at feb3ff96.

[Install, test and roll back](rc6-field.md) · [Native trial register](rc6-register.md) · [Offline qualification](results/fda57290cc5c.md) · [RC5 session evidence](rc6-fields.md) · [Earlier six-source comparisons](rc6-results.md) · [History and mechanism](rc6-investigation.md)

The [packaged revision](https://github.com/Septonious/itom/commit/fda57290cc5cc3b32ac2a79809324272614f5509) is frozen. [7d994c47](https://github.com/Septonious/itom/commit/7d994c47ed525cf15700ceb53dde123d1a33d927) changes four Python qualification files. It retains individual first-echo samples and checks their median independently. No application, server, Go worker or provider source changed between these two commits. The package stays pinned to the original build.

## Decision rule

Evaluate application probes, UDP echoes, adaptive delivery, each observed account and the first echo on newly opened streams separately for each phase. A **median above 400 ms is unusable** even when all bytes arrive. A median of exactly 400 ms is on the boundary. Missing required phases, incomplete replies, transfer failure and incorrect route evidence can independently fail a test. Keep sample counts, including single samples. The test screens apply this rule offline. There is no new runtime switch to a DNS data carrier.

Two home policies remain in force. Both require eight accounts from fifteen, complete transfers, a ramp within five seconds, sustained receiver progress, quiet p95 at most 150 ms and maximum RTT at most 200 ms. Strict requires over 200 Mbps each way and medians below 125 ms. The alternative requires at least 150 Mbps each way with medians at most 100 ms and p95 at most 150 ms throughout. See [the full gate](../../src/qualification/home_gate.py). A good average alone qualifies neither policy.

## What changed since the RC5 field failure

1. **Receipt scheduling.** RC5 could leave accepted feedback waiting behind urgent traffic on a busy CONTROL writer. The two field sessions had download rates of 0.83 and 0.80 Mbps. In each, eight of nine server snapshots had at least 500,000 of 524,288 bytes in flight. Under the direct route the median sampled bulk receipt time was 4,294 ms, giving a rough 0.98 Mbps flight-recycling rate. The reproduction and [dispatch regression](../../src/mailstream/feedback_starvation_test.go) isolate a mechanism consistent with that stall. The revised writer rechecks queued feedback, wakes on tag release or cancellation and keeps an original deadline when nearby writes share a publication.
2. **Short-message scheduling.** Six 15 Hz flows consume 64 outstanding slots in about 711 ms. A delayed batch of receipts can block all six. Adaptive writes up to 256 bytes can borrow at most 64 unused ordinary slots inside the original byte and pending limits. Reclamation and flow-control reservations remain independent. Under measured slow command service, feedback uses a bounded interval up to 64 ms and can share publication with urgent records. No extra probes are sent.
3. **Slow bulk delivery.** A 256 KiB raw burst occupies 419 ms at 5 Mbps before encoding. With a slow measured service baseline, admission limits the amount of fresh data awaiting confirmation. A measured slow rate also limits each pacing burst to roughly one full record. This keeps a compressed arrival of receipts from releasing a complete slow flight at once. The limit leaves the measured window intact.
4. **Two-way bursts.** At 5 Mbps, four concurrent writes every 20 ms carry 3,125 bytes each. They fall below the old 4,096-byte bulk signal. An independent timestamp now records successfully applied, nonduplicate IMAP DATA of at least 1,024 bytes. When the measured rate is below 750,000 B/s, bulk RTT is at least 280 ms and reverse input is no older than 500 ms, new bulk work uses the smaller of the ordinary limit and the larger of 128 KiB or 300 ms of delivery. New epochs and nonadaptive or experimental windows are excluded. [Implementation](../../src/mailstream/duplex.go) · [Tests](../../src/mailstream/slow_publication_test.go)
5. **Compatibility.** No new wire format, account policy, authentication or mailbox deletion changes. The app carries forward the compact diagnostics with a visible export action and expandable account rows. Engine and package identifiers are updated together. The Android UI test variant uses synthetic measurements and is excluded from the field ZIP.

## What the packaged code achieved

Every RTT series below is **minimum / median / p95 / maximum in milliseconds**. Percentiles use nearest rank. Means of rates weight each run equally. Pooled RTT summaries weight individual replies and do not determine the verdict.

| Ordinary home phase | Replies | RTT | Mean Mbps |
|---|---:|---|---:|
| Idle | 240 | 44.6 / 72.4 / 98.9 / 108.0 | — |
| Download | 1,373 | 39.3 / 77.7 / 110.3 / 718.8 | 229.4 |
| Upload | 1,358 | 44.6 / 77.6 / 109.1 / 197.8 | 230.6 |
| Recovery | 240 | 42.5 / 71.6 / 93.7 / 110.1 | — |

The ten ordinary 500 Mbps home tests covered direct and TCP exit routes, 15 and 60 seconds and both IMAP literal modes. Nine exceeded 200 Mbps both ways. One exit upload reached 197.5 Mbps. Startup took 2.76 / 4.28 / 4.62 / 4.62 seconds. Including both delayed-service holdouts, **strict passed 0/12 and the low-latency alternative passed 1/12**. The passing run was next-h2 with 213.5 / 227.4 Mbps. Eight ordinary runs missed strict ramp timing. Five missed at least one maximum RTT check. Failures overlap. In h10 a 718.8 ms application reply coincided at phase level with a 789.4 ms adaptive maximum and several slow accounts. The evidence cannot assign that event to a specific provider or scheduler.

App phase medians on the build stayed under 400 ms in all 240 recorded home, 60 current replay and 70 mobile rows. This count excludes unobserved phases. The failed drain has no verified upload. A separate path or first-echo failure always takes precedence over that aggregate count.

### Matched traffic and historical controls

The register preserves all runs. Among 19 sensitivity fixtures, 15 exercised RC6, two exercised archived RC4 and two exercised archived RC5. Both RC5 mixed controls failed to finish. Both RC4 replays crossed 400 ms median download UDP and one lost an upload echo. All 15 RC6 workloads finished. Each of the eight mixed runs completed 32 first echoes and all 1,350 download and 720 upload UDP echoes. There were 16,560 UDP replies in those eight runs.

**12/15 RC6 replays passed the corrected screen.** The original CI decision caught s4, a single 405.981 ms account observation during the opening waves. Its aggregate first echo was 172.7 / 261.3 / 415.1 / 560.4 ms. Two local pressure repeats had no missing replies or 400 ms failures. The additional first-echo check catches s14 and s19. These measurements start after a successful TLS dial and time a verified 64-byte echo. They exclude the dial.

| Service sample and route | Mbps ↓ / ↑ | First echo across 32 streams | UDP download |
|---|---:|---|---|
| Direct timings, direct route | 41.4 / 130.0 | 306.3 / 495.4 / 757.3 / 757.3 | 219.6 / 369.7 / 865.1 / 1328.6 |
| Direct timings, exit route | 40.8 / 125.8 | 281.1 / 418.0 / 644.8 / 645.2 | 217.0 / 373.1 / 880.8 / 1288.1 |
| Exit timings, direct route | 104.1 / 123.5 | 168.2 / 189.3 / 291.4 / 300.5 | 163.9 / 263.1 / 377.5 / 663.6 |
| Direct timings with earlier visibility | 92.4 / 130.4 | 169.1 / 193.2 / 913.6 / 913.7 | 122.0 / 192.5 / 496.7 / 1006.9 |

Swapping the timing input moved the slowdown with it. Earlier visibility is a sensitivity assumption. The field traces did not directly measure the provider's internal visibility time. On this two-CPU host, additional direct and crossed runs gave UDP download RTT of 222.2 / 422.3 / 980.9 / 1518.7 and 225.7 / 420.5 / 920.4 / 1391.6 ms. Both failed. The earlier unmodified 9b738883 worker also missed twice on this host. The simultaneous test load makes these stress observations unsuitable as a controlled speed comparison.

The separate common workload for historical sources used shorter fixtures. [RC22](rc6-results.md) achieved 198.7 / 212.7 Mbps at home, 67.3 / 71.0 under pressure and failed the direct tail after 14.9 Mbps down. RC6 measured 213.6 / 215.1, 87.5 / 96.2 and 39.3 / 98.0 respectively. RC6 direct-tail first echo there was 324.9 / 400.1 / 553.2 / 600.2 ms, also over the line. The four comparative runs are independent of the native gate. The earlier 199 / 173 field screenshot has no proven RC22 build identity.

### Mobile delivery and the 45-second timeout

- The timed 5/5 test cancels eight downloads at 15 seconds, uploads and checks a new HTTPS connection. It completed at 2.8 / 3.0 Mbps with application RTT of 63.4 / 311.9 / 610.3 / 864.3 down and 97.0 / 323.4 / 511.2 / 1010.3 up. Its adaptive 5 Mbps two-way burst changed from 111.3 / 475.1 / 769.9 / 951.6 (26 replies) before the duplex limit to 133.4 / 318.8 / 533.8 / 567.7 (39 replies). The fixed-file burst changed from 190.3 / 488.5 / 813.6 / 891.6 to 73.3 / 291.4 / 491.1 / 534.8. Timing jitter and account selection vary across runs.
- The 5/5 file test verified 4,194,304 bytes in each direction across eight streams. Four upload accounts still exceeded 400 ms. The worst was a02 with 208.0 / 532.7 / 743.9 / 743.9 across eight replies. At 20/10 direct, a07 download measured 179.5 / 410.6 / 468.0 / 468.0 across five replies. The 20/10 and 170/88 paired runs passed the 400 ms screen. A maximum near one second remains possible on a slow link.
- The unlimited origin test still failed. It delivered 15,302,584 download bytes before the deadline. The upload and fresh-connection checks could not complete. Eight local HTTPS senders can buffer many seconds of work. Even the optimistic base64 payload limit at 5 Mbps is 3.75 Mbps before other overhead. A 38,928,384-byte transfer alone would need at least 83 seconds at that ceiling.
- On the preceding f9fe584a code, extending the fixture deadline from 45 to 135 seconds yielded all 38,928,384 bytes in 119.9 seconds and 14,680,064 upload bytes in 43.4 seconds. The application RTT distributions were 63.5 / 292.6 / 501.6 / 836.1 and 66.0 / 328.1 / 555.8 / 991.1. Limiting only the receiving socket to 64 KiB left the failure intact.
- In an isolated fda57290 run, limiting **only the local HTTPS origin send buffer** to 64 KiB with the original 45-second deadline yielded 11,730,944 bytes down in 34.5 seconds and 14,811,136 bytes up in 40.3 seconds. Application RTT was 80.7 / 282.4 / 488.9 / 961.9 and 61.0 / 327.8 / 610.1 / 977.4. Some pinned medians still failed. This isolates sender buffering as a contributor. Neither diagnostic alters the shipped client or passes the original drain case.

### Other trials

The first pacing changes reduced bulk queues. A smaller three-record window and an earlier broad clamp caused timeouts or severely limited progress, so both were discarded. A longer feedback interval alone gave UDP download RTT of 234.1 / 428.8 / 1265.0 / 1864.1. A 90 ms variant gave 231.4 / 443.7 / 1273.8 / 2644.8. The bounded combination gave 228.5 / 377.0 / 874.4 / 1434.9 in one trial. A faster moving average then gave 224.8 / 434.4 / 984.4 / 1539.0 and 226.3 / 429.2 / 973.8 / 1427.3. We retained the original averaging. Each number is one isolated test outcome, without a claim of repeatability.

We also tested increasing the short-write batching interval from 2 to 4 ms with the same direct tail in baseline, variant, variant, baseline order. Baseline UDP download times were 232.6 / 375.3 / 841.1 / 1449.6 and 221.6 / 425.2 / 1184.9 / 1579.1. The two 4 ms runs gave 232.9 / 437.6 / 1061.7 / 1488.8 and 232.0 / 429.5 / 963.2 / 1400.4. One 4 ms first echo improved to 329.4 / 387.1 / 794.1 / 846.8, but the other gave 403.1 / 501.8 / 816.0 / 818.4. Both UDP medians were unusable. The field pair retains 2 ms.

## Independent repeat and validation

The audit reran all 12 home tests, six mobile tests and 19 sensitivity fixtures. The Go worker and provider were rebuilt and their individual binary hashes are retained. The second sweep passed the strict home gate once, at 235.8 / 232.8 Mbps, and missed the alternate policy in all 12. Eight of ten ordinary runs exceeded 200 Mbps in both directions. The mean rates were 229.3 / 225.3 Mbps. Download RTT was 39.7 / 77.3 / 104.8 / 207.7 and upload was 39.5 / 76.1 / 108.2 / 466.3. Across the two sweeps, 17/20 ordinary runs met the rate target alone. Only two of 24 including holdouts met a full policy.

In the repeat, 13 of 15 current sensitivity fixtures passed and all finished. The two failures again used direct timing. The first-echo distribution was 329.8 / 474.2 / 685.2 / 727.6 on direct and 311.3 / 414.5 / 528.8 / 529.5 through the exit. Across eight mixed cases, all 256 first echoes and all 16,560 UDP echoes returned again. Four of six mobile cases passed. The timed 5/5 two-way burst reached 113.7 / 299.5 / 444.9 / 525.8. The fixed file finished, with upload falling to 1.6 Mbps and two pinned download medians above 400 ms. The uncapped sender again timed out. These outcomes argue for a narrow field test before any wider rollout.

The evidence bundle contains the original reports from the two final CI sweeps, raw phase samples where recorded, separate local stress trials and the corrected decision tables. Across 158 native reports including earlier checkpoints, we recalculated the available application, per-path and UDP medians, minima, nearest-rank p95 and maxima from the individual observations. The audit also verifies the newly recorded first-echo series. Aggregate-only first-echo rows from earlier runs remain as recorded. Rate checks use verified bytes divided by elapsed time.

- The [shared offline checks](https://github.com/Septonious/itom/actions/runs/49187085095) passed 19/19 on clean fda57290, Go 1.27.1, engine 0569abfd867359de40e38df205739b0190e3f4f6 and fixtures b96a053fa49b702c4e056274065b40e8e7b5628b. The separate independent demand study was not rerun. Its historical result on the same standalone engine remains open.
- Locally, 269 top-level mailstream tests passed in 382 seconds. Six inactive RC35 experiments skipped. All 158 core tests passed using the separate server routing databases, all 55 native tests passed with routing assets extracted from the field APK and all eight qualification Go tests passed. An earlier check using the Android catalog for the server correctly rejected a missing server-only category. The first candidate build stopped on an old version assertion. Pinning the assertion to RC6 resolved it. The focused race suite passed four shuffled runs. The corrected gate suite passed 15 tests.
- The [integration workflow](https://github.com/Septonious/itom/actions/runs/49187085084) passed both jobs. The Linux executable reports the RC6 identifier. The APK contains only arm64-v8a native libraries. The Android v2 signature, asset content and matched source and file hashes were checked. This is a CI test signature. The standard APK started on the Android 15 emulator with ARM translation. Separate synthetic UI instrumentation exercised all eight account rows and the export button. No live VPN or physical handset result is inferred.
- [Native home, mobile and race checks](https://github.com/Septonious/itom/actions/runs/49187085119) and [sensitivity](https://github.com/Septonious/itom/actions/runs/49187085074) remain red. The [native repeat](https://github.com/Septonious/itom/actions/runs/49188240940) and [sensitivity repeat](https://github.com/Septonious/itom/actions/runs/49188241087) use the updated scoring code. Archived RC5 failures are negative controls. Original reports and path counts are retained.
- Earlier checkpoints are [f9ee27f1 home](https://github.com/Septonious/itom/actions/runs/49184768311), [its sensitivity](https://github.com/Septonious/itom/actions/runs/49184768344), [9b738883 home](https://github.com/Septonious/itom/actions/runs/49185742489), [its sensitivity](https://github.com/Septonious/itom/actions/runs/49185742598) and [f9fe584a repeat](https://github.com/Septonious/itom/actions/runs/49186181719).

### Reproduction

Use a clean checkout, pinned dependencies, the Go toolchain above and different empty output directories. Run the scripts individually to avoid CPU interference. For the newer veto, check out 7d994c47. A nonzero exit can still leave useful JSON and records a miss.

```sh
export GOWORK=off GOTOOLCHAIN=local PYTHONDONTWRITEBYTECODE=1
out=$(mktemp -d)
python3 scripts/stage2/qualify.py --out "$out/standalone"
(cd src/mailstream && go test -mod=readonly -count=1 -timeout 14m .)
(cd src/qualification && python3 -m unittest test_home_gate test_stage2_gate)
python3 src/qualification/stage2_screen.py "$out/home" --expected-revision itom-2-0-rc6
python3 src/qualification/replay_home.py "$out/pressure" --revision itom-2-0-rc6 --pressure
python3 src/qualification/replay_home.py "$out/direct" --revision itom-2-0-rc6 --field-mix direct --field-tail
python3 src/qualification/replay_home.py "$out/crossed" --revision itom-2-0-rc6 --field-mix exit --field-tail --tail-source direct
python3 src/qualification/mobile_screen.py "$out/timed" --revision itom-2-0-rc6 --rates 5-5 --workload timed
python3 src/qualification/mobile_screen.py "$out/file" --revision itom-2-0-rc6 --rates 5-5 --workload file
python3 src/qualification/mobile_screen.py "$out/drain" --revision itom-2-0-rc6 --rates 5-5 --workload drain
```

Keep using the 400 ms veto for each observable phase. A future carrier decision needs passive evidence on each path, recent successful replies, explicit handling of missing observations and a separate bandwidth limit. An IMAP trial cannot qualify a DNS path. Before promotion, isolate the remaining first-echo tail, repeat idle recovery and ramp checks, and compare the same server and handset in direct and paired modes using the field guide.
