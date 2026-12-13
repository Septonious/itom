# Stage II · Eight-writer pacing under fixed demand

13 December 2026 · [Engine 489a1e75](https://github.com/Septonious/itom/commit/489a1e7579d344c9ef9cfa4244e6844739c6e68a) · [Full local results](results/489a1e7579d3.md) · [Manifest](results/489a1e7579d3.json) · [Shared CI](https://github.com/Septonious/itom/actions/runs/49071445787)

**Keep the guarded timing change for standalone development.** In the 288 physical writer schedules, four failing cases passed and no passing case failed. Late writes fell by 58,156 (9.47%) at identical demand. In a separate set of 96 schedules, late writes fell by 10,991 (6.85%) with no change in the number of failures. The independent gate stays red. All results here use virtual links and simulated command occupancy. They measure behavior under specified assumptions, with no provider, device or field claims.

## What changed

The [writer flight](../../engine/conductor/flight.go) now keeps one flag per direction for sub-unit commands since the last drain. For a qualified burst in physical writer mode the [next refill interval](../../engine/conductor/response.go) can fall to three quarters of its ordinary value, for example 3.9375 to 2.953125 ms. The already scheduled boundary holds. Each batch retains the same byte limit. The fast interval requires a full command, no intervening partial unit, two units per batch or more, full flight ceiling, a pace sample, the normal target and clean service. With a bound profile all charged roles must be on this device's usable accounts. Starting, retiring or competing roles disqualify it. Without a profile there is no visibility into other devices. A full grouped command can still include small writes.

The change creates no probes or timers. It cannot open a busy command, expand a byte budget or release receipt debt. Direction, generation, owner, ticket, startup and retention checks remain in force. There is no change to wire, authentication, folder cleanup or production components. [Focused tests](../../engine/conductor/bulk_refill_test.go) cover timing, disqualification, ownership, reset and rounding. Before committing, targeted pacing, writer, stream and timed selection tests ran 20 times, short race controls 10 times and vet passed.

## How much is avoidable

The [offline checker](studies/owner_floor.py) at [6f23d809](https://github.com/Septonious/itom/commit/6f23d8097dc3b302b86f8c8ffcee9bacb1977667) checks the owners log digest, reruns the exact schedule with observation after delivery and requires the original rows and verdicts to match. The [bound](studies/writer_floor_test.go) is specific to full, equal, FIFO blocks on these links. It assumes every later hop has an empty link, omits competing observer work, and ignores controller pacing and individual path ticket limits. For issue number i, an optimistic start cannot precede any of the following.

- Its ready time rounded up to the selected clock, or the preceding start.
- The start eight commands ago plus the minimum time a writer remains occupied. During an isolated outage, eight starts in the outage require at least one writer to repeat. During a common outage no new command can start before return.
- The receipt bound 64 commands ago. At most 64 full 64 KiB units fit within 4 MiB per direction. The receipt bounds are ordered even if measured replies overtake one another.

Serialize the first hop in order. Allow the best arrival from either finishing in the present propagation phase or waiting for the next boundary. Add the two publication delays, serialization and propagation for the full block and 64-byte receipt, rounding at the same observation stages as the fixture. Each measured receipt must be at or after both lower bounds. A bound under 200 ms does not prove a schedule exists that meets the deadline.

| All 13,335,040 writes per replay | Cases with a miss out of 288 | Writes over 200 ms |
|---|---:|---:|
| Optimistic service with nanosecond clock | 128 | 388,916 |
| Optimistic service with original 250 µs or 1 ms clock | 136 | 527,455 |
| [Original scheduler](results/6f23d8097dc3-bounds.csv) | 141 | 614,028 |
| [Guarded scheduler](results/489a1e7579d3-bounds.csv) | 137 | 555,872 |

All 576 directional bounds stayed identical. All 112 common interruptions force misses even at nanosecond resolution. With fixture clocks, at most 28,417 more late writes could be eliminated under these assumptions. Only one failed schedule lacks an over-budget write in that bound, the isolated interruption shown below. Preserve every failed case. Timing changes alone cannot make these fixtures all pass. The result says nothing about an absolute provider minimum.

## Matched results

| Writer readiness | Cases | Failing before → after | Late before → after |
|---|---:|---:|---:|
| No pause | 64 | 9 → 7 | 45,760 → 42,369 |
| One paused for 73 ms | 48 | 9 → 8 | 45,760 → 42,399 |
| One paused for 107 ms | 64 | 11 → 10 | 48,934 → 45,533 |
| All paused for 73 ms | 48 | 48 → 48 | 125,923 → 97,025 |
| All paused for 107 ms | 64 | 64 → 64 | 347,651 → 328,546 |

No writes were lost. Among 576 directional comparisons, median improved in 309, p95 in 370, p99 in 397, with none worse. Maximum improved in 276 and worsened in 26, up to 2.75 ms, all in common interruptions. Observer maximum increased in 59 rows by at most 2 ms. Overall worst write fell from 475 to 472 ms. Minimum sliding ten-second receiver rate fell slightly from 153.302 to 153.249 Mbps. This minimum spans different offers, including a 27 ms cadence offering about 155.34 Mbps. It cannot establish the strict throughput goal.

Examples below are ready-to-receipt times in milliseconds, including waiting. All use aligned arrivals, a mean period of 20 ms and eight writers. A uses a 1 ms clock, 45 ms store, 21/19 ms alternation, 12 ms hold, no pause. B uses the same clock, store and hold with steady arrivals and a 107 ms common pause. C uses a 250 µs clock, 40 ms store, steady arrivals, a 20 ms hold and one 107 ms pause.

| Case | Source and direction | Attempts | Replies | Lost | Late | Min | Median | p95 | p99 | Max |
|---|---|---:|---:|---:|---:|---:|---:|---:|---:|---:|
| A | Old up | 24000 | 24000 | 0 | 90 | 129.0 | 153.0 | 189.0 | 197.0 | 202.0 |
| A | New up | 24000 | 24000 | 0 | 0 | 129.0 | 151.0 | 187.0 | 195.0 | 199.0 |
| A | Old down | 24000 | 24000 | 0 | 30 | 129.0 | 153.0 | 188.0 | 196.0 | 202.0 |
| A | New down | 24000 | 24000 | 0 | 0 | 129.0 | 151.0 | 187.0 | 193.0 | 199.0 |
| B | Old up | 24000 | 24000 | 0 | 2034 | 129.0 | 154.0 | 256.0 | 285.0 | 305.0 |
| B | New up | 24000 | 24000 | 0 | 1800 | 129.0 | 151.0 | 236.0 | 278.0 | 302.0 |
| B | Old down | 24000 | 24000 | 0 | 2022 | 129.0 | 154.0 | 256.0 | 285.0 | 306.0 |
| B | New down | 24000 | 24000 | 0 | 1776 | 129.0 | 151.0 | 236.0 | 278.0 | 302.0 |
| C | Old up | 24000 | 24000 | 0 | 680 | 117.5 | 162.5 | 197.5 | 206.5 | 209.5 |
| C | New up | 24000 | 24000 | 0 | 668 | 117.5 | 162.5 | 197.5 | 205.0 | 208.0 |
| C | Old down | 24000 | 24000 | 0 | 651 | 117.5 | 161.5 | 192.5 | 207.5 | 208.5 |
| C | New down | 24000 | 24000 | 0 | 651 | 117.5 | 160.5 | 192.5 | 205.5 | 208.5 |

## Checks against regression

The [supplemental study](studies/refill.py) at [69ecf714](https://github.com/Septonious/itom/commit/69ecf714cc0d1b1a181ee71148c7403e88606f03) used two clocks (500 µs and 1 ms), 41 and 44 ms publication, steady periods 19 and 22 ms and both orders of 18/22 ms alternation. Cross aligned and staggered groups with no pause, one 89 ms pause or a common 42 ms pause at 10, 30 and 50 seconds. Use 17 ms holds. These new combinations were evaluated after choosing the guard. They share the simulator with the main suite.

Both [baseline](results/489a1e7579d3-holdout-base.csv) and [candidate](results/489a1e7579d3-holdout.csv) delivered all 4,563,456 writes. Both missed 52/96 cases. Late counts fell from 160,467 to 149,476. The minimum receiver rate held at 189.478 Mbps. Among 192 directions, 117 p95 values improved and four worsened by at most 0.25 ms. Maximum improved in 87 and worsened in 12 by at most 2 ms. Overall maximum fell from 276 to 273 ms. After correcting a scratch mutation that unintentionally replayed the original unmodified log, the parser rejected 19 altered logs per revision covering missing, duplicated, foreign or inconsistent events, directions, worker totals and exit status.

The full combined qualification exited 1. All 19 shared checks passed, including 368 tests and eight fuzz seed suites in 11 packages. All 23 raw log digests matched. Against [11f3882c](results/11f3882ce25f.md), all 4,284 transition records, home, cellular, home sensitivity and the fixed, additional and alternating CSVs were unchanged. Independent fixed failed 6/84, additional 0/24 and alternating 4/24. The standard 60-second 1 ms home run delivered 123,279/123,279 with zero lost or late. RTT min 118, median 151, p95 175, p99 180, max 186 ms. Worst duplex rolling delivery was 242.221 Mbps both ways. The strict median goal remains open.

The [primary](results/489a1e7579d3-primary.csv), [holdout](results/489a1e7579d3-additional.csv) and [validation](results/489a1e7579d3-validation.csv) adaptive grant studies changed from 10/64, 26/48 and 36/36 misses to 10/64, 25/48 and 36/36. Late writes changed from 193,709, 383,600 and 467,016 to 193,640, 382,799 and 462,692. Two directions opened up to three extra accounts. Four p95 values worsened by at most 0.25 ms and 16 maxima by at most 1.5 ms. Under overload some delays still exceeded three seconds. Keep fixed and variable grants separate.

Twelve control CSVs matched byte for byte. [Cellular](cell-grants.md) retained 111/320 and 335/640 directional misses, 344 [stream](streams.md) rows were unchanged, [bursts](bursts.md) missed 104/336 phases and [shared traffic](shared-link.md) missed 216/2,736 cohorts. Additional 4 MiB comparisons with one eight-writer or two four-writer devices, 72 cases each, matched in all 1,296 directional rows. They still had 2,816 and 4,920 late bulk writes and 6,150 and 871 late light writes respectively. Matching a failing control is only regression evidence.

## Rejected trials

On a 28-case screen, three alternatives left 3,714 late writes unchanged. Requiring at least half a window of verified demand raised that count to 3,756. Across the full suite it reduced late writes to 597,061 but still failed 141 cases and worsened p95 in 22 directions and maximum in 128. A broad interval cut gave the same exclusive writer rows as the final guard but introduced 246 late writes in 15 previously clean rotating light cohorts at width 16. Their worst time increased from 188.944 to 221.960 ms. This ruled out enabling the cut for mixed and shared work.

## Reproduction

Use a clean [69ecf714](https://github.com/Septonious/itom/commit/69ecf714cc0d1b1a181ee71148c7403e88606f03) checkout with both compared commits in history. Each output directory must be new and outside the repository. Run each command independently. A completed study with a miss returns 1. Unexpected inputs or inconsistent output invalidate the study.

```sh
python3 -B scripts/stage2/qualify.py --with-demand --out "$OUT/full"
python3 -B docs/stage2/studies/owner_floor.py --qualification "$OUT/full" --out "$OUT/bounds"
python3 -B docs/stage2/studies/refill.py --out "$OUT/extra"
```

Run the original bound at 6f23d809 on the original engine, using its own matching combined results. The recorded reference was ee2186f7, with the same engine, scripts and IMAP fork. The supplemental script restricts the comparison to the specified engine diff and replaces only the changed files by Go overlay. These studies run separately from the shared CI checks.
