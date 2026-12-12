# ITOM 2.0 Stage 2 — checkpoint 6

**Status: size-aware passive estimator and controller-facing evidence foundation; not a complete transport or performance-qualified release.** No production app/server integration, DNS integration, external mailbox operations or traffic-forwarding changes.

## Provenance

Parent source: `f0fb0f5b09c31a0d8f1e690159894f1a91a0a71b` on `work-2.0-stage2-imap-qualification`. Architecture: `c9892df1078d6161d7450ffcb0363d14713f85cd`, §§4.2 and 4.7. Go 1.27.1, previously verified RC41 go-imap fork and bbolt reference.

## Changes

- `engine/estimate/timing.go`, `size.go`: retain aggregate diagnostics and independent literal-size cohorts. Separate APPEND, read and receiver-verified delivery timing, directions, idle and loaded phases. Unknown sizes remain explicit. Cohort boundary 4,096 is actual complete literal length including headers, not useful body size; other diagnostic boundaries are 8, 24, 48, 96 KiB and above. Record minimum, mean and maximum literal length, as well as latency distributions. The size cutoffs are implementation choices, not a selected production message-size policy.
- `engine/estimate/capacity.go`: derive useful and physical rates separately from cumulative counter deltas over actual elapsed time. Completed-message counts and literal sums are tracked by cohort; impossible sizes, decreasing counters, inadequate cadence and overflowing rate arithmetic are rejected. The first observation is a baseline. No estimate is generated over an unobserved gap. Application-limited intervals do not refresh busy-window evidence. Queue backlog, in-flight bytes and window are distinct. All observations are assumed to come from an already deduplicating, correct owner; not yet integrated with live session accounting. Do not equate achieved busy rate with maximum link capacity, sum estimates across shared bottlenecks, or equate physical traffic with useful delivery.
- `engine/estimate/model.go`: combined generation-consistent timing and capacity snapshot, checked clock advancement and synchronized epoch reset. No estimator-generated sends, worker or timer. Timing and capacity Fold paths retain zero allocations in tests. Fixed histories increase bounded memory and snapshot work; mobile energy/memory qualification remains open.
- `engine/conductor/evidence.go`: pure evidence comparison, not a pacing or allocation controller. Fresh complete busy windows must be comparable in generation, direction, path and message-size count mix and within-cohort mean size. A change in the workload is distinct from a rate drop. No progress is separate evidence. For delivery-delay comparisons, compare size-conditioned idle and loaded data, requiring compatible size ranges and means; do not compare APPEND time against delivery time. Thresholds are supplied by caller, not production defaults. Capability changes must be fenced with a new epoch. Size bins and summary moments cannot prove identical distributions; additional loss, queue, and account evidence is required before interpreting congestion. No online size-selection, autonomous pacing/account adjustment or transport policy is introduced.

## Verification

```sh
source /tmp/itom-stage2-go/env.sh
cd engine
go test -mod=readonly -count=1 -cover -v -timeout 90s ./...
go vet -mod=readonly ./...
go test -mod=readonly -race -short -count=20 -timeout 120s ./...
```

115 top-level checks passed (17 more than checkpoint 5). Twenty short race suites passed across six test packages. Static analysis passed. Final coverage: IMAP 85.5%, retention 89.5%, conductor evidence 92.5%, estimator 93.9%, qualification 88.9%, session 90.0%. The zero-allocation checks for the timing and capacity Fold paths passed. Logs: `evidence/checkpoint6/`. The full suite includes the existing ordinary TLS loopback message-size experiment; the short race suite excludes its timed measurement. Controller evidence tests use synthetic counter windows, not real provider or WAN measurements.

## Open gates

Full end-to-end IMAP transport, authenticated session protocol, production-speed retention, complete controller and its actual transport wiring, deduplicating counter source, capacity confidence calibration, exact historical execution comparisons, mobile energy/CPU and physical provider qualification remain incomplete. The checkpoint does not establish 150/200 Mbps or historical RTT improvements. Integration remains frozen.

# Checkpoint 7 — workload evidence integrity (2026-12-12)

Stage I is accepted by the project owner: UI8 compact source `d8f1077379455fe2b3fa1015a1bb369ad1f571b4`, acceptance commit `a9fc28524ef007dfe54202cb84ab81f75edb507a`. This is UI approval, not independent device certification. Stage II continues separately; app/server transport integration remains gated on comparative synthetic acceptance. DNS is deferred until IMAP field acceptance.

