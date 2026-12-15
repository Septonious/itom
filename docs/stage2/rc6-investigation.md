# ITOM 2.0 Stage II · investigation after RC5

**Decision — retain the repair on the development branch and hold RC6.** The previous client could keep a delivery receipt waiting indefinitely while apparently healthy accounts accepted short requests. We reproduced that mechanism and eliminated the specific starvation case. End-to-end tail latency and sustained receiver throughput remain open. No new handset measurement exists for this code.

[RC5 field windows and per-account tables](rc6-fields.md) · [Trial register with all misses](rc6-results.md) · [Selected source](https://github.com/Septonious/itom/tree/feb3ff96acf31e5558aefc396453ab889c66414e) · [Source index](rc6/source-manifest.csv) · [Declaration matrix](rc6/declaration-matrix.csv) · [Package deltas](rc6/source-deltas.csv)

## What the two RC5 captures establish

The captures comprise 774 and 630 phone events plus 141 and 142 server events. Their revision labels match RC5. The screenshots and the two pairs of archives are independent of all later CI work. Rates below are decimal Mbps. Ping columns follow the display order. All RTT series use **minimum / median / p95 / maximum** in ms. P95 uses nearest rank unless a historical source states otherwise.

| Run | Speedtest ↓ / ↑ | Idle / ↓ / ↑ ping | Jitter | Adaptive path for whole session | During download |
|---|---:|---:|---:|---|---|
| 1 · exit configured | 0.83 / 52.1 | 226 / 335 / 347 | 11 | 199.2 / 253.4 / 397.3 / 990.0 (341) | 218.4 / 304.8 / 415.7 / 960.1 (72) |
| 2 · direct | 0.80 / 27.7 | 238 / 553 / 342 | 12 | 193.2 / 261.5 / 450.2 / 817.4 (297) | 198.2 / 353.7 / 671.9 / 817.4 (72) |

- The first server used selective forwarding. Its counters reached 79 direct decisions and 35 through the exit. From roughly 41 to 57 seconds, the direct counter rose from 34 to 63 and the exit counter stayed at six. Previous streams can keep carrying data. The trace cannot identify each Speedtest flow or demonstrate an exit-only run. The same slowdown with forwarding off rules out the exit as a necessary condition.
- The phone's direct resolvers returned 30 + 5 replies with zero failures, then 7 + 18 with ten failures. Fallback was off. The ten failures merit separate treatment. The first download was already unusable with all 35 lookups answered.
- Nine server observations during **each** download all reported 524,288 bytes of delivery allowance. Eight in each had at least 500,000 bytes in flight. The sender already had the small starting window when observed. An earlier increase followed by contraction cannot be inferred. The final direct observation and first selective observation show zero flight.
- Sampled last bulk receipt RTTs were **466 / 2,838 / 5,585 / 5,585** and **305 / 4,294 / 5,971 / 5,971**. Server retransmission counters advanced from 0 to 249 and 31 to 114. Maximum sampled phone interactive queue waits were 1,811 and 9,570.8 ms. Phone receipt backpressure reached 0 and 122 respectively. No CONTROL reconnect appeared during those windows. The connection count and cheap IMAP command times alone concealed the loss of progress.
- The mobile UI's 30-second echo box measures a moving window. The second capture's 119 replies and no timeout at screenshot time can coexist with a failing application transfer. An adaptive reply can use a healthy account while an older receipt on another account is still waiting. Only 10 and 3 pinned samples survived during download. Per-account tails there are poorly constrained.

### A scale check for the observed failure

If a sender can recycle W bytes every T seconds, its approximate goodput scale is 8W/T bits per second. For 512 KiB, a 4.294-second receipt interval gives 0.977 Mbps and 5.971 seconds gives 0.702 Mbps. The selective median gives 1.478 Mbps. The differences from Speedtest are expected given partial flights, duplicate work and two-second samples. Deltas of the server's delivered counters between the first and last download observations give **0.894 and 0.690 Mbps** over about 16 seconds. This is a separate consistency check. The counters and Speedtest measure different boundaries.

For 200 Mbps over a 200 ms receipt loop, roughly 5 MB of useful confirmed flight is needed. At 150 Mbps over 150 ms it is 2.81 MB. Expanding a stalled 4.294-second loop to 200 Mbps would instead need 107.35 MB before overhead, beyond a 32 MiB pending budget. Blind credit growth is unsafe. We kept the starting window, ownership and pressure bounds.

A tagged APPEND measures the time until a sender sees command completion. Visibility can precede it. With two serial pre-visibility legs of 96 ms each there is only 8 ms left in a 200 ms budget for both reads, link transit, scheduling and any remote hop. That is a model calculation, with no independently observed physical floor. The sensitivity experiment changes how much of the same service budget occurs before visibility. It does not change the provider.

## Revisiting the preliminary comparison

The supplied preliminary assessment stops at [da206443](https://github.com/Septonious/itom/tree/da206443878ad1db248734033ed6acfa8c946a72). Its latest reported field failure was RC4. Its source inventory was useful for locating boundaries. We have since run the six-subject comparison, reprocessed the two RC5 trace pairs and repeated the independent standalone demand experiments. The earlier assessment's warnings about the difference between the standalone controller and the deployed product still apply.

| Reference | Field Speedtest ↓ / ↑ | Field idle / ↓ / ↑ ping | RTT series | What it can support |
|---|---|---|---|---|
| A · 1.5.1 RC16 | 222 / 326 reported | 158 / 169 / 171 | — / 122 / 168 / 235 (145), then — / 141 / 170 / 303 (131) | Strongest historical throughput. Sampled runtime, maxima from separate segment summaries, historical screenshot alignment uncertain. |
| B · 1.7.0 RC7 | 127 / 223 | 150 / 169 / 181 | — / 127 / 173 / 194 (114) | The retained log began after Speedtest. It contains no sustained upload. The later 109 / 185 result is separate. |
| C · 1.7.0 RC10 | 111 / 115 | 155 / 162 / 161 | App — / 133.573 / 167.482 / 230.686 (66), pinned — / 175.668 / 270.089 / 420.127 (130) | 2 app and 39 pinned replies above 200 ms. Typical and pinned observations differ materially. |
| 1.7.0 RC22 | — | — | — | Last pre-MultiDNS source in this lineage. No verified link to the 199 / 173 screenshot. |
| D · da206443 and successors | — | — | — | New tests are from the controlled provider. No deployed result can yet be attributed to these changes. |

These observations come from the supplied qualification history and [RC5 evidence](rc5.md#historical-and-development-checks). Missing minima stay blank. A source reference alone cannot identify the installed binary. We kept the three distinct controls, RC22 and RC5. Each CI job checks out pinned production files separately from the workload. Historical failures remain part of the comparison.

## Source decomposition

The [Go indexer](../../scripts/stage2/fragments.go) reads production Go declarations under src/mailstream, src/core and src/native for Linux amd64 and Android arm64. It filters build constraints, parses syntax without comments and hashes formatted declarations. Methods include receiver names. Grouped declarations count as a unit. The matrix aligns 2,266 keys by package, symbol and platform set. Equal letters **within one row** mean equal syntax, followed by filename and line range. Missing symbols use a dash. This does not resolve transitive dependencies or prove reachability. Generated dependencies, vendored code, tests, alternative build tags and Kotlin are outside this count. We compared the Android changes separately.

| Source | Declarations | Identical | Modified | Only here | Only in target |
|---|---:|---:|---:|---:|---:|
| [58da8299](https://github.com/Septonious/itom/tree/58da8299e08b2b8c65ea2d4a3b81ad6d98a5ad5c) | 1453 | 1176 | 209 | 68 | 703 |
| [8d2e7eb0](https://github.com/Septonious/itom/tree/8d2e7eb0e83b797e1a8ebeddc97067df282ae7bb) | 1477 | 1233 | 207 | 37 | 648 |
| [f8321f72](https://github.com/Septonious/itom/tree/f8321f72d7e0cd659b011f0dd662bd438bba8047) | 1509 | 1267 | 201 | 41 | 620 |
| [090fb630](https://github.com/Septonious/itom/tree/090fb630109210afe59cd354824d28586420042c) | 1702 | 1398 | 175 | 129 | 515 |
| [0f4de5c5](https://github.com/Septonious/itom/tree/0f4de5c59bedcacafe55b4c805c21a45ff14e9bc) | 2074 | 2055 | 19 | 0 | 14 |
| [da206443](https://github.com/Septonious/itom/tree/da206443878ad1db248734033ed6acfa8c946a72) | 2080 | 2072 | 8 | 0 | 8 |
| [a5e64a88](https://github.com/Septonious/itom/tree/a5e64a882b67e28ef7a68018ca093d28df6ecc2d) | 2088 | 2088 | 0 | 0 | 0 |
| [8e1aefcc](https://github.com/Septonious/itom/tree/8e1aefccc04e2a84a9e8c640d52add817a35e2fc) | 2088 | 2086 | 2 | 0 | 0 |
| [40c31f74](https://github.com/Septonious/itom/tree/40c31f74a8a8b4ef76baf10a0159b216c595d99e) | 2088 | 2087 | 1 | 0 | 0 |
| [feb3ff96](https://github.com/Septonious/itom/tree/feb3ff96acf31e5558aefc396453ab889c66414e) | 2088 | 2088 | 0 | 0 | 0 |

The target is feb3ff96. A Git tree comparison confirms that src/mailstream, src/core, src/native and engine are identical to a5e64a88. We reused its declaration records for that identical tree. Across all ten sources there are 18,647 indexed declarations. The current carrier differs from deployed RC5 in 19 matched declarations and 14 additions across the three Go roots.

### Who actually owns each decision

| Boundary | Historical behavior | Current behavior and decision |
|---|---|---|
| Android, TUN and application | Earlier clients have different route, UI and session wiring. | Android chooses device route and DNS. The native stack delivers TCP and UDP to the integrated Go session. The fixture uses the native adapter with generated destinations. It does not measure phone scheduling, RF or a real Speedtest site. |
| Session, wire, crypto | The three finalists share mail protocol foundations. The later product has additional state. | Keep current identity binding, authenticated sealing, sequence and replay checks. Receipts retain their individual sealed bytes. No wire migration is needed. |
| Startup and admission | A/B/C share startup helpers. Grant handling and tunnel callers changed. | Keep the current authenticated grant, make-before-break fences, two-account minimum and actual ready-role checks. Eight granted from fifteen gives 32 client roles. A historical requested list is weaker evidence. |
| Allocation and health | A and B have matching allocation source. C changes it. Shared health helper code does not prove equal workloads. | Keep current per-user allocation, account limits and committed peer checks. A dynamic trial can use extra accounts and cannot qualify the fixed-eight policy. |
| Physical I/O | Four roles per active account and bounded tag occupancy. CONTROL and DATA have distinct connection costs. | Keep independent writers, readers and two CONTROL tag slots. Command success is distinct from verified delivery. No new socket pool. |
| Receive and discovery | A/B/C share the scale reader. Work arriving at that reader differs. | Preserve explicit ownership and asynchronous completion. The replay separates visibility, tagged completion and physical demand. A slower FETCH alone is insufficient to identify a stalled publisher. |
| Urgent publication | A has a dedicated urgent publisher. B/C have an additional feedback queue. A nominal spare tag can remain unusable while another tag is occupied. | One publisher owns pending work. A ready urgent publication shares space with compatible receipts already accepted. Publication never waits for a new receipt. |
| Feedback timing | B uses a short 2 ms collection interval. C uses 8 ms and lengthens the bulk receipt delay from 8 to 16 ms. Modern grouping has an absolute deadline up to 32 ms on measured slow writers. | Keep absolute deadlines. Drain ready items before a zero timer can split a batch. Replace the idle 1 ms polling loop with a completion signal and a fresh occupancy check. |
| Tiny DATA | C suppressed duplicate tiny receipts for 250 ms and experimented with extra copies for selected short isolated work. | Restore the duplicate receipt guard with 128 direct-mapped slots in the receive loop. An eviction costs a redundant receipt. A collision, expired interval or reversed clock never suppresses a needed acknowledgement. No additional hedged copy. |
| Bulk credit and pacing | All keep a 512 KiB initial grant. A lacks the later Wi-Fi ceiling. B/C share delivery and stream sources, including the conditional 16 MB/s carrier ceiling. RC22 can lift this with evidence. | Preserve authenticated credit, full-round evidence and pacing. The 128 Mbps equivalent applies conditionally to carrier bytes. It cannot explain sub-Mbps progress. The extra gain experiment failed. |
| Sequencing and stream credit | Existing ordering, reassembly and per-stream limits differ from the standalone study. | Keep bounded pending bytes and stream admission, no receipt from speculative output and no credit from a timer. Test concurrent new streams alongside steady transfers. |
| Retention and rotation | Active cleanup competes for owner time. Historical ownership tests are imperfect. | Preserve generation checks, budget charging, verified reuse and mandatory cleanup. Reject both moving every proof onto the independent publisher and the smaller live retirement page. No folder deletion. |
| Relay and DNS | A changed relay lineage, B/C share one relay tree, RC22 predates integrated MultiDNS. RC4 uses QUIC. | RC5 and the candidate retain TCP/TLS paired forwarding and selective server policy. Ordinary DNS continues to race the two configured direct resolvers. No auxiliary DNS carrier was introduced. |
| Diagnostics and failure recovery | Historical sampled values can repeat and miss brief peaks. | Report queue and receipt age, command occupancy and explicit error counts. A skipped probe supplies no RTT. Tests include post-load and fresh HTTPS completion. |
| Standalone engine | The reference branches do not use today's separate engine lifecycle. | In the product the integrated session still owns delivery. The standalone conductor, estimator, IMAP contracts and tests provide independent evidence. Their suite cannot confer field acceptance. |

Follow [client entry](../../src/core/tunnel/api.go), [server](../../src/core/tunnel/server.go), [admission](../../src/mailstream/imap.go), [publisher](../../src/mailstream/interactive_writer.go), [folding](../../src/mailstream/feedback_fold.go), [receipt processing](../../src/mailstream/session.go), [window](../../src/mailstream/delivery.go), [home rate budget](../../src/mailstream/rc5_home_budget.go) and [resolver](../../src/native/resolver.go). The standalone [conductor](../../engine/conductor) has a distinct state machine. Adding a second authority over the same account would make the ownership problem worse.

## What broke and how we isolated it

In the previous publisher an urgent work item could arrive without a feedback-join hint when a tag was occupied. Standalone feedback could not take the final reserved slot. A continuing sequence of urgent messages could therefore go out while already accepted receipts stayed behind. Rapid small writes, several new TLS connections and UDP can sustain this condition. The network can continue to answer probes while the bulk sender stops earning new credit.

1. [Deterministic regression](../../src/mailstream/feedback_starvation_test.go). Reserve one tag, accept 16 overdue receipts, then inject two urgent records. The old implementation published only 2 of 18 in three of three attempts, leaving 16 records and 8,880 bytes charged. The new one publishes 18 in exactly two APPENDs with the physical encoded charges checked. This proves an implementation defect. It does not establish that every field stall was caused by it.
2. [Restored progress](https://github.com/Septonious/itom/commit/0c7146db4c17ee6f949f7e3fd6b5d2a6f9f8fe69). Recheck the accepted backlog at dispatch. Share up to 16 records total, at most 4,096 added feedback bytes, same pipe and session. Preserve a carry item across incompatible work. The two previous CI controls failed during download and missed 1,229 and 1,037 of 1,350 UDP echoes. Under the same mixed configuration both repaired runs completed at 74.2 / 97.0 and 96.5 / 101.8 Mbps. These are first-pass results.
3. [Slow command handling](https://github.com/Septonious/itom/commit/47c820447edea6a06b7790f6da8fa51880fd9966). Wake on tag release or cancellation. Use observed service to rank occupied writers. Retain the immutable head while a slow command completes and collect compatible work after acquiring the slot. The final bound is eight recent service intervals, each capped at 125 ms. This can add wait on a provider capable of parallel operations. Real release wakes immediately. Receipt age, shared count and queue observations make this trade-off visible.
4. [Short bursts and duplicates](https://github.com/Septonious/itom/commit/a5e64a882b67e28ef7a68018ca093d28df6ecc2d). Coalesce a short urgent burst for at most 2 ms on a measured slow adaptive link with recent bulk. Avoid overdue writers during exploration and keep the original deadline. Do not apply a new wait to isolated idle work or fast links. [Tiny receipt guard](../../src/mailstream/small_receipts.go) applies only to duplicate authenticated IMAP DATA up to 4,096 bytes.
5. [Resolver fault injection](../../src/native/resolver_burst_test.go). The baseline lost 10 of 35 requests when the first two datagrams for each affected lookup received no reply. A single primary resend halfway through the existing 250 ms budget, on the same protected socket, recovered these synthetic failures. Invalid replies remain excluded. New timeout, other error and retry counts aid diagnosis. The field record lacks packet-level evidence to prove silence caused the ten real failures.

### Changes we rejected

| Experiment | Observation | Decision |
|---|---|---|
| Local serialized batch only, then ranking, then completion wake | Direct mixed runs 85.9 / 104.0, 78.6 / 83.4, 102.2 / 116.8 Mbps | Keep event-driven wake. A single run cannot isolate the ranking contribution. |
| Spread optional probes by 125 ms | Fewer pinned samples and worse UDP in the local comparison | Keep the original probe schedule and coverage. |
| Rank fresh feedback only | Local asymmetric 58.4 / 84.9 compared with 50.5 / 118.0 for the combined design | Reject an upload regression without a demonstrated latency win. |
| 8e1aefcc, route storage proofs through independent CONTROL and raise one pacing interval | Zero complete native passes out of four. Two knobs changed together. | Revert both. No single-factor attribution. |
| 40c31f74, retire up to 16 live UIDs under low pressure instead of up to 64 | Zero of four passed. One run recorded nine successful logins for one account. | Restore the earlier behavior. A login count alone does not establish nine simultaneous connections or causality. |
| Treat all APPEND delay as delay to receiver visibility | At 40c31f74, moving half the modeled CONTROL service behind visibility changed direct download median from 343.6 to 190.0 ms while throughput fell from 55.4 to 48.0 Mbps. | Preserve both timing assumptions. Changing the fixture cannot be counted as a transport gain. |

Local experiments ran on a shared two-CPU host. Candidate trials use clean revisioned jobs. Archived replay controls have a measurement-only overlay and the result records the resulting dirty flag. There is substantial run-to-run variance even with identical code.

## Comparing the six production sources

The [six-way comparison](https://github.com/Septonious/itom/actions/runs/49176754416) ran 24 trials. The selected source repeated the same four conditions in [the final replay](https://github.com/Septonious/itom/actions/runs/49179468847). These are independent hosted workers. One trial per cell gives direction and an opportunity to reproduce failure. It cannot rank small differences with confidence.

The worker uses a common local Go mailbox service and native TCP path. Production code comes from the pinned source. A build overlay supplies measurement support to old workers. We request eight accounts and verify the outcome separately where the old telemetry permits. Historical fixtures do not establish the modern granting contract. To keep comparison possible across generations, these four columns exclude the later six-flow UDP train.

| Subject | Ordinary direct ↓ / ↑ | Delayed paired ↓ / ↑ | Direct with direct trace delays ↓ / ↑ | Paired with selective trace delays ↓ / ↑ |
|---|---:|---:|---:|---:|
| A · RC16 | 281.9 / 318.9 | 119.5 / 117.6 | 0.8 partial, 24/32 openings | 55.0 / 78.5 |
| B · RC7 | 124.0 / 122.9 | 112.0 / 88.5 | 18.1 partial, 31/32 | 50.7 / 68.3 |
| C · RC10 | 117.4 / 121.1 | 86.7 / 90.4 | 13.2 partial, 31/32 | 33.5 / 74.9 |
| RC22 | 198.7 / 212.7 | 67.3 / 71.0 | 14.9 partial, 31/32 | 18.3 / 59.1 |
| RC5 | 214.8 / 236.1 | 54.9 / 91.8 | Aborted | Aborted |
| D · da206443 | 211.7 / 224.2 | 97.9 / 122.2 | 40.3 / 81.7 | 60.3 / 118.6 |
| Selected · feb3ff96 | 207.7 / 232.0 | 89.0 / 101.2 | 38.6 / 108.2 | 80.3 / 133.5 |

The historical field leader A was also fastest in ordinary conditions. Its direct stress run lost eight opening echoes, so a wholesale rollback would keep a known failure. D was slightly faster than the selected build in two downloads. The selected build recovered more upload capacity on both trace replays and improved paired download. The [full register](rc6-results.md) includes opening echo timings, failed transfers and early controls. The earlier RC22 Go run and two targeted repeats failed the delayed FETCH, interactive publication and shared-folder tests. All three named cases passed three shuffled repeats on the newer code. Two fixtures have changed over time, limiting any inference from those tests alone.

## Reproducing RC5 under mixed traffic

The [replay workflow](https://github.com/Septonious/itom/blob/feb3ff96acf31e5558aefc396453ab889c66414e/.github/workflows/itom-2-mail-replay.yml) keeps the simpler tests and archived QUIC comparison. In the new mixed case, 32 additional TLS connections arrive in four waves of eight, starting 500 ms apart. Each verifies 64 bytes after handshake. The transfer flushes short fragments before sustained writes. Six UDP flows together send 90 packets/s during download and 48 during upload. Each 48-byte echo has a three-second deadline. Both directions use 15 seconds of offered work. The load combines the traffic types observed together in the field. Flow counts and timing are approximations.

The initial pressure model uses LITERAL+, a 96 ms service parameter with a third of that value as jitter amplitude, a 6 ms tag component and additional DATA delay. For trace timing, [field_tail.go](../../src/qualification/provider/field_tail.go) replays eight ranked writer observations per two-second interval, independently for phone and server during download. The model discounts nominal access and tag time, rotates the ranks across lanes and records use on both sides. Ranking retains the observed spread but discards original account identity and some persistence. Initial traces have only snapshots. A visibility sensitivity case moves half of CONTROL service after publication while retaining command occupancy. None of these assumptions is a direct measurement of internal mailbox processing.

| Last mixed trials | Mbps ↓ / ↑ | Download application RTT | UDP returned ↓ / ↑ | Peak sampled queue wait ms | Server retransmissions |
|---|---|---|---|---:|---:|
| RC5 direct | Stalled | Incomplete | 100/1,350 · — | 7,488.8 | 106 |
| RC5 paired | Stalled | Incomplete | 544/1,350 · — | 11,359.9 | 403 |
| Selected direct | 120.4 / 114.7 | 171.3 / 232.2 / 309.6 / 369.5 | 1,350/1,350 · 720/720 | 124.8 | 0 |
| Selected paired | 121.9 / 131.2 | 173.8 / 232.4 / 322.7 / 492.8 | 1,350/1,350 · 720/720 | 130.6 | 0 |
| Direct, direct delays | 43.9 / 119.6 | 147.2 / 302.8 / 849.5 / 946.4 | All | 322.7 | 45 |
| Paired, direct delays | 33.9 / 128.0 | 148.5 / 316.5 / 631.0 / 981.2 | All | 137.3 | 3 |
| Direct, selective delays | 98.2 / 130.7 | 161.7 / 242.3 / 360.8 / 384.7 | All | 205.5 | 0 |
| Paired, selective delays | 99.5 / 122.7 | 160.6 / 248.2 / 376.9 / 425.0 | All | 159.4 | 0 |
| Direct, direct delays, earlier visibility | 85.8 / 135.8 | 88.4 / 193.7 / 382.5 / 1,012.0 | All | 756.8 | 69 |
| Paired, selective delays, earlier visibility | 114.2 / 136.1 | 80.9 / 131.2 / 218.4 / 276.2 | All | 222.3 | 1 |

Across seven sets, **0/14** archived RC5 mixed controls completed and **14/14** matched development trials completed. Those fourteen repairs span multiple source revisions. On the final eight mixed cases all **16,560 UDP echoes** and **256 opening echoes** returned. No missing upload was counted as a zero-loss train. Worst UDP reply was 2,664.0 ms. Timely delivery still needs work. Comparison of both routes with both traces shows the larger effect followed the delay pattern. The mixed workload reproduces the field failure pattern. The exact Speedtest rates and provider timeline have not been reconstructed.

## Native home decision

Use [the unchanged checker](../../src/qualification/home_gate.py). Strict requires over 200 Mbps each way, median below 125 ms and quiet p95 at most 150 ms. The alternative requires 150 Mbps with median at most 100 ms and p95 at most 150 ms. Both require a maximum of 200 ms, five-second ramp, ten-second floors and every coverage, completion and recovery check. A per-account or post-load failure counts even when application timing looks excellent.

The [extended native suite](https://github.com/Septonious/itom/actions/runs/49179468851) used a 500 Mbps home model, 15 available accounts, eight active, two cycles alternating 100 kbps, 500 kbps, 2 Mbps and 5 Mbps with idle, plus full transfers in both directions. Standard uses LITERAL−, plus uses LITERAL+. The holdout changes the timing model. All trial phases and each failed limit are in the [register](rc6-results.md#all-native-policy-misses). The pooled summary below is descriptive only. Unsent opportunistic probes are listed separately from replies.

| Test group | Scope | RTT in ms (replies / attempts) | Above 200 ms | Skipped |
|---|---|---|---:|---:|
| 15 s standard | application | 39.2 / 72.3 / 103.8 / 141.0 (1381/1381) | 0 | — |
| 15 s standard | adaptive | 41.9 / 81.4 / 113.4 / 175.5 (1570/1570) | 0 | 17 |
| 15 s standard | pinned | 39.3 / 81.5 / 114.4 / 235.5 (2548/2548) | 3 | 550 |
| 15 s plus | application | 40.9 / 73.1 / 102.4 / 137.5 (691/691) | 0 | — |
| 15 s plus | adaptive | 42.9 / 81.2 / 114.0 / 224.4 (785/785) | 1 | 8 |
| 15 s plus | pinned | 40.5 / 81.9 / 115.8 / 192.9 (1272/1272) | 0 | 268 |
| 60 s standard | application | 38.7 / 76.1 / 107.0 / 140.0 (1410/1410) | 0 | — |
| 60 s standard | adaptive | 40.4 / 82.5 / 118.4 / 370.8 (1494/1494) | 1 | 20 |
| 60 s standard | pinned | 39.0 / 83.0 / 118.1 / 378.2 (2388/2388) | 4 | 570 |
| 60 s plus | application | 39.9 / 74.9 / 106.8 / 189.1 (1408/1408) | 0 | — |
| 60 s plus | adaptive | 41.5 / 82.4 / 114.9 / 220.1 (1484/1484) | 2 | 26 |
| 60 s plus | pinned | 40.6 / 82.3 / 115.8 / 306.8 (2352/2352) | 6 | 568 |
| Provider holdout | application | 58.2 / 98.1 / 136.2 / 214.2 (669/669) | 1 | — |
| Provider holdout | adaptive | 52.8 / 111.6 / 153.1 / 187.8 (798/798) | 0 | 20 |
| Provider holdout | pinned | 58.8 / 111.0 / 156.8 / 283.8 (1270/1270) | 3 | 293 |

**Nine of twelve** exceeded 200 Mbps in both directions on the full transfer averages. All reached 150 Mbps on that measure. **Zero of twelve** met either policy. The 60-second direct LITERAL+ run reached 249.8 / 247.0 Mbps but two post-load checks hit 200.728 and 220.116 ms. The 15-second paired holdout reached 167.2 / 172.9 Mbps but one account reached 283.85 ms. Two earlier strict successes in four trials on a5e64a88 did not generalize to a repeat on identical production source. Do not mix the best speeds and the best timings across runs. Repeated full promotion runs are pending these failures.

## Standalone engine and app integration

The [shared offline report](results/feb3ff96acf3.md) and [identity record](results/feb3ff96acf3.json) report 19/19 on Go 1.27.1. The independent evidence below ran separately from clean 8e1aefcc, which has engine tree `0569abfd867359de40e38df205739b0190e3f4f6` and study tree `7b2937a385a15dbc8e263ea0f29fe1ef9c969f18`. Both match the selected source. The calculations cover the standalone model, whereas the field product still schedules real mail through src/mailstream.

| Finite-demand case | Paired misses / cases | Late / offered writes, both directions | Lost |
|---|---:|---:|---:|
| Fixed | 6 / 84 | 40,369 / 3,717,696 | 0 |
| Additional | 0 / 24 | 0 / 1,100,640 | 0 |
| Alternating | 4 / 24 | 6,150 / 1,152,000 | 0 |
| Writer ownership | 137 / 288 | 555,872 / 13,335,040 | 0 |

**147/420** combined cases failed. The ownership study accounts for 137 misses and has more cases than the others. It measures the sensitivity to an occupied physical writer at fixed release times. Treating completed transmissions as the demand source would hide waiting. The separate occupied burst study missed 104/336 phases. Cellular grant sweeps missed 111/320 and 335/640 directional cases. Their two-account subsets missed 16/64 and 116/128. We retained the two-account floor.

The standalone stream study produced 200 ordinary and 144 validation rows. Light-load losses were 69/244,800 and 640/300,672. Bulk losses were 7,140/842,414 and 9,927/1,178,790. These runs are measurement-only. Their successful process exit does not confer qualification. A matched live mobile reference remains outstanding.

### Android and CLI

[UI change](https://github.com/Septonious/itom/commit/b324b27d62f0982e310b04a836a3d6ca6532278c) · [Layout fixture](https://github.com/Septonious/itom/commit/25dabd5d95086fc333a6cc69ce5fede81137b08d) · [Final build and emulator checks](https://github.com/Septonious/itom/actions/runs/49179468868)

- The diagnostics screen groups connection and route timing, then DNS and tracing. Min, median, p95 and max share a labeled row. Account cards collapse to the two most useful timings. Expansion shows traffic and a short mail RTT window. Direct mode no longer labels that row as exit latency.
- The trace export is reachable above the account list. Explanations wrap. Network settings use shorter text. Connection progress has its own planet state. Navigation and scroll checks cover the last of eight accounts.
- The Linux amd64 and ARM64 app development build passed its integration job and Android 15 emulator launch. The unpopulated app and a separate disposable populated-layout variant were tested independently. The latter uses synthetic data. Its screenshots verify layout only. The production variant continues to identify as RC5. Do not mix it with the original field pair or distribute it as RC6.
- Regression checks include server routing, exit selection, transfer authentication, writer wakeups, backlog, receipt ordering, duplicate suppression, reconnect and video keepalive. The full mailstream run on clean feb3ff96 took 386.9 seconds. 264 top-level tests passed, zero failed and six experimental tests were skipped by design. Those six then passed with their feature tags. This does not enable any experimental tags in the app.

The full core run passed 157 top-level tests and skipped one preset check pending its data files. The skipped case then passed against the archived RC5 GeoIP and GeoSite pair. Native mobile and route policy tests passed, as did 13 Python gate tests and four race-enabled repetitions for the qualification provider and worker.

<details>
<summary>Android 15 screenshots from the candidate build and populated fixture</summary>

The standard app shows the disconnected home screen, settings and the network menu at ordinary and larger type sizes.

![Android settings and large type](rc6/settings.jpg)

The synthetic device shows a collapsed view, an expanded account and the last of eight accounts after scrolling.

![IMAP diagnostics with synthetic values](rc6/diagnostics.jpg)

</details>

## Native cellular and slow-link diagnostics

The stock worker on this host uses a variable 30–150 ms phone command path and 20–40 ms server path, with 15 seconds of offered work and up to 30 additional seconds for each HTTP request to drain. The UI, physical radio, handset load and public network are outside this model. All main trials used the same worker and provider digests, a grant of eight from fifteen, one light cycle and a direct or encrypted local target. Rates include drain. Complete results appear in the [mobile register](rc6-results.md#mobile-diagnostic).

- **170/88 Mbps ceiling, paired** gave 57.8 / 49.2 Mbps. Download RTT was 70.7 / 157.1 / 272.5 / 279.5, upload 96.7 / 192.3 / 306.5 / 414.9. The separately recorded 5G screenshot cannot serve as a matched baseline.
- **20/10 Mbps** gave 11.3 / 6.1 direct and 10.6 / 6.4 paired. The download phases took 43.1 and 43.2 seconds. Upload p95 reached 679.9 and 904.6 ms. Finishing just before timeout leaves little margin.
- **5/5 Mbps, eight concurrent streams** reached the same 45-second download deadline twice while still delivering data. 17.66 and 18.19 MB arrived before failure. The first run returned all 94 probes at 66.4 / 523.9 / 965.7 / 1,050.3 ms. Cancelling all eight requests at 15 seconds let upload start, but the upload response then timed out. A separate single-stream control finished at 3.1 / 3.0 with download RTT 84.9 / 536.4 / 996.8 / 1,066.0 ms.
- **Queue sensitivity** used an isolated worker overlay. Only the local HTTP origin's requested TCP send buffer and the simulated phone application's send-buffer settings changed to 64 KiB. Eight streams then completed at 3.1 / 3.1, with 37.4 and 30.6 seconds of total phase time. Download RTT remained 94.8 / 543.1 / 985.7 / 1,100.0 ms. One run supports a backlog explanation for the deadline, with no evidence of a latency fix. Linux may double the requested SO_SNDBUF. The overlay changes both ends and cannot isolate a single buffer. Production and qualification defaults remain unchanged.

At 3.1 Mbps useful throughput, the extra 30 seconds can drain about 11.6 MB, or only 1.45 MB per stream if evenly divided across eight. HTTP writes can be accepted by several socket, TUN and peer buffers before useful bytes reach the receiver. A 256 KiB burst alone takes 419 ms at a raw 5 Mbps before encoding. A 512 KiB delivery allowance takes about 1.35 s to recycle at the measured useful rate. Neither figure is a measured per-packet delay. They motivate testing smaller bursts independently from the outstanding-byte contract.

### Smaller paced bursts, rejected

On a disposable overlay we kept the delivery allowance and replaced the paced byte quantum below 2.5 MB/s with the larger of 60 ms of measured service, the next record and 64 KiB plus 512 bytes. The unmeasured first flight and ordinary fast path were untouched. This was a conditional limit per paced send, so it only applied where the existing controller requested pacing.

- The 5/5 single-stream trial improved from 3.1 / 3.0 to 3.6 / 3.6 Mbps. Download p95 fell from 996.8 to 834.4 ms. Upload p95 rose from 782.6 to 967.7 ms.
- The eight-stream run still timed out on download. The 3.6 Mbps result was partial.
- At 20/10 direct it completed at 11.6 / 7.3 versus 11.3 / 6.1 Mbps. Download p95 fell from 514.9 to 395.9 ms but upload p95 rose from 679.9 to 742.3 ms. Startup also varied between runs. This one pair does not isolate a causal gain.

The three experiments are labeled quantum in the trial register and retain their separate worker digest. They provide no repeatable two-way latency or stability win. Keep the existing pacing. All eleven local cases, including the timed cancellation, the one-stream control and the buffer overlay, are listed separately from hosted CI.

## Trial identities and reproduction

The [register](rc6-results.md) includes 58 historical and repeated common-workload comparisons, 36 native home screens and 107 sensitivity trials, plus the separate local mobile cases. Unsuccessful controls and abandoned experiments remain visible.

| Prefix | Code | Native home | Delivery stress |
|---|---|---|---|
| home / first | 0c7146db | [49173510893](https://github.com/Septonious/itom/actions/runs/49173510893) | [49173510897](https://github.com/Septonious/itom/actions/runs/49173510897) |
| h2 / s2 | 47c82044 | [49174454513](https://github.com/Septonious/itom/actions/runs/49174454513) | [49174454531](https://github.com/Septonious/itom/actions/runs/49174454531) |
| h3 / s3 | da206443 | [49176754444](https://github.com/Septonious/itom/actions/runs/49176754444) | [49176754447](https://github.com/Septonious/itom/actions/runs/49176754447) |
| h4 / s4 / c4 | a5e64a88 | [49177617283](https://github.com/Septonious/itom/actions/runs/49177617283) | [49177617303](https://github.com/Septonious/itom/actions/runs/49177617303) |
| h5 / s5 / c5 | 8e1aefcc | [49178079453](https://github.com/Septonious/itom/actions/runs/49178079453) | [49178079437](https://github.com/Septonious/itom/actions/runs/49178079437) |
| h6 / s6 / c6 | 40c31f74 | [49178629611](https://github.com/Septonious/itom/actions/runs/49178629611) | [49178629537](https://github.com/Septonious/itom/actions/runs/49178629537) |
| h7 / s7 / c7 | feb3ff96 | [49179468851](https://github.com/Septonious/itom/actions/runs/49179468851) | [49179468847](https://github.com/Septonious/itom/actions/runs/49179468847) |

[Original RC22 comparison](https://github.com/Septonious/itom/actions/runs/49173510924) · [Overlapping TCP control](https://github.com/Septonious/itom/actions/runs/49174852335) · [Historical matrix](https://github.com/Septonious/itom/actions/runs/49176754416) · [Standalone CI](https://github.com/Septonious/itom/actions/runs/49179468854)

Use the clean tested checkout, Go 1.27.1, Python 3 and the repository's pinned modules. Write results outside the checkout. The commands below use generated mailboxes and local target services. They do not require a subscriber profile.

```bash
git worktree add --detach ../itom-feb3ff96 feb3ff96acf31e5558aefc396453ab889c66414e
cd ../itom-feb3ff96
export GOWORK=off PYTHONDONTWRITEBYTECODE=1
out=$(mktemp -d)
(cd src/mailstream && go test -mod=readonly -count=1 -timeout 15m ./...)
(cd src/native && go test -mod=readonly -count=1 ./...)
(cd src/qualification && python3 -m unittest test_home_gate test_stage2_gate && go test -race -count=4 ./...)
python3 scripts/stage2/qualify.py
python3 src/qualification/replay_home.py "$out/direct" --revision itom-2-0-rc5 --field-mix direct --field-tail
python3 src/qualification/replay_home.py "$out/cross" --revision itom-2-0-rc5 --field-mix exit --field-tail --tail-source direct
python3 src/qualification/stage2_screen.py "$out/home" --expected-revision itom-2-0-rc5 --seconds 60 --mode plus
```

For the remaining variants use the exact arguments in [home](https://github.com/Septonious/itom/blob/feb3ff96acf31e5558aefc396453ab889c66414e/.github/workflows/itom-2-native-home.yml), [replay](https://github.com/Septonious/itom/blob/feb3ff96acf31e5558aefc396453ab889c66414e/.github/workflows/itom-2-mail-replay.yml) and [comparison](https://github.com/Septonious/itom/blob/feb3ff96acf31e5558aefc396453ab889c66414e/.github/workflows/itom-2-compare-rc22.yml). A failed policy deliberately returns nonzero. Inspect the JSON even when a job allows an archived failure. The version string identifies the protocol family here. Always check the source hash, worker and provider digests alongside it. No build was tagged as RC6.


## What remains before RC6

1. **Find the source of the remaining delay.** Record local durations for admission, queue residence, tag acquisition, literal flush and tag completion on the publisher. Correlate with reader wake, fetch completion, authenticated receipt, allowance change and verified application progress using bounded session-local identifiers. Track overwritten observations and missing pairs. Never subtract clocks on different machines. Keep tracing opt-in, within one session and its five-minute retention limit.
2. **Locate the recovery spikes.** Preserve both directions and per-account sampling. Correlate the instant of the last full-size write with reader cleanup, tag age, Go scheduling pauses and the final reply on each path. The current two-second snapshots cannot distinguish a 200 ms scheduling pause from a mailbox stall. Reject a change that only shifts observations into skipped probes.
3. **Make drain observable.** Record bytes offered by the application, accepted by each endpoint and verified at the far end at the send cutoff, then the remaining backlog by elapsed time. Repeat 5/5 and 20/10 on both paths with unmodified send buffers. Test bounded backpressure at the ingress and at each receiver independently. A timed cancellation must leave a usable next stream. Do not extend the request timeout as a workaround.
4. **Preserve controls and independently qualify.** Keep the original three sources, RC22 and RC5. Require the starvation regression and every mixed case including opposite trace timings before the full home repetitions. Run the independent ownership and cellular studies after controller changes. The two complete home policies, field verification, matching client and server identities, and physical resource checks remain separate. The current build is a development checkpoint. No Stage III migration or release promotion follows from this report.
