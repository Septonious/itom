# Stage II · Duplex evidence and admission limits

13 December 2026 · [Tested engine](https://github.com/Septonious/itom/commit/22ca37524058e1b43370cf9b08eb07446a02202d) · [Combined result](results/22ca37524058.md) · [Shared Actions](https://github.com/Septonious/itom/actions/runs/49077664377) · [Study source](https://github.com/Septonious/itom/commit/ea2faf7fd58936c4d5367ec932beb5c4e408000e)

**Keep the acceptance clocks and the existing pacing policy.** The controller handled two duplex users, including an unconfirmed command and an observation gap. With all writers available the dominant constraint on late writes was the 4 MiB directional budget. During a common interruption the backlog frequently outlasted the interruption itself. Changing internal clock rounding affected scores, but 132 of 288 cases still missed, including every common interruption.

## Duplex recovery

[The new loopback test](../../engine/carrier/imap/profile_duplex_test.go) uses two devices, one flight and estimator per device, distinct bodies in both directions and one account per direction. It starts all four APPENDs before reading any of them. Each of three windows has independently verified upload and download. The fixture runs on the local clock with no simulated path delay. It checks decisions and accounting. The sample is too short for a performance claim.

* Device 0 loses the second upload tag after the reader verifies that body. The application receives it once. The unknown publication UID and exact receipt UID remain as separate evidence. The owner retires, all four roles stay charged until joined, a spare is verified and the third upload succeeds without a repeat. The other direction retains its original owner.
* Device 1 omits its first download counter. The controller reports insufficient evidence both for that window and for the next counter spanning two windows. A fresh third window restores normal decisions. The missing sample produces no zero-rate input and no account move.
* The target is two for each device. Four owners together never exceed 16 roles. At the end all roles are joined. There are 12 verified data messages, one lost command confirmation and five setup publications across five local servers.

Verified and ordered times coincide for each individual stream. Clean regression timings in ms follow, with nearest-rank statistics. An unknown command outcome is not a lost verified body.

| Stream | Attempts | Replies | Lost | Late | Min | Median | p95 | p99 | Max |
|---|---:|---:|---:|---:|---:|---:|---:|---:|---:|
| Device 0 up | 3 | 3 | 0 | 0 | 0.409 | 0.873 | 2.715 | 2.715 | 2.715 |
| Device 0 down | 3 | 3 | 0 | 0 | 0.141 | 0.322 | 1.318 | 1.318 | 1.318 |
| Device 1 up | 3 | 3 | 0 | 0 | 0.251 | 0.425 | 1.526 | 1.526 | 1.526 |
| Device 1 down | 3 | 3 | 0 | 0 | 0.465 | 0.977 | 1.830 | 1.830 | 1.830 |

The fixture covers simultaneous use of separate authorized accounts. It does not demonstrate both directions sharing a single physical mailbox or independent authenticated processes. The latter remain separate work.

## Where the queue waits

[All observed combinations](results/ea2faf7fd589-limits.csv) · [Observer](studies/limits_test.go) · [Checks](studies/limits.py) · [Earlier write attribution](admission-delay.md)

The [read-only overlay](studies/limits_internal_test.go) inspects each grid immediately after dispatch. It records whether a whole 64 KiB write fits the hard credit ceiling and adaptive limit, whether pacing permits another full unit, and whether a ready writer has both command and receipt space. Multiple concurrent limits form a single row. Current state classifies each grid until the next observation. This measures exposure to a limit, not how many milliseconds would be saved by removing it.

For write i let R be its release, G its first grid at or after R, A its admission, and P the preceding admission in FIFO order. The first-grid rounding is G − R. Time waiting at the front is A − max(G, P). All grid waiting is A − G. A blocked grid with ten outstanding offers adds one interval to the front column and ten intervals to the all-writes column. Summing those columns together would double-count. Columns prefixed `late_` use only writes whose ordered delay exceeds 200 ms. The Go observer independently reconciles the total time and the front time of both populations against the complete admission timeline. The Python checks independently reconstruct initial grid rounding from the offer schedule, require the full writer and stream census and compare all 576 original directions.

The table shows shares of accumulated waiting time for **late writes**, including time behind the front of the queue. Each row uses the sum of wait times in that group as its denominator. A command is occupied when every available writer is already executing a command. Percentages use the whole campaign for that group, not averages of trial percentages.

| Writer condition | Credit only | Credit plus another limit | Pacing only | Occupied only | Occupied plus pacing | None ready, with or without pacing | Initial rounding |
|---|---:|---:|---:|---:|---:|---:|---:|
| No pause | 70.34% | 28.12% | 1.00% | 0.12% | 0.18% | 0% | 0.24% |
| One paused | 68.51% | 27.16% | 0.97% | 1.83% | 1.31% | 0% | 0.23% |
| Common pause | 17.31% | 18.70% | 0.56% | 24.36% | 36.30% | 2.70% | 0.08% |

Pacing alone accounts for over half of all head stalls by duration, yet only 0.61% of the accumulated wait for late writes. Broadly shortening the interval would change the frequent short waits and leave the largest constraints in place. With 20 ms occupancy and 20 ms between groups of eight, the ideal issuing rate is 8 / 0.020 = 400 writes/s. The offer is also 400 writes/s. A common interruption leaves no spare service to drain its backlog during the constant-load interval. The short time recorded with zero ready writers excludes the subsequent queue behind occupied writers.

## Publication clock sensitivity

[All directional distributions](results/ea2faf7fd589-delivery.csv) · [Publication counts](results/ea2faf7fd589-relay.csv) · [Test overlay](studies/publication_test.go)

In the original simulation each of four legs is observed on the endpoint clock. In this supplemental comparison, release the second and fourth legs at the exact simulated publication times of the preceding legs. Preserve order of equal times, shared access serialization, both publication delays, command occupancy, outages, offered writes, observer traffic, sink sampling, final confirmations, decisions and admission grids. The relay rejects stale events and any unexpected intermediate arrival that would require an earlier endpoint observation. Each leg has 13,473,280 publication events including the observers in both directions. These times measure simulated rounding under an alternative model. No endpoint or provider implementation changed.

| Grid | Original misses | Supplemental misses | Original late | Supplemental late |
|---|---:|---:|---:|---:|
| 1 ms | 71/144 | 66/144 | 321,772 | 251,506 |
| 250 µs | 66/144 | 66/144 | 234,100 | 228,356 |
| Both | 137/288 | 132/288 | 555,872 | 479,862 |

Both confirmed all 13,335,040 writes, losing zero. Five cases flipped to passing, none to failing. Without pauses the missed count fell from seven to six out of 64. With one paused writer it fell from 18 to 14 out of 112. All 112 common pauses still failed. The worst sliding ten-second directional delivery rate across the matrix was 153.249 Mbps in both experiments. Forty directional rows had more late writes and 92 had higher p95, all at 250 µs. Treat the change as sensitivity evidence only. It changes the assumptions behind the [original clocked lower bound](refill.md).

These examples show ordered write delay in ms. A is staggered upload, 1 ms grid, 45 ms publication, 19 ms group, 12 ms writer occupancy and no pause. B is aligned download, 250 µs grid, 40 ms publication, 20 ms group, 19 ms occupancy and a 107 ms common pause.

| Trial | Attempts | Verified | Lost | Late | Min | Median | p95 | p99 | Max |
|---|---:|---:|---:|---:|---:|---:|---:|---:|---:|
| A original | 25,256 | 25,256 | 0 | 5,551 | 129 | 155.625 | 220.875 | 227.875 | 231.125 |
| A supplemental | 25,256 | 25,256 | 0 | 3,302 | 128 | 148.125 | 209.625 | 217.875 | 222.875 |
| B original | 24,000 | 24,000 | 0 | 1,191 | 117.5 | 138.5 | 200 | 256 | 269.5 |
| B supplemental | 24,000 | 24,000 | 0 | 1,287 | 117 | 138 | 203.75 | 256.5 | 269.75 |

## Reproduction

Use a clean [22ca3752](https://github.com/Septonious/itom/commit/22ca37524058e1b43370cf9b08eb07446a02202d) checkout and a fresh absolute `OUT` outside the repository. Use the pinned Go toolchain. Run each command separately. Only the first two are expected to exit zero.

```sh
go -C engine test -mod=readonly -race -count=10 -run '^TestProfileMailboxDuplex$' ./carrier/imap
go -C engine test -mod=readonly -race -count=3 -shuffle=311413 -run '^Test(ProfileMailbox.*|ApplyDemand.*|QueuedUnchangedDemand|QueuedPreserveBorrower)$' ./carrier/imap ./conductor
GOMAXPROCS=2 python3 -B scripts/stage2/qualify.py --with-demand --out "$OUT/duplexFull"
```

Use [ea2faf7f](https://github.com/Septonious/itom/commit/ea2faf7fd58936c4d5367ec932beb5c4e408000e) for both supplemental checks. This includes [371314b5](https://github.com/Septonious/itom/commit/371314b50bce6c5fc8e55c61b6a3237e370eefae). A completed comparison exits 1 when deadlines fail. A missing case, malformed transcript or runner error invalidates the experiment.

```sh
GOMAXPROCS=1 python3 -B docs/stage2/studies/limits.py --qualification "$OUT/duplexFull" --out "$OUT/limits-final"
GOMAXPROCS=1 python3 -B docs/stage2/studies/publication.py --qualification "$OUT/duplexFull" --out "$OUT/relay-final"
```

The targeted tests, vet and shared Actions passed. The full shared suite passed all 19 checks, including 381 regression tests and eight fuzz seed suites. Independent failures remained at 6/84 fixed, 0/24 additional, 4/24 alternating and 137/288 exclusive writer. Against 5fa0e8a3, all 4,284 transition records, home, sensitivity and cellular summaries, and the four independent CSVs matched. Each run's 23 log hashes were independently checked.

The final [limit observer](studies/limits.py) also distinguishes hard ceiling from adaptive reductions. No separate adaptive or receipt-slot hold appeared on these schedules. The 3,513 duration rows reconciled. The exploratory and clean publication results agreed. Twenty-one invalid limit inputs and eight invalid publication transcripts were rejected. The first round of limit tests covered five normal runs and the extended overlap checks ran ten times under race.

| Log | SHA-256 |
|---|---|
| Limits | `4030f7844610d61be00e3425b77021baa67f158ec11ddcc81d5aca08b2435e23` |
| Publication | `91a7ce8797df0618d4ec70f31231b7f4aec2d67506c7714fa83ff4eb85c9cea8` |

For the next comparison, separate unavailable capacity from service time while keeping original loads and resource limits. Prioritize independent receiver scheduling and measured delivery during bounded drains. Faster wakeups cannot recover windows when all paths are unavailable. Standalone promotion remains blocked. No field or production decision follows from the supplemental models.