Checkpoint 6's archived checksums and Go 1.27.1 environment were reverified before work. The previous metric-only campaign checker could pass with missing finite workload. `qualification/demand.go` introduces an independent offline evidence format: whole-unit finite source budget on the declared measurement grid, generator readiness during saturated intervals, sink bytes attributed to their origin phase, source/sink conservation, and no credit for late delivery in a different workload phase. `GateDemand` additionally requires finite workload delivery by the phase deadline and complete drainage before the campaign ends. These are new explicit candidate qualification conditions, not claims about historical tests. Recovery scenarios retain their separate recovery contract. The strict `GateObservedCampaign` composes demand, fixed-grant and metric checks. This verifier assumes genuinely collected independent source/sink observations; it cannot prove that fabricated input records are real. No actual end-to-end runner, provider test, adaptive control, or network protocol was added. Existing metric-only gates remain available for report analysis and are not sufficient for strict acceptance. Same-commit hashes differing only in letter case no longer qualify as independent source identities.

Verification: 124 top-level tests passed (9 more than checkpoint 6), six packages passed 20 repeated short race suites, `go vet` passed; qualification statement coverage 89.1%. Logs `evidence/checkpoint7/`. The timed TLS fixture is included in the full suite, excluded by `-short`. These are correctness and fixture-level results only; the comparative performance and field gates remain open.

# Checkpoint 8 — strict recorded-trial comparison and local timing integration (2026-12-12)

Recovered checkpoint 7 and verified all entries in its SHA256SUMS. Restored the offline Go 1.27.1 toolchain after verifying all four bundle manifest entries; no network dependency fetches. Stage I remains accepted; Stage II is not transport-qualified.

## Changes

- `engine/qualification/admission.go`: separate structural fixed-grant evidence validation from observed account availability defects. Missing roles and unused saturated account-directions are retained as counts in the historical report. Malformed samples, incorrect roster, unallocated writers and unexpected logins are still rejected. Candidate acceptance continues requiring complete active roles and every granted account used in saturated directions.
- `engine/qualification/observed_compare.go`: combine both runs' admission and workload evidence with existing comparative metrics and candidate absolute gates. A complete historical run with undrained payload is reportable; incomplete evidence is not. Require declared artifact, runner and environment SHA-256 identities, unique trial identifiers, matched campaign parameters and distinct immutable build identities. Repetitions keep the same build and runner/environment and vary only the declared seed. The digests are collector-supplied provenance claims, not cryptographic attestation of real execution. The comparator still rejects missing probes, timeouts outside the separate recovery contract and integrity errors.
- `engine/cmd/qualcheck`: offline JSON verifier for complete recorded cohorts, requiring 3–20 paired repetitions; rejects malformed or trailing input, unknown fields, oversized input and invalid policies; emits JSON with a `passed` verdict and nonzero exit status on rejection. A partial failed pair may appear in results; it is not acceptance. Absolute thresholds are explicitly supplied in the request, not a new production default. Unit test cohorts are constructed records, not measured historical runs.
- `engine/carrier/imap/observed_timing_test.go`: actual TLS loopback APPEND and independent verified FETCH of ordinary text messages with 16 and 64 KiB bodies. Feed measured operation times into size-aware timing, test duplicate rejection, reverse-direction unknown, and epoch reset. No physical-wire counter is collected, so capacity remains unknown; local message timing is not application RTT.

## Reproduction

Restore the archived toolchain into a fresh directory using its supplied restore script, source that directory's `env.sh`, then from `engine/`:

```sh
go test -mod=readonly -count=1 -cover -v -timeout 90s ./...
go vet -mod=readonly ./...
go test -mod=readonly -race -short -count=20 -timeout 120s ./...
go run -mod=readonly ./cmd/qualcheck < evidence.json > verdict.json
```

The verifier input is a JSON object matching the `request` type in `cmd/qualcheck/main.go`; the complete illustrative three-pair test in `main_test.go` shows the format. No actual historical trial request is provided. Durations use integer nanoseconds in JSON.

