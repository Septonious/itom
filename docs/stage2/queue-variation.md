# Regression on a fast changing link

[Sender study](queue-study.md) · [Native repeats](queue-followup.md#matched-mobile) · [All simulation rows](queue-rotations.csv)

## Why another correction was needed

At 170/88 Mbps over the encrypted exit the before build achieved 44.42/53.22 on Actions and 47.64/49.68 locally. The first combined sender (323014ae) fell to 21.34/26.32 on Actions and 20.47/16.94 locally. On a direct 20/10 Mbps link the paired local change was smaller, 11.57/6.75 to 10.53/5.92. Both latest local runs had missing individual light-phase observations. All four runs used a production eight-account grant, a fresh fixture, one light cycle, and timed cancellation. We reversed build order on the lower rate. The actual account identities differ. [Full timing distributions and coverage](queue-followup.md#matched-mobile) include all failed checks.

The fast server's sampled delivered rate declined from 7.43 MB/s at 2.22 seconds to 1.63 MB/s at 12.22 seconds in the combined run. The guard set a 300 ms horizon on a measured full-body minimum of 250 ms. By 4.22 seconds it had cut the window from 2.23 MB to 1.15 MB. The phone meanwhile recorded full-body receipt times from 267 to 464 ms during upload samples after the first two seconds. Its window reached roughly 0.58 MB at 9.18 seconds. The earlier guard had allowed 500 ms. A smaller window can reduce the next measured service rate, which in turn reduces the next window. In the simple continuously limited case, at a constant 400 ms round and a 300 ms rate budget, the next rate is at most about 300/400 = 0.75 of the previous rate before floors, rate memory, pacing and delivery variation. Session counters are sparse and include other work. This mechanism is consistent with the rate decline.

## Controlled comparison

The extra experiment varies delay on the sender simulation without changing wire capacity. Add the generated provider's mobile series 30, 45, 85, 150, 70, 120, 50 and 95 ms to the two independent base delays (40 ms control and 110 ms DATA) at the sending tick. Advance every 500 ms. Preserve the 50 ms receipt batch, sender accounting and unrelated delay from the [original experiment](queue-study.md#why-the-clocks-matter). This is a simplified propagation experiment. It does not reproduce the entire drop seen on the real worker. It intentionally excludes app, mailbox and reverse-direction scheduling.

Each capacity uses all eight possible starting steps times three control offsets. Each of the 1,008 runs has 150 control replies. The [CSV](queue-rotations.csv) contains min, median, p95 and max in ms, the rate in the last five seconds, and all 400 ms misses. Worst columns below take the maximum median or p95 across 24 runs. These are separate distributions.

- **before** uses bea35ac8 and **after** uses 323014ae. For other rows replace just queueHorizon in 323014ae. Let B be the larger of the two minimum RTTs for CONTROL and DATA and S the larger of the minimum and full-round DATA times. Use milliseconds. The initial proposed horizon is H = max(300, S + 50). A missing minimum keeps H in floor, variable, ratio and minimum. The existing one-second upper bound on the persistent guard remains.
- **floor** uses max(H, 300 + min(200, 2 × max(0, 200 − B))). Below a 100 ms minimum it preserves the earlier 500 ms floor. It interpolates smoothly for 100–200 ms. Both minima must be low. This policy recovered the fastest three worst-case tail rates above 75% of input. The allowance for a genuinely slow reader is preserved.
- **variable** uses max(H, min(500, 2 × S)) when B is below 150. **minimum** uses max(H, 500) in that range. Both left the worst fast rates below the original delivery criterion.
- **ratio** uses max(H, min(500, 2 × (S − B) + 200)) if B is below S. It violated the independent pressure test by allowing 1,960,000 bytes instead of 1,500,000. **steady** restores max(500, S + 100) and failed two tests including a 2,000,000-byte allowance on that same comparison. Neither was retained.

| Model | Input Mbps | Worst tail Mbps | Median tail Mbps | Worst control median ms | Worst p95 ms | Medians above 400 |
|---|---:|---:|---:|---:|---:|---:|
| before | 5 | 3.880 | 3.985 | 512.5 | 1338 | 24/24 |
| before | 10 | 7.759 | 7.995 | 537.5 | 753 | 24/24 |
| before | 20 | 15.676 | 15.886 | 411.5 | 1449 | 2/24 |
| before | 40 | 31.405 | 31.877 | 374.5 | 981 | 0/24 |
| before | 88 | 69.363 | 69.966 | 347 | 515 | 0/24 |
| before | 170 | 128.084 | 131.203 | 275.5 | 421 | 0/24 |
| after | 5 | 3.880 | 3.985 | 408 | 1338 | 1/24 |
| after | 10 | 7.759 | 7.995 | 400 | 714 | 0/24 |
| after | 20 | 15.519 | 15.886 | 356 | 1449 | 0/24 |
| after | 40 | 29.989 | 31.641 | 313 | 638 | 0/24 |
| after | 88 | 65.955 | 68.996 | 292.5 | 438 | 0/24 |
| after | 170 | 126.091 | 129.709 | 256.5 | 403 | 0/24 |
| floor | 5 | 3.880 | 3.985 | 408 | 1338 | 1/24 |
| floor | 10 | 7.759 | 7.995 | 400 | 714 | 0/24 |
| floor | 20 | 15.519 | 15.886 | 356 | 1449 | 0/24 |
| floor | 40 | 30.618 | 31.641 | 313 | 638 | 0/24 |
| floor | 88 | 68.157 | 69.206 | 292.5 | 438 | 0/24 |
| floor | 170 | 128.084 | 130.810 | 256.5 | 403 | 0/24 |
| variable | 5 | 3.880 | 3.985 | 408 | 1338 | 1/24 |
| variable | 10 | 7.759 | 7.995 | 400 | 714 | 0/24 |
| variable | 20 | 15.519 | 15.886 | 356 | 1449 | 0/24 |
| variable | 40 | 29.989 | 31.641 | 313 | 638 | 0/24 |
| variable | 88 | 65.955 | 68.996 | 292.5 | 438 | 0/24 |
| variable | 170 | 126.091 | 130.286 | 256.5 | 403 | 0/24 |
| ratio | 5 | 3.880 | 3.985 | 408 | 1338 | 1/24 |
| ratio | 10 | 7.759 | 7.995 | 400 | 714 | 0/24 |
| ratio | 20 | 15.624 | 15.833 | 373 | 1449 | 0/24 |
| ratio | 40 | 31.038 | 31.719 | 337.5 | 649 | 0/24 |
| ratio | 88 | 67.423 | 69.888 | 308.5 | 478 | 0/24 |
| ratio | 170 | 128.084 | 130.731 | 275.5 | 421 | 0/24 |
| minimum | 5 | 3.880 | 3.985 | 408 | 1338 | 1/24 |
| minimum | 10 | 7.759 | 7.995 | 400 | 714 | 0/24 |
| minimum | 20 | 15.519 | 15.886 | 356 | 1449 | 0/24 |
| minimum | 40 | 29.989 | 31.641 | 313 | 638 | 0/24 |
| minimum | 88 | 65.955 | 68.996 | 292.5 | 438 | 0/24 |
| minimum | 170 | 126.091 | 130.286 | 256.5 | 403 | 0/24 |
| steady | 5 | 3.880 | 3.985 | 408 | 1338 | 1/24 |
| steady | 10 | 7.759 | 7.995 | 400 | 714 | 0/24 |
| steady | 20 | 15.729 | 15.965 | 380.5 | 1449 | 0/24 |
| steady | 40 | 31.457 | 31.772 | 359.5 | 694 | 0/24 |
| steady | 88 | 69.468 | 69.993 | 340 | 540 | 0/24 |
| steady | 170 | 128.084 | 131.203 | 275.5 | 421 | 0/24 |

The 5 Mbps case at starting step 7 and offset 65 ms still missed the median screen. It delivered 3.880 Mbps in the tail and recorded 112 / 408 / 1,248 / 1,456 ms (150 replies). No measurement or gate has been discarded. That miss and long tails on the slowest links keep cellular qualification open. The original 30 cases use different delay assumptions.

## Native check of the interpolated floor

The single floor overlay used the same encrypted timed 170/88 fixture and worker SHA-256 3eea822de8978c15442b3191f9228535f0ba7d2bb93020c3a4a7c7995cebee89. It reached 41.69/30.09 Mbps. Download RTT was 80.27 / 162.99 / 270.16 / 313.48 ms (60 replies) and upload RTT 66.56 / 163.99 / 287.97 / 320.30 ms (67 replies). Both returned all attempts. A missing pinned observation during burst_2000k kept this a failure. The server observed a 446 ms guarded horizon with a 126 ms DATA minimum. The phone observed a 500 ms horizon after it reached higher throughput. A slow upload start remained visible for more than six seconds. See the [subsequent committed runs](queue-horizon.md) separately.
