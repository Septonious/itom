# Stage II · Device access to a first account

13 December 2026 · [Tested commit 76bb5e04](https://github.com/Septonious/itom/commit/76bb5e0401e400202f1d36064e60b976a851c1c3) · [Shared and independent campaign](results/76bb5e0401e4.md) · [Manifest](results/76bb5e0401e4.json) · [Actions](https://github.com/Septonious/itom/actions/runs/49068741822)

**Keep the new planner optional.** In a controlled turnover case, the existing planner gave five devices all 200 grants. The new planner gave each of twenty devices ten turns. Across 92,000 scripted decisions the candidate started 5.2% fewer account owners, and unchanged participants lost their last assignment twice instead of 518 times. Some schedules served fewer devices. Neither policy guarantees a deadline for a waiting device.

## One scheduler, two tie policies

[Original matching](../../engine/conductor/accounts.go) · [Profile transitions](../../engine/conductor/profile.go) · [Optional waiting order](../../engine/conductor/queue.go) · [Original profile contracts](profiles.md)

`NewProfile` and `PlanAccounts` retain their device-index tie policy. `NewQueuedProfile` uses the same profile, matching procedure, physical budgets, authorization, retry gates, generation fencing, worker join and receipt accounting. No production caller selects it. The change operates on desired first assignments. A plan is never proof that a device can send data.

1. Keep user grant count first and device grant count second. A new comparison runs only when two devices have no assignment yet in this pass or its base and their user totals are equal.
2. Favor a still eligible primary. Among other tied requests, prefer one whose authorized set can use a mailbox unclaimed at the beginning of this pass. This is an estimate of displacement cost. The matching procedure still enforces distinct accounts, capacity and permissions.
3. Among comparable requests, prefer previous eligible borrowers and then the earliest waiting revision. Equal waiting revisions retain device-index order. No change to sequential packing.
4. Record the successful planning revision for an eligible unserved request. Maintain it only across the same generation with overlapping permission. Zero demand, complete loss of eligibility, a new generation or an assignment ends that wait. A stale or rejected plan does not update the queue.
5. No elapsed-time eviction or polling. One fixed array of fifty uint64 values adds 400 bytes of logical state per opted-in profile. A waiting request may still be constrained by other people's leases or lack of a compatible unclaimed account. The fallback never authorizes access to a mailbox during its drain.

The scheduler records when an assignment was planned. Time until usable service also includes lease acquisition, startup and authenticated verification. The waiting statistic below counts consecutive eligible decisions without an assignment in the same generation. A decision has no implied wall duration.

## Reproduction of starvation

[First-grant, stale-plan, retry, rebind, drain and exhaustion tests](../../engine/conductor/queue_test.go)

Five users each request eight grants on four devices. Fifteen accounts are available with a total of 23 socket roles, enough for five complete owners at four sockets each. Neither policy can use the three spare roles. For 40 rounds each winning device starts, verifies, stays stable across three unchanged plans, then voluntarily advances its own generation. Its previous owner must join. Each user receives one grant per round.

| Policy | Slots 0–4, each | Slots 5–19, each | Distinct winners | Total grants |
|---|---:|---:|---:|---:|
| Device index | 40 | 0 | 5 | 200 |
| First-grant queue | 10 | 10 | 20 | 200 |

A second case leaves an actual reservation in drain across a plan. Its successor must wait for the join. A failed replacement remains excluded until explicitly retried. A stale revision, a fabricated retry, authorization removal and a generation change cannot transfer queue position to a different owner.

## Comparative campaign

[Executable schedule](../../engine/conductor/turnover_test.go) · [Per-group counts](results/76bb5e0401e4-grants.csv)

Both policies replay the same independent PCG inputs in each group. Five users, twenty devices, fifteen accounts, up to two grants per account, explicit sharing and fixed total budgets per seed. Every decision either rotates one generation, changes one authorization mask, toggles sharing, sets a target of 0–15 or leaves demand unchanged. The test runs the actual profile reservation, verification and join methods with prompt simulated callbacks. Each decision is also repeated without a demand change. The duplicate must retain the exact plan and produce no drain. All accounts drain at the end of each trace.

| Key | Seeds × steps | Complete-grant budgets | Starts, stable → queue | Removed from unchanged devices | Lost last grant | Longest wait, decisions |
|---:|---|---|---:|---:|---:|---:|
| 43201 | 16 × 1,000 | 6–21 | 5,516 → 5,058 | 1,695 → 1,197 | 98 → 2 | 487 → 245 |
| 753351 | 32 × 1,250 | 4–27, then 4–11 | 14,702 → 14,000 | 4,667 → 3,954 | 206 → 0 | 966 → 264 |
| 991347 | 24 × 1,500 | 3–26 | 14,407 → 13,756 | 4,912 → 4,238 | 214 → 0 | 658 → 281 |

| Key | Sum of granted accounts across decisions | Device decisions with service | Unserved device decisions after ten consecutive misses |
|---:|---:|---:|---:|
| 43201 | 215,969 → 215,969 | 203,988 → 204,109 | 86,086 → 70,286 |
| 753351 | 539,606 → 539,639 | 466,465 → 466,369 | 252,093 → 216,660 |
| 991347 | 521,502 → 521,501 | 449,833 → 447,962 | 194,908 → 167,111 |

The last group lost one grant and 1,871 served device decisions (0.42%). Across all groups there were 32 net additional grants and 1,846 fewer served device decisions. A device with two grants counts twice in the first metric but only once in the second. These results do not establish that one choice is uniformly better. The test guards coverage at the observed candidate levels as well as reductions in turnover and long waits. Every start had a matching join. No time, socket traffic or throughput is inferred from these simulated callbacks.

### Decisions during development

An initial rank-by-age experiment removed 2,650 still-authorized same-generation assignments in the first group versus 2,023 for the existing planner. This broader measure includes devices whose demand changed. The selected preference for otherwise unclaimed capacity reduced that number to 1,535. The initial exploratory wait counter did not reset on rebind. Discard that counter. The final comparison resets when generation changes and uses matched schedules.

Reusing both primary and borrowed preferences without distinguishing them destabilized 254 repeated plans. Removing the primary distinction destabilized 530. Favoring current availability alone produced 1,559 removals and 203,835 served device decisions. Comparing unclaimed accounts at the beginning of the pass produced 1,535 removals and 204,109 served device decisions. Combining both checks gave the same counts, so only the unclaimed check remains. The next two groups tested the chosen comparison on different inputs.

Seven clean benchmark repetitions at GOMAXPROCS 2 with a fixed 43-socket budget measured median reconciliation costs of 2,229 ns for the existing planner and 2,377 ns for the candidate. Both measured zero allocations per reconcile. This is an additional 148 ns per profile decision, excluding construction. It runs on a scheduling decision, never per application packet.

### Verification and limits

Focused tests ran before each integration. Ten race repetitions covered both first-grant behavior and the existing profile and matching tests. A separate temporary overlay replaced the constructor in the old profile, TLS startup and TLS handoff fixtures. Three race repetitions of the TLS group and five of the profile, device and competing-stream group passed. The overlay is distinct from the unmodified shared result. Delayed production leases and device energy remain unmeasured. The controlled equal-turn result depends on voluntary release. Do not treat it as a general starvation bound.

```bash
go -C engine test -mod=readonly -count=1 -v -run '^Test(Queued.*|GrantTurnover)$' ./conductor
go -C engine test -mod=readonly -race -short -count=10 -run '^Test(Accounts|Profile|Queued|StreamCompeting)' ./conductor
go -C engine test -mod=readonly -count=7 -run '^$' -bench '^BenchmarkProfileFirstGrants' -benchmem -benchtime=200ms ./conductor
python3 -B scripts/stage2/qualify.py --with-demand --out "$HOME/itom-grant-qualification"
```

The shared workflow passed locally and on Actions. All 23 local log hashes were verified. The home, sensitivity and cellular sections, 4,284 transitions and all four independent CSVs matched 11f3882c. The combined exit code was 1 with the same 6/84 fixed, 0/24 additional, 4/24 alternating and 141/288 exclusive writer misses. There is no new latency or speed qualification.

Preserve the original allocator and fixed account groups. The next useful integration is delayed, failed and interrupted starts on the mixed 20-device campaign, counting verified usable time and the delays to first delivery. The existing one-device and two-device TLS checks cannot replace that campaign.