135 top-level tests passed (11 more than checkpoint 7), seven packages passed 20 repeated short race suites, and static analysis passed. Qualification coverage 89.9%; verifier 79.4%; IMAP coverage in the full run 85.0% (previous run 85.5%, coverage varies with exercised fixture paths). The full run includes the timed message size experiment; `-short` excludes it but includes the new local timing check. Actual execution logs in `evidence/checkpoint8/`.

## Limitations

No actual historical RC performance comparison, independent end-to-end workload collector, production controller/transport wiring, app/server integration or DNS integration was implemented or qualified. No external mailbox operations were performed. Existing legacy metric-only APIs remain usable for diagnostics; strict acceptance must use the recorded-trial gate. This is a local checkpoint; the remote branch was not advanced in this run.

# Checkpoint 9 — independently checked local mailbox receipts (2026-12-12)

Recovered checkpoint 8 from its archive, verified its entire SHA256SUMS, and restored the exact offline Go 1.27.1 bundle (outer SHA-256 `4ef012186c8d1cd078f60ce37fa16823af4ee20c4faf779d583ee28bc7519fba`; all four internal manifest entries verified). The recovered short suite passed before modification. Stage I remains accepted and Stage II remains unqualified.

## Implementation

`engine/qualification/mailaudit.go` defines an offline evidence format for a finite sequential local mailbox fixture, distinct from application RTT and saturated throughput qualification. The expected message IDs, full literal sizes and SHA-256 digests are declared before the observations, with an independent manifest digest. Separate source and receiver records are required for every planned message, including explicit failed or unattempted operations. Each confirmed APPEND must have a unique mailbox/UIDVALIDITY/UID identity; each receiver record must match it. The audit rejects missing/duplicate receipts, invalid time spans, overlapping sequential operations, changed manifests, source digest mismatches and invalid identities. A complete failure record is not silently discarded: ambiguous APPENDs, failed reads and receiver content mismatches remain visible in the report. Only hash- and size-matched completed reads count as verified delivery. Operation timing distributions are distinct from verified-delivery timing. No link capacity or application RTT is inferred.

`engine/cmd/mailaudit` is a bounded offline JSON verifier. It rejects unknown fields, malformed or trailing input, and structural audit failures. Exit 0 = valid and complete; 1 = valid but incomplete; 2 = malformed/unverifiable input or output error. It does not open a mailbox or launch a transport. The local fixture test `carrier/imap/mailaudit_test.go` collects actual TLS IMAP APPEND and exact READ timings using fixed ordinary text messages, with independent reader/writer connections. The two fixed cases produce the same four-message corpus (24,000 total literal bytes). Normal case: all four messages verified; injected committed APPEND without UID: three verified messages (9,502 bytes), one uncertain (14,498 bytes), four server-side stores and no retry. The audit correctly returns incomplete in the latter case. This is a fixed fixture test, not a general-purpose end-to-end traffic collector. Recorded source/receiver hashes are evidence from the local test and not remote attestation.

## Reproduction

Restore the archived toolchain into a fresh directory, source its env.sh, then from `engine/`:

```sh
go test -mod=readonly -count=1 -cover -v -timeout 90s ./...
go vet -mod=readonly ./...
go test -mod=readonly -race -short -count=20 -timeout 120s ./...
go build -mod=readonly -o /tmp/mailaudit ./cmd/mailaudit
/tmp/mailaudit < ../evidence/checkpoint9/mail-complete.json
/tmp/mailaudit < ../evidence/checkpoint9/mail-ambiguous.json # expected exit 1
```

Full test log: `evidence/checkpoint9/test.log` (140 top-level `Test` PASS lines); all eight test packages passed the 20-repeat short race suite; go vet passed. Coverage: qualification 90.0%, mailaudit CLI 83.3%, IMAP 85.5%, retention 89.5%, session 90.0%, estimate 93.9%, conductor 92.5%, qualcheck 79.4%. Actual raw receipts and separately computed verifier outputs are included in `evidence/checkpoint9/`. The prior checkpoint 8 full log is named `evidence/checkpoint8/full.log`.

## Outstanding gates

No complete IMAP transport, adaptive controller, end-to-end traffic collector, historical performance comparison or external provider qualification was implemented or qualified. No app/server/DNS integration. This is a local checkpoint; GitHub was not advanced. The new receipts validate ordinary local mailbox operations, not synthetic acceptance of the full transport. The offline evidence verifier cannot prove that arbitrary third-party records are genuine.

