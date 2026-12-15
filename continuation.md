# ITOM 2.0 continuation

**Stage I accepted · Stage II open · Stage III deferred**

Continue in [work-2.0-stage2-development](https://github.com/Septonious/itom/tree/work-2.0-stage2-development).
Read [working rules](AGENTS.md), the [workflow](docs/stage2/workflow.md), the
[results register](docs/stage2/results/README.md) and the [architecture plan](docs/ITOM-2.0-PLAN.md).
The integration baseline remains `2.0-rework`.

## Stage II · RC19 field test only · 15 December 2026

[RC19 and measured results](docs/stage2/rc19.md) use the RC17 writer selection with the subsequent batch and probe fixes. The requested one-time build passed the Android 15 launch check. Full p95 worsened against at least one control in 23 of 40 series at 15 s and 28 of 40 at 60 s. Reject promotion. The temporary workflow is retired. Keep ordinary packaging suspended and retain both controls and the existing thresholds.

## Stage II · Reliability checkpoint · 15 December 2026

[02d1b34c and matched results](docs/stage2/reliability-and-exit.md) cover fixed-account dispatch, probe coverage and paired replay. Keep the existing adaptive writer policy. The two ranking experiments were rejected. Both final GitHub Full workers passed individual thresholds, but the short comparison regressed in p95 and RC18 invalidated the long comparison. A separate, valid reverse-order run failed two light-traffic p95 checks. Four field-derived replays missed every median and p95 target. Keep packaging suspended. Correlate ordinary application delivery times with the first-row waits and service gaps before another writer experiment.

## Stage II · RC18 rejected and packaging suspended · 15 December 2026

[RC18 failed the Full exit comparison](docs/stage2/rc18.md). Keep d70f19e0 as rejected reference evidence only. The previous field build was be9ee8cf. Stage II packaging is suspended. The older field installation notes below describe their own revisions.

Use the [qualification workflow](docs/stage2/workflow.md) and [workflow archive](docs/stage2/workflow-archive.md). Full must sustain at least 100 Mbps in each direction and deliver median RTT at most 150 ms with p95 below 200 ms at idle and under each direction of load. Reject any matched Full application or adaptive p95 regression. Keep the 400 ms veto, eight-account ceiling, 500 ms polling, TCP exit and Direct controls. Run a planning, development, independent testing and critical review cycle before considering another build. Test failures return to development and review findings return to planning. Preserve the recorded timing gaps and separate fallback service from actual observations in future experiments.

## Stage II · RC17 adaptive DATA and exit measurements · 15 December 2026

Use the [RC17 field pair and measurements](docs/stage2/rc17.md) from be9ee8cf. Upgrade the phone and primary together and start a fresh session. The authenticated DATA limits changed. Keep the existing TCP exit, 500 ms polling, eight-account ceiling and original gates. The [paired workflow](https://github.com/Septonious/itom/actions/runs/49431001582) uses built-in timings. The offline importer at 36f2e6fc adds per-probe relay subtraction and nearby command waits. Verify Direct and Full with fixed test destinations. Upload latency, slow reads and sustained field rates remain open.

## Stage II · RC16 delayed reads and DATA writes · 14 December 2026

Use the [RC16 field pair and evidence](docs/stage2/rc16.md) from 5ecfb79f. The offline importer at 310204f8 adds optional large DATA tag delays. RC15 had repeat bulk slowdowns on one peer and two large RTT excursions on another. Keep the 500 ms polling periods, eight-account testing ceiling and Direct controls. Verify per-connection DATA skips, fallback admissions and sustained rates across reconnects. Neither speed nor latency is accepted.

## Stage II · RC15 two-way reader feedback · 14 December 2026

Use the [matched RC15 pair and test evidence](docs/stage2/rc15.md) from 3279b66f. The earlier build e4d7a4ec missed account coverage. The offline importer at 28eecea2 compares both directions. Adaptive and pinned periods are each 500 ms. Verify reader reports, slow slots, pinned coverage and DATA writer delays on the next Direct run. All six local idle medians met the target. Five downloads and all uploads missed. Field acceptance remains open.

## Stage II · RC14 direct Wi-Fi and DNS · 14 December 2026

Use the [RC14 field pair and comparison](docs/stage2/rc14.md) at a3e059b5. The offline importer at fa8522d2 also reports adaptive 150 ms coverage and per-slot outliers above 500 ms. RC13 showed slow control reads on two accounts and distinct slow DATA writers. The RC14 decision prefers recent verified delivery for fresh client control work. Existing pinned probes, DNS defaults, grant limits and session retirement remain in force.

Measure idle below 150 ms and loaded at most 150 ms in Direct mode alongside the existing qualification checks. Trace-driven upload still missed. Check failed lookups, no-record outcomes and rejected replies separately. Field acceptance remains open.

## Stage II · RC13 session retirement and portrait UI · 14 December 2026

Use the [RC13 matched field pair and test record](docs/stage2/rc13.md) at 1aad3514. The following two commits through b37774aa add tests only.
The owner requires zero verified session mailboxes after disconnect. This supersedes the earlier blanket prohibition on folder deletion for this specific idle path. Preserve the shared CU/CD pair and namespace owner.
Leave the primary running after disconnect. With server diagnostics enabled, confirm all accounts were audited and no session names remain in the session_cleanup log. Do not use full purge as a routine cleanup step.
The RC12 field pair showed a shared endpoint stall on three sockets. The recording cannot establish why the earlier connection was faster.
Standalone passed. Home, mobile, provider cleanup and phone performance acceptance remain open.

## Stage II · RC12 forwarding modes and same-session variation · 14 December 2026

Use the [RC12 field pair and analysis](docs/stage2/rc12.md) at efb9e3db. Use 8ed12521 or later for per-phase sender evidence.
Under manager option 19, choose 0 Direct, 1 Selective or 2 Full. Import is 3, status is 4 and Enter returns. Keep the route fixed across runs.
RC11 reached 81.1/164 and 134/123 Mbps in one Direct session with eight accounts. RC12 bounds rising queues and adjusts the first pacing step. Replays failed to reproduce the full spread.
Standalone qualification passed. Home, mobile and field acceptance remain open. Keep the eight-account cap and the original gates.

## Stage II · RC11 direct DNS and paired Wi-Fi captures · 14 December 2026

Use the [RC11 downloads, installation and measurements](docs/stage2/rc11.md) at e06f7810. Offline analysis at 2d0cf37e adds directional bounds for adaptive outliers.
RC10 with Podkop reached 158/155 Mbps, while ordinary Wi-Fi reached 97.4/122. Thirteen of fifteen ordinary adaptive outliers over 400 ms spent more than half of the total time after the primary replied.
Keep the eight-account test limit. Compare matched slots and CONTROL reader stalls. DNS timeouts preceded the download.
Home and mobile acceptance remain open.

## Stage II · RC10 direct DNS and writer selection · 14 December 2026

Use the [RC10 matched downloads, installation and results](docs/stage2/rc10.md) at 685773e9.
Both RC9 peers held eight accounts throughout the 122/193 Mbps Wi-Fi trial.
RC10 updates the backup resolver to 77.88.8.8 and checks DATA capacity when placing a fresh batch.
Home acceptance remains open. Test the same direct route and compare adaptive RTT, queue dwell across all writers and the delayed slots separately.
Both-tag saturation across the entire grant, CONTROL reader stalls and incomplete mobile recovery remain open.

## Stage II · RC9 eight-account field measurement · 14 December 2026

Use the [RC9 pair and test procedure](docs/stage2/rc9.md) from clean 2de02514.
The RC8 direct Wi-Fi test reached 14 active accounts. Retain the spare inventory but keep testing packages at eight per user, including replacement. Standard ITOM pairs use normal profile limits.
Both home gates remain open despite four aggregate rate passes. Mobile coverage regressed. Capture the phone and primary before disconnect, compare peak widths and timing, and isolate the slow reader and flight limits before extending the pacing change.

## Stage II · RC8 instrumented field pair · 14 December 2026

[RC8 downloads, measurements and reproduction](docs/stage2/rc8.md) are ready for a controlled retest.
Use 2edb3922 for the actual APK and binary and 28c2525b or later for paired archive analysis.
Preserve the eight logical paths and distinguish declines, timeouts, missing outcomes and recorder drops.
Neither home policy passed. Stage II remains open.

## Stage II · Delivery under variable delay · 14 December 2026

Continue on the development branch at [4484815c](https://github.com/Septonious/itom/commit/4484815c5f0a20b59cbe9eaa5026e6756376a479) or its evidence commit.
Start with the [decision and qualification](docs/stage2/queue-horizon.md),
[matched mobile repeats](docs/stage2/queue-followup.md#matched-mobile)
and [guard experiments](docs/stage2/queue-study.md). The clean 323014ae sender
improved the constrained synthetic cases but regressed fast mobile delivery.
Keep its evidence separate from the correction. Preserve the 400 ms usability veto,
including lost and missing paths. No new RC or provider qualification.

## Previous Stage II · Paired IMAP transport rebuild · 14 December 2026

Continue on the development branch. Read the [rebuild and experiments](docs/stage2/reader-rebuild.md)
and [per-trial register](docs/stage2/reader-register.md) first.
The active reader was 97f8c976. The preceding comparison used 55ecda15.
The fixture, coverage and CI changes through e16735dd are included. RC7 remains the previous
field build. These development checkpoints share its version string.
All four ordinary home trials exceeded 200 Mbps in both directions. No full home policy passed.
The service replays and independent demand studies still show failures. Keep promotion and field acceptance open.

## Previous Stage II · RC7 controlled IMAP retest · 14 December 2026

Continue from [2fc9068f](https://github.com/Septonious/itom/commit/2fc9068ffbf837d871091ba593abcd3730d416c6) or its evidence commit.
Read the [analysis and field instructions](docs/stage2/rc7.md) and [trial register](docs/stage2/rc7-register.md).
RC6 on direct Wi-Fi showed elevated idle RTT. The reproduced gain depends on faster
ready mailboxes. Staggering probes alone did not remove the idle delay.
Restore the original startup reservation sizes for the next comparison.
Keep the normal and adverse cases separate. The shared suite passed, strict home
passed 2/12 and the latency alternative passed 0/12. The second account under upload,
crossed tail, pinned timeout and mobile misses remain open. No field acceptance yet.

## Stage II · RC6 controlled IMAP field test · 14 December 2026

Use the [RC6 results](docs/stage2/rc6.md), [native register](docs/stage2/rc6-register.md)
and [field guide](docs/stage2/rc6-field.md). The APK and binary are pinned to
[fda57290](https://github.com/Septonious/itom/commit/fda57290cc5cc3b32ac2a79809324272614f5509).
Continue from [7d994c47](https://github.com/Septonious/itom/commit/7d994c47ed525cf15700ceb53dde123d1a33d927)
or the newer documentation commit. The difference is qualification code only.
The shared offline suite passed. Both Android build and launch jobs passed.
The complete home gates remain open. Collect paired field traces before promotion.
Keep the 400 ms veto per phase and per account, including the first 64-byte echo
after TLS setup. Investigate service timing, short-write delay, 5 Mbps drain and
the isolated home tail without relaxing the existing gates. Stage III stays deferred.

## Earlier Stage II decision · RC5 stall reproduced and RC6 held at feb3ff96

Continue from [feb3ff96](https://github.com/Septonious/itom/commit/feb3ff96acf31e5558aefc396453ab889c66414e).
Read the [mechanism and comparison](docs/stage2/rc6-investigation.md),
[phone and server evidence](docs/stage2/rc6-fields.md) and [all trial outcomes](docs/stage2/rc6-results.md).
RC5 on a phone missed in both selective and direct sessions. An occupied CONTROL writer
could strand accepted receipts. Keep the bounded dispatch repair and the negative controls.
The final eight mixed cases returned every expected UDP and opening echo.
Nine of twelve home trials exceeded 200 Mbps in both directions. Neither complete policy
passed any of the twelve. Long-tail service, recovery and 5 Mbps drain still need work.
Independent standalone demand missed 147/420. Keep Stage III deferred and the original
RC5 engineering artifacts distinct from these development builds.

## Stage II · RC5 selective TCP exit and RC4 field replay · 13 December 2026

The [RC5 engineering build](docs/stage2/rc5.md) is pinned to [0f4de5c5](https://github.com/Septonious/itom/commit/0f4de5c59bedcacafe55b4c805c21a45ff14e9bc).
Read the [routing and migration guide](docs/stage2/exit-routing.md) before upgrading either server.
Menu 19 now controls selective routing, all-exit and disabled modes. Both hosts require TCP.
The default preset sends unmatched flows from the primary. A paired cold start initially uses
the exit until GeoData validates. DNS remains a client-side direct policy.

The shared offline suite passed 19/19. All four final fixed-eight home runs exceeded
200 Mbps both ways. Zero passed either complete acceptance policy. Four of 4,039 path
observations exceeded 200 ms during recovery. The delayed mailbox and packet-train
cases remain open. No RC5 handset result or new independent demand result.
Retain timing evidence around the last load bucket, recovery, cleanup and tag occupancy.
Preserve the checks, per-account sample counts and two-account minimum.

## Stage II · RC4 home replay and trace retention · 13 December 2026

Use [b0f82f39](https://github.com/Septonious/itom/commit/b0f82f3935de785d56661790671a66c5b54dc7c4) as the tested diagnostic source.
Read the [RC4 field analysis and run register](docs/stage2/rc4.md) before further work.
The shared suite, Linux smoke and Android 15 emulator passed. One direct trial passed
strict. The other direct and both paired trials failed. Delayed fixed-eight goodput
averaged 180.0/177.6 Mbps with a worse 332.8 ms peak at the start of download.
Keep Stage II open. Preserve the unchanged workload, both policies and per-account
checks. Focus next on stream opening and post-burst pinned latency. Export current
phone and server traces while connected. Stop and replacement clear their history.

## Stage II · RC3 field investigation · 13 December 2026

[RC3 and verification](docs/stage2/rc3.md) record the RC2 5G failure, startup repair, UI9 resources, one-tap invitation risk, 16 development screens and mobile comparisons. Use [1c7a2dd6](https://github.com/Septonious/itom/commit/1c7a2dd6e63edb55661674ee8c00aba6e6065194) for the diagnostic package. The read grouping experiment at 7e88c03b passed one strict home check but underperformed both controls on mobile and was reverted. The selected transport has no full home pass. **Cellular throughput and tail latency remain open.** Keep RC2 for rollback. Never treat a shared check or a single passing trial as field acceptance.

## Stage II · RC2 field package · 13 December 2026

**RC2 is packaged for a controlled field test. Formal qualification remains open.** The selected [source](https://github.com/Septonious/itom/commit/445fe5ccaaf4e0d96d1425fe4ec9c214c38516fd) keeps the UDP-only exit. See the [package and setup](docs/stage2/rc2.md) and [20-trial comparison](docs/stage2/rc2-evidence.md). All four selected trials exceeded 200 Mbps each way and stayed within 200 ms. Each missed a complete policy. Keep the individual account p95 and five-second startup checks. Investigate the quiet intervals following bursts and uploads. The independent replay still misses 147 of 420 cases. Stage III remains deferred.

## Stage II development · UDP-only exit

**Hold RC1.** Review [the native comparison](docs/stage2/native-home-progress.md) and [the paired exit](docs/stage2/quic-exit.md) before further work. The primary-to-exit protocol now requires QUIC over UDP at both ends. Test the direct and paired paths separately. Keep the two throughput and latency policies intact. An integrated CI package is a build check only.

## Historical RC1 field package · 13 December 2026

[Setup and configuration](docs/stage2/rc1.md) · [Audit and limits](docs/stage2/rc1-evidence.md) · [Source](https://github.com/Septonious/itom/commit/80f2ce2279acbdc68e635add85edb61fd20145db) · [Integrated workflow](https://github.com/Septonious/itom/actions/runs/49112939182) · [Shared qualification](https://github.com/Septonious/itom/actions/runs/49112939189)

This pair was withdrawn from field consideration after the performance review. The signed Android arm64-v8a APK and the Linux amd64 executable share revision `80f2ce2279acbdc68e635add85edb61fd20145db`. Server and Android require at least two distinct enabled accounts. Manager and admin issue E2 links with a separate unlock key. At each authenticated startup clients receive the reserved server resolver pair and their own notice. Direct DNS is unchanged.

Shared offline checks passed. Independent acceptance remains blocked on 147 of 420 cases. The native eight-account screen also missed the original speed and RTT gates. Measure delivery, writer queue age, grant repair and application RTT on a physical phone before considering promotion. Retain the verified Stage I baseline, provider and physical retention limits and all historical evidence.

## Field 2 integrated candidate · 13 December 2026

[Install and configure](docs/stage2/field2.md) · [Integration record and exact artifacts](docs/stage2/field2-evidence.md) · [Build and launch](https://github.com/Septonious/itom/actions/runs/49107464321) · [Standalone check](https://github.com/Septonious/itom/actions/runs/49107464346)

Use the matched Field 2 pair at `07e3c38c5df6cd0d9e57faa1ebb2383750918c61` for the application trial. The measurement-only Field 1 pair below remains a separate control. The live client shares UI9 components and runs the existing authenticated mailstream transport with Stage II account planning and verified timing. Neither field binary substitutes for independent qualification of the experimental engine. Standard app DNS races both direct resolvers. IMAP fallback requires an explicit opt-in. The DNS carrier remains disabled.

The packaged Android 15 navigation and native loopback checks passed. The [independent replay](docs/stage2/field2-evidence.md#independent-demand-replay) repeated 147/420 misses. The owner requested a working field integration before the next audit. Preserve live traces privately and compare application behavior with the independent studies before drawing conclusions. Field acceptance, production promotion and the full refinement audit remain open.

## UI9 measurement checkpoint · 13 December 2026

[Field 1 setup](docs/stage2/field-guide.md) · [Exact package and evidence](docs/stage2/field-evidence.md#arm64-field-pair) · [Qualification](docs/stage2/results/9eb1455abe9e.md) · [Actions package](https://github.com/Septonious/itom/actions/runs/49101996270)

Use UI9 from `work-2.0-ui-final` at `94b7edb21521b567ee27578bfd2293591e82299a`. UI8 on the CP14 integration baseline is historical. Continue on this dedicated development branch. Preserve the clean and simulation flavors. The Android ARMv8 and Linux amd64 measurement build is pinned at `9eb1455abe9ec4ca41e5dc9c9455b9b113b787ce`. The [Android 15 emulator](https://github.com/Septonious/itom/actions/runs/49102794648) loaded that exact engine. [Android 11 under ARM translation](https://github.com/Septonious/itom/actions/runs/49102511410) hit SIGILL. Physical phone behavior is unverified. Do not mix builds or replace a deployed server with this one-shot peer.

Owner interruption after reservation, publication and receipt passed nine local checks. The 2 and 5 Mbps reader replay completed 160 endpoint measurements with 47 above 200 ms. The caller cancellation check now survives a successful IDLE join. Shared checks passed. Independent home demand still missed 147 of 420 cases. No timing requirements changed. The field pair tests one dedicated account and fixed payloads only.

Next collect matching phone and Linux reports on authorized Wi-Fi and cellular paths. Keep setup, APPEND and full reply timing separate. Check the effect of missed notifications against local results before changing scheduling. Remaining product work includes multi-account restart and shared credit across independent endpoints, the independent home and cellular gates, application traffic and device lifecycle tests. No automatic maintenance or Stage III promotion.

## Matched ledger recovery · 13 December 2026

[Replayed evidence and open gates](docs/stage2/ledger-replay.md) · [Two independent endpoints](docs/stage2/account-budget.md) · [Clean qualification](docs/stage2/results/629dfc9660ee.md)

Continue on this Stage II branch. The engine tested at 629dfc96 rejects requests over budget and handles exact receipt and tag repeats before copying the snapshot. One decision owner coordinates two child processes in a local fixture. Loss of a command response stays distinct from a verified delivery. A gate failure remains visible in 147 of 420 independent cases. Automatic maintenance stays off.

Next interrupt the decision owner after reservation, publication and receipt, then reconcile from durable state with no hint about the interruption. Keep the original data and control limits. After that, measure a late or missed reader wakeup at 2 and 5 Mbps. Preserve the independent load schedules, 200 ms threshold, ordered delivery and cellular comparisons. No application, field or Stage III promotion.

## Shared account limits · 13 December 2026

[Current measurements and gaps](docs/stage2/progress.md) · [Shared ledger, both endpoint lifecycles and repeat failure](docs/stage2/consumer.md#one-decision-owner-and-one-account-ledger) · [Full engine report](docs/stage2/results/df04d0464f66.md)

One local scheduler now exercises both endpoint leases and one ledger through two lost confirmations. The independent-process study separately demonstrates reverse progress during a pause. The two tests cover different boundaries. Next enforce the same aggregate limits across separate endpoint owners, keep missing confirmations charged and split reader waiting from service. Reproduce all seven reader checks, include negative controls and retain the fixed independent loads. Automatic maintenance stays disabled. Promotion, provider testing and product integration remain closed.

## Reverse progress through an interruption · 13 December 2026

[Current scope and measurements](docs/stage2/progress.md) · [Clean reader results](docs/stage2/consumer.md#reverse-progress-while-the-upload-reader-is-down) · [Full qualification](docs/stage2/results/df04d0464f66.md)

The loopback test now holds one upload response through the upload reader's exit and requires a complete reverse transfer before restart. Keep both folders, independent logs, missing-tag debt and exact application checks. Next account for both directions under one scheduler and one profile budget, then recheck under repeated faults and turnover. A controlled pause between separate owners cannot establish this integration. Independent demand still fails. Keep automatic maintenance off. The accepted UI, deployed wire format, production integration and provider access remain outside this work.

## Consumer recovery · 13 December 2026

[Reader recovery](docs/stage2/consumer.md#recovery-at-the-credit-boundary) · [Last qualified engine](docs/stage2/results/df04d0464f66.md) · [Remaining gates](docs/stage2/progress.md)

The same reader recovered across four exit points with no duplicated application bytes. Leave the original credit, retention and latency checks intact. The next independent pair should demonstrate reverse progress during a real held command or receiver exit. Independent demand still fails. Keep automatic maintenance off and production and field work separate.

## Independent application credit · 13 December 2026

[Consumer pressure](docs/stage2/consumer.md) · [Timing](docs/stage2/timing.md) · [Qualification](docs/stage2/results/df04d0464f66.md) · [Open gates](docs/stage2/progress.md)

The standalone writer, application windows, disk ledger and independent reader now have a local two-stream pressure test. Keep the five denied grants and exact storage comparison. One direction can still regress during an interruption of the other. Combine independent receiver stalls and restart with dual-direction observations before enabling any automatic maintenance. The shared suite passes but fixed, alternating and exclusive-writer demand still fail. No production or field promotion.

## Equal-work timing and concurrent reader restart · 13 December 2026

[Results and commands](docs/stage2/timing.md) · [Last qualified engine](docs/stage2/results/df04d0464f66.md) · [Current coverage](docs/stage2/progress.md)

The reader can exit during a held command and recover a local test prefix. Overlapping test processes counted every FETCH. The scheduling trial completed all 2,496 restarts per arm and cut late writes from 876,149 to 664,800, but 76/104 cases still missed. Passive timing and an unconditional two-second shift recovered the same 21 cases versus immediate start. Keep these as supplemental experiments. The engine has no automatic maintenance trigger. Shared qualification passed and the independent gate stays closed. Next isolate opposite-direction effects during shared service degradation. Exercise bounded receiver stalls across independent processes with persistent evidence and actual command ownership. Keep the fixed schedules, required work totals, no-shift and blind-shift controls, and both cellular models.

## Planned account retirement · 13 December 2026

[Maintenance comparison and local TLS](docs/stage2/maintenance.md) · [Engine qualification](docs/stage2/results/df04d0464f66.md)

Keep planned maintenance opt-in. A receipt can precede the command tag. Join the actual workers and reverify the replacement before any further voluntary interruption. The local mailbox survived 10 isolated restarts without repetition or loss. In the model a shorter drain did not compensate for a saturated writer pool. Both orderings missed nine of 40 cases at each setup cost. Do not advance the oldest-first rule. Carry the independent failures forward. Next combine concurrent peer discovery, reader restart and durable reconciliation, keeping stalled readers distinct from stalled commands.

## Duplex loopback and waiting limits · 13 December 2026

[Joint duplex checks and queue measurements](docs/stage2/duplex-limits.md) · [Confirmed reference](docs/stage2/results/22ca37524058.md)

Both devices now exercise both directions in the same decision window on separate mailbox owners. A lost tag and a missing counter no longer require separate fixtures for coverage. Use the original timing gates. With no writer paused, 98.46% of all waiting time on late writes involved the hard byte ceiling. The alternative publication clock still missed all 112 common outages. Next measure actual receiver scheduling and planned drain costs. Keep correlated outages, explicit probe and data timing, owner joins, bounded retention and sparse cellular controls.

## Joint decisions and admission delay · 13 December 2026

[Multi-device recovery](docs/stage2/joint-recovery.md) · [Where writes waited](docs/stage2/admission-delay.md) · [Tested engine](docs/stage2/results/5fa0e8a3d13c.md)

Use one scheduler owner for the opt-in demand round. Preserve the queued allocator's unchanged-plan and borrower tests. Under oversubscription, a device can still wait indefinitely. Keep denied offers separate from uncertain grants and verified delivery. The shared suite passes. Independent demand remains red with 137/288 exclusive-writer failures. Tie rotation redistributed late writes without reducing the total. Next isolate overlapping credit, writer and pacing limits at admission and extend concurrent TLS coverage to both directions on each device. Keep the unchanged fixed schedules, shared outage and cellular controls.

## Planned pauses and recovery · 13 December 2026

[Matched interruption studies](docs/stage2/rotation.md) · [Independent process recovery](docs/stage2/process-pair.md) · [Current engine](docs/stage2/results/94c59c0a5d1c.md)

Prefer one-at-a-time testing for deferrable pauses with room for recovery. The one-second trial missed 20/112 primary and 16/72 shifted cases. Keep all original correlated failures. Do not infer that a real network-wide outage can be staggered. The fixture holds readiness only. Before changing defaults, exercise actual drain, authenticated re-verification, and recovery under shared capacity. Independent local processes retained all 128 reservations across writer exit, including when unrelated same-size mail occupied the final position. Keep the signed and field gates closed.

## Loopback feedback · 13 December 2026

[Measured account transitions](docs/stage2/feedback.md) · [Combined qualification](docs/stage2/results/94c59c0a5d1c.md)

The passive observation, decision, grant and physical writer interfaces now run together under real local TLS in a single process. Preserve delayed responses, isolated failure, late audit and explicit idle coverage. Separate endpoint processes and durable restart remain open. No carrier or product changes.

## Exclusive writer pacing · 13 December 2026

[Stage II progress](docs/stage2/progress.md) · [Writer evidence](docs/stage2/refill.md) · [Combined qualification](docs/stage2/results/489a1e7579d3.md)

Retain the guarded cadence in 489a1e75. The 200 ms gate remains open. With these commands, releases and clocks, the optimistic bound already requires misses in 136 of the remaining 137 schedules. Preserve shared outage controls. Next link passive timing and grants under live local TLS, then compare staggered versus shared interruption when independent service is available. Keep mixed traffic, cellular recovery and all rolling receiver windows in scope.

## Full snapshot writes · 13 December 2026

[Three-way cost comparison](docs/stage2/snapshot-cost.md) · [Clean qualification](docs/stage2/results/ee2186f79c54.md)

Keep the canonical single-output encoding. It eliminated the measured regression against both earlier revisions. Only two of six large-inventory means fit the 200 Mbps illustrative budget even on memory-backed storage. Preserve full commit, corruption and reopen checks. No network result changed.

## Delayed starts and validation · 13 December 2026

[Matched evidence](docs/stage2/ordered-evidence.md) · [Combined qualification](docs/stage2/results/c4f147f08a92.md)

Keep delayed startup, failure and drain coverage for both planners. The four-start comparison was promising. The eight-start comparison was mixed. Keep the stable default. Large synchronous commits regressed despite cheaper validation. Compare the complete persistence path against 5a0bbf9c and c4f147f0 before selecting changes. The independent latency gate remains open.

## Matching and voluntary turnover · 13 December 2026

[First assignments](docs/stage2/waiting.md) · [Clean combined qualification](docs/stage2/results/76bb5e0401e4.md)

Keep the existing stable planner by default. The optional queue reduced starts and long waits in a synthetic 92,000-decision comparison, with some loss in served device decisions. Verify startup delays, failures and drains before considering any runtime policy. The queue cannot supply capacity when compatible grants never come free. The independent latency gate is unchanged.

## Joined TLS readers and storage · 13 December 2026

[Measured changes](docs/stage2/retention-cost.md) · [Full report](docs/stage2/results/066e109a2677.md)

The local TLS pair joins all inventories before releasing sockets. Ledger validation is cheaper without weakening receipt and generation checks. The large reference store still exceeds the illustrative average service budget at 200 Mbps duplex. Keep synchronous durable commits, corroborated receipts and verified-before-reuse. Investigate storage contention separately. Independent demand is unchanged and still blocks promotion.

## Sparse local TLS · 13 December 2026

[Paired results and reproduction](docs/stage2/timed-pair.md) · [Full report](docs/stage2/results/89584662491b.md)

Keep rotation for independent sparse streams. Sender wait rose under the timed option despite all 10,240 local writes arriving within 200 ms. Eight experimental contention rules failed to improve the overall result. Check reader shutdown independently of delivery. The old fixture allows one unfinished inventory per path. Preserve the historical logs. Shared checks passed locally and on GitHub, with the same independent misses. No promotion or field verdict.

## Competing users and bounded queue age · 13 December 2026

[Scheduling and handoff](docs/stage2/shared-link.md) · [Combined qualification](docs/stage2/results/ac9ab1a7c9fc.md) · [Capacity check](docs/stage2/studies/shared_bounds.py)

Keep timed admission optional. The two-device cap-16 replay reduced late bulk writes by 43% with no late light writes, but 24 of 216 bulk cases still missed. The receiver and independent controls remain mandatory. The shared suite passed and independent demand failed. Continue with independent TLS workers under mixed demand. Separate real scheduler delay, role occupancy, verified receipt and ordered delivery. Eight cap-16 cases have an unavoidable command deficit even with optimistic service. Keep the original cases visible. Run additional trials on fresh settings. No changes to deployed behavior or integration permissions.

## Contiguous writes and physical writer availability · 13 December 2026

[Stream admission](docs/stage2/streams.md) · [Burst results](docs/stage2/bursts.md) · [Full local qualification](docs/stage2/results/6b0a390d8bfd.md)

Grouping already-ready writes eliminated 9,918 late writes on the two-cycle eight-writer 40 ms fixture. The slower profiles and independent fixed-demand tests still miss. This is optional standalone code. Keep the original controls, ready-time accounting, physical reservations, full loss and bulk results. Before any promotion verify isolation, rebind and fair service with competing authorized devices and a mix of small and bulk streams. UI integration and Stage III remain closed.

## Exact receiver windows · 13 December 2026

[Results and reproduction](docs/stage2/rolling-estimator.md) · [Clean combined run](docs/stage2/results/11f3882ce25f.md)

Shared checks passed locally and on GitHub. The grant study now reuses its device snapshot. Checking every rolling start lowered 752 of 1,136 directional minima without changing the independent failures. Keep the 4 MiB ceiling and record the continuous and clocked lower bounds separately. Continue separating sender wait from service around cellular transitions.

## Account startup · 13 December 2026

[Timing and ownership](docs/stage2/startup.md) · [Local report](docs/stage2/results/7a36aa89e7de.md)

The profile now supports bounded setup across users. Parallel role setup cancels siblings on failure and joins before return. Two accounts with two setup workers each are a candidate to test further. No change to live defaults. The first role CI exposed a test observation race corrected in 27a7a838. Preserve the failed run. Independent demand still blocks promotion.

## Restart boundaries and decision history · 13 December 2026

[Results and reproduction](docs/stage2/history-restart.md) · [Combined run](docs/stage2/results/086266601ba1.md)

Covered six persistence boundaries on both schemas. A device flight can retain its most recent 128 decisions on request. Rebind, detach and disable clear the ring. Mandatory counters stay active. No change to the four independent demand results or five grant comparisons. Standalone promotion remains blocked.

## Cellular pressure and recovery · 13 December 2026

[Cellular grant study](docs/stage2/cell-grants.md) · [Pressure on sparse grants](docs/stage2/account-control.md#pressure-on-sparse-grants) · [Combined result](docs/stage2/results/28b15a790aa2.md)

On the new cellular schedules, better recovery reduced directional misses from 386 to 335 of 640. Absolute peaks remained unchanged. All 148 home allocation trials reproduced the previous tables. Preserve independent failures. Next exercise whole-process ledger boundaries and bound diagnostic cost, then continue investigating delay at load transitions. No product default or integration decision.

## Profile ownership and passive demand · 13 December 2026

[Grants and live handoff](docs/stage2/profiles.md) · [Independent setup and demand comparison](docs/stage2/account-control.md) · [Latest combined report](docs/stage2/results/2b68cb1ddea5.md)

The standalone, optional profile now handles verified writer handoff and bounded expansion. On variable grants the selected change reduced late writes from 106,087 to 49,805 across 5,113,984 attempts. All 24 reserved adaptive cases still missed the maximum. Keep fixed limits and original independent failures visible. Next test pressure and recovery under partial grants. No production integration.

## Reopening and capacity · 13 December 2026

[Local recovery and clock study](docs/stage2/recovery-capacity.md) · [Combined qualification](docs/stage2/results/49e2fbd33800.md)

Reopen inspection preserves unresolved debt. Four of six fixed misses are unavoidable under the exact modeled service, workload and credit. Keep every miss visible. The next separate Stage II task is bounded allocation with independent owner and drain tests. Preserve the fixed controls and shared measurements.

## Writer and reader integration · 13 December 2026

[Tests and limitations](docs/stage2/writer-integration.md) · [Exact results](docs/stage2/results/e57a263067cb.md)

The local duplex fixture uses independently verified reads, physical writer ownership and bounded per-stream admission. Shared checks pass. Fixed offers miss 6/84 cases, additional grid 0/24, alternating schedules 4/24 and simultaneous or isolated writer stress 141/288. Keep rotation opt-in. The next local target is evidence across interruption and reopening. Run `python3 scripts/stage2/qualify.py --with-demand` on clean checkpoints. Preserve the nonzero exit while the independent deadlines are exceeded. No production or field acceptance.

## Independent discovery and writer tests · 13 December 2026

[Results, limitations and commands](docs/stage2/imap-discovery.md) · [Shared qualification](docs/stage2/results/13a02ad9259d.md)

Test-only engine checkpoint `13a02ad9259d` and external studies `83349acc5913`. Shared checks passed. Independent acceptance remains blocked. Pre-dispatch writer choice removed the additional delay from isolated pauses with spare capacity. Shared pauses, exhausted capacity and the earlier 45 ms publication failures remain open. The next local comparison should combine measured writer occupancy with independent discovery, full delivery accounting and small application transactions. No production transport or Stage III work has begun from these tests.

## Interim architecture review · 13 December 2026

[Stage II substages, evidence and next decisions](docs/stage2/interim-review.md) · [Clean repeat](docs/stage2/results/f98c3925adb5.md)

Estimated scope demonstrated is **46/100**. The first six local workstreams account for 43 points. Independent endpoints, dynamic allocation, product integration and owner acceptance remain open. Keep the current engine for offline work. The next priority is to put the fixed-rate and alternating verdicts alongside the shared suite, then exercise wide-window pacing in a two-endpoint mailbox fixture before changing timing constants.

## Previous controller checkpoint

[Fixed-rate study](docs/stage2/home-writes.md) · [Local qualification](docs/stage2/results/ca3312b193e8.md) · [Tested code](https://github.com/Septonious/itom/commit/ca3312b193e821e45d0dc2acdfbf41c288038455)

The shared offline suite passed. **Hold promotion.** The additional fixed-rate test failed 6/84 cases, down from 9/84. The worst write took 244 ms. Cellular records and all 42 previous transition cases matched the previous engine. The strict home median goal remains open. Production and field results are unassessed.

## Previous next steps at 13a02ad9

1. Confirm a clean checkout and match the engine, fork and fixture IDs to the [manifest](docs/stage2/results/13a02ad9259d.json). Compare with `2b62a35a`. Run `python3 docs/stage2/studies/home_writes.py` in addition to the shared suite. The study exits nonzero while any case misses the target.
2. Prioritize latency and stability. Retain throughput unless a large latency improvement justifies a reduction toward 150 Mbps each way. Aim for roughly 100 ms median and p95 ≤150 ms. Preserve useful-byte accounting, the 4 MiB ceiling and fixed application release times. Investigate service delay and sender wait separately at 19–20 ms write periods, including recovery when fixed demand becomes saturated. Keep the responsive controller opt-in. Repeat the [cellular evaluation](docs/stage2/cellular-requalification.md) after controller changes.
3. Run targeted tests during edits and the full `python3 scripts/stage2/qualify.py` on a clean checkpoint. Update the register in a following commit. Keep integration and field acceptance separate from standalone checks.

## Earlier handoffs

Use the [archive](docs/stage2/checkpoints.md) for exact identities. Older branch and workflow instructions describe their original runs.

**Prior handoff: [Stage II intermediary Codex handoff](docs/stage2/codex-handoff.md).** The prior branch `work-2.0-stage2-imap-adapter-audit` contains the cumulative lifecycle, estimator, session data, retention and IMAP adapter audits. Last tested source `38c6d6b449abc215330bbfdfda333df60f5443ba`; exact engine tree `50d1f7b3001b0a2651f2a008d8ff093656f78848`. The handoff documents are later documentation-only changes. See [consolidated evaluation](docs/stage2/codex-change-evaluation.md) and exact-revision CI links. Do not create a replacement packet classifier here.

**Cellular checkpoint.** [The local refinement](docs/stage2/cellular-refinement.md) at `0c25cf86` was replayed on the handoff as `d52b945b`. This preserves the opt-in controller and its original evidence separately from requalification.

**Earlier experiment:** [Simultaneous cellular recovery](docs/stage2/cellular-recovery.md) pins the tested engine at `7c4ca0d6` on `work-2.0-stage2-cellular`. The responsive controller remains an opt-in standalone candidate with service recovery and increased tail delay. It is not a production verdict.

**Earlier evidence:** [Stage II admission and mailbox evidence](docs/stage2/admission.md) pins `f4cf48af` and builds on [baseline reconciliation](docs/stage2/baseline-reconciliation.md), [local mailbox evidence](docs/stage2/local-mailbox-evidence.md) and [evidence integrity](docs/stage2/evidence-integrity.md). The historical inventory below describes the CP14 integration baseline, not the current task engine. Keep histories intact.

## Integration baseline inventory

The integration branch is `2.0-rework`. It now contains two separate, unconnected source modules:

| Location | Role |
|---|---|
| `app/` | Accepted UI8 compact source; offline UI, no transport |
| `engine/` | Restored CP14 standalone Go foundation |
| `engine/carrier/imap/` | Ordinary authenticated mailbox operations and local reference tests |
| `engine/estimate/`, `engine/session/`, `engine/conductor/` | Bounded reference models and evidence comparisons; not a complete runtime |
| `engine/qualification/`, `engine/internal/strictjson/`, `engine/cmd/` | Independent evidence checks and offline audit tools |
| `src/` and existing archives | Existing legacy implementation and reference material; unchanged |
| `docs/stage2/` | CP14 handoff, archive manifest and independent audit |
| `docs/ITOM-2.0-PLAN.md` | Reconciled three-stage architecture |
| `AGENTS.md` | Working rules |

No source from the divergent Flight branch is silently promoted. UI/engine integration is not implemented. Existing rollback source is protected.

## Historical checkpoints

| Reference | Revision |
|---|---|
| Accepted UI8 build | `d8f1077379455fe2b3fa1015a1bb369ad1f571b4` |
| UI8 owner acceptance | [a9fc285](https://github.com/Septonious/itom/commit/a9fc28524ef007dfe54202cb84ab81f75edb507a) |
| Recovered CP14 source | [8733238](https://github.com/Septonious/itom/commit/8733238fd0832e20e5ace8deaf03fb9399268ba6) on `work-2.0-stage2-imap-qualification` |
| Divergent Codex review | [e87a5e7](https://github.com/Septonious/itom/commit/e87a5e7cf980b5db3d932c380eeb246a5fa6fe3d) on `work-2.0-stage2-recheck` |
| Original Claude plan | [source](https://github.com/Septonious/itom/blob/cd7015c7a6d0de13726f09205265b07f6571fed3/docs/ITOM-2.0-PLAN.md) |
| Earlier ChatGPT plan | [source](https://github.com/Septonious/itom/blob/c9892df1078d6161d7450ffcb0363d14713f85cd/docs/ITOM-2.0-PLAN.md) |
| Protected rollback | `cc871c95b4157c7ad113532da1eb2c8fbb792a04` |

Exact CP14 engine tree `fec76237defdc6e3361e94abae8ee6e519ac726e` (66 files), pinned IMAP fork tree `298b5a705cedb62ac6c6636608d72dcaaee6c286` (117 files), accepted UI tree `af79e31a398e2c1677968e24d939e376acbf6d8f`. The source was recovered from archive SHA-256 `119eab89b4f98a650b5e875188b9b4534b70e21990a41c3b7ffa827dc99584be`; all 294 archive entries verified. The historical archive manifest in docs includes evidence files not checked into Git. Full logs and the original ZIP are retained as separate artifacts, not included in this source-only import.

## Earlier qualification and remaining gaps

Read [independent requalification](docs/stage2/independent-requalification.md) and [CP14 handoff](docs/stage2/cp14-handoff.md). CP14 passed 158 original tests, 20 short race repetitions and vet. Recheck passed 123 original tests, full and short race tests and vet. Both are reference/correctness results. CP14 fails six additional audit checks: account totals, two outage-boundary cases, retained timing freshness, redundant snapshot writes and strict paired-comparison accounting. The recheck fixes the first five but lacks CP14's strict paired-comparison component and other later evidence tools.

The earlier reconciliation branch includes the six audit corrections and selectively reconciles the flight controller with CP14's estimator and evidence tooling. Independent review remains open. Next examine abrupt rate drops under independent schedules, retry and recovery across a full process restart, and competing grants. Keep the existing paired tests and the prior paced mode for comparison. Do not infer end-to-end performance from virtual-link or local mailbox measurements. Complete production session, authorization, privacy, resource and lifecycle reviews remain outstanding, as do independent comparative evidence and field acceptance. Do not advance to Stage 3 before Stage 2 field acceptance.

The historical offline toolchain archive SHA-256 is `4ef012186c8d1cd078f60ce37fa16823af4ee20c4faf779d583ee28bc7519fba`. Toolchain binaries stay outside Git.
