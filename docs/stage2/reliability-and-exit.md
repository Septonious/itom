# Stage II reliability and exit measurements

**Hold packaging.** The field reference remains RC17. RC18 remains rejected. This cycle corrected two ways to lose evidence and a fixed-account dispatch failure. The development branch retains the previous writer ranking. The UI, server management, account limits and polling periods are unchanged. No live mailbox operations or phone runs were performed.

[Measured source](https://github.com/Septonious/itom/commit/02d1b34c9d6eba2d0746376ba755e10ff7f6d2c7) · [Results and fixture identities](results/02d1b34c9d6e.json) · [Acceptance policy](workflow.md)

## How far the original field capture is from 150 ms

The two windows came from [one RC17 session](rc18.md). Across the session, 1 of 563 adaptive replies took at most 150 ms. To move the median to 150 ms or below with that sample count, at least **281 more replies** would need to reach 150 ms (rank 282). Only 445 replies were below 200 ms. The nearest-rank p95 is reply 535, so **at least 90 more** would need to move below 200 ms. Those sets can overlap. These are counts for the original session. Each acceptance phase is scored separately.

For 560 matched rounds, subtracting each round’s relay challenge before sorting left a median of 161.279 ms and p95 of 213.436 ms. Even the 208 rounds that used account slot 2 on both legs measured 174.351 and 202.956 ms respectively. These are conditional observations. They neither predict Direct latency nor identify a faulty provider IP. Faster relay handling alone cannot remove enough time from this recording.

## Four matched replays of the final checkpoint

Each row uses three native workers on a single fixture with two Go scheduler threads. The source order alternates RC17 → candidate → RC18 and RC18 → candidate → RC17. The last two rows repeat the windows with measured first-row waits imposed on the fixture clock. All other timing columns matched for the 568 rows of window 1 and the 560 rows of window 2.

 Each idle bin covers one account on one side for 250 ms. Window 1 had no CONTROL APPEND in 1,331 of 2,048 bins. In window 2 the count was 692 of 1,280. The fixture uses default timing in those bins. Window 2 has only 10 s of observed upload service for a 15 s replay. The remaining 5 s use fixture defaults. The added relay RTT is 21 ms. These are offline experiments with a generated provider.

| Profile | Mbps down / up | App median idle / down / up | App p95 idle / down / up | Adaptive p95 idle / down / up | Higher p95 vs RC17 / RC18 |
|---|---:|---:|---:|---:|---:|
| Window 1 | 165.5 / 190.3 | 170.9 / 185.4 / 172.0 | 244.5 / 246.2 / 247.1 | 290.6 / 260.9 / 266.3 | 3 / 3 |
| Window 2 | 166.1 / 135.4 | 173.6 / 179.8 / 217.5 | 248.8 / 250.9 / 301.3 | 282.7 / 294.1 / 302.4 | 3 / 5 |
| Window 1 with stalls | 138.8 / 158.9 | 156.4 / 180.3 / 171.5 | 255.1 / 277.8 / 270.2 | 275.7 / 297.0 / 347.1 | 5 / 2 |
| Window 2 with stalls | 127.3 / 145.0 | 173.1 / 177.8 / 198.1 | 253.6 / 259.0 / 303.2 | 321.5 / 343.1 / 293.2 | 4 / 6 |

Latency is in milliseconds. Each comparison count covers eight series, covering idle, download, upload and recovery for application and adaptive RTT. **All 32 medians exceeded 150 ms and all 32 p95 values exceeded 200 ms.** The candidate had a higher p95 in 15 of 32 comparisons against RC17 and 16 of 32 against RC18. None of the four diagnostics qualified. Changing the order between different windows is insufficient to establish a causal difference.

Every transfer exceeded 100 Mbps both overall and in the weakest full post-ramp 10 s receiver window. Seven of eight also reached four consecutive 500 ms buckets at 100 Mbps by 5 s. The last download took 6 s. The first stress trial exercised 11 reader delays and the second exercised one. The candidate recorded all 32 pinned groups in each trial and zero dropped observations. Counts of declined adaptive admissions were 1, 1, 2 and 0. No figure here replaces the missing light traffic tests or a phone qualification.

## GitHub qualification

The [first run](https://github.com/Septonious/itom/actions/runs/49490552037) tested the sweep and replay corrections at 90fffc8b. Each of the 12 native workers supplied 96 pinned groups. All four comparisons produced 40 application and adaptive phase scores. The earlier missing groups did not recur in this run.

The Full 15 s trial cleared the absolute exit thresholds but had 18 higher p95 values than RC17 and 20 higher than RC18. The 60 s trial had 22 and 21 respectively. In the second 2 Mbps light burst the candidate had seven adaptive replies. The median was 105.634 ms, yet its maximum of 259.063 ms was also the nearest-rank p95. The reference p95 values were 125.512 and 135.717 ms. The candidate failed. Both Direct trials failed their independent historical screens.

The [second run](https://github.com/Septonious/itom/actions/runs/49493536053) tested the fixed-session repair and the private comparison command at 02d1b34c. The Stage II workflow pins checkout 7.0.1, setup-go 7.1.0 and upload-artifact 7.0.2 by upstream commit. The previous runner forced Node 20 actions onto Node 24. All 13 references now select Node 24 explicitly through the action versions. Only the revisions and tag comments changed in this workflow step. Permission settings, job inputs, artifact retention and failure handling were preserved. The tester compared both YAML and normalized bytes and exercised 36 shell scenarios. No separate actionlint or ShellCheck binary was available.

Both GitHub runs passed the 19 standalone checks and transport tests. The final transport job ran 43 selected Python tests, the mailstream race suite, the original recovery case, Go fixture tests, routing tests and the version check. A local discovery run passed 51 Python tests. The extended jobs were off. There were no interrupted GitHub workers. All 24 raw native reports were rescored. The absolute failures, p95 tables and regression counts reproduced.

| Final Full duration | Mbps down / up | Weakest 10 s down / up | Application p95 idle / down / up, ms | Adaptive p95 idle / down / up, ms | Gate |
|---|---:|---:|---:|---:|---|
| 15 s | 200.3 / 192.5 | 236.8 / 221.4 | 117.7 / 133.0 / 137.7 | 161.0 / 138.3 / 138.9 | Failed relative p95 |
| 60 s | 215.0 / 181.0 | 205.9 / 154.0 | 126.6 / 137.8 / 133.3 | 144.5 / 146.9 / 150.5 | Invalid comparison |

Both final Full workers cleared their individual absolute exit checks. The short trial nevertheless regressed in 12 of 40 phase comparisons against RC17 and 17 against RC18. The long RC18 worker reported eight peak connections and eight logins for each of a07 and a08 outside the reported grant. Its diagnostic grant and physical account checks failed. The comparator withheld all relative scores. All twelve workers still recorded all 96 pinned groups. The final Direct trials failed historical controls, including the 200 Mbps download ramp. The updated exit requirement stays at 100 Mbps.

A separate local 60 s Full run used the reverse order RC18 → candidate → RC17. The candidate sustained 172.8 / 166.8 Mbps. Its first 100 kbps light burst had an application median of 102.022 ms across ten replies and an adaptive median of 112.678 ms across seven replies. The corresponding p95 values reached 250.408 and 206.149 ms. Both missed the limit. All three workers supplied valid evidence. The candidate had a higher p95 in 14 of 40 comparisons with RC17 and 19 of 40 with RC18. This is a separate observation on a different runner. The invalid GitHub comparison remains recorded.

The next experiment should measure queueing, time to the first read, relay turnaround and return delivery on ordinary application traffic at the same time. Keep unmatched events visible. The recorded app traffic and the adaptive probes both miss their targets. A faster number on the probe alone would leave the application problem unresolved.

## A session failure with fast delivery

The keepalive test once reached `MAILSTREAM_PROTOCOL` on the first request after a burst. It passed in isolation and the unmodified RC18 control passed separately. That test did not trace the failing dispatch, so attribution remains open.

The tester then reproduced a deterministic failure independently. Both fixed and negotiated sessions use delivery feedback. On a fast fixed link the dispatcher could choose a batch larger than the session had negotiated. IMAP correctly rejected the unnegotiated size and the dispatcher closed the session. In the independent 40-case matrix, **12 failed on RC18**. The common factors were a fixed link, recent delivery samples and sufficient rate. The failures spanned one, two and eight accounts on both peers, starting with either an empty or full pacing allowance. An assertion that reads the pacer during dispatch needed locking. The tests now wait for initial route discovery before injecting the measurements. The corrected dispatcher passed all 40 cases in three ordinary runs, three race runs and ten race stress repetitions.

The fix checks the negotiated capability before choosing the pacing allowance. A fixed link uses the normal size. First transmissions on adaptive links can still expand under the original conditions. Retries keep the normal limit. Direct attempts to queue an unsupported size still fail. The tests verify byte identity, sequence, delivery accounting, deferred work at a full allowance and retry behavior. The adaptive eight-account workload used for exit tests already had the capability. No improvement in its RTT follows from the dispatch fix.

## Coverage and timing

[90fffc8b](https://github.com/Septonious/itom/commit/90fffc8bb324cf9a38a9c87738d67a60620d0fc4) separates a busy snapshot from a confirmed empty grant. In an eight-account Go reproduction, a busy slot after a02 caused both references to start again at a01. Eight usable slots then covered only six accounts. The corrected sweep keeps only its place in rotation across the busy slot. It discards deferred work and covers all eight accounts over eight usable offers. Confirmed emptiness resets the sweep. A partial snapshot can only offer accounts it checked. Normal admission still checks grant ownership and capacity.

The RC17 phone recording contained one busy link snapshot in 564 sweeps. This establishes that the condition occurs. It does not establish why earlier synthetic trials missed groups. A skipped admission and an unavailable snapshot are different events.

The worker and replay scorer now derive idle duration from the same frozen CSV. Each phone idle row contributes 250 ms. On the two RC17 timing profiles the old scorer expected 24 replies from each run and rejected 76 over 32 s and 45 over 20 s. The repaired evidence check accepted their actual coverage and still reported **17 failed exit checks on each of the initial RC18 runs**. A critic reproduced another error when 48 of the first 128 idle rows were quoted or zero-padded. Parsing fields restored 32 s from 20 s. Tests cover three schema versions, both custom labels, incomplete application and adaptive samples, changed source files, and missing service measurements. Ordinary screens still require their original counts.

## Why the writer changes were withheld

The historical comparison used successful CONTROL APPEND commands from the full RC17 session. There were 6,054 phone and 5,932 primary completions. A deterministic test alternated 75 and 35 ms for 16 completions against a steady 62 ms writer. The moving mean was 53.685 ms with deviation 21.036 ms. RC18 used 58.685 ms after its deviation discount. Using the full deviation gives 74.721 ms. The latter chose the steady writer in this test, but made the observed command tail worse.

For comparison, take the first observed successful command per writer starting in each non-overlapping 100 ms interval. Use only service measurements completed before that interval and at most 15 s old. Include intervals with at least two measured choices and rotate ties through each possible starting writer at 2 ms resolution. With the full deviation, command p95 increased from 76.650 to 77.445 ms on the phone and from 68.223 to 69.289 ms on the primary. These rotations reuse observations. They omit queue state, actual eligibility and feedback from changing selections.

The next experiment adjusted only fine-grained ordinary rankings with mean service at least 40 ms and deviation below half the mean. It used half the difference between the median of the last three successful completions and the mean, limited to ±5 ms. Two of four fresh samples at least 10 ms over the mean restored the full deviation. History belonged to one physical writer and session. On the later half of the same observations the command p95 fell from 76.356 to 74.407 ms and 68.328 to 68.007 ms. This exploratory result did not carry over to exit latency.

On a full local exit replay, the symmetric median adjustment increased application or adaptive p95 in 7 of 8 phase comparisons on window 1 and 1 of 8 on window 2 against the initial RC18 runs. Against RC17 the counts were 8 of 8 and 3 of 8. Adaptive upload p95 in window 1 rose by 80.896 ms compared with RC18. In window 2 application p95 improved in all four phases while adaptive recovery p95 increased by 15.089 ms.

The last experiment kept the repeated-delay rule and limited the median adjustment to −5 through 0 ms. It appeared better in all eight series against the first RC18 replay of window 2. Compared with RC17 it increased recovery application p95 by 24.364 ms. Against the repeat of RC18 it increased download, upload and recovery application p95 by 19.998, 28.239 and 0.708 ms. The two RC18 window 2 runs themselves differed by 54.176 ms in adaptive idle p95. This variation makes a causal speedup claim unsafe. The first valid rejection stopped further testing of that variant. No window 1 run was attempted with it.

All exploratory replays shared one provider, two Go scheduler threads, 15 ready readers, the same eight accounts and a 21 ms encrypted relay. The field timings and hashes were fixed before measurement. The early fixture used the corrected duration for canonical exports and preceded the additional CSV validation. The order was RC18 windows 1, 2, symmetric windows 2, 1, RC17 windows 1, 2, one-sided window 2, RC18 repeat window 2. Reversing windows alone does not balance the order of the implementations. Numerical results for those temporary experiments are separate from the final source comparisons.

## Reproduce a private comparison

Use clean local checkouts of the measured source and the pinned [RC17](https://github.com/Septonious/itom/commit/be9ee8cf56d425053d15997ed81d883e8f5fc857) and [RC18](https://github.com/Septonious/itom/commit/d70f19e09315e9c2dd3c6f3d4332b1d255eeed5d) references. The example uses the first time window from the RC17 capture. Set PHONE and PRIMARY to the two local archives, RC17 and RC18 to the pinned checkout paths, and OUT to a separate absolute directory outside the source tree. Have the Go dependencies available locally for all three workers. The second interval uses `304,324,324,340,342,352,354,378`. For reader stalls use `-stall-stress` in place of `-data-stress`.

~~~bash
export GOWORK=off GOTOOLCHAIN=local GOMAXPROCS=2 GOMEMLIMIT=768MiB PYTHONDONTWRITEBYTECODE=1
mkdir -p "$OUT"
(cd src/qualification && go build -mod=readonly -o "$OUT/fieldcapture" ./fieldcapture)
"$OUT/fieldcapture" -windows 240,272,272,288,289,304,305,313 -data-stress -out "$OUT/profile.csv" "$PHONE" "$PRIMARY"
python3 src/qualification/compare_native.py "$OUT/pair" \
  --candidate "$(git rev-parse HEAD)" --revision itom-2-0-rc18 \
  --rc17 "$RC17" --rc18 "$RC18" --route full \
  --replay rc8-home --field-profile "$OUT/profile.csv"
~~~

Repeat with `--reverse` and a fresh output directory to swap the two references. The protocol marker stays at `itom-2-0-rc18`. The source commit identifies the specific candidate. The comparison reads the original bytes once, binds all three arms to their SHA-256, schema and idle duration, and requires the corresponding service counters. The CLI keeps the timing CSV local. No CI input or output includes these recordings. A failing diagnostic returns a nonzero status. Check the comparison manifest for both measured failures and incomplete evidence. These mixed replays omit the light traffic cycles and can never authorize packaging.

Preflight and independent rescoring reject incomplete or out-of-order pairs before comparing p95, including when all three reports claim the hash of the same malformed input. Go and Python agreed on 334 checks, including the four actual profiles. A separate hand-padded 131,073-character numeric value exceeded Python’s default CSV field limit. Go accepted it. This case is rejected before scoring in Python. Exported uint16 values have at most five digits. The 1 MiB file limit is unchanged.