# Checkpoint 10 — unambiguous offline evidence and stopped local trials (2026-12-12)

Recovered checkpoint 9 from the supplied source and checked its SHA256SUMS. The archived Go 1.27.1 toolchain matches the outer SHA-256 `4ef012186c8d1cd078f60ce37fa16823af4ee20c4faf779d583ee28bc7519fba` and all four inner manifest entries. No dependencies were downloaded. Stage I remains accepted.

## Changes

- `engine/internal/strictjson`: bounded two-pass offline JSON decoding for `mailaudit` and `qualcheck`. Rejects duplicate keys at every object depth, including case and escaped-name variants, non-ASCII keys, invalid UTF-8 bytes, trailing input, unknown fields and excessive nesting. Existing ASCII evidence schemas remain supported; null semantics and required evidence are still enforced by the typed validators where applicable, not by this scanner. Input is buffered up to the existing CLI size limits (16 MiB and 128 MiB), so offline verifier peak memory and parsing cost increase; not an online engine hot path. The nesting cap of 64 is a conservative new verifier limit. No runtime network behavior is changed.
- `qualification/mailaudit.go`: add explicit `AppendNotAttempted` and confirmed-APPEND/unattempted-read cases. Require zero observation fields for skipped operations; all skipped APPENDs form a suffix, and a skipped read following a confirmed APPEND stops subsequent attempts. Keep planned workload unchanged. A skipped operation receives no verified bytes or latency sample. A confirmed write without a read remains in APPEND timing only. Existing complete and ambiguous outcomes remain compatible.
- `carrier/imap/mailaudit_test.go`: add a deliberately stopped local ordinary mailbox trial using the fixed 24,000-byte corpus. Cancel after the second confirmed write; only first message read, last two never attempted. Fixture-side observed storage count is two. Normal and ambiguous cases retained. No forwarding or adaptive transport policy added.

## Measured results

Normal: 4/4 verified (24,000 bytes), audit CLI exit 0. Ambiguous: 3/4 verified (9,502 bytes), one uncertain, exit 1. Stopped: 1/4 verified (218 bytes), two confirmed APPENDs, one skipped read, two skipped APPENDs, exit 1. Duplicate-key input: exit 2. Raw JSON and independent CLI outputs under `evidence/checkpoint10/`.

147 top-level tests passed (actual `--- PASS: Test` count), nine packages passed the 20-repeat short race suite, and `go vet` passed. The first combined verification invocation hit the outer tool timeout during the race build (no verdict); the subsequent full race invocation completed successfully, recorded separately in `race-retry.log`. Coverage: IMAP 85.0%, retention 89.5%, mailaudit CLI 79.2%, qualcheck 76.9%, conductor 92.5%, estimate 93.9%, strictjson 88.7%, qualification 90.2%, session 90.0%. The CLI coverage percentages decreased after delegating validation to the independently tested package. Full timed experiment included in the non-short suite. These are local correctness results, not historical transport performance.

Reproduction: from `engine/` with restored offline environment, `go test -mod=readonly -count=1 -cover -v -timeout 90s ./...`, `go vet -mod=readonly ./...`, `go test -mod=readonly -race -short -count=20 -timeout 120s ./...`. `go build -mod=readonly -o /tmp/mailaudit ./cmd/mailaudit`, then replay each `../evidence/checkpoint10/mail-*.json` on stdin.

## Outstanding gates

Full IMAP engine, adaptive Conductor, production integration, historical comparative qualification and field acceptance remain unestablished. No external provider tests, app/server integration or DNS integration. Local checkpoint, remote branch unchanged. The verifier validates structure and consistency, not authenticity of arbitrary records.

# Checkpoint 11 — atomic offline evidence decoding

Recovered checkpoint 10, verified all 273 parent manifest entries and exact offline Go 1.27.1 bundle (outer digest and four inner entries). Parent short suite passed. Strict JSON now rejects unpaired UTF-16 surrogate escapes, while preserving valid pairs and intentionally encoded replacement characters. Decode into a fresh typed value and publish it only on success; failed or incomplete records cannot inherit a previous object's fields. Existing typed validators remain responsible for required-field semantics. The extra linear scan is offline-only.

