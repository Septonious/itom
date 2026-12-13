# Stage II · adaptive account demand

13 December 2026 · [Ownership](profiles.md) · [Architecture](../ITOM-2.0-PLAN.md) · [Shared and independent checks](results/README.md)

**Decision** Keep the opt-in policy for further offline testing. Bringing the first request forward cut deadline misses by 53% in the adaptive trials. It did not reduce the normal service floor. Every reserved validation schedule still missed the 200 ms maximum. The result does not qualify a fixed eight-account flight or a deployment.

## Changes

* [016bafd4](https://github.com/Septonious/itom/commit/016bafd498798755e4e162d133fdb7487bb98ff6) introduced [DemandControl](../../engine/conductor/target.go). See [report](results/016bafd49879.md), [manifest](results/016bafd49879.json) and [CI](https://github.com/Septonious/itom/actions/runs/49055893736).
* [8dc0bb63](https://github.com/Septonious/itom/commit/8dc0bb6321cda764de51e9717f95ed661ce17d59) added [the replay](studies/allocation_test.go) and [the verifier](studies/allocation.py) outside the module. This is the comparison source using the same engine as 016bafd4.
* [2b68cb1d](https://github.com/Septonious/itom/commit/2b68cb1ddea5f7ec45b12f7b70938539494a925e) lowered the initial backlog threshold and held further growth while the backlog shrinks. See [report](results/2b68cb1ddea5.md), [manifest](results/2b68cb1ddea5.json) and [CI](https://github.com/Septonious/itom/actions/runs/49056689002).

### Inputs and actions

A single device owner passes the same generation, aggregate estimator and local interval as the flight decision. Byte counters, window, in-flight bytes and freshness must agree. Missing windows break a streak. No probe is generated. The output requests a count. Authorization, capacity, drains, role verification and actual readiness remain separate.

1. Start at half the authorized inventory rounded up. Keep a caller-defined minimum of at least one. Two successive windows in the same direction with terminal failures or at least a quarter of verified receipts above the adaptive pressure threshold cut roughly a quarter of the usable count, at least one slot. A single overdue mark cannot count again as an independent failed interval. The reporting deadline stays fixed.
2. Restore one slot toward baseline after four clean windows with verified progress and a settled allocation. After four seconds of explicit idle above baseline, step back by a quarter, bounded by baseline.
3. Above or at baseline, require two consecutive clean busy windows in one direction. Each needs a denied admission with all usable writers occupied, at least two verifications and pending bytes above 1/16 of useful bytes. Both directions must be clean or explicitly idle. Loaded p95 must stay within 90% of the pressure threshold. While above baseline the backlog must also stop shrinking before another expansion. Increase by half, e.g. 8 → 12 → 15. Outstanding requests inhibit growth.

## Independent offered work

Eight logical sources each release 65,536 bytes every 20 ms in each direction for the primary trial. This offers 209.7152 Mbps each way. Eight physical writers held for 21 ms can start at most 199.73 Mbps each way. Keeping them busy cannot eliminate that deficit. With backlogged useful service of roughly 6.24 MB per 250 ms the old quarter-window threshold waited for about 1.56 MB. The new threshold is about 390 kB. These are estimates, not measured queue samples.

The offline fixture uses a 60 s load and 5 s drain, a shared 500/500 Mbps home link, 1 Gbps peer, modeled publication and four hops including 64-byte receipts. It charges at most 4 MiB each direction. Releases are co-phased or staggered. Counters start at scheduled release and stop at ordered verified completion. Each row retains the slowest sliding ten-second rate after the initial five seconds, separate service and observer distributions, application delay and the number of commands on each writer. Setup zero is a fixed eight-writer control. All adaptive trials start with eight verified grants out of fifteen and simulate parallel setup after a successful grant. No TLS contention, provider behavior or production socket cost is inferred.

| Set | Conditions | Before | Selected |
|---|---|---|---|
| Primary | 250 and 1,000 µs clocks, 40 ms publication, 12/19/20/21 ms writer occupancy, 250/500/1,500 ms setup | [data](results/8dc0bb6321cd-allocation-primary.csv) | [data](results/2b68cb1ddea5-allocation-primary.csv) |
| Additional, used for selection | 500 µs, 42/45 ms publication, steady and alternating periods including 19/21 ms, same setup times | [data](results/8dc0bb6321cd-allocation-holdout.csv) | [data](results/2b68cb1ddea5-allocation-holdout.csv) |
| Reserved for validation | 500 µs, 43/44 ms publication, 22/23 ms writer occupancy or 18/22 ms alternating releases with 20/21 ms occupancy, 750/1,000 ms setup | [data](results/8dc0bb6321cd-allocation-validation.csv) | [data](results/2b68cb1ddea5-allocation-validation.csv) |

### Example with a 21 ms writer, staggered release and a 1 ms clock

Times are milliseconds. Expansion shows first demand increase and first verified use beyond the original eight. Zero means none. The fixed row is identical for both sources. All figures here describe synthetic application writes.

| Policy | Setup | Direction | Peak usable | Expansion / use | Attempts / verified / lost / late | Min / median / p95 / p99 / max | Worst 10 s Mbps |
|---|---|---|---|---|---|---|---|
| before | fixed | up | 8 | 0.0 / 0.0 | 24000 / 24000 / 0 / 23476 | 119.0 / 1633.5 / 2979.5 / 3124.5 / 3148.5 | 199.334 |
| before | fixed | down | 8 | 0.0 / 0.0 | 24000 / 24000 / 0 / 23476 | 119.0 / 1633.5 / 2978.5 / 3124.5 / 3148.5 | 199.334 |
| before | 250 | up | 12 | 1500.0 / 1885.0 | 24000 / 24000 / 0 / 175 | 119.0 / 135.0 / 155.5 / 194.5 / 218.5 | 209.348 |
| before | 250 | down | 12 | 1500.0 / 1885.0 | 24000 / 24000 / 0 / 175 | 119.0 / 135.0 / 155.5 / 194.5 / 219.0 | 209.348 |
| before | 500 | up | 15 | 1500.0 / 2156.0 | 24000 / 24000 / 0 / 629 | 119.0 / 135.0 / 155.5 / 226.5 / 250.0 | 209.348 |
| before | 500 | down | 15 | 1500.0 / 2156.0 | 24000 / 24000 / 0 / 633 | 119.0 / 135.0 / 155.5 / 226.5 / 250.0 | 209.348 |
| before | 1500 | up | 12 | 1500.0 / 3135.0 | 24000 / 24000 / 0 / 813 | 119.0 / 135.0 / 155.5 / 269.0 / 291.5 | 209.348 |
| before | 1500 | down | 12 | 1500.0 / 3135.0 | 24000 / 24000 / 0 / 818 | 119.0 / 135.0 / 155.5 / 269.0 / 291.5 | 209.348 |
| after | 250 | up | 12 | 750.0 / 1136.0 | 24000 / 24000 / 0 / 0 | 119.0 / 135.0 / 155.5 / 155.5 / 182.5 | 209.348 |
| after | 250 | down | 12 | 750.0 / 1136.0 | 24000 / 24000 / 0 / 0 | 119.0 / 135.0 / 155.5 / 155.5 / 182.5 | 209.348 |
| after | 500 | up | 12 | 750.0 / 1385.0 | 24000 / 24000 / 0 / 0 | 119.0 / 135.0 / 155.5 / 158.5 / 194.5 | 209.348 |
| after | 500 | down | 12 | 750.0 / 1385.0 | 24000 / 24000 / 0 / 0 | 119.0 / 135.0 / 155.5 / 159.0 / 195.5 | 209.348 |
| after | 1500 | up | 12 | 750.0 / 2406.0 | 24000 / 24000 / 0 / 689 | 119.0 / 135.0 / 155.5 / 247.0 / 262.5 | 209.348 |
| after | 1500 | down | 12 | 750.0 / 2406.0 | 24000 / 24000 / 0 / 685 | 119.0 / 135.0 / 155.5 / 247.0 / 262.5 | 209.348 |

### Suite counts

A duplex case misses if either direction misses. Writes include both directions. All were verified. Late means over 200 ms, including time waiting for a writer.

| Set | Policy | Mode | Misses / cases | Attempts | Lost | Late | Minimum up / down Mbps |
|---|---|---|---|---|---|---|---|
| primary | before | fixed | 4 / 16 | 768000 | 0 | 187979 | 199.334 / 199.334 |
| primary | before | adaptive | 12 / 48 | 2304000 | 0 | 13486 | 209.348 / 209.348 |
| primary | after | fixed | 4 / 16 | 768000 | 0 | 187979 | 199.334 / 199.334 |
| primary | after | adaptive | 6 / 48 | 2304000 | 0 | 5730 | 209.348 / 209.348 |
| holdout | before | fixed | 8 / 12 | 566848 | 0 | 367321 | 190.264 / 190.264 |
| holdout | before | adaptive | 24 / 36 | 1700544 | 0 | 31284 | 199.282 / 199.282 |
| holdout | after | fixed | 8 / 12 | 566848 | 0 | 367321 | 190.264 / 190.264 |
| holdout | after | adaptive | 18 / 36 | 1700544 | 0 | 16279 | 199.282 / 199.282 |
| validation | before | fixed | 12 / 12 | 554720 | 0 | 439220 | 174.431 / 174.431 |
| validation | before | adaptive | 24 / 24 | 1109440 | 0 | 61317 | 182.033 / 182.033 |
| validation | after | fixed | 12 / 12 | 554720 | 0 | 439220 | 174.431 / 174.431 |
| validation | after | adaptive | 24 / 24 | 1109440 | 0 | 27796 | 182.033 / 182.033 |

The adaptive runs had 106,087 → 49,805 late writes in 5,113,984 attempts and 60 → 48 failing duplex cases of 108. The 40 controls remained identical. No paired row worsened in late count, median, p95 or maximum. Six additional-set directions lost up to 0.262 Mbps, six gained up to 0.053 Mbps. In 16 additional and 10 validation directions the selected controller opened four extra accounts. The active profile can reach 15. Both directions of a trial share that profile.

At 250 ms setup the primary set dropped from 1,722 late to zero with a worst completion of 197 ms. At 500 ms, 5,071 fell to 114. At 1,500 ms, 6,693 fell to 5,616. Where startup or service already consumes the budget, more writers arrive too late to save the first burst.

### Experiments and issues

* Screening the backlog fraction at 1/4, 1/8, 1/16 and 1/32 gave 13,486, 6,769, 5,730 and 5,730 primary adaptive misses by write. Keep the larger threshold in the tie. Requiring nondecreasing backlog even on initial expansion saved another 35 late writes on the additional set but worsened some paired medians by 13.5 ms, p95 by 13 ms and maxima by 13.625 ms. Applying the trend check only above baseline retained the 35-write gain, avoided eight extra directional expansions and preserved the earlier peaks and rates there. The reserved set was evaluated after selection.
* A freshness interval shorter than the allowed observation span failed estimator construction. Align the two. Storing blocked counts in the shared sample changed eleven pacing guard cases. Keep the signal on the optional profile binding. An initial test allowed too few successive quarter reductions to reach the floor at higher counts. The revised test exercises 24 bad ticks. An overlay with an invalid array zero value failed compilation and was corrected before scoring.
* Ten malformed replay inputs were rejected. Targeted tests cover passive timing, a real flight and estimator with synthetic callbacks, stale and missing observations, wrong generations, independent directions, pressure, restore and idle. The same clean source must span each full replay.

### Combined verification

The clean combined runs for 3ea084b0, 016bafd4 and 2b68cb1d passed all 19 shared checks. Independent verdicts stayed open with 6/84 fixed, 0/24 additional, 4/24 alternating and 141/288 writer cases missing. The combined command returned 1. We checked all 23 log hashes per run and compared the home, cellular and sensitivity tables and 4,284 transition records with 13a02ad9. All matched. The four independent CSVs matched the earlier combined run. CI runs the shared checks only.

## Reproduce

On each comparison revision use an empty external directory for `OUT`. The three replay commands are independent. Exit 1 denotes completed schedules with misses, and exit 2 denotes invalid evidence. The combined suite separately retains the original independent failures.

```sh
go -C engine test -mod=readonly -race -count=10 -run '^Test(Target|Device|Writer|Pacing|Profile)' ./conductor
python3 -B docs/stage2/studies/allocation.py --out "$OUT/primary"
python3 -B docs/stage2/studies/allocation.py --holdout --out "$OUT/holdout"
python3 -B docs/stage2/studies/allocation.py --validation --out "$OUT/validation"
python3 -B scripts/stage2/qualify.py --with-demand --out "$OUT/combined"
```

## Pressure on sparse grants

[d2fc7698](https://github.com/Septonious/itom/commit/d2fc769841ffa57b0e932f91a869306d7143cf9d) · [Tests](../../engine/conductor/width_test.go) · [Results](results/d2fc769841ff.md) · [Manifest](results/d2fc769841ff.json) · [Actions](https://github.com/Septonious/itom/actions/runs/49057587044)

The profile flight used inventory size in the pressure calculation, even for unavailable or paused writers. After three windows with 250 ms completions, the preceding source allowed 1,048,576 bytes in each direction. Four usable upstream writers and two downstream should have yielded 393,216 and 196,608 bytes respectively under the existing elevated floor. The flight now counts ready handles per direction only on the profile tick. It still scans every outstanding ticket. With zero writers the arithmetic uses a minimum width of one and admission remains closed.

The old single-writer reproduction diverged from the single-path control at 2.5 s, with limits of 89,784 and 24,576 bytes respectively. The fix matches every admission, retry, decision and return to full credit for 1/2/4/8 writers on high indices in a 15-slot profile. Retiring three busy owners leaves their outstanding receipts charged even above the lowered limit. The survivor remains blocked until enough work settles.

An early 10 ms spacing in the isolated credit test hit the pacer before it reached the intended assertion. The fixture spaces commands by 30 ms. The independent 1 ms recovery comparison retains its original cadence. Targeted tests passed, including five race repeats across the conductor, session and IMAP packages. The same 23 log hash and baseline checks described above passed. Shared checks passed and the independent demand verdict stayed red. All four independent tables matched, as did all 148 allocation cases. This verifies behavior under pressure without demonstrating better field latency.

Next run the [cellular grant study](studies/cell_grants.py) with `--out "$OUT/cell"` and again with `--validation --out "$OUT/cell-validation"`. This test-only overlay separates four and eight fixed writers from eight initially active writers with adjustable floors. Keep the shared qualification unchanged.
