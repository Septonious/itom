# ITOM 2.0 Stage 2 — independent audit, 2026-12-12

## Scope and provenance
- Reviewed `work-2.0-stage2-recheck` at `e87a5e7cf980b5db3d932c380eeb246a5fa6fe3d`, 12 commits ahead of `0a5e2806abe10874f65269e88a36f61c2d391a13`. Previous qualification branch is still at the latter handoff commit.
- Recovered CP14 archive SHA256 `119eab89b4f98a650b5e875188b9b4534b70e21990a41c3b7ffa827dc99584be`, all 294 manifest entries verified.
- Restored Go 1.27.1 offline archive SHA256 `4ef012186c8d1cd078f60ce37fa16823af4ee20c4faf779d583ee28bc7519fba`; inner checksums passed, offline module verification passed for both snapshots.
- Reconstructed the published Go module from verified CP5 files and the actual GitHub diff and files. Complete engine tree matches `737b8e06db4b62594d95f2601eace9921e943ce9`; pinned 117-file go-imap fork tree matches `298b5a705cedb62ac6c6636608d72dcaaee6c286`. Direct git clone in the container was unavailable due to DNS; this alternative is byte-verified, not an approximate reimplementation. No repository changes or live provider tests performed.

## Fresh qualification results

| Test | CP14 | Recheck |
|---|---|---|
| Top-level Test functions passed | 158 | 123 |
| Fuzz seed-suite functions passed | 2 | 2 |
| Offline module verification | Pass | Pass |
| go vet | Pass | Pass |
| 20 repeated short race suites | Pass | Pass |
| Full non-short race run | Not repeated in this audit | Pass |
| Full live transport / historical performance | Not qualified | Not qualified |

The full recheck suite includes the published 384-seed virtual-link cases, both directions, and local TLS tests. The TLS independent receiver test verified 96 bodies / 98,304 useful bytes; operation-time min 20.508 ms, median 43.556 ms, p95 85.750 ms, p99/max 87.209 ms. These are local fixture observations, not application RTT, network throughput or historical RC comparison. The virtual link has no actual IMAP, TCP, cryptography, concurrent duplex workload or retransmission model; passing its relative assertions is not the Stage II practical/strict gate.

## Source reconciliation
66 CP14 engine files, 49 recheck files: 32 identical, 13 changed, 21 CP14-only, 4 recheck-only. The recheck did not import CP6–14; the differences are parallel development, not intentional removals from CP14.

The new Flight module and tests establish fixed-grant directional admission, but do not implement a unified runtime Conductor driven by the full NetworkModel. The CP14 size-conditioned timing and capacity model, strict JSON verifier, demand accounting, paired evidence comparison, mail audit, qualcheck and mailaudit commands are absent in the recheck. Both branches retain ordinary mailbox operations and reference retention/session components. The durable storage safeguards were largely independently reimplemented on the recheck; CP14 retains the stricter general JSON decoder and additional corruption/restore tests. The new branch also changes descriptor reuse and exact duplicate receipt/terminal proof persistence.

## Independently reproduced gaps

Six extra local audit checks were run on an isolated copy of CP14 (not included in its original test count). Five tests directly corroborate recheck corrections; all five fail CP14, pass on the reconstructed recheck implementation. The sixth confirms a remaining integration issue in CP14's strict comparison path.

| Check | CP14 | Recheck |
|---|---|---|
| Account interval totals must reconcile to receiver totals | Fail | Pass |
| Reject successful exchange entirely during total outage | Fail | Pass |
| Reject impossible exchange despite deadline after outage | Fail | Pass |
| Freshness must reflect retained measurement | Fail (reports age 0 instead of 500 ms) | Pass |
| Exact repeat receipt must not commit another durable snapshot | Fail (4 -> 5 writes) | Pass |
| Strict paired comparison rejects contradictory account totals | Fail | Not present on recheck |

The last finding matters during reconciliation: `CompareObservedCampaign` uses `InspectFixedGrant` directly, rather than `GateFixedGrantCampaign`, so importing the newer gate alone does not establish this invariant for paired comparisons. Account totals must be interpreted consistently with the chosen receiver accounting boundary; any earlier-phase drain credit must be explicitly classified rather than silently misattributed. Preserve failed-but-complete baseline evidence, reject malformed/inconsistent evidence on either side. Both storage variants still require a trusted private directory; neither promises recovery from arbitrary file corruption.

## Stage II architectural review
The uploaded original Claude plan (ITOM-2.0-PLAN.md, sections 2, 4, 5 and 6) calls for session identity, one Conductor, carrier ownership, passive estimation, security/wire boundaries and comparative acceptance. The revised three-stage order controls: UI8 complete; IMAP-only work remains Stage II; DNS/classification deferred until IMAP field acceptance.

Remaining gates: reconcile the two verified source histories; preserve all correctness and audit coverage; independently review end-to-end authentication, ownership, cancellation/recovery and privacy; collect independently verified real endpoint workload and physical cost evidence; reproduce matched historical tests with correct source provenance; pass practical and strict acceptance separately, then review client/server integration and field acceptance. No evidence yet certifies the complete production engine, live provider capacity, actual application RTT or goodput, concurrent multi-device admission, device energy, or signing continuity. Do not equate existing local or virtual test passes with those results.

## Reproduction
With the verified offline Go toolchain and module cache, run in each standalone engine directory (adjacent local go-imap fork must match):

```
go mod verify
go test -mod=readonly -count=1 -cover -timeout 120s -json ./...
go vet -mod=readonly ./...
go test -mod=readonly -race -short -count=20 -timeout 180s ./...
```

Full recheck race run: `go test -mod=readonly -race -count=1 -timeout 180s ./...`. Raw logs, exit codes, exact file inventory and the additional independent test outcomes accompany this report. Stage I remains accepted; Stage II remains unqualified. No changes were pushed.