150 top-level tests passed, including three new parser tests. Strict JSON coverage 91.1%; go vet passed. The initial cold race build hit the outer timeout (no verdict); the subsequent 20-repeat short race invocation passed all nine test packages. Logs under evidence/checkpoint11. No full transport or performance qualification.

# Checkpoint 12 — complete planned-byte accounting for local mailbox audit

The fixed sequential mailbox audit now partitions the planned literal bytes into seven mutually exclusive outcomes (verified, uncertain APPEND, failed APPEND, skipped APPEND, skipped read, failed read, integrity failure). Corrupt receiver lengths do not inflate accounted workload; counts refer to planned literals. A changed observed UIDVALIDITY within the fixed trial is valid evidence, but no longer qualifies as complete stable-generation success; verified message counts are preserved. No production transport, allocation or protocol changes.

152 top-level tests passed, including two new audit tests; all nine test packages passed 20 repeated short race suites; go vet passed. Qualification coverage 90.3%. Replayed checkpoint 10's actual local observations with the new CLI: complete exit 0, ambiguous and stopped exit 1. This is replay, not fresh measurements. Raw verdicts and logs in evidence/checkpoint12.

# Checkpoint 13 — fail-closed durable ledger restoration

The reference bbolt backend now validates its version-1 JSON snapshot using the strict decoder and requires byte-for-byte canonical encoding as produced by the existing writer. Omitted fields (including Generations), duplicate keys, scalar nulls that would otherwise decode to zero, and noncanonical formatting are rejected, rather than potentially interpreting incomplete records as empty state. A malformed persisted snapshot remains unchanged after a failed open. Account, folder and session identity strings must be valid UTF-8 before persistence so JSON cannot replace invalid bytes and change identity on restart. This is format hardening, not a MAC, corruption recovery mechanism, provider operation or production retention optimization. Canonical encoding is a deliberately strict compatibility choice: manually edited or differently formatted snapshots fail closed; previously generated version-1 snapshots use the same writer. Additional parsing and encoding cost occurs at restore, not in the ledger's persistence hot path.

155 top-level tests passed, including three new durable-state tests; all nine test packages passed 20 repeated short race suites; go vet passed. Coverage: retention 89.1%, strict JSON 91.1%, qualification 90.3%, IMAP 83.9%, session 90.0%, estimator 93.9%, conductor evidence 92.5%, mailaudit CLI 79.2%, qualcheck CLI 76.9%. Logs under evidence/checkpoint13. The full tests include existing ordinary local TLS fixture operations. No actual historical throughput/RTT improvements, complete adaptive Conductor, full transport, provider/field acceptance, app/server integration or DNS integration have been established. Checkpoints 11–13 are local only; no remote commit was created in this turn.

# Checkpoint 14 — non-initializing local database restore (2026-12-12)

Recovered checkpoint 13 and verified all 288 entries of its SHA256SUMS. The existing offline Go toolchain reports Go 1.27.1; the original toolchain archive SHA-256 matches the expected digest. The parent short test suite passed.

## Changes

The reference bbolt backend now uses an exclusive create directly through the database opener for explicit new-account creation. Restore opens an existing file without O_CREATE, rejects empty files before bbolt can initialize them, and checks regular-file status, private permissions and descriptor identity against the original path metadata. Invalid UTF-8 account identities are rejected before creating any file. Three regression tests cover an empty restore, invalid create identity, and a symlink restore without modifying its target. The path must still be in a private, trusted directory; these checks do not claim protection against all concurrent filesystem modification or all forms of bbolt corruption. No mailbox operations, wire behavior, or transport scheduling were changed.

## Validation

158 top-level tests passed (actual PASS lines), all nine test packages passed 20 repeated short race suites, and go vet passed. Coverage: retention 88.9%, IMAP 85.5%, mailaudit 79.2%, qualcheck 76.9%, conductor evidence 92.5%, estimator 93.9%, strict JSON 91.1%, qualification 90.3%, session 90.0%. The modest retention coverage decrease reflects new defensive branches. Full test, vet, race and parent verification logs are in evidence/checkpoint14. Reproduction commands remain the same as checkpoint 13. This is a local reference-backend correctness improvement, not a full transport implementation or comparative RTT/goodput result. No app/server/DNS integration or remote commit. Stage I remains accepted.
