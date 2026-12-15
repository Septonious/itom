# ITOM 2.0 architecture and qualification plan

Updated 13 December 2026 after checking the final Stage I source and [current handoff](../continuation.md). The three stages below replace the previous seven-phase build order.
ChatGPT through Codex owns design, implementation, review and release preparation.
The project owner accepts milestones and authorizes integration and field evaluation.

| Stage | Status | Exit criterion |
|---|---|---|
| I · Android UI | **Complete** | UI9 closed at `94b7edb2` on 12 December |
| II · Standalone IMAP, then integration | **In progress** | Reproducible standalone qualification followed by a matched client/server field pass using IMAP alone |
| III · MultiDNS and classification | **Deferred** | Opens after Stage II field acceptance. Requires independent evidence of benefit against the accepted IMAP baseline |

**Current Stage II branch** — `work-2.0-stage2-development`. Follow the
[standalone workflow](stage2/workflow.md) and [results register](stage2/results/README.md).
The [archive](stage2/checkpoints.md) preserves the prior independent histories.

**Field branch.** [UI9](https://github.com/Septonious/itom/tree/94b7edb21521b567ee27578bfd2293591e82299a/app) supersedes UI8 for Android. The dedicated development branch imports the complete final app tree at `ae539240`. The [field flavor](stage2/field-guide.md) adds an owner-requested diagnostic path only. The production integration and comparative gates remain open.

**Historical integration baseline.** Checkpoint 14 is recovered and
published at `8733238fd0832e20e5ace8deaf03fb9399268ba6`. The integration branch `2.0-rework`
contains the exact CP14 engine and the accepted UI8 app as separate modules.
Neither is newly transport-integrated. The separate `work-2.0-stage2-recheck`
branch at `e87a5e7cf980b5db3d932c380eeb246a5fa6fe3d` contains independently tested but divergent
work based on CP5. Do not overwrite either history. See [continuation.md](../continuation.md)
for the current source inventory, audit findings and qualification boundaries.
The original archive is no longer a prerequisite to obtain the engine source.
Only independently reproduced work qualifies for the current build.

## 1. Source and evidence boundaries

| Reference | What it establishes |
|---|---|
| [UI9 final source](https://github.com/Septonious/itom/tree/94b7edb21521b567ee27578bfd2293591e82299a/app) · [Earlier clean and simulation artifacts](https://github.com/Septonious/itom/actions/runs/49020816671) | Source includes two later layout commits beyond the tested `cfc4d1dd` build. Retain the distinct simulation and clean flavors. |
| [UI8 source](https://github.com/Septonious/itom/tree/d8f1077379455fe2b3fa1015a1bb369ad1f571b4/app) · [acceptance](https://github.com/Septonious/itom/blob/a9fc28524ef007dfe54202cb84ab81f75edb507a/app/README.md#stage-i-acceptance--2026-12-12) · [CI](https://github.com/Septonious/itom/actions/runs/48906568952) | Historical Kotlin/Compose app on `work-2.0-ui` |
| [Checkpoint 14](https://github.com/Septonious/itom/tree/8733238fd0832e20e5ace8deaf03fb9399268ba6/engine) | Exact recovered 66-file engine snapshot, tested independently |
| [Checkpoint 14 handoff](stage2/cp14-handoff.md) · [independent audit](stage2/independent-requalification.md) | Source is restored; full historical logs remain in the separately preserved archive. The audit identifies unresolved discrepancies. |
| [Earlier design](https://github.com/Septonious/itom/blob/c9892df1078d6161d7450ffcb0363d14713f85cd/docs/ITOM-2.0-PLAN.md) · [wire audit](https://github.com/Septonious/itom/blob/8a9df3e12c3010c4cd15507bb3a4ba96b612f761/docs/ITOM-RC41-wire-overhead-audit.md) | Historical design alternatives and sizing assumptions. Wire approval and integration require separate review |
| [RC41 rollback](https://github.com/Septonious/itom/tree/cc871c95b4157c7ad113532da1eb2c8fbb792a04) · [storage contract](../src/mailstream/REWRITE.md) | Protected reference and verified-before-reuse rules |

Keep the engine in Go and the app in Kotlin with one JNI boundary. Maintain
`itom.local/engine`, Go 1.27.1, the local go-imap fork and bbolt v1.4.3.
Keep the dedicated Stage II branch isolated from the integration baseline. Keep UI, standalone engine and integration histories
distinct until an approved merge. The separate classifier experiment has no role
in the Stage II baseline.

## 2. Stage I handoff

Preserve UI9's dark theme, fixed backdrop, system language, independent cloud and moon motion, hidden-screen suspension, reduced motion, power-saving behavior, final compact Home statistics, profiles and global ordered rules. Keep hotspot and kill-switch preferences off by default. Reopen UI work only for a
specific defect or required integration change. The accepted manifest has no
VPN service or internet permission. The compact build uses a test certificate.
UI acceptance closes visual design. Device behavior with a running service,
credential storage, release signing and upgrade continuity require separate evidence.

After standalone qualification, bind existing controls to a versioned state
snapshot. Distinguish connecting, authenticated, usable, degraded, stopping
and failed states. Publish readiness only after verified end-to-end progress.
Show sample age and unavailable values explicitly. Preserve user settings on
migration and exercise cancellation, process death, restart and permission
denial. Keep client-specific server notices. Exclude Messenger.

## 3. Stage II architecture

The [13 December interim review](stage2/interim-review.md) maps the current branch to ten substages. The CP14 column below records the original handoff. The review tracks subsequent evidence and gaps. Its completion estimate is a planning aid. The exit criteria in §4 remain unchanged.

| Substages | Responsibility | Required handoff |
|---|---|---|
| A | Reproducible qualification | Keep shared regression, independent demand schedules and promotion verdicts separate and visible |
| B–D | IMAP adapter, retention and session | Independently discover and verify ordered bytes, reconcile uncertain writes and recover across restart |
| E–F | Passive observations and fixed-grant control | Demonstrate informed, reversible decisions in the same mailbox path under bidirectional pressure |
| G–H | Account allocation and standalone pair | Verify constrained sharing, independent receiver evidence, startup and all matched campaigns. Start building the fixed-grant pair before variable allocation |
| I–J | Approved product integration and field acceptance | Test a matched Android and server pair, obtain owner acceptance and freeze the IMAP baseline |

### Standalone boundaries

The standalone runner must exercise both endpoints without Android. Use the same
engine entry points for the subsequent signed pair. Keep the following boundaries
visible in both tests and operation.

| Boundary | Checkpoint 14 handoff reports | Required for Stage II exit |
|---|---|---|
| IMAP adapter | Verified TLS, bounded APPEND and read-only FETCH, visibility, literal size and fault experiments | Independent sender and receiver under sustained demand, cancellation, recovery and provider limits |
| Retention | Persistent reference ledger with uncertain charges and guarded restore | Reconcile actual mailbox state with ownership, resource usage and restart evidence |
| Session | Exclusive roles, generation checks, bounded send, receive and reassembly models | Authenticated identities, end-to-end delivery, duplicate handling, restart and teardown |
| Passive estimator | Size-conditioned timings and rates with bounded state | Real event collection, directional confidence, freshness and device cost |
| Conductor | Comparator that rejects incompatible evidence | One adaptive decision owner, atomic application, measured response and recovery |
| Qualification | Campaigns, audits, strict decoding, comparisons and recovery fixtures | Independent execution and receiver-side evidence with provenance |

### 3.1 Session and storage invariants

Bind each operation to an authorized device, session generation, direction and
exact mailbox identity. Verify identity before allocating resources. Reject
stale callbacks after rotation. A completed write, a visible message, verified
delivery and consumer progress are separate events. Retain the charge for an
ambiguous write until reconciled. Preserve ownership across interruption.
Require exact UID and UIDVALIDITY evidence before reuse.
Under the [RC13 lifetime requirement](stage2/rc13.md), the primary
must retire verified session folders automatically after the session ends.
Use the quiet maintenance lease, validate ownership, empty and recheck the
exact mailbox, then verify its absence. Keep the persistent namespace and
discovery folders. Never delete a folder during live delivery.
Never recover a missing or empty ledger by silently creating a replacement.
Creation must be explicit, with private files in a trusted directory.

A useful accounting check from the handoff is 24,000 planned literal bytes.
One interrupted run reported 218 verified, 1,954 written but unread and
21,828 unattempted. Another reported 9,502 verified and 14,498 uncertain.
Both reconcile to 24,000. Only verified useful bytes count toward goodput.
Replaying an audit contributes no new independent trial.

Treat five concurrent users and twenty devices per profile as a design envelope.
Review device leases, per-user fairness, provider socket limits, sharing and
drain behavior separately. At eight accounts and four sockets per account,
twenty devices could request 640 sockets. Measure provider capacity before
approving a deployment limit. The fixed grants in §4 are experiment controls.
Resolve baseline rounding, minimum allocation and sharing semantics before
changing runtime policy.

### 3.2 Observation, decision and execution

1. **Observe** existing local operations. Pair timestamps within a monotonic
   clock domain. Record direction, generation, account, operation ID, size,
   phase, retry ambiguity and outcome. Count physical costs separately from
   unique delivery. A peer can supply its measured duration. Never subtract
   raw timestamps across hosts.
2. **Estimate** with bounded state. Keep APPEND completion, read completion
   and verified delivery separate, with idle and loaded distributions. Publish
   age, confidence, rates, queue, flight, loss and uncertainty by direction.
   Missing or corrupt evidence cannot establish spare capacity. Age observations
   through silence and retire them on rebind. Runtime estimation adds no probes.
3. **Decide** from one immutable snapshot. The Conductor owns the account
   target, pacing, resource budget and reason for each restriction. Evaluate
   demand on a 250 ms–1 s tick as a design candidate. Protect latency within
   one or two ticks of corroborated deterioration. Require sustained recovery
   before lifting limits. A single slow receipt cannot justify socket churn.
4. **Apply** one versioned plan. Check epoch and resource ownership before
   publication. Report requested, granted and actually usable accounts.
   Serialize conflicting transitions and drain retiring resources. Record
   partial failures and reconcile actual state before another decision.
5. **Verify** using independent receiver observations. Disable optional tracing
   without disabling required counters. Bound trace storage, redact identifiers
   and payloads, and measure allocation, CPU and idle wakeups with tracing on
   and off. Keep qualification traffic separate from runtime observations.

The reported RC41 backlog illustrates the distinction between demand and
capacity. At 64 Mbps, 9 MB would drain in 1.125 s with no new arrivals.
At 200 ms RTT, the observed bandwidth-delay product is 1.6 MB. Neither
quantity identifies the bottleneck. Compare equal-demand windows with stable
delivery, worsening radio delay and provider stalls. Only evaluate a bounded
increase when fresh evidence and leases support it. Verify the effect on
useful delivery and tail delay. A fixed-eight run must never silently expand.

## 4. Qualification and promotion

Run `python3 scripts/stage2/qualify.py` at the repository root for the shared
offline checks. Independently evaluate campaign coverage and the promotion
criteria below. A green run alone cannot authorize integration or release.

### 4.1 Recovery and correctness

Pin the current Stage II Git commit and verify module dependencies and the
local IMAP fork. Run the full offline suite, vet and repeated short race tests.
Record interrupted runs as inconclusive. The restored CP14 tree has 158 original passing tests. The divergent recheck has 123. Track missing contracts and known failing audit regressions instead of treating test counts as a readiness target.

Review malformed input, unauthorized identities, duplicate delivery, cancellation
during writes, delayed visibility, exhausted storage, interrupted persistence,
restart, stale generations and bounded shutdown. Any silent loss, unexpected
access, unbounded resource growth or false readiness blocks promotion.

### 4.2 Independent campaigns

Use the [published campaign definitions](../engine/qualification/profiles.go)
as the comparison starting point. Pin them to the tested revision.
Freeze source hashes, workload, seed, store delay, payload encoding, clock
domain, link schedule, accounts, warm-up, sample deadlines and expected counts
before collecting results.

| Campaign | Workload and verdict |
|---|---|
| Home practical · encrypted exit | 500/500 Mbps client, 1 Gbps peer, eight active of fifteen configured. Require ≥100 Mbps verified in both directions across each full phase and every complete post-ramp sliding 10 s window. Require median RTT ≤150 ms and nearest-rank p95 <200 ms separately at idle, under download, under upload and through light load and recovery. Apply both limits independently to the application and adaptive mail-to-exit series |
| Direct control and historical policies | Preserve the earlier 150 Mbps low-latency comparison and strict checks on the same samples. Only encrypted trials can qualify the practical exit gate |
| Home strict | Same runs, separate verdict. Require >200 Mbps in each direction in every complete post-ramp sliding 10 s window, median <125 ms and ramp ≤5 s. Preserve quiet p95, per-account and completeness checks |
| Light and bulk | Two cycles of 100 kbps, 500 kbps, 2 Mbps and 5 Mbps for 3 s each with 3 s idle gaps. Exercise 1, 4 and 8 streams, then 15 s and 60 s runs of download, upload and duplex with quiet recovery |
| Variable cellular | Four-account fixture. Step from 20/10 Mbps down/up to 1/1 and back, raw RTT 30→200→50 ms, loss up to 3%. Compare with a matched reference per direction, target ≥70% efficiency and report added delay |
| Adaptive allocation | Separate free-grant trials for stalled expansion, congestion, handover and simultaneous users. Report time to useful capacity, lease conflicts, abandoned work, recovery and account churn |
| Startup | Report cold and warm time to verified first byte and full readiness. Target ≤2 s first byte, ≤3 s on slower providers and ≤5 s fully warm |

For every RTT series report attempted, successful, lost and late counts plus
minimum, median, p95, p99 and maximum in milliseconds. Split by phase, direction,
account and application. Preserve deadlines and failed samples. A missing
required window or account prevents a pass. Report receiver-verified useful
bits divided by elapsed seconds alongside physical traffic and outstanding debt.

Distinguish exact historical reruns, recorded replay, summary-based synthetic
reconstruction, local mailbox correctness and live field evidence. The
[RC12 controller fixture](../src/core/accountpolicy/testdata/rc12-controller-replay.json)
can test recorded queue behavior. It cannot supply missing per-operation RTT.
Track 1.7 RC12, RC19 and RC41 separately from 1.5.1 RC7. Compare like-for-like
runs only and preserve raw records and failures with each manifest.

### 4.3 Integration and field acceptance

Require reproducible standalone correctness and comparative synthetic results
before promoting a UI9 VPN and server pair. An isolated diagnostic build may gather field evidence independently. Review permissions, credential lifecycle,
privacy, signing, migration, rollback and supported device behavior. Test a
matched APK and binary with IMAP alone on home and cellular paths. Measure
battery, CPU, startup, rebind, sustained use and recovery. Record practical
and strict verdicts independently. Stage III opens only after owner acceptance
of the IMAP field results.

## 5. Stage III backlog

Preserve the accepted IMAP run as the control. Evaluate MultiDNS, header-only
flow classification, native UDP, realtime admission, control routing and
cross-carrier failover separately. Require explicit health and directional
budget evidence, including control costs. Preserve a single Conductor and
session ownership across transitions. Compare application tail latency,
delivery, reordering, energy and fallback continuity with the same workloads.
Revisit the earlier framing proposals only after verifying integrity, replay,
generation and recovery requirements. Keep these experiments outside Stage II
and report their acceptance separately.
