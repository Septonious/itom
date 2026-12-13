# Stage II · Competing devices and bounded stream scheduling

13 December 2026 · [Go replay](studies/shared_link_test.go) · [Run and validate](studies/shared_link.py) · [Capacity check](studies/shared_bounds.py) · [Ordered writes](results/ac9ab1a7c9fc-writes.csv) · [Receiver windows](results/ac9ab1a7c9fc-sinks.csv) · [Necessary bounds](results/ac9ab1a7c9fc-bounds.csv)

**Keep the age option for standalone tests. Preserve ordinary rotation and the independent promotion gate.** At a cap of 16 ready writes, using original ready times reduced bulk writes above 200 ms from 73,344 to 41,905 of 952,328 across the matched runs. Every one of the 198,072 light writes returned within 200 ms with either policy. The largest light latency rose from 188.944 to 197.936 ms. Bulk still missed in 24 of 216 runs. The same scripted input appears in both device scheduling orders. Repeated inputs measure workload coverage. They are statistically dependent.

## What changed

| Source | Scope | Evidence |
|---|---|---|
| [ae065c4a](https://github.com/Septonious/itom/commit/ae065c4a5d875ab3427001caeca0d12903986796) | [Transfer and shared-owner tests](../../engine/conductor/competition_test.go) | 50 race repetitions of both cases · [Actions](https://github.com/Septonious/itom/actions/runs/49064581961) |
| [216cadb6](https://github.com/Septonious/itom/commit/216cadb6468c485507ed1b4ab40153acc9adb00c) | [Group admission](../../engine/conductor/ready.go) and [burst oracle](studies/bursts_test.go) | [Combined report](results/216cadb6468c.md) · [Manifest](results/216cadb6468c.json) · [Actions](https://github.com/Septonious/itom/actions/runs/49064889111) |
| [ac9ab1a7](https://github.com/Septonious/itom/commit/ac9ab1a7c9fce040509df935b937600f56460e91) | [Age option and starvation checks](../../engine/conductor/timed_test.go) and two-device comparison | [Combined report](results/ac9ab1a7c9fc.md) · [Manifest](results/ac9ab1a7c9fc.json) · [Actions](https://github.com/Septonious/itom/actions/runs/49065706427) |

The transfer test fills eight grants in both directions. A second authorized user asks for four specific paths. One can transfer immediately after its last callback and worker join while the other three still drain. The old session cannot release an account with outstanding writer or receipt work. Rotating the newcomer also tests the old flight and callback fences. A separate shared-account case deliberately gives the two owners the same sequence, path, direction, epoch and receipt index. A failed writer, ambiguous delivery and explicit retry on one owner leave the other user's command and accounting intact.

`BeginReadyStreams` validates up to 64 source slots, with at most 16 eligible contiguous writes per slot, and rotates successful commands in each direction. Each grant covers a prefix of one authorized byte stream. A physical command, pacing hold or credit refusal leaves the turn unchanged. No datagrams, control records or data from other sources are combined. The caller owns offsets, available credit, retained bytes and the original release times.

`BeginTimedStreams` accepts one original monotonic ready time per slot. Among eligible sources it can serve an earlier head up to twice before preserving the ordinary turn. A rotating head that has already waited 15% of the configured target keeps the opportunity immediately. At a 200 ms target this is 30 ms. This decision boundary introduces no wait and cannot guarantee latency. Equal ages use rotation. Empty slots do not participate. Only successful admissions consume early turns. With stable eligible slots and continuing admissions, a full rotation takes at most three times the number of slots. That command-count bound cannot provide a time guarantee during writer unavailability.

The only additional scheduling state is a bounded counter in each direction. No new timer, queue, transport message, authentication format, account, worker or network observation is needed. The existing attribution and admission APIs remain available. Only the explicit timed call changes policy. The tests use local generation, ownership and ready events. No live mailbox or app behavior changed.

## Matched replay

Two authorized devices belonging to two users share one simulated 500/500 Mbps access link and one 1 Gbps peer. Four of eight verified grants go to each user from an inventory of 15. The profile charges 32 socket roles. Each flight receives 2 MiB per direction, keeping 4 MiB across both devices. Each physical writer stays occupied independently of its verified receipt. There are 16 receipt slots per path and a separate 16-outstanding limit per logical source.

Each device offers four staggered streams of 64 KiB writes, one write per stream per period, simultaneously in both directions for 30 seconds. A fifth source adds one three-second burst at 500 kbps and one at 2 Mbps, starting at 5 and 17 seconds on device 0 and 11 and 23 seconds on device 1. A write becomes ready when its last byte is released. There are 184 and 733 original light writes respectively. A 30-second drain preserves all backlogged work. No waiting to fill a group. The clock advances by 1 ms. Original source timestamps retain sub-millisecond precision.

Every submission, return leg and independent observer consumes shared link service. The original raw-delay rotation, 40 ms per publication, separate 64-byte return and 250 ms observation interval are unchanged. Commands occupy a writer for a controlled duration. There is no claim these settings describe a particular Rambler mailbox. Trials alternate the order in which the two devices run within each tick. The replay uses warm verified paths, synthetic identities and lossless queues. It models neither field authentication nor durable receipt exchange. Live setup and competing cell links remain separate questions.

| Group | Bulk period ms | Writer occupancy ms | Caps | Trials |
|---|---|---|---|---:|
| Screen | 40, 32, 24 | 12, 20 | 1, 8, 16 | 60 |
| Stress | 36, 28, 25, 23 | 15, 18, 21 | 8, 16 | 96 |
| Validation | 29, 26, 22 | 14, 19, 22 | 8, 16 | 72 |

A trial includes both directions and both users. Run each cap with rotation and age, except cap 1 which is a rotation-only reference. The stress group informed the age guard and is part of development. The validation group was first measured after selecting the guard. Use fresh conditions for subsequent selection. All 228 trials completed. A total of 216 of 2,736 class rows contained at least one late write, including the single-write controls. The replay correctly returned a failing verdict. Every write row includes direction, counts, original-write latency distribution and maximum sender wait. Receiver tables contain unique bytes, exact minimum rolling ten-second bytes and start offsets for each user and direction after five seconds. Never sum two independently minimized windows to claim an aggregate minimum.

## Outcomes

All attempts received replies. Lost counts were zero. A miss means at least one original ordered write exceeded 200 ms. Bulk denominators are the same for each of the four grouped variants.

| Set and cap | Bulk attempts | Late bulk with rotation | Late bulk with age | Bulk runs with misses, rotation → age | Light attempts | Late light on either policy |
|---|---:|---:|---:|---:|---:|---:|
| Screen 8 | 188,000 | 4,944 | 0 | 8 → 0 | 44,016 | 0 |
| Screen 16 | 188,000 | 4,944 | 0 | 8 → 0 | 44,016 | 0 |
| Stress 8 | 423,312 | 21,651 | 11,181 | 16 → 8 | 88,032 | 0 |
| Stress 16 | 423,312 | 21,651 | 10,257 | 16 → 8 | 88,032 | 0 |
| Validation 8 | 341,016 | 46,749 | 33,396 | 24 → 24 | 66,024 | 0 |
| Validation 16 | 341,016 | 46,749 | 31,648 | 24 → 16 | 66,024 | 0 |

In the screen control with one write per command, 16,420 bulk writes and 36,004 light writes were late. Grouping alone relieved the light backlog. The separate effect of using age is visible in the matched cap comparisons above.

With cap 16, the bulk p95 improved in 48 of 216 comparisons, was unchanged in 143 and worsened in 25. Changes ranged from −252.5 to +14 ms. Light p95 improved in 159 of 216 cases at 500 kbps and 140 at 2 Mbps, but individual increases reached 12.608 and 9.296 ms. The median paired change in the minimum ten-second rate was zero. The range was −0.126 to +1.700 Mbps per user and direction, with 70 decreases and 66 increases. This experiment splits the grants and limits offered demand. Use the separate eight-account campaign for the single-device speed objective.

### One remaining failure and one held-out gain

Device 0 scheduled first, cap 16. Units are ms, with RTT measured from each original release until the ordered receipt frontier advances. Each rate is the same device's combined minimum ten-second receiver rate across both sizes for that direction.

| Period / hold | Policy | Class | Direction | Attempted / replies / lost / late | Min / median / p95 / p99 / max | Mbps |
|---|---|---|---|---|---|---:|
| 22 / 22 | rotate | bulk | up | 5455 / 5455 / 0 / 4495 | 119.0 / 754.5 / 1359.5 / 1360.0 / 1360.0 | 89.541 |
| 22 / 22 | rotate | 2M | up | 733 / 733 / 0 / 0 | 123.112 / 153.088 / 177.032 / 180.56 / 181.72 | 89.541 |
| 22 / 22 | rotate | bulk | down | 5455 / 5455 / 0 / 4495 | 119.0 / 755.5 / 1360.5 / 1361.0 / 1361.0 | 89.541 |
| 22 / 22 | rotate | 2M | down | 733 / 733 / 0 / 0 | 120.784 / 153.784 / 177.008 / 180.56 / 181.72 | 89.541 |
| 22 / 22 | age | bulk | up | 5455 / 5455 / 0 / 4484 | 119.0 / 623.0 / 1129.0 / 1140.0 / 1140.0 | 90.747 |
| 22 / 22 | age | 2M | up | 733 / 733 / 0 / 0 | 126.592 / 156.712 / 182.032 / 186.488 / 188.96 | 90.747 |
| 22 / 22 | age | bulk | down | 5455 / 5455 / 0 / 4484 | 119.0 / 624.0 / 1129.5 / 1141.0 / 1141.0 | 90.747 |
| 22 / 22 | age | 2M | down | 733 / 733 / 0 / 0 | 123.592 / 156.888 / 182.264 / 186.592 / 188.96 | 90.747 |
| 26 / 22 | rotate | bulk | up | 4616 / 4616 / 0 / 774 | 119.0 / 135.5 / 265.0 / 287.5 / 294.0 | 79.892 |
| 26 / 22 | rotate | 2M | up | 733 / 733 / 0 / 0 | 118.0 / 153.176 / 176.952 / 180.752 / 182.56 | 79.892 |
| 26 / 22 | rotate | bulk | down | 4616 / 4616 / 0 / 774 | 119.0 / 135.5 / 265.0 / 287.5 / 296.0 | 79.892 |
| 26 / 22 | rotate | 2M | down | 733 / 733 / 0 / 0 | 118.0 / 153.36 / 176.896 / 180.752 / 182.56 | 79.892 |
| 26 / 22 | age | bulk | up | 4616 / 4616 / 0 / 0 | 119.0 / 135.0 / 185.0 / 190.5 / 197.5 | 80.454 |
| 26 / 22 | age | 2M | up | 733 / 733 / 0 / 0 | 123.304 / 156.672 / 185.056 / 191.944 / 197.936 | 80.454 |
| 26 / 22 | age | bulk | down | 4616 / 4616 / 0 / 0 | 119.0 / 135.0 / 185.0 / 190.0 / 197.5 | 80.454 |
| 26 / 22 | age | 2M | down | 733 / 733 / 0 / 0 | 120.304 / 156.736 / 184.928 / 191.392 / 197.936 | 80.454 |

## What four writers can carry

For this fixture only, the earliest possible service takes at least 115 ms. That includes the two 40 ms publications and the minimum raw round trips of 15 and 20 ms. Ignore all serialization, contention, ordering, pacing and scheduling delays. A write released at the end of a three-second interval must start by 3,085 ms from the beginning of that interval to meet 200 ms. Even four initially free writers can start no more than

`4 × (1 + floor(3085 / writer_hold_ms))`

commands in that time. Count every 64 KiB bulk release in the closed interval. Add the ceiling of the light write count divided by the grouping cap. The two burst intervals are disjoint and cannot share commands. A shortfall of one command forces at least one late original write. A zero shortfall makes no prediction of success.

At 22 ms period and hold, four writers can issue at most 564 commands. A three-second 2 Mbps burst requires 46 commands at cap 16 and at least 545 bulk writes also arrive. The two bursts together force at least 28 late writes per device and direction for these exact offsets. Every scheduling order misses. With cap 16, eight of the 24 failing age rows have a positive floor and 16 others still need investigation. The bound alone explains only 224 of 41,905 late writes and cannot excuse the rest. Keep every miss in the gate.

Checked 960 combinations of period, hold, width, device and role by independent enumeration of quarter-period releases and command opportunities. The checker rejected an impossible all-zero late report. The first scratch import used an incomplete Python search path and produced no usable table. The published script resolves its imports from the study directory.

## Experiments and regression checks

* A separate prefix helper increased the median single-stream grant and settlement cost from 75.90 to 82.09 ns. Keeping admission in `BeginStream` yielded 74.75 ns in the follow-up and preserved whole-offer validation. The ready mask changed the median of the 64 plain-slot comparison from 142.4 to 112.1 ns. These are five 200 ms single-worker measurements per version. The full selected build subsequently measured 78.90 ns for one stream, 115.3 ns for 64 plain slots, 683.8 ns for 64 fully populated 16-length offers and 122.0 ns for the timed five-slot mix. Zero allocations were reported throughout. Do not infer device RTT changes from these local costs.
* In the 24/20 screen, always choosing the oldest write cleared the misses. It offered no bound on the number of commands ahead of a continuously eligible source. Allowing one early command still yielded 64 late bulk writes at cap 16. With two early commands and no wait guard, the 23/21 stress case showed 4,083 late 2 Mbps writes at cap 8 and 24 at cap 16. Four additional 500 kbps writes missed at each cap. Preserving the turn after 20 ms left 2,702 late bulk writes at 24/20. A 25 ms guard cleared that case but left 733 late bulk writes at 25/21 with cap 8. A 33 ms guard gave two light misses at 25/21 with cap 8. The selected 15% guard protected the light stream in these trials. This is an empirical setting.
* Two thousand randomized head comparisons, 50 shared-owner race repeats, two full burst races, five combined scheduler and local TLS race runs, ten focused timed and stream race repeats, two targeted race repeats across 12 mixed cases, Go vet and 21 malformed-log checks passed. The initial scratch experiment runner needed a corrected shell separator and an escaped modulo sign in Python formatting. Neither error produced data used for selection.
* Both new engine checkpoints reproduced all 344 prior cellular stream rows, 336 burst phase rows and 798 burst distributions. The burst study continues to miss 104 of 336 directional phases. The clean mixed replay at ac9ab1a7 reproduced all 912 sink rows and 2,736 ordered write distributions from its overlay. Raw mixed log SHA-256 `9230e9b108e6dc7aa3560f306047059fdc783dbafa3772546b8d479de04fbac8`.

## Reproduction

Use a clean checkout of ac9ab1a7 with Go 1.27.1 and a new output path outside the checkout. Run `shared_bounds.py` from the subsequent evidence commit against the retained raw log. An exit of 1 from the mixed replay records the deadline misses. Exit 2 indicates invalid or missing evidence. Preserve the original logs and both CSVs. This study is independent of the [shared and demand commands](workflow.md). The hosted workflow runs the shared checks.

```sh
go -C engine test -mod=readonly -race -count=5 -run '^Test(Timed|Ready|Stream|Writer|Device|Target|Profile)' ./conductor ./carrier/imap
GOMAXPROCS=1 go -C engine test -mod=readonly -count=5 -run '^$' -bench 'Benchmark(TimedStreams|ReadyOffers|StreamGrant)$' -benchtime=200ms ./conductor
python3 -B docs/stage2/studies/shared_link.py --out "$OUT/mixed"
python3 -B docs/stage2/studies/shared_bounds.py "$OUT/mixed/shared.log" > "$OUT/bounds.csv"
python3 -B docs/stage2/studies/bursts.py --out "$OUT/burst"
python3 -B docs/stage2/studies/cell_grants.py --streams --out "$OUT/streams"
python3 -B docs/stage2/studies/cell_grants.py --streams --validation --out "$OUT/validation"
python3 -B scripts/stage2/qualify.py --with-demand --out "$OUT/combined"
```

### Qualification and limits

The clean runs at 216cadb6 and ac9ab1a7 passed all 19 shared groups locally and on Actions. The local reports cover 351 and 355 top-level tests respectively, eight seed suites, seven timed fuzz targets and 20 short race repetitions. Both combined commands correctly exited 1 on the independent demand verdict. Each run's 23 log hashes were checked. Against 11f3882c, all 4,284 transition records, the home, cellular and sensitivity summaries and all four independent CSVs matched. Failures remain 6/84 fixed, 0/24 additional, 4/24 alternating and 141/288 writer cases.

The 60 s, 1 ms reference returned 123,279/123,279, lost 0, late 0, with 118 / 151 / 175 / 180 / 186 ms minimum, median, p95, p99 and maximum. Minimum rolling upload and download were 242.221 and 242.378 Mbps, with 242.221 Mbps in each direction during duplex. That reference exercises the established fixed-grant engine. It cannot validate the optional two-user policy or establish strict qualification. Production integration and field acceptance are unassessed.
