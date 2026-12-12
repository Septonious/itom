# ITOM 2.0 — continuation / Codex handoff

Updated 2026-12-12. Stage 1 is accepted by the project owner. Stage 2 is in progress, not transport-qualified. Stage 3 is deferred. This document reconciles the historical plans and the actual checkpoint inventory. It is not a production release declaration.

## 1. Source of truth and branch discipline

| Item | Exact revision / status |
|---|---|
| Integration base | `2.0-rework` — `cd7015c7a6d0de13726f09205265b07f6571fed3` |
| Original Claude plan | [ITOM-2.0-PLAN.md](https://github.com/Septonious/itom/blob/cd7015c7a6d0de13726f09205265b07f6571fed3/docs/ITOM-2.0-PLAN.md) |
| Revised ChatGPT plan | [ITOM-2.0-PLAN.md](https://github.com/Septonious/itom/blob/c9892df1078d6161d7450ffcb0363d14713f85cd/docs/ITOM-2.0-PLAN.md) on `work-2.0-passive-classifier` |
| Revised worktree rules | [AGENTS.md](https://github.com/Septonious/itom/blob/c9892df1078d6161d7450ffcb0363d14713f85cd/AGENTS.md) |
| Earlier ChatGPT architecture | [1.9.0 plan](https://github.com/Septonious/itom/blob/8a9df3e12c3010c4cd15507bb3a4ba96b612f761/docs/ITOM-1.9.0-architecture.md) — historical input, not a release target |
| Earlier framing audit | [RC41 audit](https://github.com/Septonious/itom/blob/8a9df3e12c3010c4cd15507bb3a4ba96b612f761/docs/ITOM-RC41-wire-overhead-audit.md) — historical input, not implemented 2.0 format |
| Protected rollback source | `cc871c95b4157c7ad113532da1eb2c8fbb792a04`; do not modify |
| Storage safety contract | [REWRITE.md](https://github.com/Septonious/itom/blob/cc871c95b4157c7ad113532da1eb2c8fbb792a04/src/mailstream/REWRITE.md) |
| Stage 1 accepted UI8 | `d8f1077379455fe2b3fa1015a1bb369ad1f571b4`; [CI run](https://github.com/Septonious/itom/actions/runs/48906568952) |
| Stage 1 acceptance record | `a9fc28524ef007dfe54202cb84ab81f75edb507a` on `work-2.0-ui` |
| Stage 2 published parent | CP5 `f0fb0f5b`, then the [recheck](docs/ITOM-2.0-stage2-recheck.md) and [fixed-grant controller](docs/ITOM-2.0-stage2-flight.md) through `9fa85199` |
| Stage 2 working source | Continue from the verified tip of `work-2.0-stage2-recheck`. The owner confirmed the CP6–14 archives are unavailable. Recovery is optional. |

Use an isolated worktree on the existing Stage 2 branch or a new task branch following the revised AGENTS.md naming convention. Do not merge or push to main, dev, the integration branch or the rollback branch without explicit owner approval. Do not open a PR automatically. Keep conventional, focused checkpoint commits with test evidence; use [skip ci] for documentation-only checkpoints. Recheck actual remote HEAD rather than trusting this table indefinitely.

## 2. Published baseline and optional archive recovery

Use the Git history and reproducible test results on this branch for new checkpoints. Do not wait for or request CP14 again. Treat its handoff as a list of claims to verify independently. Reimplement missing behavior with new tests where necessary. No CP14 test counts transfer to the current source.

If the following historical assets ever surface, verify their hashes before comparing them in a separate directory.

- `itom-stage2-checkpoint-14.zip`, SHA-256 `119eab89b4f98a650b5e875188b9b4534b70e21990a41c3b7ffa827dc99584be`.
- `itom-stage2-checkpoint-14-handoff.md`, SHA-256 `fe1e1a850a394dec058ced1a6377387c473692298d116b1e6bf1b20c09f8bdeb`.
- Offline Go 1.27.1 linux-amd64 toolchain archive, historically named `ITOM-Go-1.27.1-offline-linux-amd64(8).tar`, SHA-256 `4ef012186c8d1cd078f60ce37fa16823af4ee20c4faf779d583ee28bc7519fba`. Verify its inner manifest as well. This historical archive is separate from the locally installed Go 1.27.1 toolchain.

The source ZIP has a top-level `itom-stage2-checkpoint-14/` directory, with `engine/`, `src/core/third_party/go-imap/`, `evidence/`, README and SHA256SUMS. Verify the archive before extraction, extract into a staging directory, and from the extracted root run `sha256sum -c SHA256SUMS`. All 294 entries were rechecked during this handoff. Inspect the diff against the last pushed source before importing any changes. Preserve existing unrelated repository files and the pinned dependency tree. Never replace the entire legacy src tree with this partial archive.

Go module: `itom.local/engine`; Go 1.27.1; module replacement points at the verified local go-imap fork. The bbolt reference backend is pinned at v1.4.3. Use Go 1.27.1 and the offline module cache; set GOTOOLCHAIN=local, GOPROXY=off, GOSUMDB=off for reproducibility with verified assets. The previous chat's /tmp environment script is not portable. Run tests in the published standalone module, with its adjacent vendor path intact:

```sh
go version
cd engine
go test -mod=readonly -count=1 -cover -v -timeout 90s ./...
go vet -mod=readonly ./...
go test -mod=readonly -race -short -count=20 -timeout 120s ./...
```

Cold toolchain/race compilation has previously hit an outer execution timeout. Record interrupted invocations as no verdict and run a complete retry; do not count a timeout as a pass. Review the archived test logs rather than asserting that these commands have been rerun in a new environment. The full suite includes ordinary TLS loopback mailbox experiments; short race runs omit timed experiments.

## 3. Architecture reconciliation (review decisions)

The original Claude design and ChatGPT revision are useful references, but their phase numbering predates the owner's three-stage sequence. The following order is authoritative for the handoff:

1. **Stage 1: complete.** Accepted UI8 compact baseline. No redesign or theme work unless a concrete defect or integration requirement arises. Preserve the dark-only appearance, system language, fixed backdrop, orbital continuity and inline action feedback. Acceptance is the owner's UI signoff, not independent accessibility or real-transport certification.
2. **Stage 2: IMAP-only work.** Continue the standalone engine, validate correctness and reproducibility on isolated authorized fixtures, then evaluate the project's comparative acceptance gates. App/server integration and field evaluation must not be presented as complete before their actual evidence exists. DNS must not be used to compensate for an unqualified IMAP baseline.
3. **Stage 3: deferred.** MultiDNS, classifier and cross-carrier behavior belong to the subsequent phase after IMAP field acceptance. Do not start DNS implementation in the Stage 2 checkpoint.

Other reconciliations:

- Keep Go and Kotlin; no Rust side experiment or new language boundary. The 1.9 proposal is historical and was superseded by 2.0.
- Retain the single-controller ownership principle as an architectural requirement. The original plan's simplistic backlog/BDP interpretation was corrected in the later plan: a growing queue is not proof of capacity shortage. Do not mark the controller complete based on a pure evidence comparator.
- Respect independently authenticated identity and lifecycle boundaries, exact operation ownership, generation checks, bounded state, privacy and verified-before-reuse. Retain the existing no-automatic-folder-DELETE contract. Folder reclamation and destructive operations are not prerequisites for declaring the existing reference ledger correct; no enabling automatic deletion from a timeout or ambiguous result.
- Reuse the pinned dependencies; do not mistake the historical wire audit for an approved implementation. The scope of device leases, provider resource limits and per-user allocation needs explicit review; a configured device count is not evidence that the underlying provider supports it. Resolve differing historical allocation/floor assumptions with the owner before changing their semantics.
- Estimator observations, decisions and qualification evidence are distinct. Missing, stale, ambiguous or mismatched samples cannot grant confidence. A measured achieved busy rate is not proof of available capacity. Keep useful versus physical bytes, command completion versus delivery, and idle versus loaded timing separate. No synthetic measurements presented as field measurements.
- Preserve the accepted application identity and state format where feasible; any actual integration requires a separate permission, credential, signing and lifecycle review. UI8 was built with a test certificate, not a production release key.

This document changes sequencing and records review conclusions; it does not overwrite the original plans or authorize changes to the rollback source.

## 4. Historical CP14 inventory, unverified on this branch

| Subsystem | Actual tested work | Remaining limitation |
|---|---|---|
| `engine/carrier/imap` | Verified TLS, bounded ordinary APPEND and read-only FETCH, cancellation, exact UID identity, ambiguous writes, local fault tests, literal-size and visibility experiments | Ordinary isolated mailbox operations only; no complete production transport or external provider qualification |
| `engine/carrier/imap/retention` | Conservative ownership ledger, uncertain charges, proof-gated reference lifecycle, bbolt persistence, canonical snapshot validation, fail-closed restore | Reference backend; no production provider collection path or production-speed storage qualification |
| `engine/session` | Exclusive role ownership, epoch fences, bounded receive/reassembly and send/consumption reference models | Not an integrated authenticated end-to-end session |
| `engine/estimate` | Bounded, passive, generation-aware size-conditioned timing and rate models, independent observation types, zero-allocation fold checks | Real complete counter source, confidence calibration and mobile cost remain open |
| `engine/conductor` | Pure evidence comparison and rejection of incomparable/stale workloads | **No complete adaptive controller** or integrated policy application |
| `engine/qualification` | Fixtures, demand/account evidence checks, strict paired comparison, conservative byte accounting, mailbox audit, recovery scenarios | Validators and fixtures are not a full live workload collector; exact historical comparisons still absent |
| `engine/internal/strictjson` | Bounded offline decoding, duplicate/Unicode/unknown-field rejection, atomic result publication | Offline verifier cost only; parsing does not prove authenticity |
| `engine/cmd` | qualmanifest, qualcheck, mailaudit local utilities | No complete benchmark or production runtime entry point |
| UI / server / Stage 3 | UI accepted on separate branch | No new app/server transport integration, no DNS work in this checkpoint |

Checkpoint 14 changes: reject missing/empty database restoration without initializing a replacement; require private regular file and descriptor identity; explicit exclusive create; reject invalid UTF-8 account identities. The directory must still be trusted. This does not certify recovery from arbitrary corruption.

Historical handoff results only include **158 top-level passing tests**, nine test packages ×20 short race repetitions, go vet pass. The 294-entry source/evidence manifest passed this handoff's checksum recheck. Coverage: IMAP 85.5%, retention 88.9%, mailaudit CLI 79.2%, qualcheck CLI 76.9%, conductor evidence 92.5%, estimator 93.9%, strict JSON 91.1%, qualification 90.3%, session 90.0%. Raw records and logs are under evidence/checkpoint14 and earlier checkpoint directories.

Local ordinary-mailbox audit examples (24,000 planned literal bytes): complete 24,000 verified; ambiguous APPEND 9,502 verified and 14,498 uncertain; stopped 218 verified, 1,954 written/unread and 21,828 not attempted. The later audit replays are not new independent trials. No throughput/RTT improvement against historical RCs has been demonstrated.

## 5. Stage 2 remaining work and gates

Do not confuse the increasing test count with an end-to-end readiness percentage. The main outstanding architectural milestones are the full authenticated IMAP engine, complete controller, actual counter collection, independent comparative workload execution, app/server integration, and field acceptance. They remain open, not delivered by checkpoints 6–14.

Recommended immediate work, in order:

- **Baseline gate.** Verify the current Git commit, local fork, module versions and test results. Keep evidence for each new checkpoint. The earlier unarchived work is outside this baseline.
- **Correctness gate:** review existing module interfaces, error handling, identity/authorization, resource limits, cancellation, session teardown, storage accounting and recovery. Exercise only isolated local fixtures or explicitly authorized test infrastructure. Keep failure tests and verify no false successful state. Preserve the established safety contracts and avoid destructive provider operations.
- **Measurement gate:** collect independent, receiver-verified observations for ordinary local mailbox operations, check measurement scope, timestamps and provenance; keep an auditable distinction between replayed data, synthetic records and collected data. Validate that evidence tools reject missing or inconsistent samples, and document the outstanding end-to-end coverage. Do not fabricate historical trace inputs.
- **Architecture review gate:** assess the unimplemented session/engine/controller interfaces against the revised design and the actual tests. Record secure integration prerequisites and unresolved requirements separately. Do not equate reference data structures with a completed runtime.
- **Integration/release gates:** require reviewed authenticated lifecycle, permission and privacy boundaries, reproducible comparative evidence and owner-approved controlled field evaluation. Do not declare the APK/server pair ready merely because the offline UI or unit tests pass.

Keep regression comparison categories separate: exact historical run, deterministic replay from actual trace, reconstructed synthetic fixture, ordinary loopback correctness, and field measurement. Recover the historical raw recordings and pin their exact source revisions before comparing; if unavailable, label the missing evidence rather than filling it in with summary figures. The historical RC12/19/41 cases and earlier 1.5.1 RC7 baseline are distinct references; similarly numbered releases are not interchangeable. The RC41 rollback is not the new engine.

Project acceptance targets inherited from the revised plan (not measured achievements):

| Gate | Target |
|---|---|
| Home practical baseline | 500/500 Mbps link, eight active accounts, >=150 Mbps verified goodput each direction, max app RTT <=200 ms in defined accepted window |
| Historical strict benchmark | >200 Mbps in each direction and each complete post-ramp sliding 10 s window; stable median <125 ms, ramp <=5 s; preserve quiet p95, max RTT, exact account and complete sample checks |
| Cellular evaluation | Matched underlying link/reference; target >=70% relative efficiency where applicable; report path limitations and excess latency |
| Startup | Measure cold/warm distributions; prior targets <=2 s first byte (<=3 s on slower providers), <=5 s full warm; no unsupported readiness claim |
| Reliability | Exact delivery, no unauthorized access, no silent data loss, bounded resources, safe recovery and explicit failure reporting |
| Device and production review | Real device, battery, CPU, signing and reproducibility evidence; no claim of production readiness from a synthetic pass alone |

The historical plan's DNS and realtime acceptance criteria belong to Stage 3, not the Stage 2 IMAP-only gate. Retain separate practical/strict verdicts. Do not lower existing targets silently if a fixture or provider cannot meet them. These figures are goals for authorized evaluation, not performance results or instructions to alter a third-party service.

## 6. Checkpoint and reporting contract

For each continuation checkpoint: identify the actual parent and changes, record tests and failed/aborted runs, preserve raw logs and fixture identities, distinguish correctness from throughput/latency results, record scope and limitations, and package a manifest. Commit only verified changes on the authorized task branch. Review changes in a separate context when possible.

Stage 1 remains **COMPLETE**. Stage 2 is **IN PROGRESS**. Stage 3 is **DEFERRED**. There is no background job implied by this handoff. Follow the published baseline in section 2.
