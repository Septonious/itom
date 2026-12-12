# Estimator simulated profile campaign

Base: a8048ab861d654c90d16bc629f819f536274d62f. This is a standalone estimator test, not a transport or network-controller qualification.

Four synthetic profiles: near-perfect 500 Mbps home (small variation), good cellular, mediocre cellular, and bad cellular (two explicit outages). Both directions operate simultaneously and independently, using 10 ms service steps, fixed finite FIFO buffers, sampled existing completed work, independent loss/uncertain receipt outcomes, delayed sink delivery and 500 ms counter intervals. The modeled link is not TCP, IMAP, a shared cellular radio scheduler, or a provider emulator. Its nominal rate is not the estimator's inferred capacity. A saturated window is achieved verified delivery, not a spare-capacity prediction.

The workload has idle, light, bulk, application-credit-starved, recovered bulk, and idle phases. Counters arise from completed receiver deliveries and serialized physical bytes. A separate oracle checks every reported window and timing distribution, age, size grouping, phase and direction, duplicate rejection, unobserved path isolation, silence and generation reset. 16 seeds per profile; short race runs use two seeds. Results must be taken from exact-revision CI. No active probes, runtime policy changes, live provider tests or application RTT claims.

## Independent schedules and missing observations

The second campaign adds 32 independent seeds per profile with rate and RTT bands changing on independent dwell schedules, longer outages, and a four-second counter-source blackout during active traffic. Timing observation continues during the blackout. Queue age is explicitly reported and checked at every sample; both rate windows and queue evidence age during silence. Resuming after a gap establishes a new baseline without inferring an unobserved rate. The next complete interval recovers measured rates. The fixture discards unoffered fractional bytes when the application is idle, so no new work is generated during credit starvation. The full short engine suite is included as an interface regression check. No change to scheduling or transport policy.

## Final exact-revision qualification

Tested commit: `21bbb6853db962beb9499b11232ecfbfebe1a4ee`. [CI run 49027502263](https://github.com/Septonious/itom/actions/runs/49027502263) completed successfully, including both profile campaigns, the full estimator suite (96.6% statement coverage), five repeated short race suites, all eleven engine packages in short mode, and estimator vet.

The original home fixture under-represented service because its 256 KiB FIFO could not absorb one 10 ms service step at 500 Mbps. The initial workflow 49027187778 failed the home throughput sanity check (196.284 Mbps upload). The fixture was corrected to 1 MiB; this was not an estimator defect. Final results also discard residual unoffered bytes on entering a no-demand phase, and consequently supersede earlier reported results.

| Profile / schedule | Up Mbps | Down Mbps | Up median / p95 ms | Down median / p95 ms |
|---|---:|---:|---:|---:|
| Home fixed | 464.187 | 463.855 | 38 / 46 | 38 / 46 |
| Good fixed | 23.292 | 71.077 | 86 / 169 | 64 / 107 |
| Mediocre fixed | 6.039 | 19.597 | 158 / 486 | 116 / 285 |
| Bad fixed | 1.516 | 3.247 | 298 / 804 | 238 / 779 |
| Home varied | 463.812 | 462.392 | 38 / 46 | 38 / 46 |
| Good varied | 22.242 | 68.441 | 96 / 154 | 67 / 99 |
| Mediocre varied | 5.578 | 18.079 | 202 / 419 | 139 / 256 |
| Bad varied | 1.205 | 2.568 | 423 / 803 | 328 / 682 |

192 duplex seeded sessions, 44 modeled seconds each. Across the two full campaigns (not counting repeated CI runs), 217,130 sampled observations, 16,465 rejected duplicate callbacks, 3,177 timeout observations, 1,764 ambiguous observations, 613 zero-delivery busy windows and 31,488 complete counter intervals. All checked rate windows, timing distributions, queue ages and generation states matched the independent reference. The varied campaign deliberately omits 2,048 directional counter sampling opportunities, then checks the new baseline and subsequent recovery. Do not equate exact accounting with estimates of unused physical capacity or the true population of unsampled RTT.

Scope verdict: standalone passive estimator and queue freshness qualified for these offline fixtures. State and observation counts describe freshness and evidence quantity; no statistical confidence score, routing policy, transport optimization, active probing or live measurement collector is introduced. Device overhead, actual end-to-end observation provenance, provider behavior and field acceptance remain outside this checkpoint. The profile parameters are illustrative, not operator measurements. Finite tests cannot prove absence of all defects.
