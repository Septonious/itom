# Stage II · profile allocation and live handoff on loopback

13 December 2026 · [Architecture](../ITOM-2.0-PLAN.md) · [Prior recovery test](recovery-capacity.md) · [Results](results/README.md)

**Keep these as opt-in standalone components.** Substage G now has a bounded allocator, a single scheduler for partial plans, per-device flights and a four-role session acquisition. H has a two-user TLS handoff test alongside the fixed-grant pair. The independent latency failures remain open. The allocator does not establish any provider socket limit, open a production connection, change authentication, or provide a deployment policy.

## Tested revisions

| Source | Change | Targeted evidence | GitHub |
|---|---|---|---|
| [675841c5](https://github.com/Septonious/itom/commit/675841c5fa492cc48f53fa60d87fbfdd30249b8b) | [Allocation](../../engine/conductor/accounts.go) | 4,096 small-profile cases checked against exhaustive placements, 500 deterministic demand and budget changes, 5-user and maximum-size stress | [CI](https://github.com/Septonious/itom/actions/runs/49054471723) |
| [dae5a7d3](https://github.com/Septonious/itom/commit/dae5a7d3ab09d622ac5e3d5e34f76463d2abb9cf) | [Plan application](../../engine/conductor/profile.go) | 3,000 steps across 20 devices, independent socket census, stale events, revision exhaustion and rotation. Five race repeats | [CI](https://github.com/Septonious/itom/actions/runs/49054716153) |
| [978bfc5c](https://github.com/Septonious/itom/commit/978bfc5cfe719619947cc495f8eae2a22e3b64e7) | [Device flight](../../engine/conductor/device.go) | Both callback orders, revoked and replaced grants, failed command and sibling direction. Ten race repeats and three TLS pair repeats | [CI](https://github.com/Septonious/itom/actions/runs/49054923985) |
| [ea6b90d9](https://github.com/Septonious/itom/commit/ea6b90d959293b92a884b3bc47b4d3d0869cca15) | [Account lease](../../engine/session/account.go) | Partial conflicts with each role, concurrent acquisition, join across epoch rotation and parent cancellation. Session tests plus 25 targeted race repeats | [CI](https://github.com/Septonious/itom/actions/runs/49055059992) |
| [3ea084b0](https://github.com/Septonious/itom/commit/3ea084b0b64f9bac319aa1d9e31a767411a67fe1) | [Two-user handoff](../../engine/carrier/imap/profile_handoff_test.go) | Ten clean TLS repetitions and five joint race repeats. [Full report](results/3ea084b0b64f.md) · [Manifest](results/3ea084b0b64f.json) | [CI](https://github.com/Septonious/itom/actions/runs/49055236331) |

## Decisions and limits

A profile has fixed local inventory indices. The caller authenticates each session, binds its device slot and increasing generation, authorizes the account mask and supplies both the total and per-account socket budgets. Reuse of a slot after disconnect requires a newer generation. Never convert a user count or a local bit mask into authorization. The 10-user, 50-device, 20-account array bounds are implementation limits. The design case is five users and twenty devices. A grant charges four roles at the modeled endpoint. Separately account for any other sockets, endpoints or profiles touching the same provider.

1. Assign primary slots first. Give the next slot to a user with the fewest assignments, then a less-served device. Stable device slots resolve ties. A constrained device can displace another through a chain of eligible mailboxes without reducing an earlier participant's count. Preserve valid owners where feasible, then fill lower free indices in device order. Two equal requests for four slots on an empty profile receive 1–4 and 5–8.
2. Only requests with explicit sharing permission may borrow unused socket capacity on occupied accounts. No duplicate grant within one device. Keep primaries stable during this pass. The small exhaustive oracle establishes maximum primary count only for its enumerated graph family. This is a deterministic snapshot policy. It does not prove global optimality across both passes or time fairness when permanent demand exceeds capacity. A repeatedly tied device can wait indefinitely. Do not introduce periodic eviction to hide that limitation.
3. Publish a versioned plan on the scheduler. Each reservation, readiness change, retirement acknowledgement or new plan invalidates earlier decision snapshots. Eligible owners survive a new plan without restarting. A failed owner is excluded on reconciliation until explicitly retried after join, or replaced by a new generation. A plan grant is distinct from starting, usable and draining ownership.
4. Charge sockets before startup. Acquire all local roles as a unit. Verify independent delivery before marking ready. On an account revocation, retire both writers in the same scheduler turn. Existing receipt and command liabilities still require separate callbacks. Join the actual workers and release the session lease before acknowledging the join to the profile. A timeout cannot prove this. The caller must fence admission on lifecycle cancellation and reconcile any acquisition failure.
5. A draining mailbox cannot pass to a new owner. An unrelated mailbox can proceed within the budget. A device rotation additionally fences all prior generation owners until joined and requires detaching the old flight. Never recreate the account inventory underneath a bound flight.

At 43 sockets, ten complete grants fit and three sockets are unusable. In the test, one user controls 16 devices and the other four have one each. Every user receives two grants. The 640-socket test verifies arithmetic for 20 × 8 × 4 with explicitly sufficient artificial limits. No such connections were opened.

## Handoff fault and corrective work

Two device lifecycles start with three mailbox accounts and 12 real local TLS connections. Each uses an isolated per-device fixture folder. Hold one APPEND completion after publication. While its old owner drains, the two unaffected accounts exchange verified text. The independent reader sees the body before the original tag is returned. Neither the receipt alone nor a stale callback releases the account. After worker join, roles fall from 12 to 8 and then return to 12 on the replacement. Final cleanup returns to zero. This tests correctness. It provides no latency or throughput qualification, no authenticated wire format and no evidence about provider isolation.

* The first planner draft allocated 832 B in two heap objects per decision. Assigning temporary pointers at the call site removed those escapes. A clean benchmark at `675841c5` on AMD EPYC 9V74 with Go 1.27.1 and GOMAXPROCS 2 returned 22,664 / 22,067 / 22,040 ns for 5 users, 20 devices, 15 accounts and two copies. At 10 users, 50 devices, 20 accounts and 50 copies it returned 219,704 / 209,110 / 215,394 ns. Both reported 0 B and 0 allocations per decision. These are planner costs only.
* A test initially took the address of a temporary plan value and failed compilation. The test now holds a snapshot. An early drain rule would have unnecessarily blocked a different mailbox during same-generation recovery. The regression test permits this replacement within budget and still fences generation changes.
* Static analysis flagged unclear cancellation ownership in the grouped role acquisition. The group now retains the cancellation function explicitly.
* The first two TLS runs failed because the fixture attempted to register INBOX. The ledger correctly forbids this. The revised fixture provisions a second dedicated test folder. Five attempts then encountered a pacing hold. The test now honors the absolute retry offset and rejects other grant failures. No retention rule or pacing guard was relaxed.

## Reproduce

Use clean source `3ea084b0b64f9bac319aa1d9e31a767411a67fe1`. Keep the complete [workflow](workflow.md) and independent demand verdicts distinct.

```sh
go -C engine test -mod=readonly -count=10 -run '^TestProfileMailboxHandoff$' -v ./carrier/imap
go -C engine test -mod=readonly -race -count=5 -run '^Test(Profile|Accounts|AccountLease|Device)' ./session ./conductor ./carrier/imap
python3 -B scripts/stage2/qualify.py --with-demand --out "$OUT/handoff"
```

To reproduce the allocation benchmark on `675841c5` use `go -C engine test -mod=readonly -count=3 -run '^TestAccounts' -bench '^BenchmarkAccounts' -benchtime=500ms ./conductor`. Different host load can change elapsed time.

### Combined verification

The clean combined runs for 3ea084b0, 016bafd4 and 2b68cb1d passed all 19 shared checks. Independent verdicts stayed open with 6/84 fixed, 0/24 additional, 4/24 alternating and 141/288 writer cases missing. The combined command returned 1. We checked all 23 log hashes per run and compared the home, cellular and sensitivity tables and 4,284 transition records with 13a02ad9. All matched. The four independent CSVs matched the earlier combined run. CI runs the shared checks only.

See [variable demand and setup costs](account-control.md) for the separate policy study.
