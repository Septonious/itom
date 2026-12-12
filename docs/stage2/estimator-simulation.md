# Estimator simulated profile campaign

Base: a8048ab861d654c90d16bc629f819f536274d62f. This is a standalone estimator test, not a transport or network-controller qualification.

Four synthetic profiles: near-perfect 500 Mbps home (small variation), good cellular, mediocre cellular, and bad cellular (two explicit outages). Both directions operate simultaneously and independently, using 10 ms service steps, fixed finite FIFO buffers, sampled existing completed work, independent loss/uncertain receipt outcomes, delayed sink delivery and 500 ms counter intervals. The modeled link is not TCP, IMAP, a shared cellular radio scheduler, or a provider emulator. Its nominal rate is not the estimator's inferred capacity. A saturated window is achieved verified delivery, not a spare-capacity prediction.

The workload has idle, light, bulk, application-credit-starved, recovered bulk, and idle phases. Counters arise from completed receiver deliveries and serialized physical bytes. A separate oracle checks every reported window and timing distribution, age, size grouping, phase and direction, duplicate rejection, unobserved path isolation, silence and generation reset. 16 seeds per profile; short race runs use two seeds. Results must be taken from exact-revision CI. No active probes, runtime policy changes, live provider tests or application RTT claims.

## Independent schedules and missing observations

The second campaign adds 32 independent seeds per profile with rate and RTT bands changing on independent dwell schedules, longer outages, and a four-second counter-source blackout during active traffic. Timing observation continues during the blackout. Queue age is explicitly reported and checked at every sample; both rate windows and queue evidence age during silence. Resuming after a gap establishes a new baseline without inferring an unobserved rate. The next complete interval recovers measured rates. The fixture discards unoffered fractional bytes when the application is idle, so no new work is generated during credit starvation. The full short engine suite is included as an interface regression check. No change to scheduling or transport policy.
