# Stage II development and qualification

Use [work-2.0-stage2-development](https://github.com/Septonious/itom/tree/work-2.0-stage2-development) for continuing standalone IMAP work. [Results](results/README.md) lists measured revisions and open gates. [Checkpoints](checkpoints.md) records the histories that led here. Keep `2.0-rework` as the owner-controlled integration baseline. Leave the accepted UI, legacy code and archived branches intact.

## Current exit requirements after RC18 rejection

**RC18 is rejected and packaging is suspended.** See the [measured failures](rc18.md) and [active checks and archived workflows](workflow-archive.md). The default Stage II checks run on relevant pushes and pull requests. To include the extended checks, put `[extended-home]` in the head commit message of a matching source push. Manual dispatch requires a copy on the default branch. The current [main snapshot](https://github.com/Septonious/itom/tree/f4e5c7108b904414e914ccdcd19f42d1d58c2de0/.github/workflows) has no Stage II workflow, so use the push trigger on this development branch.

For future field comparisons, use the same phone, primary, Full exit, network, power mode and test destination across repeated sessions. Compare Direct separately. Report receiver-verified useful bytes divided by elapsed time, every full 10 s window starting at or after 5 s, and the first four consecutive half-second buckets at or above 100 Mbps. Both directions must sustain ≥100 Mbps and reach that ramp by 5 s. Preserve the native 15 s and 60 s workloads, including quiet recovery and both light cycles.

The exit gate requires median ≤150 ms and nearest-rank p95 <200 ms for each application and adaptive series at idle, during download, during upload and in each light and recovery phase. Reject a worse p95 in any matched Full application or adaptive phase against either reference even within those limits. Keep every late reply and record missing outcomes. Preserve the independent 400 ms veto and pinned route checks. Record every failure and avoid pooling runs to compensate for a failed phase. Paired timing replays use a 21 ms added relay round trip for this capture and remain diagnostic. The native application series, encrypted path proof and sustained receiver rates are all required for acceptance.

### Development cycle

1. The planner selects the next change, states the failure it should address and defines what would disprove the proposed improvement.
2. The developer implements the change and regression tests. The tester independently checks the exact revision, reproduces the failure and sends any defects to the developer. Repeat until those tests pass.
3. The critic audits the whole change, including the test assumptions, measurement coverage, failure paths and any regressions. Return findings to the planner and repeat the cycle.
4. Keep packaging suspended while review findings or qualification failures remain. Preserve the failed measurements and the exact revisions used.

The 15 s and 60 s screens test different durations. For stability, repeat each matched comparison on the same runner with `--reverse` (RC18, candidate, RC17) and keep separate verdicts. Require every run to pass independently. Device measurements and controlled field acceptance remain separate.

### Checks on the revised workflow

The local development snapshots below used the rejected RC18 transport as the candidate. Their purpose was to verify that bad or incomplete measurements block qualification. Snapshot IDs are temporary Git tree IDs for the qualification fixture.

- The first Full 15 s run (`4447d4de22cb`) produced 136 latency series per source. RC17 and RC18 negotiated a01–a06, a10 and a11. The candidate negotiated a01–a08. The comparison failed. The revised scorer also withholds the p95 comparison when the grants differ.
- The first attempt to wait for all standing readers (`6cece314b6aa`) timed out after 45 s on each of the three ordinary home trials. The check missed compact control folder names in the absence of a replay timing table. This fixture error invalidated all three measurements.
- The same snapshot with the mixed exit timing table admitted all 15 readers on each source, negotiated a01–a06, a09 and a10 across all three, and produced 40 latency series per source. Each replay completed successfully. The aggregate command failed, preserving 20 candidate home misses including download application p95 of 386.225 ms. The candidate regressed on four of eight application and adaptive p95 comparisons with RC17 and one of eight with RC18.
- After the compact name correction (`a5b1afcec570`), every ordinary Full 15 s trial reached 15 readers in 3.75–3.81 s and negotiated the same eight accounts. All three returned the 20 application and 20 adaptive series. The pinned counts were 96, 95 and 96 for RC17, candidate and RC18 respectively. The candidate lacked a10 during the 100 kbps burst. Its nearby a10 replies belonged to idle intervals. The comparison failed without computing relative p95. No retry replaced this result.

The final per-interval coverage checks preserved the failures in both the ordinary and mixed runs on rescoring. Tests cover a single fast echo during an otherwise missing phase, skipped probes concentrated in one interval, miscounted receiver bytes, order reversal, different grants, partial output and interruptions. Hardware and field acceptance remain open.

## RC17 matched DATA geometry and exit timing

Use the [RC17 procedure](rc17.md) to compare Direct and Full on matched phone and primary builds. Keep the independent application latency series, pinned checks, raw adaptive RTT, paired challenge times and verified minimum ten-second windows. Compare nearby reader and writer waits with the contemporaneous grant. Separate the private timing replays from the public fixture repetitions. Preserve interrupted attempts and failures.

## RC16 delayed IMAP reads and writes

Use the [RC16 field procedure](rc16.md) to compare the same accounts across different peer assignments and multiple tests on the same connection. Keep full archives private. Separate the ordinary profile, supplemental `-data-stress` profile and any substituted timings. Record matched command sizes, current role, duration, grant, lookup failures, transport counters and verified minimum ten-second rates. Keep all misses in the results.

## RC15 reader feedback and slower RTT polling

Follow the [RC15 field procedure](rc15.md) with the final pair from 3279b66f. Keep the same test server across reconnections. Compare ControlPaths and ReturnPaths from the paired importer, including the writer opposite each slow reader. Check reader_reports in both traces. Keep the ordinary profile and the optional reader stress profile separate. Preserve the independent application schedule and all missing account results.

## RC14 direct latency and DNS

Use the [RC14 procedure](rc14.md) to compare three consecutive runs and a fresh session. Record Direct status separately from the router route. Report application idle, download and upload medians and p95 alongside the paired importer’s adaptive probe counts below 150 ms, exactly 150 ms and above 500 ms. Preserve missing outcomes and pinned samples. Compare slot-specific reader times, scan skips and fallback admissions. Keep DNS lookups, individual rejected replies and successful negative answers separate. Repeat the RC13 retirement checks.

## RC13 session retirement

Follow the [RC13 field procedure](rc13.md). Export both traces before disconnect. Keep the primary running and observe the next idle audit in manager option 10 or the service journal. Check the denominator, remaining names and quarantine state. Confirm the result independently in the provider inventory.
Include normal stop, immediate reconnect, interrupted cleanup and a primary restart with abandoned mail. Keep shared discovery and ownership mailboxes intact. Never run a broad purge for a retirement test.
Run the lifecycle tests with the race detector. Record trace-on and trace-off results separately and compare against a repeated connection in the same mode.

## RC12 forwarding and transfer comparisons

Follow the [RC12 instructions](rc12.md). Record the primary mode with 19 → 4, independently of router configuration. Use the same profile and Speedtest destination twice in one session, then compare against a fresh connection. Export both sides before disconnecting.
For each set of phase boundaries, run the paired importer with a distinct output CSV. Check the Sender section on the primary for download and on the phone for upload. Report the active sample count, boundary uncertainty, missing snapshots, effective publication limit, pacing and guard activity. Keep the normal and early-visibility runs separate. Neither can qualify a field build.

## RC11 resolver verification and delay attribution

Follow the [RC11 procedure](rc11.md). Check the configured pair, opt-in state, cache hits, direct wins, lookup failures and mail retries separately. Record the router route independently of the primary's routing policy. Direct DNS requires no external configuration beyond the app settings.
Use the paired offline importer at 2d0cf37e or later to compare the adaptive RTT distribution with `AdaptiveTail`. The latter classifies individual delays above 400 ms only when the clock interval supports it. Keep the existing median, throughput and recovery decisions separate. Report the two active slot sets before interpreting a route comparison.

## RC10 direct DNS and DATA admission

Use the [RC10 collection procedure and sensitivity results](rc10.md). Keep the RC9 account checks below.
Verify direct DNS with 31.131.251.83 and 77.88.8.8. Record overrides and fallback separately.
In the paired importer compare `data_append_queue_two_pending` and `data_append_queue_below_two` per sender. These are queue dwell distributions.
Check other writers at the same instant before attributing a delay to selection. Missing pinned results still block the latency screen.

## RC9 active grant verification

Follow the [RC9 collection procedure and comparison](rc9.md). Keep spare accounts enabled.
For a fixed-eight test check grant evidence on both peers, including the peak union through replacement. Preserve the stable slot requirement for a timing CSV. Count missing observations separately.
Use an RC client and an RC primary together. The standard ITOM pair removes the test-only budget. Keep the two-account floor and explicit lower profile limits.

## RC8 paired field collection

Use the [field guide](rc8.md) to export both archives before disconnecting.
Run the Go importer on the original phone and primary ZIPs. Keep unmodified field archives private.
Select phase times from measured load. Generate a numeric fixture only for a matching session with a stable eight-slot mapping.
Use the paired timing diagnostic independently of the unmodified home checks and historical controls.

## Queue and quiet reader verification

Read the [decision](queue-horizon.md), [controlled experiments](queue-study.md),
[matched runs](queue-followup.md) and [rotating access delays](queue-variation.md).
Run TestDeliveryWithDelayedControl and TestFastDeliveryWithVariableLatency before
the paired native cases. Preserve the 5 Mbps shifting-delay failure in the extended
study and the silent-final-APPEND test. On a constrained runner serialize workloads.
Replay the ordinary observed profile before testing earlier visibility. Keep
both runtime traces, pinned observations, loss, coverage, phase drain, verified bytes,
worker and fixture identities. Distinguish application RTT from UDP, service
and control timings. Record regressions on fast cellular as well as improvements
on slow links. A diagnostic pass cannot promote a build.

## Paired transport and provider evidence

Start with the [rebuild](reader-rebuild.md) and [trial register](reader-register.md).
Preserve both the original home gate and the separate observed-service diagnostics.
Run rc16-a, rc16-b, rc22-home and rc22-cell with the actual negotiated eight slots.
Keep the ordinal mapping fixed across phases. Record missing paths, attempts, late
replies, application and pinned clocks and both sides of the reader workload.
Distinguish a direct, controlled service replay from independent demand and from field testing.
For comparisons on a CPU-limited worker, serialize network workloads and standalone tests.

## Previous RC7 field retest

Start with the [RC6 trace analysis and RC7 comparison](rc7.md) and [trial register](rc7-register.md).
Preserve the separate rotating-rank, fixed-line, adverse and startup-retention trials.
Compare the ordinary TLS echo with adaptive and same-account measurements, including
the first echo after dial. Report minimum, median, p95 and maximum with losses and
skipped admissions. Repeat slow-link cancellations and unbounded drain separately.
Keep unresolved medians over 400 ms visible even when the session survives.

## After the RC5 field stalls

Read the [evidence and reproduction guide](rc6-investigation.md) and [per-trial misses](rc6-results.md).
First exercise the occupied-tag receipt regression and the frozen RC5 direct and paired controls.
Then run the mixed cases with both delay captures on both routes, including earlier visibility.
Keep the archived harness overlays separate from clean candidate results.
Use the extended home sweep for comparison. Retain every unrounded application, adaptive
and pinned check, missing reply and recovery interval. Report slow-link offered time and
drain time separately. A completed echo train alone cannot authorize an RC.

## RC5 selective forwarding and recovery

Use the [RC5 gates, evidence and reproduction commands](rc5.md) and [manager guide](exit-routing.md).
Keep forced-direct and forced-encrypted trials separate from selective integration. Verify same-IP domain
selection, UDP associations, failure of a selected path, cache replacement and manual rules. Preserve
RC4 as the QUIC control when comparing packet trains. Check every recovery sample after the last upload.
Record the source and build identity of both hosts and the APK before making field claims.

## RC4 application and session checks

Use the [RC4 reproduction steps](rc4.md#reproduction) and [full trial records](rc4.md#qualification-decision).
The delayed-mailbox fixture is diagnostic only. Retain the original native home
screen, both routes, fixed-eight grants, per-account probes and cold starts.
Test expiration during silence, replacement, stale callbacks, stale pickers,
temporary admin downloads and two simultaneous users. Keep the durable ledger
through resets. Take phone and server snapshots before stopping the session.
The [RC4 field package](rc4.md#field-package) now has [matched phone and server evidence](rc5.md#phone-observations).

## RC3 application checks

Follow the [RC3 reproduction and installation record](rc3.md). Verify pre-attach routing and QUIC stream integrity before packaging. Preserve UI9 resources and the versioned E3 format across RCs. Handle one-tap links as private credentials. Repeat the direct and paired screens, then compare the mobile model with RC2 and selected source 1c7a2dd6. Check skipped probes, server queue depth, retransmission classes and the full tail distributions. Do not reinstate the 7e88c03b reader experiment without stronger mobile evidence. Do not select on a single phase or lower the policy thresholds.

## RC2 application checks

Use [445fe5cc](https://github.com/Septonious/itom/commit/445fe5ccaaf4e0d96d1425fe4ec9c214c38516fd) for the application baseline. Read the [decision and test procedure](rc2-evidence.md) and [setup guide](rc2.md). RC2 was packaged by owner request for field validation. Keep the automated qualification verdicts unchanged. Start with the failed quiet intervals and the paired ramp. Preserve all unsuccessful trials, individual sample arrays, skip counters and independent gate results. Compare two direct and two paired jobs on the same revision. Never promote on pooled numbers alone.

## Historical field builds and native screens

Stage II packaging is frozen. The [workflow index](workflow-archive.md) records the retired build and launch jobs, including the field workflow referenced in the frozen UI9 README. The following RC1, Field 2 and UI9 instructions document past procedures only.

### RC1 application checks

**RC1 is on hold.** Start with the [native comparison](native-home-progress.md) and [QUIC exit contract](quic-exit.md). Use the [native screen](https://github.com/Septonious/itom/blob/d70f19e09315e9c2dd3c6f3d4332b1d255eeed5d/.github/workflows/itom-2-native-home.yml) for two direct and two paired trials. Evaluate both policies separately on every trial. Keep the historical [code and architecture audit](rc1-evidence.md) as a reference. Repeat the integrated checks below. Confirm the Go-produced E2 fixture against the legacy invitation on Android, the two-user settings test and the live account floor. Run the independent schedule parser and the native home screen separately. Keep the 200 ms failure boundary and report all timeouts, losses and skipped samples alongside the minimum, median, p95 and maximum. Historical one-account controls are out of scope for live admission.

### Field 2 application integration

For the owner-requested full application trial follow the [setup guide](field2.md) and [integration evidence](field2-evidence.md). The [integrated job](https://github.com/Septonious/itom/blob/d70f19e09315e9c2dd3c6f3d4332b1d255eeed5d/.github/workflows/itom-2-integrated.yml) builds `src/android` and `src/core/cmd/itom` with the shared UI9 files. Keep this job distinct from the Field 1 measurement flavor. A successful build, Android launch, shared-model run or real field trial does not substitute for any other gate.

Run the full suites in `src/core` and `src/native` with `GOWORK=off` and Go 1.27.1. On Linux rerun `go test -race -count=2 -shuffle=on ./tunnel -run 'TestNativeVPN(PairedExit|ProcessUsesReplacement)'` from `src/core` after ingress, native routing or relay changes. Run the resolver race tests from `src/native` after DNS changes. Check the packaged app through the integrated launch job. Preserve the hash of each downloadable artifact and check the source marker.

### UI9 field integration

Use `94b7edb21521b567ee27578bfd2293591e82299a` from `work-2.0-ui-final` for the frozen Stage I source. Its app tree is `09353e2357d705d27bae8accdb2e118dad6dd1fa`. The UI8 tree in the CP14 integration baseline is historical. Keep field code in the field flavor, preserving the clean and simulation variants. The separate [field workflow](https://github.com/Septonious/itom/blob/d70f19e09315e9c2dd3c6f3d4332b1d255eeed5d/.github/workflows/itom-2-stage2-field.yml) builds test artifacts without publication. See [field checks](field-evidence.md) and [operating instructions](field-guide.md). Keep the source, app tree, engine tree and CI links together. Match artifact revisions before pairing. Reserve production and field acceptance for the owner.

Build only Android `arm64-v8a` (ARMv8.0) and Linux `amd64`. Keep the CLI and APK in one artifact. The [launch check](https://github.com/Septonious/itom/blob/d70f19e09315e9c2dd3c6f3d4332b1d255eeed5d/.github/workflows/itom-2-arm-smoke.yml) takes the exact [pinned successful build](field-build.json), verifies its hashes and source, then installs its APK on an emulator without entering credentials. Update that pair of identifiers after the next successful build. The emulator uses ARM translation on a hosted runner. Retain the original package and log any launch failure. A successful emulator check still requires a physical phone trial.

## Stream admission

For credit and receiver changes, include the [independent stalled-consumer check](consumer.md#verification). Require both streams to reach EOF and return the full receive commitment. Validate the sender after reopening its ledger. Keep the one-byte boundary, incorrect progress and repeated ticket controls. Recheck [all four consumer exits](consumer.md#recovery-at-the-credit-boundary) with no hint to the replacement about the last report. Count actual command repeats separately from application delivery. Reproduce [the opposite-direction cases](consumer.md#reproduction-and-controls) and validate the complete transcript. All reverse application evidence must arrive before either the forward reader replacement or command release.

Run [single-stream cellular controls](streams.md#reproduction-and-limits) and the [multi-stream burst study](bursts.md#verification) in addition to fixed-grant qualification when changing admission, pacing, or physical writer ownership. Capture per-write timing, blocked intervals and lost commands. The cap applies within one authorized ordered byte stream. It does not enable any change to the deployed protocol.

For stream selection and competing users, run the [shared-link study and capacity check](shared-link.md#reproduction). Keep the entire mixed comparison, including the one-write control and all failing settings. Distinguish rotating and timed selection, both device orders, light and bulk cohorts and each direction. Capacity bounds describe necessary conditions only. They never waive a miss.

For changes to stream selection, also run the [paired TLS comparison](timed-pair.md#reproduction). Preserve order, size, direction and missed notifications. Check worker shutdown separately from complete delivery. Report the per-stage and ordered distributions. The finite local transfer rate cannot qualify a ten-second window. Reader calls must equal delivered messages plus empty checks on each path. Only for historical log files through 89584662 use the explicit `--legacy-tail` parser option, which permits a single interrupted tail inventory per reader.

For full-command cadence changes, run the [writer lower bound and extra 96 schedules](refill.md#reproduction). Preserve all demand failures. The fixed revision overlay in the supplemental comparison requires its pinned engine. Re-pin explicitly and revalidate the changed file inventory before a new comparison.

For planned pauses, compare [equal downtime with the unchanged correlated controls](rotation.md#reproduction). The paired fixture removes access to new grants only. Retain the primary and shifted times, all directional distributions and the maximum rolling-window shortfall.

For admission changes, reproduce [the delay and ordering studies](admission-delay.md#reproduction). Match the aggregate from each physical writer and logical stream partition to the same clean qualification. Include ordered delay after verification.

For duplex or clock changes, run the [two-device TLS, grid accounting and internal publication comparisons](duplex-limits.md#reproduction). Compare all original writer rows before interpreting a supplemental result. Waiting time at the front is part of total waiting time, and simultaneous barriers belong to one row. Keep the acceptance grid unchanged.

## Account turnover

For any restart timing rule, run both [optional and required equal-demand comparisons](timing.md#reproduction). Always charge unfinished actions. Include an unconditional shift with identical completion counts and the late-onset control. Report the effects on the opposite direction.

When changing planned retirement, run the [same-generation TLS checks and fixed-load drain trials](maintenance.md#reproduction). Keep the steady control, count both command and receipt debt, charge setup and preserve all interrupted schedules. Record how many required actions are deferred. A slower maintenance schedule alone cannot demonstrate better recovery.

For demand or allocation changes, run [joint TLS recovery, the additional turnover holdout and the vacancy matrix](joint-recovery.md#verification). Preserve explicit replan and reversed-order controls, uncertainty, time to first service and time to restore every affected device. Keep zero-service cases visible.

For matching changes, retain the [first-grant and turnover comparisons](waiting.md#verification-and-limits) in addition to fixed and adaptive schedules. Preserve exact demand streams, requested versus verified capacity, cold starts, joins, coverage losses and long waits. Clear waiting order on generation change. A planning decision has no implied elapsed time.

Run the [delayed-start comparison](ordered-evidence.md#verification) with the ordinary regression suite. Keep both policies, setup limits 1, 4 and 8, all 12 seeds and complete joins including failed starts. A faster assignment is useful only after the readiness gates.

## Retention

Run [both endpoint budget checks](consumer.md#checks-and-limits) when changing profile ownership, command settlement or account charges. Keep the control reserve independent from the physical flight limit. Measure both endpoint role counts. Verify stale failures, drain refusal with an outstanding command and full reconstruction after the disk store reopens.

For [separate endpoint processes and a common ledger](account-budget.md#reproduction), run the race and ordinary timing variants of `recheck.py --process-budget`. Validate both transcripts with `process_budget_results.py`. Use the default three rounds for race and `--rounds 20` with ordinary timing. Require both sets of endpoint records, one aggregate ledger, exact role teardown and a retained charge for unconfirmed commands. Report the wait, command occupancy, reader service and durable receipt separately.

For the [paired replay comparison](ledger-replay.md#reproduce), run `admission.py --replay` on af63b7f0 or an identical engine. The original reservation-only comparison requires d4be37ab. Preserve matched source checks, fresh output paths, both execution orders, the comparison digest and separate timing with and without competing work.

For ledger validation changes compare [full synchronous mutations and validation](retention-cost.md#reproduce) on the same storage class with the same toolchain. Record full reopen checks and active generation counts. Keep the previous version reader, corruption, ambiguous debt, restart and process-exit tests. Memory-backed performance cannot establish device durability or throughput.

For the [three-way persistence comparison](snapshot-cost.md#reproduce), require the reference and ordered engine to differ only in ledger.go, and the ordered and candidate engine only in store.go. Use the pinned ee2186f7 checkout to reproduce the original trial. Keep full commit timings separate from encoding costs.

For mailbox reconciliation across writer exit, include the [independent process cases](process-pair.md#verification-and-boundaries). The same-size unrelated body must leave the final reservation unresolved. No receipt-only record may authorize collection. Run the [overlapping reader and writer process cases](timing.md#independent-reader-exit-during-a-live-write) and verify the FETCH count at the saved reader boundary.

## Receiver and estimator evidence

Use [all complete rolling windows](rolling-estimator.md) on new home and demand runs. Preserve aligned bytes and earliest minimum offsets alongside exact receiver counts. Historical aligned-only logs require their original parser. For estimator changes compare cold and dense models, fresh and reused storage, both cellular groups and all three allocation groups.

The non-short race selection includes [loopback account feedback](feedback.md). Keep the explicit idle direction, withheld confirmations, stale tick and revision checks, failed path retirement and later independent audit. A successful scheduler test cannot establish field performance.

## Account startup

For changes to role setup, worker limits or handoff, run [both startup groups and check their logs](startup.md#verification-and-limits). Use a clean source for timings. Keep the four-login comparison separate from the one-to-eight account worker sweep. Shared qualification exercises the same paths under the race detector without treating wall-clock timings from race builds as performance evidence.

## Variable grants

Keep [profile ownership and TLS handoff](profiles.md) and [the account policy replay](account-control.md) separate from fixed-grant qualification. Run all three allocation groups from the same clean source after policy changes. Preserve their CSVs, including failing schedules. The additional set informed selection. Use new conditions for fresh validation.

For account count and recovery changes, also run [cellular grant comparisons](cell-grants.md) with and without `--validation`. Keep the fixed-depth reference and the separate four- and eight-writer controls. Use new seeds and conditions for future validation after reviewing both groups.

## Start a session

From a clean Git clone with the pinned local IMAP fork, use Linux, Git, Python 3.10+ and Go 1.27.1 with cgo and a C compiler for race tests. Fetch dependencies once on a connected build machine or use an already verified Go module cache.

```sh
git fetch origin work-2.0-stage2-development
git switch work-2.0-stage2-development
git pull --ff-only origin work-2.0-stage2-development
git status --short --branch
GOTOOLCHAIN=local GOWORK=off go -C engine mod download
```

If the local branch has diverged, compare commit IDs before updating it. Preserve local changes. Read [continuation](../../continuation.md) before choosing the next isolated change.

## Run locally

From the repository root, the full command is

```sh
python3 scripts/stage2/qualify.py
```

For a checkpoint comparison, run the shared suite plus all four independent application schedules.

```sh
python3 scripts/stage2/qualify.py --with-demand
```

Keep `docs/stage2/studies` in the checkout for this mode. It is separate from the default Actions run. Read both summary fields. The combined command exits nonzero when either set fails, is incomplete or lacks a clean source revision. The four CSVs and logs retain fixed application releases, the additional grid, alternating demand and exclusive writer stress. A missing case, missing direction, contradictory verdict or missing owner evidence prevents a successful result. Neither verdict authorizes integration. See the [paired reader and writer study](writer-integration.md).

For [credit bounds and extra clock holdouts](recovery-capacity.md), run `python3 -B docs/stage2/studies/feasibility.py --qualification "$OUT/review" --out "$OUT/bounds"` against a clean combined run with unchanged engine and fixed study. Retain both outputs. The lower bound never substitutes for the measured gate.

Set `GOPROXY=off` to forbid dependency downloads with a populated module cache. The fixtures use simulation, local disk and loopback. They require no mailbox accounts. The [runner](../../scripts/stage2/qualify.py) pins the toolchain, clears inherited Go flags and disables Go workspaces. It requires a Git checkout. Keep the checkout unchanged throughout a run.

- Use `--quick` during edits for runner tests, module verification, vet and one short Go suite. Success means **SMOKE ONLY**.
- Default output is a fresh ignored directory under `dist/stage2/`. For a custom path use `--out` with a **new** directory outside the checkout or under ignored `dist/`. The runner refuses to overwrite an existing run.
- Commit source before full measurement. Record any deliberate fixture or contract changes separately. Use the same inputs and pinned versions to compare candidates. Report failed and interrupted attempts.

## Shared checks

| Module | Scope |
|---|---|
| Runner, modules and vet | Parser tests, dependency verification and all engine packages |
| Regression | Full uncached Go tests with coverage and JSON output. Capture standard home and cellular series and [42 transition cases](../../engine/conductor/home_transition_test.go) in the full run. Short mode omits the transition sweep |
| Sensitivity | [Eleven home variants](experiments/home_boundary_test.go) using an external Go overlay. Any RTT over 200 ms fails |
| Benchmarks | Three samples per timing, receive and retention benchmark. Report median ns/op, bytes and allocations. Compare only under matched conditions |
| Race | Twenty short repetitions across all packages, plus loopback ×3, adapter ×10, persistence ×3, lifecycle ×20 and estimator audit ×10 |
| Fuzz | Three estimator targets, three session targets and one retention target, two workers each, 10 or 15 seconds per target |

The ten estimator audit repetitions exclude the two later long simulations. Those simulations run once at full size in regression and in short form under the repeated race suite. [Exact commands](../../scripts/stage2/qualify.py) and [evidence parsing](../../scripts/stage2/evidence.py) are shared with GitHub Actions.

### Additional fixed-rate replay

For changes to admission or pacing also run `python3 docs/stage2/studies/home_writes.py` on a clean checkout. Retain the output and exit status separately. This [study](home-writes.md) keeps application release times fixed when admission stalls. It exits nonzero on any missed target. The shared runner and CI report the original suite separately. A failure in the additional study blocks promotion even if the original suite passes.

### Independent reader and writer studies

See the [discovery and writer study](imap-discovery.md) for source identities, experimental assumptions and latency distributions. Run `python3 docs/stage2/studies/reader/recheck.py` for the extra receive-window and interrupted response tests. Run `python3 docs/stage2/studies/home_writes.py --writers` for the separate 528-case availability sweep. Preserve its nonzero exit status and failing cases separately from the original 84-case replay and shared CI.

## Read and publish evidence

The runner writes `report.md`, `report.json` and individual logs as checks complete. JSON records source, engine, fork and fixture IDs, commands, durations, log SHA-256 values and parsed series. Check raw logs for individual samples and error details. A failed gate does not stop independent later checks. Missing evidence can produce **INCOMPLETE**. An otherwise successful dirty full run is **UNPINNED**. Either blocks a pass, as does a detected checkout change.

The [Stage II workflow](../../.github/workflows/itom-2-stage2.yml) runs on changes to the tested source, scripts, experiment fixtures and workflow on this development branch and pull requests targeting it. See the [workflow index](workflow-archive.md) for the comparison and extended runs. It installs dependencies before running the full command with the Go proxy disabled. It attempts to publish a summary and a 30-day artifact even after failure. The artifact name includes the tested SHA and attempt number. A cancelled job can leave no artifact. Preserve evidence separately before expiry.

After testing a clean commit, retain the original bundle. Copy its JSON manifest alongside its Markdown report under `docs/stage2/results/<tested-short-sha>.md` and add a row to the [register](results/README.md) in a subsequent commit. Include the exact tested ID, CI run link when available, unexpected failures, comparisons, decision and next action. Keep historical entries. Never substitute the later documentation commit for the tested commit. Push ordinary commits only to the development branch.

## Decision boundaries

1. **Offline checks** cover the named local fixtures. Report RTT attempts, replies, lost, late, minimum, median, p95, p99 and maximum. Distinguish observer timing from ready-to-receipt timing including sender wait. A synthetic service rate cannot establish measured application throughput.
2. **Standalone qualification** also requires independent matched campaigns, correctness, resource and recovery review. Apply [all architectural gates](../ITOM-2.0-PLAN.md#42-independent-campaigns). The [eight-account Full exit gate](#current-exit-requirements-after-rc18-rejection) requires ≥100 Mbps each way, median RTT ≤150 ms and p95 <200 ms at idle and under load, with no matched p95 regression in any application or adaptive phase. Strict home requires >200 Mbps in every complete post-ramp sliding 10-second window each way, median <125 ms and ramp ≤5 seconds. Check cellular efficiency against a matched reference in each direction with a ≥70% target. Preserve losses, late samples and missing windows.
3. **Production integration** requires separate approval and checks of ownership, authorization, privacy, lifecycle, persistence, rollback, resource use and recovery in the connected client and server. The runner leaves this verdict unassessed.
4. **Field acceptance** needs a matched APK and server on home and cellular paths and owner acceptance. It remains unassessed by CI. Stage III stays deferred.
