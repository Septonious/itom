# RC35 recovery investigation — 2026-12-09

Status: **development only; not qualified, no RC35 artifact promotion.** The branch retains RC34's wire and version defaults. The opt-in controller and bulk-geometry variants are ablations, not release decisions.

## Acceptance

The development screen requires median application RTT below 150 ms in idle, loaded and recovery phases, and receiver-verified useful throughput above 100 Mbps in each active direction. The ideal targets are below 100 ms and above 200 Mbps. The established strict home and mobile qualification gates remain unchanged, including their separate RTT-tail, ramp, integrity, negotiated grant and real field requirements. A successful CI job can mean only successful fixture execution; use the manifest's performance verdict and the original gate separately.

## Observations from the supplied RC34 field captures

The first run included an accidental resolver banlist entry. It must not be used as evidence that Podkop itself causes the failure. The later session with working DNS still delivered approximately 53/60.6 Mbps by the user's speedtest. For that final session:
- Independent `mail_adaptive_exit_echo`: 339 successful samples, median 411.2 ms, empirical P95 771.1 ms.
- Same-account exit echo: 641 successful samples, median 427.1 ms, empirical P95 907.2 ms.
- Ingress adaptive echo: 15 successful samples, median 20.2 ms. This hybrid feedback ingress measurement is not a substitute for application RTT through the configured exit.
- Allocated, ready account snapshots: median client IMAP command RTT 7 ms, APPEND completion 220 ms, latest interactive APPEND 180 ms, publication mean 217.4 ms. These are medians of exported snapshots, not unique command samples. The trace cannot separate mailbox visibility from tagged response service directly.

## Stage A: common historical workload

