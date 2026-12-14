# Stage II sender feedback and idle reader study

14 December 2026 · Generated IMAP service · Development only

[Native measurements](queue-register.md) · [Sender comparisons](queue-models.md) · [Additional link conditions](queue-sensitivity.md) · [Prior reader work](reader-rebuild.md)

See the [subsequent correction and current decision](queue-horizon.md). The labels final and current in these earlier tables refer to 323014ae.

## Decision at 323014ae

[323014ae](https://github.com/Septonious/itom/commit/323014aeee9e919276539e309853f66f904782bf) is a Stage II development checkpoint. Keep the two home policies, the 400 ms veto and the field gate open. All comparisons below are controlled experiments. No new live provider or phone session was conducted. The paired captures define synthetic service delays.

- **Less work on quiet mailboxes.** [bea35ac8](https://github.com/Septonious/itom/commit/bea35ac877195d904c069bcde7415296cfcf7f1c) cut SELECT count by 59% in the isolated home comparison. It still delivers a silent final message in the regression. This is a reduction in command count with a bounded timer tradeoff.
- **Earlier response to a shared queue.** Seven of 30 deterministic sender cases had a control median over 400 ms before the change. All 30 passed the median, delivery and accounting checks after it. At a 40 Mbps input the three handset medians fell from 373 / 393 / 403 to 251 / 262.5 / 265 ms while the final five seconds delivered 31.82–31.88 Mbps. At 5 Mbps they fell from 492.5 / 512.5 / 527 to 362.5 / 380.5 / 393 ms at 3.98 Mbps. The latter p95 values still span 1,251–1,316 ms. [All offsets and tails](queue-sensitivity.md).
- **Native cellular replay.** The clean local RC22 cellular run missed three checks compared with seven on stock. Application p95 fell from 414 to 348 ms on download and 633 to 570 ms on upload. Upload median barely changed (369.08 to 369.72 ms). UDP upload median was still 406.38 ms and two pinned paths missed. Verified download fell from 18.19 to 15.25 Mbps. Upload rose from 28.89 to 29.96 Mbps. On Actions, application upload median fell from 409.91 ms on the quiet-reader build to 326.98 ms, with five remaining misses. There is substantial run-to-run variation.
- **Home.** One encrypted trial cleared the latency option with 229.09 / 214.60 Mbps. It reached sustained 200 Mbps at 5.5 seconds in each direction. Across four ordinary trials strict passed 0/4 and the latency option passed 1/4. The RC22 home replay passed its separate diagnostic screen on Actions at 118.25 / 133.00 Mbps. Locally it missed on a05 during download at 85.17 / 126.52 Mbps overall. That local download was down from 124.11 Mbps on stock. Preserve both outcomes.
- **Mobile.** All six final mobile diagnostics missed. Two of six had passed at bea35ac8. Investigate both short-burst stalls and lost coverage. The 5/5 Mbps drain run did not finish. [CI trial register and reasons](queue-ci.md).

## Reproduction

The starting point was bf7fe1f6b94d982722f696786e6f1ad10bedfe33, whose active transport is 97f8c976. The [previous study](reader-rebuild.md) records the historical RC16, RC22 and RC7 sources, capture extraction and retained design. These experiments use the Go module used by the native worker. No change to account selection, mail format, verification, key handling, user profiles, service credentials or storage ownership.

Each observed-service run used the existing provider and candidate worker under Go 1.27.1, Linux amd64, GOWORK off, GOMAXPROCS 2. Run one network workload at a time. The captures supply two-second, per-role CONTROL FETCH and APPEND envelopes on the negotiated eight accounts, with a fixed mapping through all phases. The client pipe is an assumed 40/40 Mbps on cellular or 500/500 on home. RTT and throughput in these tables are simulation results. They cannot establish an ISP fault, provider capacity or a phone pass.

The exploratory workers were built with Go overlays and -trimpath. They use the internal RC7 label. Each used run_home.run in diagnostic mode, 15 seconds, plus, rc3-home, with trace_home, churn, packets, field_mix and field_tail enabled, account_ceiling 8 and tail_source as indicated. The workload includes 32 concurrent openings and UDP trains of 1,350 and 720 packets. The comparison uses the independently verified application rate, including drain, plus application, UDP, adaptive and individual pinned RTT. A median over 400 ms, missing path or lost attempt still vetoes usability. No threshold was lowered. A missing runtime trace separately invalidates the paired evidence.

## What was varied

- **stock** is the unchanged start. **idle** changes only the DATA repair wait after a verified empty selection. A notification still wakes the reader immediately. An empty quiet reader checks at 100 ms. A productive reader or new segment uses the original 25 to 100 ms adaptive interval. A missed notification after silence can cost up to 75 ms more timer wait. The silent IMAP peer test suppresses both IDLE and command-boundary notifications. It requires the very last APPEND to arrive through a fresh selection.
- **flight** limits a guarded flight to the smaller of its existing horizon and the control minimum plus 160 ms, floored at 300 ms. It can cut below the full DATA cost. It lost sustained throughput on a simulated slow reader and in the native download.
- **burst** restricts guarded publication between 1.9 and 6 MB/s to one full framed record. **pair** allows two. **clock** budgets whole framed records within 32 ms of measured service with the original upper bound and one-record floor. One-record turns cost 2,178 DATA APPENDs versus 838 in the first stock replay.
- **drain** paces at 75% of the estimate during the first measured round after activation, up to 500 ms, while fresh control delay is elevated by over 80 ms. The high upload tail persisted. **feedback** instead tests a gain of 0.8 with continuing dual inflation and post-activation DATA.
- **round** replaces the shared-guard minimum of 500 ms with 300 ms and reduces its allowance above the full DATA baseline from 100 to 50 ms, keeping the one-second maximum. **latch** tries the shorter round at publication for the rest of a guarded burst. **smooth** brings forward 1.20 paced discovery for a two-to-four-container flight when both paths show pressure.
- **early** temporarily limits new publication at 1.5 MB/s or more to one measured round plus 50 ms, with a 300 ms time floor and the initial byte floor. It requires both clocks within 750 ms, control above its minimum by more than the larger of 60 ms and half the minimum, and DATA above its measured baseline by more than 50 ms. The application still owns outstanding debt. **earlyround** adds round and the quiet reader. **earlyslow** adds a 500 ms slow-link budget under fresh pressure to early.
- **bounded** keeps early and only allows the 650 to 500 ms slow-link reduction when an observed minimum DATA time is positive and at most 400 ms. It preserves four full framed records. **paced** adds pair, **scaled** adds clock instead, and **paired** combines paced with round. These workers include the quiet reader and the trace timing correction.
- **checkbase** and **check** are the unchanged and bounded senders on the expanded simulation. **hold**, **mild** and **step** test 1.0, 0.95 and 0.90 pacing gain respectively on slow delivery, a control RTT above 400 ms and a current inflated DATA observation. They keep the existing minimum discovery rate in this experiment.
- **ceiling** and **reserve** use the bounded slow-link reduction when a new session already has an elevated control minimum. They require a current control RTT over 400 and 320 ms respectively as an alternative to the relative threshold. The DATA and freshness conditions still apply. **window** used a 300 ms trigger and a horizon of the larger of 425 ms and minimum DATA plus 75 ms. It failed the 500,000-byte budget test at 425,000 bytes. It also lowered delivery at 7 Mbps. Discarded.
- **integrate** and **final** use the combined development source, with the paired changes and reserve. The first is a deterministic sender test. The second runs the clean CLI on new native connections.


## Why the clocks matter

A nominal 40 Mbps pipe serializes 5 MB/s before overhead. The 7-bit MIME codec expands a nonzero 32 KiB block to 40,960 ASCII85 characters plus 172 line-ending bytes. Its payload-only ceiling is 40 × 32,768 / 41,132 = 31.87 Mbps before headers, TLS, tags and other traffic. A queued 256 KiB takes approximately 66 ms of service there. The first stock run exposed a 500 ms horizon at 4.779 MB/s and about 2.39 MB actually outstanding. A 350 ms budget at the same measured rate permits about 1.67 MB. The difference is about 143 ms of raw serialization before encoding. In-flight data also includes provider service and waiting for receipts. That calculation bounds a possible mechanism and cannot predict an exact RTT gain.

The deterministic Go experiment exercises the actual sender, pacer, credit checks and receipt callbacks. It queues the encoded body, advances on the 5 ms dispatch tick, batches returns every 50 ms with cycling 0, 15, 30 and 45 ms DATA delay, and launches control every 100 ms. Every 37th launch starting with the 16th incurs an independent 360 ms tail. Each of three launch offsets gets 150 observations, 15 s of load and 5 s to drain. The model omits MIME headers, unrelated traffic, receiver contention and the physical access route. Its last-five-second rate cannot substitute for application delivery in the native suite.

## Deadlines and evidence

The early trial returned complete transfer statistics but no server trace. Its client trace spans 119.962 s. The old context expired at 120 s. Startup took 3.344 s, observed idle at least 38 s, data 64.512 s and post-load probes 10.066 s, before opening, fresh HTTPS and settling costs. The worker allowed 2.25 s for the last probes to settle before taking the snapshot. Expiry can terminate a live session at this point, clearing its files. The surviving client file cannot prove the server shutdown order. Treat this trial as incomplete for controller attribution.

Checkpoint 4627e976 adds the explicitly requested observation interval to the outer Go and Python time budgets. The regular home workload has no extra interval. It keeps deadlines on requests, probe replies, fresh HTTPS, startup, load duration and ramp. An expired context, empty side or failed trace copy prevents observed replay success. A rotated file can still supply evidence. The CLI independently requires running samples. Production trace retention and deletion did not change.

## Selection before the clean runs

The baseline cellular upload showed a 369.08 ms application median and 435.52 ms UDP median. This is why the analysis treats each clock separately. Burst alone increased verified throughput but also more than doubled DATA APPENDs. Flight alone reduced the slow-reader simulation to 18.45 Mbps at the worst offset, against 31.88 Mbps. Drain alone increased the application upload p95 to 753.78 ms. Applying the temporary short round alone also allowed the loaded transfer to spend longer draining.

The two paired trials reduced the number of failed checks from seven to one and two. Upload application p95 fell from 632.75 to 489.58 and 535.28 ms. Their UDP upload medians were 371.57 and 372.55 ms against 435.52 ms. Each of the 720 scheduled upload packets received its reply on these runs. Download rates were 16.56 and 17.26 Mbps against 18.19, while upload was 27.95 and 29.75 against 28.89. This is a latency preference with costs. It takes more mailbox writes and did not eliminate slow single accounts. Differences in response timing, grant order and read-ahead volume make these small samples unsuitable for a precise gain estimate.

On the first home replay, quiet DATA auditing reduced SELECTs by 59.3% and IDLE entries by 55.6%. Total FETCH changed by less than 1%. Download and upload both fell approximately 4% in that comparison and the worst pinned median still missed. This change addresses redundant selection work. The CONTROL polling schedule stayed unchanged.

## Timing sensitivity

A pinned probe uses the same physical account for each mail direction. The fixture has no independent historical time for visibility. For each two-second bin with both observations, subtract the modeled side latency and 6 ms tag from each observed APPEND, clamp each at 1 ms and add the two results. On home the subtractions total 12 ms for the phone and 8 ms for the server. On cellular the phone subtraction is 37 ms. The [Go study](studies/reader/service_visibility_test.go) calls the real fixture code and checks conservation of service plus tag on every included operation.

On the first slot in RC16 A download, the ordinary pre-visibility service alone was 298 / 421 / 1,230 / 1,230 ms across ten matched bins. RC16 B produced 278 / 417 / 701 / 701 ms across ten bins. This helps explain why that slot remained slow after the controller changes. The test deliberately samples both directions in the same bin. Probes can cross bins or be skipped, and each bin may contain an old sample. Those sums are neither measured RTT nor a universal lower bound. Keeping the same writer occupancy while making the message visible midway tests the effect of the unobserved timing. The original replay remains the required one.

The corresponding first calculation on RC22 home slot five during download is 146 / 275 / 566 / 566 ms across eleven bins. Under RC22 cellular upload, slots two and six give 140 / 178 / 254 / 254 ms and 111 / 186 / 433 / 433 ms across nine bins each. The sender, other side of the queue, FETCH, mailbox polling and carrier path can still contribute delay. The [follow-up register](queue-followup.md) includes all 128 account and phase combinations, plus full native measurements.

## Reproduction on a clean revision

Use a fresh output directory outside the checkout. The Go study is an evidence overlay. Set study to its absolute path from the evidence commit if running from the earlier transport commit. The provider does not link it into builds.

~~~sh
export GOWORK=off GOMAXPROCS=2
tmp=$(mktemp -d)
study="$PWD/docs/stage2/studies/reader/service_visibility_test.go"
(cd src/mailstream && go test -count=1 -mod=readonly -p 1 ./...)
(cd src/mailstream && go test -count=1 -mod=readonly -v -run 'TestDeliveryWithDelayedControl' .)
(cd src/mailstream && go test -race -count=3 -shuffle=on -mod=readonly -run 'Test.*(DeliveryWithDelayedControl|SlowPublication|PublicationGuard|Radio|ControlHold|Pacing|QueueGuard|Guard|DataIdleSelection|IncomingGenerationCarries)' .)
(cd src/qualification && go test -count=1 -mod=readonly ./... && go vet ./... && python3 -m unittest discover)
printf '{"Replace":{"%s/src/qualification/provider/service_visibility_test.go":"%s"}}\n' "$PWD" "$study" > "$tmp/visibility.json"
(cd src/qualification && go test -mod=readonly -count=1 -overlay "$tmp/visibility.json" -run '^TestObservedWriterSensitivity$' -v ./provider)
python3 scripts/stage2/qualify.py
~~~

For each capture name run the normal command first. Exit 1 may indicate a real veto. Inspect the JSON, the number of admitted probes and both runtime traces before assigning a cause. Repeat with --early-visible in a separate directory for the visibility comparison.

~~~sh
capture=rc22-cell
python3 src/qualification/replay_home.py "$tmp/$capture" --revision itom-2-0-rc7 --field-mix direct --field-tail --tail-source "$capture"
python3 src/qualification/replay_home.py "$tmp/split-$capture" --revision itom-2-0-rc7 --field-mix direct --field-tail --tail-source "$capture" --early-visible
python3 src/qualification/mobile_screen.py "$tmp/fast" --revision itom-2-0-rc7 --rates 170-88 --workload timed --exit
python3 src/qualification/mobile_screen.py "$tmp/moderate" --revision itom-2-0-rc7 --rates 20-10 --workload timed
~~~

## Verification

- On clean 323014ae, the full local mailstream package finished in 384.009 seconds. Go reported 386 passed test and subtest events and six opt-in RC35 variants skipped. No failure. Targeted integration, vet, shuffled race repeats and qualification worker checks passed during development. Python qualification ran 24 tests. The [transport regression](https://github.com/Septonious/itom/actions/runs/49334266000/job/151811602738) also passed. The [shared offline workflow](https://github.com/Septonious/itom/actions/runs/49334265991) passed all 19 checks.
- [Field sensitivity](https://github.com/Septonious/itom/actions/runs/49334266114) and [native home and mobile](https://github.com/Septonious/itom/actions/runs/49334266000) failed overall. Among the four observed pairs, RC16 A and B failed on the first pinned slot. RC22 home passed on that runner and RC22 cellular failed. The [run details](queue-ci.md) retain earlier results for comparison.
- Standalone engine and production mailstream are different test subjects. No engine file changed since bf7fe1f6. All 11 fresh CSV files below matched the linked historical files byte for byte by SHA-256. These independent misses remain open and do not measure changes to the native sender.

| Standalone workload | Fresh result | Identical historical measurements |
|---|---|---|
| Fixed application offers | 6/84 cases missed, 40,369 late of 3,717,696 attempts, zero lost | [Both directions](results/e16735dd3fb9-fixed.csv) |
| Cellular streams | 200 + 144 rows, measurement only | [Screen](results/b645231302b9-screen.csv) · [Validation](results/b645231302b9-validation.csv) |
| Cellular grants | 111/320 directions missed | [Per direction](results/28b15a790aa2-measured-cell.csv) · [Pooled](results/28b15a790aa2-measured-pooled.csv) · [Bands](results/f2554192c1be-screen.csv) |
| Cellular grants validation | 335/640 directions missed | [Per direction](results/28b15a790aa2-validation-cell.csv) · [Pooled](results/28b15a790aa2-validation-pooled.csv) · [Bands](results/f2554192c1be-validation.csv) |
| Bursts | 104/336 phases with late observations | [Phases](results/3b1bed5f8aff-phases.csv) · [Series](results/3b1bed5f8aff-series.csv) |

## Local binaries

These are identities for the exploratory runs. The clean binaries include different build metadata. Paired+2 repeats the paired executable. Scaled ran in the deterministic study only. No package is promoted.

| Trial | SHA-256 |
|---|---|
| fixture | 8c3cde4768fcf9eddd696d50757fa4f212445eb190a9a30480d5afad24ec8e50 |
| stock | 5e6c5a8ee232770334136f8256694b091c64f0519acbcf40e0a95260d2b8408f |
| flight | b00e6667dadcbd66fed594ebed9e2bc585a7c24e105dfc1d83348ab5709caab3 |
| burst | 995c7d39c66259c0828ad5c0595ac365ba3d9ed4c6f8bc91f86526ef0befe7c4 |
| drain | bfa16c231cea8ae10ffda550bc03ef2b2eda4dd42dd948f064209dbcb24787d3 |
| idle | 134660d6ae7d31bb5cbcf10c579711443026dc9ae5ffd5407945612661dcd4e2 |
| early | f8c39bc69ff8fe2fecfdaa9ca4406f18945e56d4152c67606756cbb0b5783782 |
| pair | 1b6abb910aa9f1f390ff3e883081020236445d7881c5fd49a826d1db523eef46 |
| earlyround | f35383ba3a1efe550e84ec9519ecf82b369a08641cd6b3d51c3c36a354df276a |
| bounded | 09c2d9202f812934123c2c659509cb6d1e5b632ad54d21aed42b93a6cfbb1ded |
| paced | dd3ad743df48aacd01265659c0eab8191b11cae9bff24c77126200e315c2e251 |
| scaled | e7160a2b3bac18fc296b41325df6e460310a0f8f3e88a2c8b4e5ccdb49455636 |
| paired | 675616a877d725ccbe726b366f4b34183ae9636465221b706a4b7c02ae46c686 |
| before-worker | 8efb8ecac6ccde5618c64df57cc210b9a5a9d0883820dd9ecc51e702383cc9eb |
| provider-current | 2cc8f94850154c145cbfbf5cfd61726c1d2c4689cae13ec49e9453159f83c084 |
| current | eb32fefef00c8ebffa8b289ee446f3902dc57e6fc01126c518fcf09f519ca9f0 |

## Earlier visibility on RC16 A

In the second replay, each CONTROL writer kept its total service and tag budget. The first slot's download went from 418.60 / 636.25 / 1,296.28 / 1,296.28 ms (9 replies) to 217.00 / 440.57 / 683.47 / 683.47 ms (6 replies). Upload and recovery medians came below 400 ms. The download still missed. Idle application median fell from 126.37 to 74.89 ms. Visibility timing is material. Sparse per-account probes, different launch times and other sources of delay remain relevant. The change to the fixture is a sensitivity test only.

On RC22 cellular the UDP upload median fell from 406.38 to 348.55 ms at the earlier visibility setting. The application upload median fell from 369.72 to 294.83 ms. A pinned upload still missed, and UDP download p95 worsened from 888.12 to 1,019.05 ms. Both runs completed the same number of UDP replies. [All paired measurements](queue-followup.md#earlier-visibility).
