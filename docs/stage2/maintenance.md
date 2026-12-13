# Stage II · Planned account retirement

13 December 2026 · [Engine df04d046](https://github.com/Septonious/itom/commit/df04d0464f66711fb8e42fbea118907a472a5db3) · [Shared CI](https://github.com/Septonious/itom/actions/runs/49079029067) · [Combined qualification](results/df04d0464f66.md) · [Drain study 52017ddf](https://github.com/Septonious/itom/commit/52017ddf1823151317fb1b4f420c3a453eb773a6) · [TLS study 7027f220](https://github.com/Septonious/itom/commit/7027f2202bfb757b101f30bd01ac5ab3aac084d8)

**Leave planned restarts under explicit scheduler control.** A verified spare lets the caller close and reverify one account without admitting new work to it. A spare with a full queue cannot absorb another writer's load. The matched study found five additional failing schedules per restart arm. Choosing the least recently used writer shortened the median drain by 5 ms but never reduced the number of late writes in either direction.

## Contract

[BeginMaintenance and DrainReady](../../engine/conductor/maintenance.go) add no timer or network activity. They require the existing single scheduler. The caller must distinguish an optional restart from failure, generation replacement and mandatory retention limits.

1. Begin with a current revision, a usable owner, no other drains, the whole current grant set verified and a ready alternative in each direction on the affected device. No grant or demand changes. Both directions stop taking work on that owner.
2. Keep all four roles charged while either a command or a delivery ticket remains unsettled. DrainReady checks these obligations. The caller must still stop, join and release the actual workers before Joined. Ledger evidence survives independently.
3. Reserve the replacement, check the account, mailbox and generation, then independently verify fresh delivery before admitting traffic. The old owner cannot update the replacement. An uncertain writer or explicit failure during a planned drain requires a separate retry decision after join. A stale generation cannot mark its successor failed.
4. Do not infer service headroom from readiness. Keep optional work deferred when capacity is unknown. Required retirement and existing safety limits remain in force. No automatic retry or folder deletion.

## Same mailbox over local TLS

The [overlay](studies/reader/maintenance_tls_test.go) runs each direction separately. Two accounts consume eight actual loopback TLS roles. The spare has a synthetic readiness flag in the opposite direction. The fixture holds the first APPEND reply after the reader verifies its body. An early join and re-enabling that writer both fail. The other account completes the second data message before the reply is released. The old roles close and the charge falls from eight to four before the replacement starts.

The replacement keeps the cursor, ledger and generation. It rejects a foreign account, checks the two retained messages, verifies a fresh setup message and then delivers the third data message. Exactly four publications on the restarting account and two on the spare include three setup messages. All roles return to zero. The test uses an in-memory ledger. The [process recovery controls](process-pair.md) test a separate persistent ledger.

Local verified and ordered times were identical. Times in ms cover grant to independent receipt of each ordinary test message. Each row contains three samples, so p95 and p99 equal the maximum. They exclude setup and are unsuitable for network forecasts.

| Run | Attempts | Replies | Lost | Late | Min | Median | p95 | p99 | Max |
|---|---:|---:|---:|---:|---:|---:|---:|---:|---:|
| 1 up | 3 | 3 | 0 | 0 | 0.8090 | 0.8255 | 0.8427 | 0.8427 | 0.8427 |
| 1 down | 3 | 3 | 0 | 0 | 0.6789 | 0.8121 | 0.8381 | 0.8381 | 0.8381 |
| 2 up | 3 | 3 | 0 | 0 | 0.7133 | 0.7227 | 0.8169 | 0.8169 | 0.8169 |
| 2 down | 3 | 3 | 0 | 0 | 0.6727 | 0.7234 | 0.7357 | 0.7357 | 0.7357 |
| 3 up | 3 | 3 | 0 | 0 | 0.6765 | 0.6909 | 0.7033 | 0.7033 | 0.7033 |
| 3 down | 3 | 3 | 0 | 0 | 0.6323 | 0.6966 | 0.7439 | 0.7439 | 0.7439 |
| 4 up | 3 | 3 | 0 | 0 | 0.6989 | 0.7320 | 0.7485 | 0.7485 | 0.7485 |
| 4 down | 3 | 3 | 0 | 0 | 0.7269 | 0.9238 | 1.0077 | 1.0077 | 1.0077 |
| 5 up | 3 | 3 | 0 | 0 | 0.7103 | 0.7897 | 1.1642 | 1.1642 | 1.1642 |
| 5 down | 3 | 3 | 0 | 0 | 0.8130 | 0.9757 | 0.9972 | 0.9972 | 0.9972 |

## Equal-demand restart study

The [model](studies/maintenance_study_test.go) runs one device, eight accounts, up to 32 roles, eight logical sources per direction, 64 KiB units and the original flight limits. Each arm runs 40 duplex schedules across 1 ms and 250 µs grids, 40 and 45 ms store inputs, aligned and staggered writes, periods 19, 20, 21 and 27 ms and a 12 ms writer gap. The 40 ms store and 20 ms period also exercise 18 and 20 ms gaps.

Each 60-second offer has three 20-second cycles. At seconds 10 through 17 in each cycle, one account stops admitting new work. After both directions settle, a simulated join takes zero additional time. A replacement then waits a fixed synthetic 107 or 500 ms to become usable. These are model inputs. In one order the first account advances by one per cycle. In the other, the account with the oldest last grant across both directions goes first among those due. Each path has three interruptions. The reference has none. Every reference row matches the original exclusive-writer replay. All arms keep the full offered traffic.

| Arm | Misses | Attempts | Verified | Lost | Late over 200 ms | Lowest sliding 10 s Mbps |
|---|---:|---:|---:|---:|---:|---:|
| Steady | 4/40 | 1,822,208 | 1,822,208 | 0 | 36,984 | 154.875 |
| Fixed 107 | 9/40 | 1,822,208 | 1,822,208 | 0 | 191,847 | 154.875 |
| Oldest 107 | 9/40 | 1,822,208 | 1,822,208 | 0 | 191,849 | 154.875 |
| Fixed 500 | 9/40 | 1,822,208 | 1,822,208 | 0 | 196,991 | 154.875 |
| Oldest 500 | 9/40 | 1,822,208 | 1,822,208 | 0 | 196,992 | 154.875 |

[All 400 directional rows](results/52017ddf1823-delivery.csv) include write, observer, service and queue distributions. [All 3,840 intervals](results/52017ddf1823-drains.csv) include elapsed drain and total unavailability. These drain durations in ms exclude setup. Each includes sampling at the next simulation step.

| Order and setup | Count | Min | Median | p95 | p99 | Max |
|---|---:|---:|---:|---:|---:|---:|
| Fixed 107 | 960 | 96.5 | 129 | 149 | 155.5 | 166 |
| Oldest 107 | 960 | 97.25 | 124 | 141 | 147.5 | 152 |
| Fixed 500 | 960 | 96.5 | 129 | 149.5 | 156 | 166 |
| Oldest 500 | 960 | 97.25 | 124 | 141 | 147.5 | 152 |

### Why a high rate concealed a large delay

With eight streams writing every 20 ms, demand is 400 units/s or 209.7152 Mbps per direction. At a 20 ms minimum command spacing, eight writers can start at most 400 units/s in steady state. Losing one temporarily reduces the ceiling to 350. Returning to 400 leaves no sustained surplus to repay the backlog. At a 12 ms gap the spacing limit alone allows 666.7 units/s. Byte credit, verification and other limits still apply. A minimum throughput check cannot stand in for a latency check.

Two aligned examples at a 40 ms store and 20 ms period follow. The 12 ms example uses the 1 ms grid and the 20 ms example uses the 250 µs grid. Compare arms within each example. Timings are from application offer to verified receipt in ms, including queueing. The final column is the lowest rolling 10-second rate after 5 seconds.

| Gap | Arm | Direction | Attempts | Replies | Lost | Late | Min | Median | p95 | p99 | Max | Mbps |
|---|---|---|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|
| 12 | steady | up | 24000 | 24000 | 0 | 0 | 119 | 139 | 164 | 165 | 165 | 209.296 |
| 12 | steady | down | 24000 | 24000 | 0 | 0 | 119 | 140 | 165 | 165 | 165 | 209.296 |
| 12 | fixed107 | up | 24000 | 24000 | 0 | 0 | 119 | 140 | 164 | 165 | 168 | 209.243 |
| 12 | fixed107 | down | 24000 | 24000 | 0 | 0 | 119 | 140 | 165 | 165 | 169 | 209.243 |
| 12 | fixed500 | up | 24000 | 24000 | 0 | 0 | 119 | 140 | 164 | 167 | 168 | 209.243 |
| 12 | fixed500 | down | 24000 | 24000 | 0 | 0 | 119 | 140 | 165 | 167 | 168 | 209.243 |
| 20 | steady | up | 24000 | 24000 | 0 | 0 | 117.5 | 141 | 168 | 168.5 | 168.5 | 209.296 |
| 20 | steady | down | 24000 | 24000 | 0 | 0 | 117.5 | 142.5 | 167.5 | 168.5 | 168.5 | 209.296 |
| 20 | fixed107 | up | 24000 | 24000 | 0 | 19320 | 117.5 | 400.5 | 801.5 | 828.5 | 843 | 204.577 |
| 20 | fixed107 | down | 24000 | 24000 | 0 | 19323 | 117.5 | 400 | 801.5 | 829 | 843 | 204.577 |
| 20 | fixed500 | up | 24000 | 24000 | 0 | 19892 | 117.5 | 847.5 | 1989.5 | 2012.5 | 2021.5 | 196.293 |
| 20 | fixed500 | down | 24000 | 24000 | 0 | 19892 | 117.5 | 848 | 1989.5 | 2012 | 2021 | 196.293 |

## Verification and limitations

The first implementation hid an uncertain command during retirement. TestMaintenanceFailure caught it and the implementation now keeps explicit failure evidence until an authorized retry. The initial test-first build lacked the new methods and a later fixture needed an addressable plan for a pointer receiver. The first TLS inventory assertion counted only payload. Two 1,024-byte bodies occupied 2,372 literal bytes including headers. The corrected check reconstructs each full literal.

Targeted checks included 20 normal repetitions, shuffled race tests, vet and allocation controls. Five final race repetitions per TLS direction and three process-pair race repetitions passed. The clean shared run passed 19 checks with 386 tests and eight fuzz seed suites. All 23 raw log hashes for both df04d046 and 22ca3752 verified. All 4,284 transition records and the shared home, sensitivity and cellular results matched. Four independent CSVs matched byte for byte. Fixed missed 6/84, additional 0/24, alternating 4/24 and exclusive writers 137/288. The 1,440-row vacancy comparison also matched the [previous coverage table](results/5fa0e8a3d13c-coverage.csv). Nine malformed drain transcripts were rejected. The exploratory and clean summaries agreed.

| Evidence | SHA-256 |
|---|---|
| Clean restart model log | `3a1eed767e4d7cc02a33e09b8fb8f862ca4fef8adceca3aae2fdb1b6371c1b63` |
| Clean TLS study log | `f4c4757c611fe64207e122f4b966b616ff2e9e1b9e114b9193797f7c56fbb2df` |

## Reproduction

Use clean checkouts of df04d046 for qualification and vacancies, 52017ddf for the model and 7027f220 for TLS. Set OUT to a fresh directory outside the repository. The qualification and restart study return status 1 for complete failing demand. The other commands must pass.

```sh
GOMAXPROCS=2 python3 -B scripts/stage2/qualify.py --with-demand --out "$OUT/qualification"
GOMAXPROCS=1 python3 -B docs/stage2/studies/vacancies.py --out "$OUT/coverage"
GOMAXPROCS=1 python3 -B docs/stage2/studies/maintenance.py --qualification "$OUT/qualification" --out "$OUT/drains"
python3 -B docs/stage2/studies/reader/recheck.py --maintenance
python3 -B docs/stage2/studies/reader/recheck.py --process-pair
```

No provider traffic, wire change, default restart policy, production integration or field acceptance follows from these tests.