[Historical run](https://github.com/Septonious/itom/actions/runs/48388702570): RC22–34 plus RC34 with production path probes experimentally disabled. The fixture normalizes the independent TLS echo cadence to 250 ms, uses native TUN and authenticated encrypted exit, configures 15 accounts with the production 8-account grant, and measures receiver-verified application bytes. Each source runs 15-second sequential and duplex phases on four fixture profiles. One repeat is screening only.

Selected results, DNS disabled, low propagation and 40 ms pre-visibility APPEND service:

| Source | Sequential DL | Sequential UL | Duplex DL | Duplex UL | Duplex median RTT |
|---|---:|---:|---:|---:|---:|
| RC22 | 205.2 | 222.7 | 193.7 | 115.9 | 155.6 |
| RC25 | 213.1 | 209.8 | 198.7 | 138.7 | 118.5 |
| RC29 | 225.6 | 209.2 | 195.9 | 181.3 | 110.7 |
| RC30 | 196.9 | 206.8 | 210.1 | 188.0 | 126.8 |
| RC33 | 209.2 | 179.0 | 198.1 | 146.2 | 132.7 |
| RC34 | 217.6 | 212.0 | 138.5 | 156.0 | 168.5 |
| RC34 without probes | 205.6 | 213.4 | 166.4 | 141.8 | 174.1 |

Throughput is Mbps, latency ms. Probe removal alone does not resolve the modeled duplex degradation. With 120 ms service added before each APPEND is visible, even the pre-DNS sources fail the latency objective. This is a sensitivity test, not a reconstruction of actual provider visibility.

[Native hybrid fixture](https://github.com/Septonious/itom/actions/runs/48389472288): local-only generated DNS authority and resolver endpoints, healthy 6 ms and slow 157 ms propagation, intentional load-time outage and parallel feedback. The production resolver/account configuration is not changed.

## Stages B/C/D: primary transport experiments

- [Independent receipt dispatch and exact unpublished batching](https://github.com/Septonious/itom/commit/32f48d9190d43a797632a83f04949fa963933c9e).
- [Committed-grant and spare-writer probe admission](https://github.com/Septonious/itom/commit/90903b5884f61cd761bf41653e3b365e4902d005).
- [Loaded interactive publication ranking](https://github.com/Septonious/itom/commit/5fca7e6fe8da8dc119ce149e2b07aa5e6b098e31).

[BC regression and fixture run](https://github.com/Septonious/itom/actions/runs/48390670737): all five Go module race/vet jobs, gate tests and comparison jobs completed. Performance is mixed; some duplex cases miss the development screen.

## Stage E: controller isolation

[Receipt-clocked controller](https://github.com/Septonious/itom/commit/5d203e9a07d5bc42af50c93bdbfcac86a67aa99d) uses the explicit build tag `itom_rc35_controller`. It keeps distinct receipt return-route timings and demonstrated delivery rate versus pacing budget. It is **rejected for release in this form**.

[DE screen](https://github.com/Septonious/itom/actions/runs/48393370057), selected one-repeat duplex results:

| Fixture | Legacy controller DL/UL Mbps | Legacy median ms | Experimental controller DL/UL Mbps | Experimental median ms |
|---|---:|---:|---:|---:|
| Zero additional service | 193/157 | 88.9 | 204/196 | 44.6 |
| 40 ms publication, DNS off | 196/206 | 122.4 | 92/58 | 101.4 |
| 40 ms publication, healthy DNS | 167/143 | 108.4 | 115/140 | 133.9 |
| 40 ms publication, slow DNS | 167/180 | 116.7 | 148/94 | 111.4 |
| 40 ms publication, DNS outage | 120/110 | 109.7 | 168/46 | 107.3 |
| 40 ms publication + 140 ms tagged response delay, DNS off | 53/47 | 182.3 | 8/4 | 98.9 |

The experimental controller also timed out in the sequential tagged-response case; the legacy controller completed that case at 63.8/62.1 Mbps. This reproduces a similar throughput scale to the field result without claiming the same cause. The new controller's lower RTT with very low delivered rate is not a performance improvement.

The DE regression job reported a repeated hybrid admission test timing failure: a test observed an empty queue before the in-flight feedback writer/budget was ready. The test now drains the actual socket and checks completed scheduling, feedback waiting state and the real data admission budget. This is a synchronization correction, not removal of the admission assertion; repeat verification is required.

## Stage F: publication geometry experiment

[Isolated bulk profile](https://github.com/Septonious/itom/commit/895220220e3890a3bec2a78f6f29963100bcc379): `itom_rc35_bulk512` permits larger DATA-only MIME containers, with 512 KiB plaintext and 64 packets rather than 256 KiB and 16. The segment APPEND count is 64 rather than 128, preserving the nominal maximum plaintext bytes per segment. Control decoder and control writer bounds remain unchanged. The experimental handshake prologue prevents mixing the two profiles. This is fresh matched fixture geometry only; persistent-mailbox migration is not qualified.

Do not change the default geometry, release version, or produce promoted APK/BIN/exit artifacts unless comparative repeats, strict original gates, correctness and migration checks support it.

The isolated execution environment lacks the project's required toolchain/network access; the user's development terminal tunnel is disconnected. GitHub CI supplies the actual Go 1.27.1 executions. No new physical-device field test has been performed.

## Stage G: independent capacity discovery

[Controller changes](https://github.com/Septonious/itom/commit/4bf34e237af25fab8df6d7a68d69b415e9ff2b1a) separate flight exhaustion from pacing deferral; sparse samples no longer reduce demonstrated capacity, missing matched latency evidence permits bounded receipt-funded growth, and congestion cuts reduce the selected budget rather than the already throttled observed delivery rate. [Hybrid test correction](https://github.com/Septonious/itom/commit/eddbeb25f0e317a3137970b8f83bc32770c13025) uses actual encoded feedback size for the completion assertion and retains the conservative charge for admission.

[Stage G CI](https://github.com/Septonious/itom/actions/runs/48399956220): all four focused jobs passed the ten-repeat race tests, three-repeat hybrid/path integration race tests and vet. Comparison job completion is not performance qualification. Standard 256 KiB geometry, one repeat per case:

| Fixture | Seq. DL/UL Mbps | Duplex DL/UL Mbps | Duplex median ms |
|---|---:|---:|---:|
| Ideal | 231/236 | 234/216 | 47.8 |
| 40 ms service, DNS off | 192/228 | 162/115 | 152.4 |
| 40 ms service, healthy DNS | 212/222 | 191/199 | 132.1 |
| 40 ms service, slow DNS | 205/208 | 136/123 | 124.0 |
| 40 ms service, DNS outage | 194/233 | 195/180 | 119.1 |
| 40 ms service + 140 ms tag delay | 9.65/timeout | 12.16/8.65 | 99.6 |

Same-revision legacy-controller ideal duplex was 188/143 Mbps, 93.0 ms; tagged-delay duplex was 51/49 Mbps, 214 ms. The 512 KiB Stage G tagged-delay duplex was 9.94/41.88 Mbps, 103.2 ms, and sequential was 11.2/10.55 Mbps. **Reject for release:** ordinary mail-only duplex narrowly misses RTT, tagged-delay throughput collapses, and a sequential tag-delay workload fails to finish. The ideal case passes the development screen, not the strict gate.

## Stage H: bounded service-occupancy ablation

[Implementation](https://github.com/Septonious/itom/commit/a0cef5ad34d531568b2b267ddbeca15c8b04168b) adds a separate opt-in build tag, `itom_rc35_service_tail`, alongside `itom_rc35_controller`. It samples fresh paired local command/publication service from ready accounts in the stable grant without waiting on account locks. A fast direct command and slow tagged publication disparity is not proof of uncongested network or early visibility; it is only a hypothesis for a bounded experiment. While active, normal pacing can be suspended, but growth requires actual receipts and flight is capped at two bulk publication envelopes per sampled account. Stall and large matched-inflation guards remain. Default controller, geometry, authentication, and release gates are unchanged.

[Stage H CI](https://github.com/Septonious/itom/actions/runs/48401741943) includes both geometries and all six fixture cases, with regression tests. Provider class counters distinguish compact upload/download/control folders for telemetry only and preserve the existing fixture stress policy. All 14 jobs completed, including both repeated regression configurations. One-repeat duplex screen:

| Fixture | 256 KiB DL/UL Mbps | Median ms | 512 KiB DL/UL Mbps | Median ms |
|---|---:|---:|---:|---:|
| Ideal | 212/209 | 75.1 | 180/134 | 78.9 |
| 40 ms service, DNS off | 169/131 | 157.1 | 147/134 | 158.2 |
| Healthy DNS | 217/208 | 118.3 | 210/165 | 147.6 |
| Slow DNS | 154/146 | 157.6 | 140/111 | 152.9 |
| DNS outage | 147/118 | 149.2 | 167/128 | 148.6 |
| 40 ms service + 140 ms tag delay | 68/57 | 124.4 | 89/83 | 191.1 |

The 512 KiB tag-tail sequential phases pass the minimum screen at 130.2/138.7 Mbps and 123.9/126.4 ms. Its duplex 10-second post-ramp minima are 121.6/131.7 Mbps; full-phase throughput and RTT fail. 256 KiB duplex tag-tail completed with 68.1/57.2 Mbps and 124.4 ms. Larger bundles trade performance on ideal and slow-tag paths and remain fixture-only.

Per-class telemetry for 512 KiB tag-tail duplex: 658 DATA-download APPENDs (267,399,289 MIME bytes), 524 DATA-upload APPENDs (248,980,202 bytes), 2,875 control APPENDs (976,295 bytes). Mean tagged service approximately 183/189/181 ms respectively; control visibility approximately 40.5 ms. This confirms service separation in the *fixture*, not the field provider. The control publication volume motivates the next ablation. No promotion.

## Stage I: bulk-only receipt aggregation

[Implementation](https://github.com/Septonious/itom/commit/90a36019d10a99974257dcbb2d921fdadb4ccf07) adds opt-in `itom_rc35_ack_batch` on top of H. Only a new bulk-only mail receipt batch may use a longer timer, bounded at 40 ms and conditioned on fresh local tagged-service disparity. Existing 128-entry limit, immediate interactive deadline preemption, fresh DNS feedback, authentication, and immutable admitted ciphertext remain unchanged. The qualification summary exports selected numerical RC35 diagnostics to identify actual activation.

[Stage I CI](https://github.com/Septonious/itom/actions/runs/48402557263): all ten jobs completed. Tag-tail 512 KiB sequential DL/UL 127.0/185.4 Mbps at 117.5/121.2 ms median. Duplex 101.3/104.9 Mbps at 178.8 ms (P95 329.8 ms), sustained 10-second minima 131.9/161.4 Mbps. Throughput crosses the development minimum but latency fails. Standard geometry tag-tail duplex 59.6/46.4 at 112.8 ms. Standard ideal duplex 185.1/142.7 at 91.0 ms; 512 KiB ideal duplex 179.0/137.6 at 81.8 ms. Do not select a release profile from single-repeat results.

Grant provenance: the production fixture starts with an authenticated eight-account grant, not a constant eight-account load configuration. The existing adaptive policy may borrow eligible exclusive spares, and the new diagnostic sample counts confirm up to 15 ready eligible accounts in certain runs. No new experimental code changes account admission or grants. Comparative claims are for the existing adaptive-grant fixture; fixed-eight throughput remains to be measured independently.

## Stage J: upper envelope sensitivity

[Implementation](https://github.com/Septonious/itom/commit/7df209cdb5a12a2240886e5f666c9c1396cd03c6) adds opt-in `itom_rc35_bulk1024` (1 MiB/128 packets, 32 APPENDs per segment, matched handshake), preserving the nominal plaintext segment ceiling and independent control limits. [CI](https://github.com/Septonious/itom/actions/runs/48402998852): both comparison jobs complete; focused job also completed successfully. Tag-tail sequential 172.5/191.4 Mbps, 116.4/156.5 ms; duplex 106.9/91.8 Mbps, 189.2 ms (P95 515.3 ms). Ideal duplex 217.1/177.1 Mbps, 74.6 ms. Reject 1 MiB as a release candidate: no improvement across the critical combined throughput/latency objectives.

## Stage K: prefer empty independent interactive writers

[Implementation](https://github.com/Septonious/itom/commit/322e7273f7af6749ce9a0bf1195bfa8d0cf17505) adds opt-in `itom_rc35_empty_first` to Stage I. A completely empty tag set with no queued interactive work is tried before a merely free tag, followed by existing bounded fallback. Some providers serialize publication on a socket despite multiple local tag slots; this ablation does not assume pipelined visibility. No extra connections, grant changes, or queue capacity increases. [Stage K CI](https://github.com/Septonious/itom/actions/runs/48403542641): all five jobs completed. Ideal duplex 228.1/221.1 Mbps, 63.1 ms; mail-only 40 ms service 114.0/178.3 Mbps, 124.5 ms; healthy DNS 177.1/139.9 Mbps, 166.9 ms; tag-tail 93.7/84.0 Mbps, 148.3 ms (P95 431.9 ms). Tag-tail sequential 110.1/141.3 Mbps, 106.3/114.6 ms. Duplex tag-tail 10-second post-ramp minima 138.6/135.7 Mbps. Median latency improved on tag-tail relative to I, but full-phase throughput fell. No promotion.

## Stage L: joint DNS and tagged-response stress

[CI](https://github.com/Septonious/itom/actions/runs/48403782611), all three comparisons complete. All use K with 512 KiB geometry and adaptive allocation, initially eight accounts.

| DNS mode | Sequential DL/UL Mbps | Sequential median DL/UL ms | Duplex DL/UL Mbps | Duplex median/P95 ms |
|---|---:|---:|---:|---:|
| Healthy | 170.2/214.2 | 107.9/129.9 | 152.0/110.3 | 139.0/314.5 |
| Slow | 111.9/147.2 | 116.7/113.7 | 117.5/90.4 | 131.7/339.6 |
| Outage | 100.3/122.9 | 109.3/128.7 | 115.0/101.9 | 194.8/358.3 |

Healthy DNS passes the one-repeat minimum development screen; slow and outage fail respectively on upload goodput and latency. These are independent fixture runs, not evidence that a specific DNS resolver caused field failures.

## Stage M: repeatability and grant provenance

[Implementation](https://github.com/Septonious/itom/commit/e4755ba432a40408b2edad503b275abd7ea2a359) uses the existing authenticated `MaximumAllocatedAccounts` profile option to impose an eight-account ceiling while retaining all 15 configured accounts and the production grant handshake. This is a ceiling, not a guarantee of eight usable accounts at every instant. Worker checks negotiated ceiling, summary checks final allocated count. No production allocation changes. Adds first-two-second goodput, first half-second bin crossing 100 Mbps, receiver gaps, send/elapsed durations and final allocation to comparison summaries. [CI](https://github.com/Septonious/itom/actions/runs/48404497809) runs three repeats per combination, 20-second sending phases, both K and I, both ceiling 8 and adaptive, ideal/tag-mail/tag-healthy. All 12 jobs completed. Three-repeat ideal duplex K adaptive: 240/232, 242/228, 235/231 Mbps, median RTT 44/45/68 ms. I adaptive: 237/232, 239/231, 236/228 Mbps at 62/60/60 ms. Tagged healthy, eight-account ceiling: both I and K pass 3/3 minimum screens. Tagged mail-only at ceiling: both fail 3/3 duplex; I 96/90, 88/95, 98/92 Mbps at 195/188/176 ms; K 94/80, 108/94, 102/99 Mbps at 179/205/197 ms. Adaptive borrowing is not consistently beneficial: K tagged healthy only 1/3 passes. No promotion.

## Stage N: startup allowance

[Implementation](https://github.com/Septonious/itom/commit/61918792c5583a6d2aa7edca6e89c3c95a84e95d) adds opt-in `itom_rc35_startup`. Only fresh paired fast-command/slow-tag evidence from ready stable-grant accounts permits a first-flight increase: at most half a bulk envelope per measured account, never above 2 MiB or existing pending bound. No capacity rate is seeded. Stale unconfirmed hints and stalled flights are bounded; first new receipt confirms progress, not the historical rate. Existing guards and physical admission are retained. The rationale is the gap between full-phase and post-ramp verified throughput, not a claim that startup alone explains the whole gap. [CI](https://github.com/Septonious/itom/actions/runs/48404857683) runs focused tests and same 20-second fixture comparisons, one repeat per case. All jobs complete; ideal adaptive duplex 243/233 Mbps at 42.6 ms, fixed 224/199.5 at 80.8 ms. Tagged healthy fixed 131/128 at 131.4 ms, adaptive 129/135 at 123.8 ms. Tagged mail-only adaptive 113/116 at 188 ms, fixed 103/99 at 202 ms. No promotion.


## Stage O: feedback writer ranking and original gate

[Implementation](https://github.com/Septonious/itom/commit/a34d91db6c10a5f33125d21a74db57cc532cf3ea); [comparison](https://github.com/Septonious/itom/actions/runs/48405767147). Rank feedback writer candidates using fresh service and queue occupancy under slow tagged APPEND only; no physical admission changes. Tagged healthy adaptive 170/140 Mbps at 132 ms; fixed 134/128 at 121 ms. Tagged mail-only adaptive 117/122 at 241 ms; fixed 84/87 at 214 ms. Outage remains unqualified. [Full correctness and original home screen](https://github.com/Septonious/itom/actions/runs/48406202365): core/native/multidns/qualification race and vet jobs passed; mailstream failed geometry-dependent collection fixtures and measured slow-path pacing. Both unchanged and candidate original home screens failed, including fixed-eight evidence despite adaptive borrowing, and actual performance failures. No gate thresholds modified.

## Stages P/Q: background receipts and explicit fixed-eight home fixture

[P implementation](https://github.com/Septonious/itom/commit/9aabcfa3decc457b1475752d879c709f3cd55b9f), [CI](https://github.com/Septonious/itom/actions/runs/48406619321): only receipts of already-applied WINDOW, capacity/health and control-read/collected frames may join bounded bulk-only batching during observed slow tagged service; urgent frames retain preemption. Mixed results, including tagged mail-only fixed 79/53 Mbps at 157 ms and adaptive 123/109 at 188 ms. [Q implementation](https://github.com/Septonious/itom/commit/cb7756647d7ed79a75fcc1413320132348ee34e1) uses the existing authenticated ceiling for an explicit home fixture arm; original gate unchanged. [CI](https://github.com/Septonious/itom/actions/runs/48406980812): all four home screens failed; P came closest, failing download ramp 6.0 s, upload ramp 6.5 s, and verified upload 191.96 Mbps. All other checks passed on that screen. This is not qualification.

## Stages R/S: shared writer occupancy and phase-aligned evidence

[R implementation](https://github.com/Septonious/itom/commit/0d335c952a9abc9b62b4075a7f4fc6615ce11e7b) accounts for data-actor CONTROL APPEND occupancy in experimental urgent writer ranking. [R CI](https://github.com/Septonious/itom/actions/runs/48407255706): no clear improvement; fixed tagged mail-only 89/88 Mbps, 202 ms, with 148/216 actor CONTROL starts overlapping an occupied independent tag. [S evidence exporter](https://github.com/Septonious/itom/commit/3b27df4a71b0a420351dd05f87e00b089e47edd6) adds phase boundaries and numeric trace extraction without identity/credentials. Initial S jobs failed due Python local-name shadowing, corrected in U. [Successful trace run](https://github.com/Septonious/itom/actions/runs/48409236024): fixed tagged mail-only I 97/95 Mbps, 205 ms; R 96/94 Mbps, 200 ms. Early mail-only duplex trace shows control receipt means 630–956 ms, window cuts and substantial unspent pending data; direct command observations remain fast. Healthy DNS I 140/133 Mbps, 122 ms. The two-second trace cadence is insufficient to identify every queue event; receipt timing is not direct application RTT or provider visibility.

## Stages T/U: bounded fast-path discovery and geometry corrections

[T implementation](https://github.com/Septonious/itom/commit/2bfef9e525434b288b34b8e6ebfde5a30ef84190), [CI](https://github.com/Septonious/itom/actions/runs/48408247825): focused tests passed. Fixed ideal duplex 237/233 Mbps at 69.1 ms, sequential 251/253 Mbps at 30.6/32.4 ms. Adaptive ideal duplex 190/164 at 89.3 ms. Fixed tagged healthy duplex 141/132 at 114.8 ms; fixed tagged mail-only 112/94 at 228.1 ms. Candidate home screen fails, including 172/176 Mbps verified download/upload. No promotion.

[U production fixes](https://github.com/Septonious/itom/commit/17c12ccb525de8fb5cb91bd2320193b72b929258) retain original small pacing quantum on guarded/slow measured links, original 128-message eligibility ceiling for healthy historical collection, and correct the S harness name collision. [U fixture corrections](https://github.com/Septonious/itom/commit/5061cb2baf6965b65b49947d38ba4407a4a32b7f) preserve active-generation total mutation byte pressure with profile-matched message counts; historical tests retain 128 messages and active reclaim still requires exact matched UID proof. [U CI](https://github.com/Septonious/itom/actions/runs/48409355114): both default and bulk512 previously failing collection/pacing regression sets and vet pass. Full matched-profile regression still required; no release.

## Stages V/W: independent storage-proof publication and full validation

[V implementation](https://github.com/Septonious/itom/commit/f3726ff913f8d82e42f12dbb63e08af256e7f789) tests already-admitted matched recovery CONTROL publication on the existing independent publisher rather than waiting on DATA tags. Retains physical recovery budget, message reservations, collection exclusion, same authenticated session/folder and default fallback. Opt-in only. [V CI](https://github.com/Septonious/itom/actions/runs/48410199354) completed: focused and comparisons executed, both strict home screens failed. No promotion. [W implementation](https://github.com/Septonious/itom/commit/9764adbe152ef65e18ca32fca1eae8ee84db6d3d) reruns full race/vet suites for both default and matched candidate across all five modules. Performance qualification and persistent-mailbox migration remain outstanding. No production default, grant policy, wire version or release artifact promotion.

[W CI](https://github.com/Septonious/itom/actions/runs/48410290740) completed: nine of ten module/profile jobs passed. The candidate mailstream suite failed `TestWriterKeepaliveTimeoutDuringVideoRecovers` (fixture stalled one writer, no client writer reconnect recorded). Default mailstream passed. The fixture globally injected the fault into the first unselected writer that had appended, while it only checked client-side recovery; this makes the failure ambiguous, not evidence that recovery works. Requalification required.

## Stage X: urgent-only receipt publication

[CI](https://github.com/Septonious/itom/actions/runs/48411601710), all eight development comparisons executed and focused tests passed. Strict home screen failed (194.66/176.50 Mbps verified download/upload; 7/8.5 seconds sustained ramp).
 
| Fixture | Initial/adaptive allocation | Eight-account ceiling |
|---|---:|---:|
| Ideal duplex (Mbps DL/UL, ms) | 241/212, 84.4 | 186/165, 88.8 |
| Tag-mail duplex | 120/106, 187.4 | 97/90, 186.0 |
| Tag-healthy duplex | 143/130, 123.5 | 136/99, 152.8 |
| Tag-outage duplex | 116/124, 197.6 | 107/105, 188.9 |

Reject X as the next qualification baseline. Stage P was closest to the original strict home gate (only ramp and upload goodput failed); K retains strong repeatable ideal duplex results. Neither is release-qualified.

## Stage Y: exact recovery fault target

[Commit](https://github.com/Septonious/itom/commit/90557ac707709be3b46759ff1f3e7b1831da33aa) restricts the existing Poll-based idle writer fault to an unselected writer that previously published a compact upload DATA folder. The test now requires replacement of the actual pre-fault client DATA writer and a failed bounded NOOP recorded on that writer, in addition to the existing verified bulk/video integrity, unchanged readers/session and four-line recovery assertions. No production recovery path or timeout is modified. [CI](https://github.com/Septonious/itom/actions/runs/48413054185) repeats the targeted test and idle EOF test twice on default, Stage P, and the W candidate. All three jobs passed, including the formerly failing candidate. Full suite still required.

## Stage Z: receipt-clock discovery on Stage P

[Commit](https://github.com/Septonious/itom/commit/656583d1b445a57082cb5b961a099dbe8243736b) adds opt-in `itom_rc35_discovery_cadence` to Stage P, not X or V. The first three seconds of a new mail epoch may use a 125 ms measurement window, 250 ms growth cadence, and 1.45 gain instead of 250/500 ms and 1.30. Requires fresh paired healthy receipt evidence, actual demand, at least four ready stable-grant accounts with fresh fast command/publication service, no guard and no congestion cut in the epoch. Retains the compression-resistant delivery bound, 2x demonstrated rate ceiling, 32 MB/s global estimator cap, receipt-funded window and existing initial-flight/physical limits. Slow/tag-tail/DNS-return/stale paths do not activate it. [CI](https://github.com/Septonious/itom/actions/runs/48413213678) completed; focused tests passed. Strict home candidate failed only the upload sustained ramp (6 s versus 5 s); paired P baseline failed DL ramp 6.5 s, UL goodput 169.39 Mbps and UL ramp 12.5 s. Z ideal duplex 194/156 Mbps at 83.6 ms versus P 236/227 at 53.8 ms. Z cannot be selected as-is because of the material duplex regression. No new release or migration claim.

## Stages AA–AG: comparison gates, directional discovery, feedback occupancy and CPU evidence

- [AA](https://github.com/Septonious/itom/commit/d01ef9f10229a822447a4176b92c719917524091): explicit per-run development verdict and optional minimum-enforcing harness; matched-provenance comparison rejects incomplete or duplicated repeats, absolute misses, ideal fixture target failures and material median throughput/RTT/P95 regressions. Additional experimental no-regression tolerances: throughput >=90% of paired baseline median, median RTT <= baseline + max(10 ms,15%), P95 <= baseline + max(25 ms,25%). These are provisional additional screens, not release thresholds. [Python tests](https://github.com/Septonious/itom/actions/runs/48413830131) passed, including unchanged home-gate assertions.
- [AB](https://github.com/Septonious/itom/commit/d8aa2a2b7ce27412bbabfd453e44113a453eece4): gate Z cadence on absence of recent reverse DATA, latch once per epoch. [Three-repeat CI](https://github.com/Septonious/itom/actions/runs/48414194029): focused passed; matched verdict failed. P ideal fixed-eight duplex 191/169, 196/160, 188/159 Mbps at 83/86/83 ms; AB 202/159, 190/167, 196/158 at 80/81/93 ms. No consistent ideal screen pass. P tagged healthy 3/3 duplex minimum, AB 2/3; mail-only and outage still fail. AB strict home UL 183.91 Mbps, ramp 8 s. P baseline UL 191.98 Mbps, ramp 9.5 s, DL ramp 6.5 s. The detector also blocked all sequential final-client discovery observations in the ideal repeats. No promotion.
- [AC](https://github.com/Septonious/itom/commit/74ecb3b23d28c67f47039b5867a36daef210b0d9): [full correctness](https://github.com/Septonious/itom/actions/runs/48414461313) P and AB, eight module/profile jobs passed; two mailstream jobs running at this checkpoint.
- [AD](https://github.com/Septonious/itom/commit/c54d0d60e23708a905cce92b6c2410fcfbed82c8): piggyback only already-held compatible feedback on an existing urgent control publication under fresh slow tagged/fast command evidence, unchanged packet/byte bounds and 8 KiB incremental serialization cap. [CI](https://github.com/Septonious/itom/actions/runs/48414988921): focused passed. Fixed-eight duplex P versus AD: ideal 222/216 at 76 vs 239/233 at 53 ms (zero joins); tag-mail 117/96 at 196 vs 111/101 at 164 ms (97 joined records); tag-healthy 133/67 at 152 vs 142/131 at 121 ms (29 records); tag-outage 100/87 at 173 vs 117/89 at 183 ms (123 records). Counts are joins attempted, not confirmation of individual delivery. Home screen failed. Retain the slow-service hypothesis, not a release.
- [AE](https://github.com/Septonious/itom/commit/faea2b0a51887d41c32505d1dae228478138e5c8): distinguish newly applied reverse bulk within the current epoch from recently completed download or duplicate packet. [CI](https://github.com/Septonious/itom/actions/runs/48415230090) focused passed; strict home still fails (192.13/137.80 Mbps verified DL/UL, DL ramp 6.5 s, no sustained UL ramp). Repeated ideal/tag-healthy comparison pending. No claim that direction-awareness fixes home ramp.
- [AF](https://github.com/Septonious/itom/commit/1fce1fcfadeb63d1e8357ea505b93aeeee6e52d7): [diagnostic CPU and phase evidence](https://github.com/Septonious/itom/actions/runs/48415915930) for P and AE, fixed-eight ideal and tagged mail-only. Profiles are whole-process (startup/idle/load/recovery), not phase-local CPU measurements. Both generated fixture processes profiled; runner cgroup quota/throttling captured. No runner resource increases or changed gate.
- [AG](https://github.com/Septonious/itom/commit/22b90c3b9b9e47ab3527b7d9172b91c31965db66): [CI](https://github.com/Septonious/itom/actions/runs/48416271721) tests widening AD to a nonblocking prefix of the already-admitted feedback queue. Older held carry and compatibility boundaries preserve order; total additional plaintext <=8 KiB, at most 16 control packets and existing full control byte limit. No additional connection, queue capacity, timer, or physical budget. Pending.

**Checkpoint decision:** Stage P remains the reference for strict home tests. AD is the most promising current slow-tag ablation, not yet qualified. All current transport variants remain opt-in. The original home/mobile gates and field requirements remain unchanged. No APK/BIN/exit promotion, no persistent mailbox migration qualification. Do not equate any single successful ideal result with repeatable performance or field readiness.


## Stage AH — corrected profile provenance and actual home phase evidence
- Full Stage AC race/vet matrix: **10/10 passed**, including both mailstream profiles (run 48414461313). This establishes correctness for those profiles at that revision, not throughput, current AG correctness, migration, or release eligibility.
- AF CPU/trace diagnostics (48415915930): fixed-eight ideal duplex P 234/225 Mbps @82.1 ms, AE 238/227 @72.7 ms. No cgroup throttling reported, four available CPUs, whole-run worker CPU about 92–93% of one CPU and provider 32%. These averages do not rule out loaded-phase contention. Tagged-mail duplex P 88/93 @183 ms; AE 101/90 @155 ms. The tagged trace shows first-round guard cuts and windows below 2 MB, despite later observed rate above 22 MB/s.
- AG (48416271721): ready-prefix versus held-prefix AD, respectively healthy DNS 146/132 @113 vs 136/121 @158 ms; outage 122/110 @159 vs 121/110 @171 ms; mail-only 117/104 @198 vs 117/92 @171 ms. Single samples, not repeatable evidence; ready-prefix mail-only sequential upload also missed the latency screen. Do not select AG as the universal profile.
- Provenance correction: inspection of generated workflow shell commands revealed AB, AE, AD and AG **candidate home-screen** runs used the cadence tag rather than their intended full controller tags. Earlier descriptions of these home-screen numbers as AB/AE/AD/AG outcomes are superseded; those rows cannot establish the named candidate's home behavior. Their rc35_compare.py comparisons have the intended controller selections; Z's cadence-only home run and Stage AC correctness matrix are correctly tagged. Corrected the workflow commands and started fresh runs. AH commit a4ff493968d1a8f236b5db8e5151ea78cf23efb0 adds optional home phase/CPU evidence, exact GOFLAGS in home manifests, and repeated diagnostic screens preserving gate checks and nonzero failure exit. AH run 48417126713; corrected AE 48417126541. No gate was relaxed.
- Next evidence decision: inspect actual home receiver buckets, flight/window/rate, per-phase direction, guard, and CPU before altering startup or queue policy again. Keep Stage P as the working reference and experimental slow-provider candidates separate. No release promotion, no assumption that an incomplete or successful CI job is a performance pass.
