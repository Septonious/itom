# Stage II results and regressions

[Development workflow](../workflow.md) · [Decision criteria](../../ITOM-2.0-PLAN.md#4-qualification-and-promotion) · [Archive](../checkpoints.md)

## Decision register

See the [interim architecture review](../interim-review.md) for the subsystem score, independent replay and recommended integration order.

| Tested source | Evidence | Offline decision | Standalone promotion | Production integration | Field acceptance |
|---|---|---|---|---|---|
| [3b1bed5f](https://github.com/Septonious/itom/commit/3b1bed5f8affcbbb7430d1faa9df15fd67792710) and [6b0a390d](https://github.com/Septonious/itom/commit/6b0a390d8bfd8e9a3b90bbf80a96562dac549e41) | [Admission](../streams.md) · [Bursts](../bursts.md) · [Report](6b0a390d8bfd.md) · [Manifest](6b0a390d8bfd.json) · [Actions](https://github.com/Septonious/itom/actions/runs/49063430840) | Shared local **PASS** · independent **FAIL** · original demand and grant results reproduced · stream gains only under tested occupancy | Blocked | Unassessed | Unassessed |
| [11f3882c](https://github.com/Septonious/itom/commit/11f3882ce25f68d93eeaee8bde449ff2081fd800) and c9acf254 | [Receiver windows and snapshots](../rolling-estimator.md) · [Report](11f3882ce25f.md) · [Manifest](11f3882ce25f.json) · [Actions](https://github.com/Septonious/itom/actions/runs/49061584013) | Shared **PASS** · independent **FAIL** · 752 lower directional minima, same verdicts | Blocked | Unassessed | Unassessed |
| [7a36aa89](https://github.com/Septonious/itom/commit/7a36aa89e7de2c1ee29f2764a6de36cc08504d09), 06855ba7 and test fix 27a7a838 | [Bounded setup](../startup.md) · [Report](7a36aa89e7de.md) · [Manifest](7a36aa89e7de.json) | Shared local **PASS** · first role CI **FAIL** · independent **FAIL** · observer race reproduced and corrected | Blocked | Unassessed | Unassessed |
| [08626660](https://github.com/Septonious/itom/commit/086266601ba1c7beea8b826df461fbbad5cbc4d1) and df8e2929 | [Process recovery and decision history](../history-restart.md) · [Report](086266601ba1.md) · [Manifest](086266601ba1.json) | Shared **PASS** · independent **FAIL** · unchanged demand and account policy outcomes | Blocked | Unassessed | Unassessed |
| [28b15a79](https://github.com/Septonious/itom/commit/28b15a790aa2d3a6f534eb7507248162df9fa937) and 21c93033 | [Cellular grants](../cell-grants.md) · [Report](28b15a790aa2.md) · [Manifest](28b15a790aa2.json) · [Actions](https://github.com/Septonious/itom/actions/runs/49058444246) | Shared **PASS** · independent **FAIL** · 111/320 screening and 335/640 validation directional misses | Blocked | Unassessed | Unassessed |
| [d2fc7698](https://github.com/Septonious/itom/commit/d2fc769841ffa57b0e932f91a869306d7143cf9d) | [Directional pressure](../account-control.md#pressure-on-sparse-grants) · [Report](d2fc769841ff.md) · [Manifest](d2fc769841ff.json) · [Actions](https://github.com/Septonious/itom/actions/runs/49057587044) | Shared **PASS** · independent **FAIL** unchanged · 148 allocation cases reproduced | Blocked | Unassessed | Unassessed |
| [2b68cb1d](https://github.com/Septonious/itom/commit/2b68cb1ddea5f7ec45b12f7b70938539494a925e) and 8dc0bb63 | [Account demand](../account-control.md) · [Report](2b68cb1ddea5.md) · [Manifest](2b68cb1ddea5.json) | Shared **PASS** · independent **FAIL** · adaptive misses 60 → 48 / 108, all 24 reserved cases still missed | Blocked | Unassessed | Unassessed |
| [016bafd4](https://github.com/Septonious/itom/commit/016bafd498798755e4e162d133fdb7487bb98ff6) | [Policy inputs](../account-control.md) · [Report](016bafd49879.md) · [Manifest](016bafd49879.json) | Shared **PASS** · independent **FAIL** · original passive controller | Blocked | Unassessed | Unassessed |
| [3ea084b0](https://github.com/Septonious/itom/commit/3ea084b0b64f9bac319aa1d9e31a767411a67fe1) | [Profiles](../profiles.md) · [Report](3ea084b0b64f.md) · [Manifest](3ea084b0b64f.json) | Shared **PASS** · independent **FAIL** · two-user TLS handoff exercised locally | Blocked | Unassessed | Unassessed |
| [49e2fbd3](https://github.com/Septonious/itom/commit/49e2fbd3380067f74afb32edfb201911c6f42dd2) and e63244e9 | [Reopening and capacity](../recovery-capacity.md) · [Combined report](49e2fbd33800.md) · [Manifest](49e2fbd33800.json) · [Actions](https://github.com/Septonious/itom/actions/runs/49053310179) | Shared **PASS** · unchanged demand **FAIL** · 6/20 extra misses, four above the deadline even under ideal scheduling | Blocked | Unassessed | Unassessed |
| [e57a2630](https://github.com/Septonious/itom/commit/e57a263067cb5024b98e5cab21736b2d425103c5) | [Writer, reader and scheduling study](../writer-integration.md) · [Combined report](e57a263067cb.md) · [Manifest](e57a263067cb.json) · [Actions](https://github.com/Septonious/itom/actions/runs/49052621634) | Shared suite **PASS** · independent demand **FAIL** · 6/84 fixed, 0/24 additional, 4/24 alternating and 141/288 exclusive writer misses | Blocked | Unassessed | Unassessed |
| [13a02ad9](https://github.com/Septonious/itom/commit/13a02ad9259d3a48c93666eba83d23e046212b23) and [83349acc](https://github.com/Septonious/itom/commit/83349acc59135946a6c71bb7dca2f42f6ccca1d8) | [IMAP discovery and writer tests](../imap-discovery.md) · [Local report](13a02ad9259d.md) · [Manifest](13a02ad9259d.json) · [Actions](https://github.com/Septonious/itom/actions/runs/49048407968) | Shared suite **PASS** · fixed writes **FAIL** 6/84 · writer stress **FAIL** 333/528 · test changes only | Blocked | Unassessed | Unassessed |
| [f98c3925](https://github.com/Septonious/itom/commit/f98c3925adb517018183ddf09365ed82ad181c51) | [Clean local repeat](f98c3925adb5.md) · [Manifest](f98c3925adb5.json) · [Review](../interim-review.md) | Same engine as ca3312b1. Shared suite **PASS** · fixed writes **FAIL** 6/84 · alternating **FAIL** 4/24 | Blocked | Unassessed | Unassessed |
| [ca3312b1](https://github.com/Septonious/itom/commit/ca3312b193e821e45d0dc2acdfbf41c288038455) | [Local report](ca3312b193e8.md) · [Manifest](ca3312b193e8.json) · [Actions](https://github.com/Septonious/itom/actions/runs/49044681169) · [Paired records](ca3312b193e8-writes.csv) | Shared suite **PASS** · [fixed writes](../home-writes.md) **FAIL** 6/84 | Blocked | Unassessed | Unassessed |
| [2b62a35a](https://github.com/Septonious/itom/commit/2b62a35aa8b6060cca7685361d934c372d5aae03) | [Local report](2b62a35aa8b6.md) · [Manifest](2b62a35aa8b6.json) · [Actions](https://github.com/Septonious/itom/actions/runs/49042958287) | **PASS** · 11/11 sensitivity and 42/42 transitions | Open | Unassessed | Unassessed |
| [abcff57d](https://github.com/Septonious/itom/commit/abcff57dadbfb2fe64d243103fc66838621419b8) | [Local report](abcff57dadbf.md) · [Manifest](abcff57dadbf.json) · [Actions](https://github.com/Septonious/itom/actions/runs/49037137507) | **PASS** · 11/11 sensitivity cases | Open | Unassessed | Unassessed |
| [052a0e4c](https://github.com/Septonious/itom/commit/052a0e4cbb2cab1d55b9f9fa15c2eb6441410dce) | [Local report](052a0e4cbb2c.md) · [Manifest](052a0e4cbb2c.json) · [Actions](https://github.com/Septonious/itom/actions/runs/49035032703) | **FAIL** · 3/11 sensitivity cases over 200 ms | Blocked | Unassessed | Unassessed |
| `6a213ace` with study at `522e8513` | [Cellular and home comparison](../cellular-requalification.md) | Standard checks passed. Separate sensitivity study failed | Blocked | Unassessed | Unassessed |
| `38c6d6b4` | [Subsystem audit](../codex-change-evaluation.md) · [handoff](../codex-handoff.md) | Subsystem evidence only | Open | Unassessed | Unassessed |
| `8733238f` and `e87a5e7c` | [CP14 and independent recheck](../independent-requalification.md) | Original suites passed with additional audit gaps | Historical | Unassessed | Unassessed |

## Latest decision

Keep [independent readers and exclusive writer ownership](../writer-integration.md) for controlled standalone work. Opt-in rotation reduces waiting behind unrelated bulk writes. The bulk median increased, especially under CPU contention. The earlier independent demand failures remain. Use the combined runner before proposing promotion.

## Previous decision at `ca3312b1`

Retain [intermittent demand pacing](../home-writes.md) for standalone work. The original 19 checks passed. Matched fixed-rate writes showed 27.4% fewer late completions. Six cases still crossed 200 ms, with 40,369 late writes and no losses. The separate alternating schedule failed four more cases. All existing cellular observations matched. Keep the 200 ms limit and strict criteria.

## Previous decision at `2b62a35a`

Retain [receipt-based pacing](../home-transitions.md) in standalone development. All 19 checks passed. The worst original sensitivity case was 195.75 ms. The new transition study reached 200 ms in four cases. The slowest transition window fell from 233.203 to 232.102 Mbps. Cellular records were unchanged. The strict median goal remains unmet.

## Previous decision at `abcff57d`

Retain [wide-window pacing](../home-pacing.md) for standalone development. All 19 offline checks passed. The worst home sensitivity case was 197.75 ms, and the slowest standard home window went from 242.745 to 242.483 Mbps. The strict median goal remains unmet. Match the cellular evidence and broaden independent timing schedules before promotion.

## Previous decision at `052a0e4c`

The local run passed 18 of 19 checks. It completed 253 top-level tests, eight fuzz seed suites, 20 short race repetitions and seven fuzz targets with 1,959,201 executions including repeats. The sensitivity check failed. The consolidated run preserves engine `b57d58235a7a6b8467008211dc784032fbfd264d`, fork `298b5a705cedb62ac6c6636608d72dcaaee6c286` and fixture tree `b96a053fa49b702c4e056274065b40e8e7b5628b`. The timing failures predate the workflow change. Its full command now includes the previously separate sensitivity study.

- **Home** — The 60 s, 1 ms grid produced 123,465 replies with no losses. Four reached exactly 200 ms. Min, median, p95, p99 and max were 118, 150, 176, 181 and 200 ms. The strict median goal of <125 ms remains unmet. The slowest complete synthetic service window was 242.745 Mbps. Practical application throughput and latency still require independent measurement.
- **Sensitivity** — Raising modeled publication time from 40 to 41 ms on that grid produced 40 late replies. At 45 ms there were 92 late replies on the 1 ms grid and 40 on the 250 µs grid. See the [complete distributions](052a0e4cbb2c.md). Investigate first-window pressure and sender wait without changing accounting or thresholds.
- **Cellular** — Keep the candidate opt-in. Track [recovery versus delay](../cellular-refinement.md) and [loss and tail regressions](../cellular-requalification.md#cellular-comparison) separately for each direction. The 750 ms late counter is descriptive. Independent matched efficiency evidence remains required.
- **Cost** — [Benchmark medians](052a0e4cbb2c.md#median-local-benchmarks) are local measurements. The earlier [receive-storage comparison](../cellular-requalification.md) recorded an extra allocation for partial tails and a provisional reverse-order slowdown. Use paired measurements on the same host before assigning significance to timing differences.

## Historical evidence by subsystem

[Admission](../admission.md) · [Cellular](../cellular-recovery.md) · [Estimator](../estimator-audit.md) · [Estimator profiles](../estimator-simulation.md) · [Session lifecycle](../session-lifecycle.md) · [Session data](../session-data-audit.md) · [Retention](../retention-audit.md) · [Persistence](../persistence-integrity.md) · [IMAP adapter](../imap-adapter-audit.md) · [Loopback](../local-mailbox-evidence.md) · [Evidence integrity](../evidence-integrity.md)

Preserve these records. For each new measured checkpoint add a row, a result snapshot, its machine-readable manifest, a durable raw log reference and an explicit next decision. Record incomplete and failed runs. Never infer field acceptance from offline evidence.
