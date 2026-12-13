# Stage II · Planned pauses and unplanned outages

13 December 2026 · [Study f03f7163](https://github.com/Septonious/itom/commit/f03f7163ab1ef9e2054dae862a71e0d312504fbd) · [Engine and shared controls](results/94c59c0a5d1c.md) · [Test](studies/rotation_test.go) · [Verifier](studies/rotation.py)

**Prefer testing one planned interruption at a time, with recovery space between starts. Keep the correlated outage as a failing control.** The primary comparison reduced failures from 112 to 20 at equal total writer downtime. An additional shifted comparison reduced failures from 72 to 16. The real provider can still interrupt all paths at once. Nothing in these experiments makes that event schedulable. There is no automatic rotation, deletion, new account or production timing change here.

## Conditions and checks

The eight fixed writers run in both directions on the [same 60-second home simulation](refill.md). Each of three 20-second cycles pauses every account exactly once. New admissions stop on that account in both directions, while admitted commands and outstanding receipts retain their original completion rules. The test checks downtime and entry count per path, grants during pauses, complete settlement, all eight writers contributing in both directions and the original rolling receiver windows. Each case is a duplex pair. A single failed direction fails the case. For ordered application writes, the 200 ms deadline includes pre-admission waiting. The same observer, service and minimum 150 Mbps checks apply as in the original independent test.

The primary matrix repeats all 112 common interruptions. Each begins at 10 seconds into its cycle, with a 73 or 107 ms pause. Test all eight at once, then groups of four, pairs or single writers with one group returning when the next leaves. Finally test one account per second. The starting account advances with each cycle. The shifted set starts at 5.137 seconds, has 89 or 133 ms pauses and uses 500 µs ticks, 41 or 44 ms publication, 19/20/22 ms source periods, 13/17/19 ms command holds and aligned or staggered releases. Compare common and consecutive individual pauses with starts 1,000 or 877 ms apart. The latter shifts the start within each simulated second.

## Results

Every policy delivered all original writes with zero loss. Primary rows each have 5,180,416 attempts and replies. Shifted rows have 3,411,456 each. Times below are worst write delays in milliseconds across the workload set, with the lowest rolling delivery rate in decimal Mbps. Each linked CSV retains both directions and all write, service and observer distributions, earliest waits, rolling window locations and per-writer totals. The policy column names the original control for matching. The plan, width and stride columns identify the actual schedule.

| Set and plan | Missed cases | Writes over 200 ms | Max ms | Min Mbps |
|---|---:|---:|---:|---:|
| [Primary, simultaneous](results/f03f7163ab1e-together.csv) | 112/112 | 425,571 | 472 | 153.249 |
| [Four at once](results/f03f7163ab1e-four.csv) | 54/112 | 294,810 | 473 | 154.875 |
| [Pairs](results/f03f7163ab1e-two.csv) | 29/112 | 257,363 | 463 | 154.875 |
| [Single, consecutive](results/f03f7163ab1e-single.csv) | 26/112 | 246,728 | 457 | 154.875 |
| [Single, 1,000 ms](results/f03f7163ab1e-spaced.csv) | 20/112 | 233,001 | 472 | 154.875 |
| [Shifted, simultaneous](results/f03f7163ab1e-shift-together.csv) | 72/72 | 523,593 | 1,447 | 188.115 |
| [Single, consecutive](results/f03f7163ab1e-shift-single.csv) | 24/72 | 429,221 | 1,406.5 | 190.159 |
| [Single, 1,000 ms](results/f03f7163ab1e-shift-spaced.csv) | 16/72 | 408,196 | 1,379 | 190.159 |
| [Single, 877 ms](results/f03f7163ab1e-shift-walking.csv) | 16/72 | 407,565 | 1,341 | 190.159 |

In the primary set the one-second option reduced late writes by 45.25%. Across 224 directions median improved in 73, p95 in 176 and p99 in 208, with none worse. Maximum improved in 216 and stayed unchanged in eight. Five observer maxima rose by up to 0.5 ms. Consecutive pauses had a lower overall maximum but more late writes. With four at a time, three p95 values and four maxima rose by up to 1 ms. In the shifted set the one-second option reduced late writes by 22.04%. Across 144 directions p95 improved in 90 and never worsened. Seven observer maxima rose by up to 0.5 ms. The 877 ms alternative gave a lower overall maximum but increased 14 observer maxima by up to 1.5 ms against the common control. These are paired deterministic comparisons, with no statistical claim about the best interval.

### Application timings

A is the aligned 20 ms offer, 12 ms hold, 40 ms publication, 1 ms clock, 107 ms pause. B is the shifted aligned 19 ms offer, 19 ms hold, 44 ms publication, 500 µs clock, 133 ms pause. RTT columns are in milliseconds.

| Case and interval | Direction | Attempts | Replies | Lost | Late | Min | Median | p95 | p99 | Max |
|---|---|---:|---:|---:|---:|---:|---:|---:|---:|---:|
| A, together | up | 24000 | 24000 | 0 | 1038 | 119.0 | 140.0 | 185.0 | 245.0 | 272.0 |
| A, together | down | 24000 | 24000 | 0 | 1023 | 119.0 | 140.0 | 184.0 | 245.0 | 273.0 |
| A, pairs | up | 24000 | 24000 | 0 | 0 | 119.0 | 139.0 | 164.0 | 165.0 | 168.0 |
| A, pairs | down | 24000 | 24000 | 0 | 0 | 119.0 | 140.0 | 165.0 | 165.0 | 168.0 |
| A, 1,000 ms | up | 24000 | 24000 | 0 | 0 | 119.0 | 139.0 | 164.0 | 165.0 | 167.0 |
| A, 1,000 ms | down | 24000 | 24000 | 0 | 0 | 119.0 | 140.0 | 165.0 | 165.0 | 168.0 |
| B, together | up | 25256 | 25256 | 0 | 23983 | 126.5 | 864.0 | 1396.0 | 1426.5 | 1447.0 |
| B, together | down | 25256 | 25256 | 0 | 23977 | 126.5 | 853.5 | 1369.0 | 1400.0 | 1420.0 |
| B, 1,000 ms | up | 25256 | 25256 | 0 | 23983 | 126.5 | 802.0 | 1328.0 | 1362.5 | 1379.0 |
| B, 1,000 ms | down | 25256 | 25256 | 0 | 23977 | 126.5 | 779.5 | 1286.5 | 1324.5 | 1339.5 |
| B, 877 ms | up | 25256 | 25256 | 0 | 23983 | 126.5 | 794.0 | 1282.5 | 1320.5 | 1335.0 |
| B, 877 ms | down | 25256 | 25256 | 0 | 23977 | 126.5 | 794.0 | 1288.5 | 1325.5 | 1341.0 |

### Limits on recovery

Each writer can start at most ceil(L/h) commands during an available interval of L milliseconds when commands on that writer must start at least h milliseconds apart. A previously started command can overlap the start of a pause. With 19 ms spacing, a 133 ms pause every 20 seconds leaves 19,867 ms available, or at most 1,046 starts in one such interval compared with about 1,053 offered. Rotating the first account changes the lengths of the intervals. Over many cycles there is still only one available interval per pause on average. Even allowing one rounding slot per interval, (19,867/19 + 1) < 20,000/19. This is an optimistic long-run count. A finite campaign can finish by draining past its offer window while still missing deadlines.

The measured 1,000 ms plan still had 372,381 late writes in the 19 ms hold cohort alone. For the shifted example B, spacing reduced the worst delay but left the same number late in each direction. Moving planned maintenance cannot substitute for spare service, admission control or recovery after an unscheduled interruption. A real role change also needs drain, re-verification and possibly login. This fixture only withholds readiness.

## Reproduction

Use the study checkout and the clean 94c59c0a qualification or a new matching qualification. Run each independently in a fresh external directory. The combined qualification and both supplemental runs completed with exit 1 because of actual misses. Shared CI covers the common regression suite only.

```sh
python3 -B scripts/stage2/qualify.py --with-demand --out "$OUT/full"
GOMAXPROCS=1 python3 -B docs/stage2/studies/rotation.py --qualification "$OUT/full" --out "$OUT/primary"
GOMAXPROCS=1 python3 -B docs/stage2/studies/rotation.py --qualification "$OUT/full" --out "$OUT/shift" --shift
```

All 224 common directional rows match the original qualification including each writer count. Nine new CSVs matched the exploratory runs byte for byte. The shared event reader also matched both 96-case supplemental outputs from [the refill comparison](refill.md). Negative checks rejected 20 invalid primary and 19 invalid shifted inputs. The raw log SHA-256 digests are `cd335c3c45624180c1ad1f09f28e1387304fd524e67288f358c13ecfdef6468d` and `e92c6f890f9015aab1bb755a1c7e96171d3276df7ca0c04b08a0560bb08a94ee` respectively.
