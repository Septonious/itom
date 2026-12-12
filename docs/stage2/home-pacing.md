# Stage II home pacing review

**Decision** — Keep the shared paced admission change at [abcff57d](https://github.com/Septonious/itom/commit/abcff57dadbfb2fe64d243103fc66838621419b8). The three home timing failures reproduced on the [parent](https://github.com/Septonious/itom/commit/d87639b08f478261d476145211b90196478361e0) and cleared on the candidate. The existing relative throughput and cellular recovery checks still hold. Standalone promotion remains open.

[Full local results](results/abcff57dadbf.md) · [Manifest](results/abcff57dadbf.json) · [GitHub Actions](https://github.com/Septonious/itom/actions/runs/49037137507) · [Previous results](results/052a0e4cbb2c.md)

## Scope and reproducibility

Go 1.27.1. Parent engine `b57d58235a7a6b8467008211dc784032fbfd264d`, candidate `b7bdf41d63029f729a9250f3c5d779102482f32f`. Both retain fixture tree `b96a053fa49b702c4e056274065b40e8e7b5628b` and IMAP fork `298b5a705cedb62ac6c6636608d72dcaaee6c286`. Use a clean checkout of each revision and the [shared workflow](workflow.md). Run `python3 docs/stage2/experiments/home_boundary.py` to isolate sensitivity. The parent exits with failure by design when reproducing the breaches.

[Flight](../../engine/conductor/flight.go) tracks one additional duration per direction. Both paced constructors share [the interval calculation](../../engine/conductor/response.go). Immediate admission is unchanged. The responsive controller remains opt-in. The earlier paced behavior is preserved at the parent commit for matched comparisons. No new probes, goroutines, timers, paths, credit, retries or application changes. Existing 16 ticket slots per path, byte limits, three-second fixture timeout, ownership and pressure rules remain in force. [New tests](../../engine/conductor/pacing_test.go) cover directional isolation, drained flights, unverified completions, duplicate callbacks, overlap, elevated floors and the small-window boundary.

The local qualification passed 19 checks, including 255 top-level tests, eight fuzz seed suites, 20 short race repetitions and 2,779,886 fuzz executions across seven targets. GitHub Actions passed on the same commit. Across the 11 sensitivity cases, 172 late replies out of 1,350,212 on the parent fell to zero out of 1,348,955. Case counts include repeated simulated workloads.

## Why the first burst stalled

The 4 MiB flight holds 64 units of 64 KiB. At two units every 3.9375 ms the sender can exhaust credit in about 122 ms. A receipt can take 165 ms. The next unit on a stream is ready when its predecessor is admitted, so the gap enters ready-to-receipt latency. At a 45 ms publication delay and a 1 ms clock, upload index 65 changed from 55 ms waiting plus 165 ms service to 26 ms waiting plus 165 ms service. The new overall peak occurred elsewhere. At 40 ms publication, that same index went from 45 + 155 to 20 + 156 ms.

For windows large enough to hold 32 full units and without an elevated service floor, start at 80% of target divided by 32 batches. A verified receipt below 80% of target permits pacing at 90% of its observed service time divided by 32, bounded below by the existing 63% cadence. At a 200 ms target this gives 3.9375–5 ms per batch. A slower receipt restores the conservative spacing. Draining the direction clears the sample. This is a bounded response to the latest verification. Timing for a single operation can vary, and the settings were tuned on synthetic schedules. Smaller windows and elevated-floor recovery retain their previous cadence.

## Matched timing and throughput

Each case uses eight grants of fifteen accounts, 500/500 Mbps with a 1 Gbps peer, seed 1, plus mode, light cycles and 60 s bulk in each of three phases. RTT includes sender wait through receipt. Here and below times are milliseconds, counts are attempts equal to replies, and there was zero loss. Late means strictly greater than 200 ms. Each rate is the slowest complete post-ramp 10 s sink window in that direction at one-second steps across applicable bulk phases. Shifted runs are excluded from these integer-second rate comparisons.

| Store / grid | Version | Replies | Late | Min | Median | p95 | p99 | Max | Up Mbps | Down Mbps |
|---|---|---:|---:|---:|---:|---:|---:|---:|---:|---:|
| 40 / 1 | Parent | 123465 | 0 | 118 | 150 | 176 | 181 | 200 | 242.850 | 242.745 |
| 40 / 1 | Candidate | 123319 | 0 | 118 | 151 | 176 | 180 | 187 | 242.483 | 242.483 |
| 41 / 1 | Parent | 122246 | 40 | 120 | 153 | 178 | 181 | 204 | 239.914 | 240.071 |
| 41 / 1 | Candidate | 122166 | 0 | 120 | 153 | 178 | 180 | 187 | 239.809 | 239.914 |
| 45 / 1 | Parent | 117277 | 92 | 128 | 161 | 187 | 195 | 220 | 229.009 | 229.009 |
| 45 / 1 | Candidate | 117022 | 0 | 128 | 161 | 186 | 190 | 197 | 228.170 | 228.327 |
| 45 / 0.25 | Parent | 118505 | 40 | 126 | 158.25 | 186.75 | 193.25 | 215.75 | 231.473 | 231.526 |
| 45 / 0.25 | Candidate | 118426 | 0 | 126 | 158.75 | 183 | 187.25 | 197.75 | 231.316 | 231.526 |

The standard home minimum window fell 0.11%. The largest directional decrease among the seven unshifted pairs was 0.37%. Saturated demand is closed-loop, so slowing admissions also slightly reduced sample counts. The standard light workload retained all 11,144 units and its distribution of 118 / 132 / 154 / 154 / 154 ms for min / median / p95 / p99 / max. The independent small observers returned 1,984 of 1,984, zero late, at 118 / 134 / 154 / 154 / 155 ms on both versions. The aggregate median increased by 1 ms. The strict median goal below 125 ms remains unmet.

## Experiments and tradeoffs

Preliminary variants used Go overlays on the parent. Early overlay generation attempts with an invalid variable reference and a missing statement separator failed compilation and yielded no measurements. Only corrected runs informed selection.

- Spreading only the first 78% or 82% of a target before restoring the original cadence left 10 or 5 late replies respectively on the 250 µs grid at 45 ms. A fixed 80% span passed those cases with 0.5 ms margin.
- Slowing every flight above 90% occupancy to a 70% span cut the standard 1 ms minimum window to 235.825 Mbps. Rejected for throughput cost.
- Smoothing measured service over 16 receipts at 95% overlap factor yielded 243.689 Mbps on the 500 µs grid at 40 ms. A 100% factor fell to 242.483 Mbps. Neither justified extra history.
- Slowing only until the first verified receipt still produced ten late samples in the 100 µs, 815 ms shift case at 45 ms publication. Using 90% of the last verified duration alone landed twice on 200 ms in the 500 µs, 815 ms case. Reinstating startup spacing at 80% of target reduced that maximum to 198 ms.

## Cellular preservation

The four-account campaign caps each direction at 16 full 16 KiB units, below the new wide-window rule. Reassembled split JSON output lines before matching all 9,874 CELL, OBS, POOLED, DROP and PHASE records against a fresh parent run. Identical normalized SHA-256 `6d243b953e31de4b90fa573a84a5fac9dc46891effdf94d10ffc8830732d07b9`. This includes the 448 original seeds, 64 asymmetric schedules and 64 delayed-RTT schedules. All 1,152 responsive directional comparisons retain the full-load and final-five-second 70% floors. These rates are mean verified sink Mbps in simultaneous load.

| Schedule | Up | Down | Final 5 s up | Final 5 s down |
|---|---:|---:|---:|---:|
| Original | 4.28808 | 4.32352 | 9.85679 | 9.86574 |
| Asymmetric | 4.26578 | 4.27110 | 9.87709 | 9.82139 |
| Delayed RTT | 4.30182 | 4.31432 | 9.89921 | 9.81074 |

[All cellular distributions](results/abcff57dadbf.md#cellular) remain unchanged, including the long ready-to-receipt tail. This does not establish behavior on a cellular path with a wider grant or a live provider.

## Additional timing cases

The 12 longer cases informed selection. The 16 shorter combinations were run after the code commit. Two of the longer cases also appear in the official matrix. The supplementary table uses the same home study with only the duration and tuples replaced. All use seed 1 and the same model. Each run had zero lost and zero late. The smallest remaining margin is 1 ms. Keep independent comparison, real mailbox contention, startup and matched field acceptance open.

| Bulk s | Grid µs | Shift ms | Store ms | Replies | Min | Median | p95 | p99 | Max |
|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|
| 60 | 1000 | 0 | 45 | 117022 | 128 | 161 | 186 | 190 | 197 |
| 60 | 1000 | 375 | 45 | 117016 | 128 | 161 | 186 | 190 | 197 |
| 60 | 1000 | 815 | 45 | 117012 | 128 | 161 | 186 | 190 | 197 |
| 60 | 500 | 0 | 45 | 117689 | 127 | 160 | 184.5 | 189 | 198 |
| 60 | 500 | 375 | 45 | 117687 | 127 | 160.5 | 184 | 188.5 | 198.5 |
| 60 | 500 | 815 | 45 | 117672 | 127 | 160.5 | 184.5 | 189 | 198 |
| 60 | 250 | 0 | 45 | 118426 | 126 | 158.75 | 183 | 187.25 | 197.75 |
| 60 | 250 | 375 | 45 | 118403 | 126 | 159 | 183.25 | 187.25 | 197.75 |
| 60 | 250 | 815 | 45 | 118409 | 126 | 159 | 183 | 187.25 | 197.75 |
| 60 | 100 | 0 | 45 | 118853 | 125.4 | 158 | 182.8 | 185.9 | 195.5 |
| 60 | 100 | 375 | 45 | 118837 | 125.4 | 158.1 | 182.8 | 186 | 195.1 |
| 60 | 100 | 815 | 45 | 118845 | 125.4 | 158.2 | 182.8 | 185.9 | 195.1 |
| 15 | 1000 | 65 | 42 | 38405 | 122 | 154 | 179 | 181 | 189 |
| 15 | 1000 | 290 | 43 | 38130 | 124 | 157 | 181 | 183 | 192 |
| 15 | 1000 | 710 | 44 | 37883 | 126 | 159 | 183 | 187 | 199 |
| 15 | 1000 | 965 | 45 | 37612 | 128 | 161 | 185 | 190 | 196 |
| 15 | 500 | 65 | 42 | 38584 | 121 | 153 | 178 | 180.5 | 188 |
| 15 | 500 | 290 | 43 | 38314 | 123 | 155.5 | 180.5 | 182 | 189 |
| 15 | 500 | 710 | 44 | 38053 | 125 | 157.5 | 181.5 | 184.5 | 194 |
| 15 | 500 | 965 | 45 | 37773 | 127 | 159.5 | 183.5 | 188 | 197.5 |
| 15 | 250 | 65 | 42 | 38730 | 120 | 152.25 | 177.25 | 180.75 | 186.5 |
| 15 | 250 | 290 | 43 | 38471 | 122 | 154.25 | 179.25 | 181.75 | 188 |
| 15 | 250 | 710 | 44 | 38241 | 124 | 156.25 | 181 | 182.5 | 191 |
| 15 | 250 | 965 | 45 | 37954 | 126 | 158.5 | 182.5 | 186 | 196.75 |
| 15 | 100 | 65 | 42 | 38815 | 119.4 | 151.6 | 176.5 | 180.3 | 185.9 |
| 15 | 100 | 290 | 43 | 38568 | 121.4 | 153.7 | 178.6 | 181.1 | 190.2 |
| 15 | 100 | 710 | 44 | 38341 | 123.4 | 155.7 | 180.6 | 183.3 | 189.6 |
| 15 | 100 | 965 | 45 | 38064 | 125.4 | 157.9 | 182 | 184.9 | 195 |
