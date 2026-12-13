# Stage II · Bursts and return to idle with occupied writers

13 December 2026 · [Stream admission](streams.md) · [Go workload](studies/bursts_test.go) · [Verifier](studies/bursts.py)

**Measured source [3b1bed5f](https://github.com/Septonious/itom/commit/3b1bed5f8affcbbb7430d1faa9df15fd67792710) · [All phases](results/3b1bed5f8aff-phases.csv) · [Per-stream, account and observer distributions](results/3b1bed5f8aff-series.csv).** This separate offline study uses two light-load cycles from the home fixture and tests the space between application readiness and physical writer availability. No change to deployed defaults. The study retains every failed control and stress case. The 200 ms maximum remains mandatory on the perfect home reference. These results do not establish the speed gate, field latency, or strict home qualification.

## What is measured

* Start eight verified writers per direction with the existing 4 MiB per-direction limit, 64 KiB unit, responsive pacing and 16 receipt slots per path. Each writer has exclusive command use until the modeled callback. There are no extra grants.
* Keep the original 500 Mbps access link, 1 Gbps peer, 40 ms store delay per publication, 1 ms virtual clock and rotating raw delay sequences. The initial five seconds are idle. Twice, release 100 kbps, 500 kbps, 2 Mbps and 5 Mbps for three seconds with three seconds of idle after each. Active stream counts are 1, 4, 8 and 8. Both directions run simultaneously.
* Each stream has independently scheduled 1 KiB writes plus any partial final write. An available command can carry up to 1, 8 or 16 consecutive already-ready writes of **one** stream within **one** burst. No time is spent waiting to fill it. The one-write control calls the original writer API. Stable slots rotate after successful admission. An earlier backlog is never discarded at a phase change.
* Measure each write from its own release through verified receipt including any earlier write still missing on that stream. Preserve order across phase changes. Report by direction, burst, stream and physical writer. Independent 64-byte probes share the link but bypass the writer queue. The idle label describes the offer. Remaining work can drain during it. Collect delayed replies after the last idle gap without offering further data.
* Uniform writer occupancy is held at 10, 20, 40, 80 or 120 ms. Two additional schedules assign 20/20/20/20/40/40/120/120 ms (mixed) and 40/60/80/100/120/140/160/180 ms (spread) by writer. These are deliberately controlled service times, independent of network delay. They are not measured Rambler parameters or independent field traces.

## Results

Each direction in every row had 5,572 attempts, 5,572 replies and zero losses. Times are **min / median / p95 / p99 / max** in ms. Late counts show how many original writes exceeded 200 ms. The test counts each recovered application write even when multiple writes shared a physical command.

| Occupancy | Cap | Upload RTT | Late up | Download RTT | Late down |
|---|---:|---|---:|---|---:|
| 10 ms | 1 | 118 / 132 / 154 / 154 / 154 | 0 | 118 / 132 / 154 / 154 / 154 | 0 |
| 10 ms | 8 | 118 / 132 / 154 / 154 / 154 | 0 | 118 / 132 / 154 / 154 / 154 | 0 |
| 10 ms | 16 | 118 / 132 / 154 / 154 / 154 | 0 | 118 / 132 / 154 / 154 / 154 | 0 |
| 20 ms | 1 | 118 / 491 / 1,586 / 1,683 / 1,706 | 3,504 | 118 / 491 / 1,586 / 1,683 / 1,706 | 3,504 |
| 20 ms | 8 | 118 / 135 / 154 / 160 / 168 | 0 | 118 / 136 / 154 / 160 / 168 | 0 |
| 20 ms | 16 | 118 / 135 / 154 / 160 / 168 | 0 | 118 / 136 / 154 / 160 / 168 | 0 |
| 40 ms | 1 | 118 / 1,640 / 5,806 / 6,169 / 6,252 | 4,959 | 118 / 1,640 / 5,806 / 6,169 / 6,252 | 4,959 |
| 40 ms | 8 | 118 / 149 / 175 / 191 / 193 | 0 | 118 / 149 / 175 / 192 / 193 | 0 |
| 40 ms | 16 | 118 / 149 / 175 / 191 / 193 | 0 | 118 / 149 / 175 / 192 / 193 | 0 |
| 80 ms | 1 | 118 / 8,240 / 18,288 / 20,267 / 20,768 | 5,335 | 118 / 8,240 / 18,288 / 20,267 / 20,768 | 5,335 |
| 80 ms | 8 | 118 / 167 / 211 / 226 / 233 | 722 | 118 / 167 / 211 / 226 / 233 | 720 |
| 80 ms | 16 | 118 / 167 / 211 / 226 / 233 | 722 | 118 / 167 / 211 / 226 / 233 | 720 |
| 120 ms | 1 | 118 / 21,951 / 43,629 / 46,716 / 47,387 | 5,343 | 118 / 21,951 / 43,629 / 46,716 / 47,387 | 5,343 |
| 120 ms | 8 | 118 / 283 / 611 / 659 / 685 | 4,196 | 118 / 281 / 611 / 659 / 685 | 4,196 |
| 120 ms | 16 | 118 / 187 / 249 / 262 / 273 | 2,206 | 118 / 187 / 249 / 262 / 273 | 2,204 |
| Mixed | 1 | 118 / 1,040 / 3,702 / 3,938 / 3,988 | 3,594 | 118 / 1,040 / 3,702 / 3,938 / 3,988 | 3,594 |
| Mixed | 8 | 118 / 139 / 162 / 168 / 182 | 0 | 118 / 140 / 162 / 168 / 183 | 0 |
| Mixed | 16 | 118 / 139 / 162 / 168 / 182 | 0 | 118 / 140 / 162 / 168 / 183 | 0 |
| Spread | 1 | 118 / 10,875 / 22,999 / 25,197 / 25,714 | 5,339 | 118 / 10,873 / 22,999 / 25,197 / 25,714 | 5,339 |
| Spread | 8 | 118 / 172 / 225 / 240 / 267 | 1,166 | 118 / 172 / 225 / 240 / 267 | 1,161 |
| Spread | 16 | 118 / 171 / 224 / 240 / 267 | 1,131 | 118 / 171 / 224 / 240 / 267 | 1,125 |

With 40 ms occupancy, grouping reduced commands from 11,144 to 5,736 across both directions and late writes from 9,918 to zero. At 10 ms the command counts and delivery distributions were unchanged. At 120 ms the cap of eight still missed 8,392 writes. Increasing that cap to 16 reduced the count to 4,410. Neither is a pass. At 80 ms the higher cap gave no further benefit. There is no blanket reason to increase the cap in the cellular study.

A 5 Mbps offer requires about 610.35 full 1 KiB writes per second in each direction. Eight writers at 40 ms supply at most 200 commands/s. At 120 ms the corresponding bound is 66.67 commands/s. Even an always-full batch of eight can then carry only 4.37 Mbps. A 16-write cap can remove that throughput bottleneck but cannot remove the wait for the next available writer. These calculations ignore partial final writes, pacing, command variability and credit. They explain why useful service can recover before the latency gate does.

## Verification

Run `python3 -B docs/stage2/studies/bursts.py --out "$OUT/bursts"` on the clean revision. A complete run with missed directional burst phases exits 1, while incomplete or malformed evidence exits 2. The study is independent of the default shared checks. The baseline, cap eight and cap sixteen are all in the same run.

The 21 trials produce 336 per-phase results and 798 summaries. The verifier reconciles counts, losses, deadline misses and extrema across all three partitions. The 116 idle and 96 loaded observers per direction must be present in every trial. Two race repetitions reproduced the full table, and 16 missing, altered or duplicate log variants were rejected. 104 of 336 directional burst phases missed the maximum across **all** arms. Do not interpret that sum as the failure rate of a single configuration.
