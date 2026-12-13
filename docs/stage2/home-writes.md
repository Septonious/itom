# Stage II home latency at fixed write rates

**Retain the pacing change for development. Hold promotion.** The [tested controller](https://github.com/Septonious/itom/commit/ca3312b193e821e45d0dc2acdfbf41c288038455) reduced late writes by 27.4% versus [2b62a35a](home-transitions.md) without a throughput cap. Six of 84 cases still exceeded the inclusive 200 ms gate. The original shared suite passed. Independent qualification, production integration and field acceptance remain open.

[Shared report](results/ca3312b193e8.md) · [Manifest](results/ca3312b193e8.json) · [Actions](https://github.com/Septonious/itom/actions/runs/49044681169) · [All directional records](results/ca3312b193e8-writes.csv)

## Why the old suite missed it

The original saturated fixture makes the next unit ready when the previous one is admitted. Fixed-rate producers can keep accumulating work while admission is blocked. A stream can receive 219 Mbps on average and still miss its latency target for part of every cycle.

The [new offline replay](studies/home_writes_test.go) keeps release times fixed for both directions. Each of eight paths emits a 64 KiB application write every 27, 25, 22, 21, 20 or 19 ms for 60 seconds, followed by a five-second drain. Only whole periods are offered. At period P in seconds the nominal per-direction rate is 8 × 65,536 × 8 / P bits per second. Sources start together or are staggered by P/8. One verified receipt closes a 64 KiB write, or two when fragmented. Earlier writes on that path must also have completed. Every fragment stays subject to byte credit and slot limits. The primary metric runs from the original application release through ordered verification, including all sender delay. Observer exchanges, individual service and sender wait are separate. A missing completion fails the test.

The study uses the existing 500/500 Mbps client, 1 Gbps peer, eight of fifteen accounts, 4 MiB per direction, 16 slots per path, seed 1, plus mode, 40/42/45 ms publication delay and 1 ms or 250 µs clocks. It measures modeled useful delivery. Provider commands, actual mailbox processing costs, Android scheduling, encryption and live TCP are outside the model. The same 20 ms cases also test 32 KiB fragments. The 84-case totals count repeated offers across configurations.

## Comparison

| Controller | Cases over 200 ms | Late / 3,717,696 writes | Lost | Worst ms |
|---|---:|---:|---:|---:|
| [abcff57d](home-pacing.md) | 7 | 47,834 | 0 | 247 |
| [2b62a35a](home-transitions.md) | 9 | 55,625 | 0 | 247 |
| ca3312b1 | 6 | 40,369 | 0 | 244 |

The previous checkpoint improved the closed-loop transitions but regressed fixed arrivals. This checkpoint preserves the 42 transition traces and improves fixed arrivals compared with both predecessors. Across 168 matched directional pairs against 2b62a35a, p95 fell in 93 and held in 75. Maximum fell in 94, held in 73 and increased from 219 to 219.25 ms for staggered upload at 19 ms, 45 ms publication and a 250 µs grid. Median rose once from 140 to 141.5 ms on aligned download at 22 ms, 40 ms publication and a 250 µs grid. Two minimum receiver windows declined by at most 0.052 Mbps. No pair had more late writes.

| ca3312b1 case | Direction | Replies | Late | Min | Median | p95 | p99 | Max | Slowest 10 s Mbps |
|---|---|---:|---:|---:|---:|---:|---:|---:|---:|
| Staggered 20 ms, store 40, 250 µs | up | 24,000 | 0 | 117.5 | 132.5 | 152.5 | 152.5 | 152.5 | 209.348 |
| Staggered 20 ms, store 40, 250 µs | down | 24,000 | 0 | 117.5 | 132.5 | 152.5 | 152.5 | 152.5 | 209.348 |
| Aligned 20 ms, store 40, 1 ms | up | 24,000 | 0 | 119 | 141 | 167 | 168 | 168 | 209.401 |
| Aligned 20 ms, store 40, 1 ms | down | 24,000 | 0 | 119 | 142 | 167 | 168 | 168 | 209.401 |
| Aligned 19 ms, store 45, 1 ms | up | 25,256 | 6,809 | 129 | 165 | 229 | 238 | 243 | 218.838 |
| Aligned 19 ms, store 45, 1 ms | down | 25,256 | 6,951 | 129 | 166 | 229 | 237 | 244 | 218.785 |

All times in ms. All rows use unsplit writes. Service windows count receiver bytes at one-second steps after a five-second ramp. The endpoint at 27 ms intentionally offers about 155 Mbps. The slowest window across different offers cannot be interpreted as saturated capacity.

At 40 ms publication all 28 cases passed. All offers with periods of 21 ms or longer passed at every delay. Five failures occurred at 19 ms, and one at 20 ms. The latter was aligned at 45 ms publication on the 1 ms grid. It fell from 420 late writes to 60 across both directions. The original 60 s / 1 ms closed-loop case retained 118 / 151 / 175 / 180 / 186 ms. The slowest original window remained 242.378 Mbps. All 4,284 transition output records and all 9,874 normalized cellular records matched the previous baseline. The [cellular losses, long tails and recovery tradeoffs](home-transitions.md#rejected-alternatives-and-recovery) remain.

## Latency budget

At a fixed path phase each modeled exchange pays two publications plus a round trip on each access link. The four propagation sums are 35, 50, 70 and 50 ms. At 40 ms per publication this yields 115, 130, 150 and 130 ms before serialization, clock rounding and queueing. A 64 KiB payload and 64-byte receipt cost about another 1.574 ms for serialization across the two links. Timings that cross phase boundaries can combine different legs. The 100 ms median goal cannot be met in this fixture through pacing alone. This model does not establish a universal lower bound for IMAP.

At 165 ms of verified turnaround the sustained credit bound is approximately 4 × 2²⁰ × 8 / 0.165 = 203.36 Mbps. Demand at 19 ms is 220.75 Mbps. During a long slow phase, outstanding work accumulates even when the average over the full cycle looks healthy. In the slowest aligned 19 ms download case, grant-to-receipt p95 was 165 ms and sender wait p95 was 78 ms. Independent percentiles are not additive. Reducing the modeled path delay to meet a target would invalidate the comparison.

## Controller and experiments

[Admission](../../engine/conductor/flight.go) tracks whether credit, path slots or a pacing timer refused a grant. A retry after a refusal cannot count as a voluntary gap. [Pacing](../../engine/conductor/response.go) requires two unblocked gaps in one decision tick, verified progress of at least half the byte limit, a full configured window of at least 32 units, a normal floor and clean feedback. Eligible gaps exceed one quarter of the batch interval and stay below one tenth of target. They are evidence of intermittent demand. A short owner pause can mimic a gap.

For up to two seconds of decision spans, eligible work uses the existing minimum spacing. This can temporarily override conservative overlap spacing. The controller retains its slow-receipt history. Negative feedback suppresses the faster cadence. Drain, a missed tick, a silent tick or expiry clears the preference. Two booleans and one duration per direction. No increased byte or slot limits, extra timers, probes or changes to verification. [Tests](../../engine/conductor/pacing_test.go) cover refusal, expiry, healthy progress, tick boundaries, drain, direction and revocation.

- Reducing units from 64 to 40 KiB with only 64 units of credit cut the standard 1 ms service window from 242.378 to 152.371 Mbps for a p95 change from 175 to 174 ms. Smaller windows in that screen fell below 150 Mbps. Rejected.
- Splitting a write into two fragments made individual receipts look faster on saturated trials. At 20 ms and 40 ms publication the aligned 1 ms replay produced identical whole-write times on the previous controller. Fragmentation doubles modeled operations. Keep 64 KiB as the baseline.
- Early tests of a clean tick alone, a per-path reserve and verified-volume ceilings produced isolated median or maximum regressions. One second of faster spacing left 8,354 late uploads in the aligned 19 ms, 45 ms publication, 1 ms case. Two seconds reduced that trial to 6,809. A single gap was too easy to confuse with an owner delay. The second gap and progress check cost one extra late write across the full grid versus the unguarded two-second variant.
- An early draft had a mismatched integer type and did not compile. The initial wait summary incorrectly used the strictly positive RTT helper on waits containing zeros. Discarded those wait summaries and used nearest ranks on nonnegative waits. The final replay checks all counts. A temporary file naming collision during the fragmentation screen required rerunning the earlier variants.

## Additional checks after freezing the code

| Schedule | Cases | Attempts | Late before / after | Failed cases before / after | Peak before / after ms |
|---|---:|---:|---:|---:|---:|
| Additional clock and delays | 24 | 1,100,640 | 0 / 0 | 0 / 0 | 188 / 183 |
| Alternating, faster first | 12 | 576,000 | 9,817 / 6,030 | 3 / 3 | 221 / 218 |
| Alternating, slower first | 12 | 576,000 | 330 / 120 | 1 / 1 | 206 / 202 |

The additional grid uses 500 µs, publications of 41, 43 and 44 ms, periods of 23, 21 and 20 ms, and the same fragmentation comparison at 20 ms. Alternating runs use only 64 KiB, both original clocks, the three original publication delays and both source alignments. In each second, 25 groups at 19 ms precede 25 at 21 ms, or the reverse. The CSV names that average period 20 ms, with the order in the set column. All writes completed. The worst alternating direction returned 24,000 replies with 129 / 154 / 205 / 212 / 218 ms and 2,085 late. These schedules reuse the same simulator.

## Reproduction and decision

Run from the root of a clean checkout with Go 1.27.1. The second command should exit 1 for the recorded failures. Preserve both verdicts.

```sh
python3 scripts/stage2/qualify.py
python3 docs/stage2/studies/home_writes.py
```

- Tested source `ca3312b193e821e45d0dc2acdfbf41c288038455`, engine `e72725c1ef3219918670c19148c307a7f50bd370`, study tree `a5f72475c5107bd5c5204dd2699e012c32fbea86`. The external overlay leaves the original fixtures `b96a053fa49b702c4e056274065b40e8e7b5628b` and IMAP fork `298b5a705cedb62ac6c6636608d72dcaaee6c286` unchanged.
- Replay against `2b62a35aa8b6060cca7685361d934c372d5aae03` and `abcff57dadbfb2fe64d243103fc66838621419b8` by overlaying their conductor flight.go, response.go and pacing_test.go with the same study. Each measured engine uses the same source offers. The [CSV](results/ca3312b193e8-writes.csv) uses milliseconds for all time fields. Write counts are application writes. Service and wait cover individual units. The observer series covers 240 separate requests per direction.
- The [shared run](results/ca3312b193e8.md) covers 259 top-level tests, eight fuzz seed suites, 20 short race repetitions and seven timed fuzz targets. The fixed-write replay has its own exit code and is outside that suite. Local benchmarks ran alongside other experiments on a shared host. Timing differences require a matched isolated run.

Keep this checkpoint for further offline work. Resolve the 19–20 ms source periods under longer publication times before promotion. Preserve independent write releases during backlog, as well as receiver windows and cellular recovery. Test a sudden transition to continuous saturation while faster pacing is still active, and distinguish a short scheduler stall from an actual gap in application demand. Measure publication, retrieval, receipt and sender wait with the same verified identities before estimating an achievable field target.
