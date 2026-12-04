---
title: "ITOM transport architecture outlook"
subtitle: "Field evidence, transport design and the path to 1.7.0 RC1"
date: "3 December 2026"
geometry: margin=0.82in
fontsize: 10pt
mainfont: "DejaVu Serif"
monofont: "DejaVu Sans Mono"
colorlinks: true
---

## 1. Architecture decision

Build a session-oriented transport over a pool of IMAP mailboxes. Keep logical TCP streams alive independently of the IMAP connections that carry their records. Give interactive records a bounded route to a ready writer and an active reader. Expand bulk concurrency separately in each direction only when the receiving application consumes more unique bytes without an unacceptable increase in interactive delay. Keep the existing Android routing and exit-policy boundary above the carrier.

Three different performance goals emerged from the project. Historically, ITOM delivered a strong home result of **172 Mbps down, 339 Mbps up, 164 ms idle and 185/189 ms loaded ping**. The user’s product objective is **near 150 ms RTT, a hard 200 ms ceiling under perfect conditions, and at least 150 Mbps each way with eight active accounts, ideally 200 Mbps**. The five-account diagnostic experiment used **50 Mbps simultaneously each way and a 650 ms per-account loaded p95**. The last two goals have different scopes. The supplied captures qualify neither the eight-account product target nor the separate five-account experiment. A more aggressive 100 ms objective in the draft plans should remain a separate infrastructure-dependent research target.

**Recommended first configuration.** Retain operator account order, server grants, long-lived stream identity and verified mailbox ownership. On a healthy five-account pool, spread bulk workers before doubling up on a login. Provision independently schedulable interactive work without permanently removing one fifth of the pool from bulk use. On a mobile-like path, start with fewer simultaneously busy bulk workers and keep the remaining grants available. Four busy workers is a sensible mobile comparison point from these captures. Five mailboxes, eight bulk workers and the number of open TLS sockets are three different quantities.

**Where the two design proposals agree and diverge.** Adopt the clean-sheet plan’s session ownership, independent credit and custody ledgers, directional progress and fault replay. Take the other plan’s ideas of useful-rate estimation, workload classes and selective repair as candidates with simple controls. Its proposal to unify reception on IDLE conflicts with the field notification delays. A bandwidth estimate alone also cannot limit receiver memory, mailbox occupancy or control queueing. Keep those constraints explicit. Retain the proven session and storage semantics from past releases where their tests apply; no entire historical RC earned all of today’s requirements.

**Two deployments need distinct decisions.** On Rambler both endpoints are ordinary IMAP clients. Only tagged replies, independent reader observations and verified bodies are observable. The clean-sheet plan also proposes an operator-controlled mailbox service. On that service a server-local store adapter could deliver committed records to the exit and publish responses through the same authenticated namespace, saving reader detection and remote commands on the server leg. Put it behind the same ordering, ownership, durability and credit contract as a loopback IMAP reference. Compare both adapters against identical sink bytes, limits and latency clocks. This is the branch with a credible way to remove a provider turn; its gains cannot be booked against Rambler or assumed on Android.

**RC1 decision, 2 December.** Field traces confirm roughly 140 ms session RTT on quiet intervals. The current native fixture reproduces sub-150 ms application echoes at idle and breaches the 200 ms ceiling on every active account during duplex. The next development comparison gives ordinary interactive traffic a bounded wait for a physical writer. Section 3 gives the field measurements and section 9 specifies the reference, competing changes and release decision. Field performance of the 1.7 transport remains unmeasured.


## 2. Capacity and latency from the raw carrier

The following rows use the two most recent raw-infra-1.3 reports. Each worker transferred four 256 KiB logical payloads per phase. Upload is confirmed APPEND with later body verification. Download is FETCH of prepared records and may benefit from caching. Duplex sends and fetches equal byte counts on separate connections; the two rates use the same wall time. They therefore have the same numerical value by construction. A symmetric row does not establish a symmetric link.

| Path | Workers / accounts used | Upload only, Mbps | Download only, Mbps | Duplex Mbps each way | Duplex seconds |
|---|---:|---:|---:|---:|---:|
| Wi-Fi | 4 / 4 | 45.5 | 148.8 | 49.4 | 0.679 |
| Wi-Fi | 5 / 5 | 64.9 | 186.5 | 59.0 | 0.711 |
| Wi-Fi | 8 / 5 | 100.4 | 245.0 | 97.3 | 0.689 |
| Cellular | 4 / 4 | 23.7 | 33.5 | 20.6 | 1.626 |
| Cellular | 5 / 5 | 27.8 | 32.0 | 24.1 | 1.738 |
| Cellular | 8 / 5 | 35.0 | 63.1 | 25.4 | 2.644 |

**Repeatability depends on the path.** Three five-account Wi-Fi captures with eight workers delivered 81.617, 81.489 and 97.342 Mbps each way. Two cellular captures with four workers delivered 22.146 and 20.634. With eight workers cellular delivered 7.339 and 25.381. In the slower run a single duplex FETCH took 8.600 s. In the faster run three accounts recorded APPENDs around 1.13 s during the same duplex window. Repeated same-login trials returned IMAP NO at higher concurrency. These observations support account spreading and correlated-stall handling. They do not identify a fixed Rambler connection limit or a universally optimal worker count.

**Time to read a complete small message.** Each entry is the median of 25 64-byte observations, five per account. Read each cell as elapsed time from the original submission. Polling and IDLE were separate sweeps. The medians cannot be added or subtracted to reconstruct an individual packet.

| Latest path | APPEND tag during polling | SEARCH sees message | Verified body after SEARCH | IDLE signals | Verified body after IDLE |
|---|---:|---:|---:|---:|---:|
| Wi-Fi | 79.3 ms | 120.0 ms | 132.7 ms | 659.4 ms | 681.5 ms |
| Cellular | 110.5 ms | 193.5 ms | 230.9 ms | 611.7 ms | 675.4 ms |

Across **220 baseline publication rows** in those two captures, neither independent observer reported visibility before the APPEND tag. Polling observes visibility at an instant after it occurs; this evidence cannot identify the internal commit time. An authenticated NOOP, a pinned-account probe, one mailbox delivery, a serial mailbox echo and Speedtest ping each time different work. Earlier successful 64-byte remote echoes on Wi-Fi had medians of **274 and 476 ms**. Both latest captures ran auto mode and the remote echo returned IMAP NO. Wi-Fi resolved the service to 198.18.1.148, consistent with address synthesis or an intermediary. Cellular resolved public Rambler endpoints. Network labels alone do not isolate radio effects.

**What the 150 ms target means.** For a single serial echo, if the first leg of that very echo takes 133 ms, at most 17 ms remain for all return-path and endpoint work under a 150 ms target, or 67 ms under a 200 ms ceiling. If that first leg takes 231 ms, the ceiling is already exceeded. These are arithmetic budgets, not predictions made by doubling same-device medians. A remote server has a different reader location; an application ping can use another account and destination. The historical 140 ms observation and these present measurements can both be true.

**Decision.** Use about 80–100 Mbps each way as a demonstrated Wi-Fi **burst** range for these five accounts and about 20 Mbps each way as a cellular **planning** figure from these sessions. Do not extrapolate either linearly to fifteen accounts. Keep terminal failures, timeouts and unavailable measurements in the evidence.


## 3. What successive ITOM releases actually established

| Source | Observation | Architecture consequence |
|---|---|---|
| 1.1.5 and 1.1.7 RC2 FIX3 | Historical review reports 290/340 Mbps peaks and roughly 200 ms loaded for 1.1.5; 355/359 Mbps Speedtest with 202 ms idle and 224/220 ms loaded for FIX3, with some build-identity uncertainty. | Keep 1.1.5 as a stability reference. Earlier high throughput rules out a universal low carrier speed ceiling. |
| User’s home Speedtests | 180/299 Mbps with 167 ms idle and 193/196 ms loaded; 172/339 with 164 and 185/189 ms; a different run reached 202/102 with 49 ms jitter. Later reports included 22.0/17.9 and 14.9/13.2 Mbps. | Retain complete vectors of throughput, latency and jitter. Selecting the best upload and best download from different runs invents a result. |
| 1.5.0 RC15–20 | The six client/server capture pairs contain detailed IMAP timings; client control APPEND median ranges from 53.0 to 187.1 ms across these captures. Both endpoints show long operation tails. | Model measured control work and local waiting separately. Preserve common stalls. |
| 1.5.1 RC7 and RC16 | Matched-exit RC7 retest was 101/128 Mbps, sampled p95 189.5 ms and max 206 ms. RC16 had two substantial sessions with sampled p95 166.6/170.0 ms and high native peaks, and another short session with 333.6 ms p95. | Use RC16 for useful behavior and RC7 for a matched-exit comparison. Native peak counters cannot stand in for delivered application throughput. |
| 1.6.0 | RC1 had sampled p95 149.35 ms with negligible load. RC5–9 had startup failures in the retrospective. RC10 could start in 3.07 s; its steady-state p95 was 188.75 ms in idle evidence. | The reported ~140 ms minimum is plausible. Startup progress and useful service under load must both be explicit gates. |

**Cross-check against raw operation events.** Nearest-rank p95 over control APPEND events carrying a duration in the indicated detailed event archives. Maxima describe observed events. Filtering on an operation does not turn its duration into whole-session RTT.

| 1.5.0 capture | Control APPEND count | Median / p95 / max, ms | Control FETCH median / p95 / max, ms |
|---|---:|---|---|
| RC17 client | 9,002 | 53.0 / 111.9 / 935.3 | 6.9 / 40.5 / 1,062.3 |
| RC17 server | 8,742 | 68.8 / 129.9 / 791.0 | 22.2 / 73.8 / 825.0 |
| RC20 client | 7,874 | 62.8 / 185.0 / 1,601.6 | 6.7 / 55.5 / 1,602.0 |
| RC20 server | 9,686 | 103.4 / 256.3 / 1,679.0 | 21.8 / 81.7 / 1,648.6 |

**A concrete false positive.** Exact 1.6.0 RC8 passed the narrow early-visibility synthetic screen three times: mean directional results of 225.37/223.81 Mbps and mean idle p95 of 52.54 ms. The same release family includes a field RC8 startup failure. A synthetic benchmark that starts after the path is already usable, or exposes records early, can rank the wrong revision first. Include cold setup and delayed visibility in the qualification path.

In the latest cellular run, 64-byte foreground delivery during eight-worker duplex had a median of **454 ms**, with four samples and a maximum of **596 ms**. In the preceding cellular run, five samples gave **469 ms median and 2,904 ms maximum**. The raw probe reproduced stalls without ITOM’s controller. The controller still determines whether one stall blocks an unrelated OPEN, response or credit update. The traces establish both risks without assigning a percentage of every spike to either cause. The earlier **51.7 Mbps mobile comparison was VLESS** and is excluded from ITOM results.

### What the phone actually displayed

Six available 1.5.0 Android exports identify their builds. The table uses unique, revision-matched `client_runtime` snapshots with active lines and a positive session RTT. The account column includes each ready, active, non-standby account marked RTT-fresh with a positive value. A snapshot can retain a previous probe reading. Counts therefore describe what the user could see at sampling times. Packet-level latency, failure rates and individual probe timing require different evidence. Each cell gives **min / median / nearest-rank p95 / max in ms** and the observation count.

| 1.5.0 field build | Displayed session RTT (n) | Fresh account RTT (n) |
|---|---|---|
| RC15 | 290 / 451 / 761 / 1,049 (64) | 297 / 500.5 / 985 / 2,503 (254) |
| RC16 | 139 / 174 / 304 / 1,925 (144) | 72 / 231 / 763 / 7,103 (1,349) |
| RC17 | 142 / 172 / 269 / 374 (169) | 83 / 231 / 426 / 842 (1,505) |
| RC18 | 141 / 166 / 312 / 439 (137) | 144 / 200 / 433 / 1,008 (1,218) |
| RC19 | 144 / 201.5 / 373 / 517 (88) | 9 / 242 / 560 / 1,273 (1,036) |
| RC20 | 142 / 192 / 416 / 473 (95) | 44 / 247 / 601 / 1,625 (990) |

**The remembered minimum has a traceable source.** In 1.5.0 RC16, 58 intervals between adjacent snapshots with zero increase in either native byte counter gave session RTT **139 / 163.5 / 189 / 201 ms**. One reading exceeded 200 ms. IMAP housekeeping and probes could still run during those intervals. The full-session account median was 231 ms. These observations justify keeping a near-150 ms quiet target and judging each mailbox separately.

**Stream churn at light load.** Within 1.5.0 RC17, adjacent connected snapshots no more than three seconds apart with positive combined native traffic below 100 kbps gave **142 / 169.5 / 220 / 306 ms** with an unchanged TCP stream count (36 intervals, four above 200 ms). With a changed count they gave **145 / 174 / 274 / 295 ms** (31 intervals, nine above 200 ms). In the 100 kbps–2 Mbps band the corresponding readings were **152 / 173.5 / 274 / 274 ms** (eight) and **156 / 198 / 305 / 305 ms** (17). Rate is eight times the change in uploaded plus downloaded bytes divided by elapsed seconds. Counter resets and long gaps are excluded. This within-build association motivates varying churn at fixed offered bytes in the fixture. The field intervals cannot isolate causality or detect opens and closes whose net count was zero.

**Throughput has a different historical reference.** One home Speedtest delivered **172/339 Mbps**, with **164/185/189 ms** idle/download-loaded/upload-loaded ping and **12 ms** jitter. Another delivered **180/299 Mbps**, **167/193/196 ms** and **14 ms** jitter. The **202/102 Mbps** run had **183/204/193 ms** and **49 ms** jitter. A later regression reached **22.0/17.9 Mbps**, **178/248/318 ms** and **38 ms** jitter. The screenshots supply workload summaries for separately loaded directions. Exact build and active grant are unconfirmed for these screenshots. They support achievable speed and latency trade-offs on real routes. They cannot establish eight-account simultaneous goodput, worst-account delay or a packet maximum. The 1.1.5 stability report, the build-attributed 1.5.1 RC7 matched-exit retest, and RC16’s native peaks in the historical table serve distinct comparison roles.

**Provider contribution.** Re-reading the final five-account raw-infra captures, a 64-byte SEARCH followed by a verified body took **101.64 / 132.71 / 159.97 / 161.24 ms** on Wi-Fi and **198.36 / 230.85 / 278.96 / 301.75 ms** on cellular. The equivalent IDLE notification then body took **533.46 / 681.50 / 726.23 / 729.84 ms** and **577.33 / 675.41 / 726.53 / 770.75 ms**, respectively. Each distribution contains 25 successful observations, five per account, with zero unsuccessful observations in those rows. This is one mailbox publication on the probe device. Keep active reader discovery available during traffic and measure the actual two-leg path at the client. A 150 ms guarantee on these cellular observations would require the first leg alone to finish sooner than any recorded sample.


## 4. Runtime and physical ownership

| Owner | Owns | Contract under failure |
|---|---|---|
| Android native bridge and Linux exit | App routing decision, socket binding, origin TCP state, delivered byte counters | Bind routing policy once per flow. Record direct, bypass and tunnel destinations separately. Propagate half-close and terminal errors to the app. |
| Authenticated session per device | Epoch, stream registry, receipt state, capability negotiation and recovery contract | Preserve valid logical streams across mailbox reconnections. Fence late completions by epoch and connection generation. |
| Stream mux, per direction | Offsets, stream and session credit, class queues, deduplication and bounded reassembly | A gap holds only its affected stream. A slow sink withholds consumption credit for that stream. Bound total reassembly across the session. |
| Server allocator | User entitlement, device subdivision, account lease epochs, physical socket admission | Account numbers follow configured order. Multiple devices cannot multiply one user’s grant. Count shared physical connections across sessions and roles. |
| Directional scheduler | Active workers, runnable demand, service estimates, one expansion trial at a time | Keep the last working assignment while a new lane logs in and proves delivery. Base decisions on recent progress. |
| IMAP adapter per physical role | TLS, selected mailbox, UIDVALIDITY/cursor, command serialization and cancellation | Every command has an owner; isolate a stuck role, preserve uncertainty after a lost acknowledgment, then replace it with a new generation. |
| Custody and maintenance | Persisted ownership ledger, reservations, uncertain writes, reclamation and rotation | Enforce quota before dispatch. Cleanup runs outside the live path, with bounded I/O and operator-visible unresolved debt. |

**First connection layout.** Per active account and endpoint, begin with a writer and a reader for the appropriate outbound and inbound mailbox. Distinguish logical roles from physical connections. A selected connection can wait inside an IMAP operation; a second Go goroutine sharing it does not create independent progress. Across the pool keep at least one ready scheduling opportunity for small/control records while admitting bulk work. Compare a reserved writer on a healthy account with a pool-wide cap on outstanding bulk writes. Grant a separate interactive reader/writer pair only where socket admission and measured latency justify it. The one-account fallback must still carry control, with an explicit degraded-latency status when all available connections are busy.

**Session sequence.** The server issues a provisional lease bound to the authenticated user, device, server and session epoch. The first ready account completes a small authenticated exchange in both directions. Bring the VPN data plane online when the exit and a usable return path are ready; show remaining accounts as warming. Start other leased connections with bounded overlap. Admit a stream by independent OPEN/OPEN-OK state and an idempotent stream ID. If the existing authentication contract permits early encrypted data, carry the first bytes with OPEN, credit-limit them and hold them until OPEN is accepted. A late OPEN cannot resurrect a cancelled stream. A duplicate OPEN cannot dial the origin twice.

**Account policy.** With 15 configured accounts and one healthy user, propose rounding half up to eight baseline grants on either network. With two simultaneous users and compatible requests, prefer disjoint consecutive grants, e.g. 1–4 then 5–8 for two four-account requests. When demand exceeds the remaining eligible pool, subdivide fairly by user before device and permit explicit shared leases subject to socket and mailbox capacity. A grant authorizes use; its warm, busy and draining worker counts are separate. On a deteriorating path, stop assigning new records to the lane, preserve outstanding receipt/recovery state, and close after drain or bounded migration. Interactive latency must survive a standby login failure.


## 5. Delivery protocol and critical path

**Two clocks and three acknowledgments.** For one full application echo use a single endpoint’s monotonic submission-to-verified-reply interval. At each endpoint locally record enqueue, carrier submit, tagged response, independent observation, body ready, authentication, reassembly and consumption. Correlate with record and stream IDs. One end cannot infer the other end’s clock offset or the provider’s durable commit. Serial echo time contains both mailbox legs plus endpoint work; operations within a leg can overlap. Do not add independent stage p95s or subtract a NOOP median from an echo median to estimate a provider delay.

**Reception.** Use a selected reader, progress by UID on a known UIDVALIDITY epoch, then authenticate and dispatch records to streams. Start with the probe’s active discovery as a reference. Compare it locally to UID-range FETCH that retrieves the data in the discovery operation when safe. Track highest *contiguous processed* position and bounded gaps; mailbox UIDs can have holes and are never session record IDs. A UIDVALIDITY change invalidates the cursor; rescan the owned mailbox under a budget and deduplicate by authenticated record ID. A missed EXISTS is recoverable. Use IDLE as an optional sleeping hint on a quiescent path; when traffic is expected, allow independent bounded discovery without waiting for an IDLE notification or a bulk reader to finish.

For a nominal 20 ms polling period with instant queries and random arrivals, residual polling wait averages 10 ms and is below 20 ms. The real probe sleeps after a query; command time and server-side visibility add delay. At five readers a rigid 20 ms cadence can issue up to roughly 250 queries/s before accounting for query time; eight readers imply 400/s per endpoint. Use an endpoint-wide token budget, schedule reads preferentially on paths with outstanding work, back off when idle, and allow a local stream opening to request an immediate read. An unsolicited downlink after full idle has no local OPEN to trigger discovery. Preserve one wakeable reader and a budgeted safety scan; include this first-downlink latency explicitly when comparing idle policies. Record empty commands per useful record and mobile wakeups. The RC history contains much higher empty-command rates; an always-on fast loop would recreate a known cost.

**Record format and custody.** Negotiate a versioned authenticated envelope binding user/device session, direction, key epoch, record sequence and negotiated features. Inside it carry bounded frames with stream ID, stream offset, type, length and payload. Use existing reviewed cryptographic primitives and handshake; specify nonce uniqueness per key/direction across retries and restart, replay window, key rotation and downgrade rejection. An exact record retransmission reuses the already sealed bytes. A newly sealed record gets a fresh sequence/nonce. Route hints grant no authority.

1. APPEND tagged OK records a carrier outcome. An EOF after submission means unknown outcome and retains the storage charge.
2. An authenticated receiver receipt acknowledges a record ID or cumulative range plus bounded gaps. It can retire sender flight state once, subject to the negotiated durability contract.
3. Application consumption advances monotonically increasing stream and session credit. Deletion or verified absence in an owned mailbox separately releases the storage reservation.

Writes can be pipelined within configured count and byte caps. Coalesce ordinary feedback into outgoing traffic; bound feedback age and send independently when forward progress depends on it. Prefer selective repair of demonstrated gaps. A missing final record may produce no later gap; use a bounded checkpoint/query exchange before retransmission, with backoff and expiration. Duplicate or reordered feedback cannot inflate credit. After an uncertain write, reconcile by stable authenticated identity and folder generation; never delete from an unrelated or ambiguous folder.

**Scheduling.** Reserve service for small OPEN, FIN, reset, credit and interactive DATA. Bound the interactive queue by bytes and age, and protect bulk from control floods with a separate bounded quota. Use per-stream fair scheduling within each class. Coalesce large records only on busy bulk paths. A short interactive frame bypasses a bulk fill timer. Reassign work at record boundaries; preserve stream offsets and a bounded reorder window. Keep opposite directions independent except for their explicitly shared physical and memory budgets.


## 6. Quantitative sizing and controller behavior

| Engineering relation | Checked example | Design consequence |
|---|---|---|
| Payload goodput = 8 × verified unique bytes / wall seconds | Latest Wi-Fi duplex: 8 × 8,388,608 bytes / 0.689413 s = 97.34 Mbps per direction. Latest cellular, same bytes / 2.644019 s = 25.38 Mbps. | Account for drain, failed windows and the slower completion. Distinguish a subsecond transfer from sustained service. |
| Flight bytes ≈ useful bytes/s × effective receipt cycle | At 200 Mbps and a 150 ms cycle, 3.75 MB per direction; at 200 ms, 5.00 MB. Equal shares across eight accounts would be 469/625 kB each, respectively. | A starting estimate under steady service. Measure the actual receipt cycle. Reassembly, retries, ciphertext and mailbox reservations require separate budgets. |
| Useful service ≈ workers × record bytes / mean worker cycle | For 256 KiB, eight independent serial writers at 0.20 s/cycle yield 83.89 Mbps; reaching 200 Mbps requires ~19.1 equivalent outstanding records at that cycle. | Consider bounded pipeline depth and larger bulk batches; neither creates underlying bandwidth. Correlated stalls invalidate independent-worker scaling. |
| Non-preemptible serialization = 8 × record bytes / service bps | 256 KiB occupies ~419 ms at 5 Mbps before protocol overhead; 16 KiB occupies ~26.2 ms. A 20 ms blocking budget at 5 Mbps admits at most 12,500 wire bytes. | Choose size from estimated directional service and queue-delay budget. A separate connection can remove local head-of-line waiting; a shared radio or mailbox bottleneck remains. |
| Base64 bytes = 4 × ceil(raw bytes / 3) | For 262,144 B, 349,528 B before MIME headers and folding. A recorded probe message was 358,911 B, about 73.0% logical payload. | At that efficiency 200 payload Mbps needs ~274 Mbps of message bytes per direction before TLS, TCP and feedback. Negotiate literal8/BINARY where byte verification succeeds; retain Base64 fallback. |
| Sizing for a two-way objective | 200/200 Mbps = 50 MB/s aggregate application data at the endpoints. Five equally loaded accounts would need 40 Mbps each per direction; eight need 25. | Budget server CPU, IMAP sessions, buffers, exit and Android bridge accordingly. Real accounts have unequal service rates. |

**Per-direction controller.** Start with a fixed, bounded reference policy. Observe new runnable bytes, queue age, delivered unique bytes, physical outstanding work, recent errors, per-account progress and fresh small-message tails. Use matching-window rate and delay comparisons. Trial one change while retaining the working set. Expand across an unused granted account before opening an additional writer on a busy login. Under sustained backlogged demand keep a trial only if useful throughput improves beyond its normal variation and the interactive budget holds. Short bursts can immediately use already warm capacity. A grant change updates the allocator first; only proved directional workers enter selection. A TCP stream-count change alone does not justify login, migration or expansion.

When rates are low with no demand, leave the capacity estimate unknown. When several lanes stall in an overlapping interval, group them by endpoint/network and reduce concurrent bulk admissions; opening more logins into the same failure is unlikely to help. Preserve a healthy independent progress path. A single slow lane should first lose new bulk assignments; shrink gradually after the other lanes have proved capacity. Use a cooldown and separate scale-up/scale-down criteria. Treat an IMAP NO with no explanatory code as a rejected operation, without hard-coding a provider-wide limit. Maintain feedback separately in upload and download. A read-heavy path can tolerate a level of concurrency that harms duplex interactive latency.

**Statistical limits.** For independent draws from a continuous distribution the probability of seeing at least one value above its true p95 in five draws is only 1 − 0.95⁵ = 22.6%. At least 59 independent draws are needed for that probability to reach 95%. Correlated observations reduce the information further. The maximum in a five-sample group is its empirical nearest-rank p95; keep counts, maxima, timeouts and run-to-run variation visible. Neither a sample maximum nor a clean local run can guarantee an Internet-wide latency ceiling.

## 7. Two Go contracts for the reference implementation

**Admission of new bytes.** Offsets and limits are absolute within one authenticated epoch. A session owner computes this allowance and reserves it before handing a record to a worker. Local buffer space is in payload-equivalent bytes after encoding and envelope reservations. The owner checks the distinct on-disk mailbox quota before dispatch. A retry of an identical record consumes physical resources again but cannot consume new logical stream credit. This pure function covers the byte limit calculation; atomic ownership and the receipt ledger belong to its caller.

```go
// Absolute limits and committed offsets refer to one authenticated epoch.
// The session owner updates all four counters in one decision.
type Credit struct {
    StreamLimit, StreamSent   uint64
    SessionLimit, SessionSent uint64
    FlightLimit, InFlight     uint64
    LocalBufferFree           uint64
}

func remaining(limit, used uint64) uint64 {
    if used >= limit {
        return 0
    }
    return limit - used
}

func (c Credit) SendableNewBytes() uint64 {
    return min(remaining(c.StreamLimit, c.StreamSent),
        remaining(c.SessionLimit, c.SessionSent),
        remaining(c.FlightLimit, c.InFlight), c.LocalBufferFree)
}
```

**Retaining an extra bulk worker.** The inputs describe two observed, backlogged windows in one direction. SinkBytes counts unique bytes consumed at the peer. The caller supplies sample sufficiency, validated finite durations, a minimum meaningful gain and allowed tail variation, and separately enforces absolute latency and failure gates. Queueing, endpoint failures and recovery must be indicated even when few requests finish. A false result means the extra capacity has not earned retention. Drain only the trial worker; preserve the established session. A production controller should distinguish a failed trial from insufficient evidence in its telemetry.

```go
type Window struct {
    SinkBytes                          uint64
    Seconds, SmallP95MS                float64
    EnoughSamples, Backlogged, Stalled bool
}

// Compare one direction and one traffic class with its pre-trial baseline.
// The caller supplies hysteresis margins derived from baseline variation.
func KeepExtraWorker(base, trial Window, gainFraction, tailSlackMS float64) bool {
    if !base.EnoughSamples || !trial.EnoughSamples ||
        !base.Backlogged || !trial.Backlogged || trial.Stalled ||
        base.Seconds <= 0 || trial.Seconds <= 0 ||
        gainFraction < 0 || tailSlackMS < 0 {
        return false
    }
    before := float64(base.SinkBytes) / base.Seconds
    after := float64(trial.SinkBytes) / trial.Seconds
    return after > before*(1+gainFraction) &&
        trial.SmallP95MS <= base.SmallP95MS+tailSlackMS
}
```

The accompanying Go module includes tests for independent credit limits, counter underflow, large counters, rate normalization, tail regression, stalls and insufficient demand/samples. These checks cover the examples only. Timing improvements require the production transport and verified endpoints.

## 8. Recovery, diagnostics and the first packet after idle

| Event | Required behavior | Evidence preserved |
|---|---|---|
| A new stream opens after a quiet period | Use a ready route; if its first operation fails, isolate its connection generation, perform a bounded retry and prove the replacement. Race only eligible existing paths under a duplicate-suppression contract. | Time to first useful body, failure code, selected route, queue wait and retry count. |
| Wi-Fi gives way to cellular | Bind replacement sockets to the new Android network. When overlap exists, prove the return route before retiring old workers. Without overlap retain session state subject to a bounded expiry, resume receipts and repair gaps. | Last delivered offset before loss, first after recovery, outage, surviving streams and reconnects. |
| APPEND succeeded but its tag was lost | Preserve the owned record’s identity and charge. Reconcile under UIDVALIDITY; make a bounded idempotent retry if necessary. | Unknown-write count and bytes, duplicate record receipts, oldest unreconciled write. |
| A reader or collector exits | Replace the affected physical role. A lost diagnostic consumer may drop counted samples; its lifetime cannot cancel the transport or export job. | First terminal cause, bounded ring drop count, generation and last progress. |
| Cleanup stalls, quota is exhausted, or a lease is revoked | Stop new bulk writes to the affected grant, allow bounded control progress within a reserved budget, fence stale writers and drain known work. Reclaim authenticated owned records only. | Charged, uncertain and reclaimed bytes by account; explicit BUSY or backpressure. |
| The exit process loses a live origin TCP socket | Report a terminal reset for affected streams. An epoch change or a new connection to the same origin cannot recreate that TCP state. Other sessions continue where ownership still holds. | Explicit stream termination and final delivered offsets. |

Every socket has a bounded lifecycle: connecting, authenticated, proved, active, draining, closed. Failures with repeated matching causes enter cooldown. A new generation can become active before the old one closes if both remain within physical caps. Each logical grant exposes readiness separately for upload and download. A green indicator requires recent applicable proof; a stale sample retains its age and does not count in a new measurement window.

Use a server-owned background export with a job ID; the app can leave the tab and later copy the same completed result. Rotate trace generations at the requested lifecycle boundaries. End an app session’s trace when that VPN session ends, and start a fresh server trace generation on service restart, update or manual cleanup. Keep already requested diagnostic exports distinct from the current rotating trace. Keep mandatory storage/receipt recovery journals independent of diagnostic retention. Redact origin and account identifiers by default, omit credentials and application bodies, and include first failure, error codes, coverage and exported time range.

## 9. Development branches and release decision

The December 4 update compares the Field 2 rotation fix against lower home pacing and larger credit thresholds. The mobile field trace shows a separate session failure on an uplink CONTROL writer. [Home qualification](field2-home-pacing.md) · [Cellular incident](field2-cellular-disconnect.md)

### Current measurement and choice of reference

The public transport at `2de89a9` and the bounded desktop pacing checkpoint `2e8d864` share the verified UID rotation, encoder and container changes. Keep both as controls. The latter fixes the non-mobile pacing limit at 34 MB/s of authenticated wire bytes and the flight allowance at 8 MiB. A review of the receiver bookkeeping and a trial also limiting completed DATA reads to two per owner turn were measured on top of it. One unprofiled run per row used the native TUN frontend, the same 500 Mbps full-duplex client fixture, LITERAL+, the encrypted exit with 20 ms modeled RTT, eight granted accounts out of fifteen, and eight verified streams *in each direction* for 60 seconds simultaneously.

| Transport tested | Whole phase down / up (Mbps) | Weakest sliding 10 s after ramp allowance, down / up (Mbps) | 200 Mbps ramp down / up (s) |
|---|---:|---:|---:|
| Public transport | 202.17 / 169.27 | 182.24 / 169.53 | 4.5 / 58.5 |
| Bounded pacing reference | 209.11 / 190.03 | 197.08 / 183.95 | 8.0 / 9.0 |
| Reuse reader bookkeeping | 208.53 / 183.19 | 183.19 / 179.65 | 11.5 / 13.5 |
| Reuse plus bounded DATA completions | 212.15 / 182.92 | 194.88 / 177.10 | 8.0 / 13.0 |

Ramp is the end of the first four consecutive half-second bins over 200 Mbps. The sliding-window check starts five seconds into the transfer. Each RTT cell below gives **min / median / nearest-rank p95 / max in ms**. The brackets give **observations over 200 ms / successful observations**. There were zero failed or invalid RTT attempts in these rows. Pinned counts pool the eight named accounts. The gate checks each account separately.

| Transport and phase | Application echo RTT [over / n] | Same-account echo RTT [over / n] |
|---|---|---|
| Public, initial idle | 122.08 / 135.76 / 166.21 / 191.72 [0/24] | 75.17 / 94.44 / 167.64 / 184.80 [0/37] |
| Public, duplex | 156.77 / 249.78 / 314.50 / 401.58 [115/122] | 101.88 / 205.19 / 368.66 / 511.06 [134/243] |
| Bounded, initial idle | 121.83 / 140.45 / 154.15 / 185.38 [0/24] | 76.07 / 96.33 / 170.97 / 265.30 [1/36] |
| Bounded, 100 kbps–2 Mbps bursts | 97.80 / 115.70 / 160.55 / 207.30 [1/109] | 72.70 / 103.08 / 169.09 / 272.79 [4/152] |
| Bounded, quiet after these bursts | 98.33 / 116.78 / 170.76 / 214.55 [1/93] | 75.10 / 101.23 / 177.57 / 311.16 [5/131] |
| Bounded, duplex | 153.92 / 231.60 / 322.49 / 413.16 [106/122] | 79.82 / 212.30 / 383.44 / 474.48 [142/237] |
| Bounded, quiet after duplex | 97.91 / 112.90 / 155.78 / 176.28 [0/24] | 82.72 / 99.35 / 172.01 / 219.04 [1/24] |
| Reuse bookkeeping, duplex | 136.22 / 240.16 / 317.67 / 384.74 [114/122] | 84.58 / 210.34 / 349.13 / 503.85 [142/243] |
| Reuse plus bounded DATA, duplex | 150.37 / 242.98 / 324.71 / 400.21 [95/122] | 89.95 / 210.22 / 371.21 / 573.40 [139/244] |

The bounded reference had the strongest upload and weakest-direction goodput of these four runs. Its loaded application maximum exceeded the public transport's, and its slowest pinned reply was 474.48 ms. Every mailbox breached 200 ms under duplex, with seven to 27 breaches per account. In an isolated 16-lane empty reader turn, reuse reduced the median measured time from 229.8 to 34.49 ns per turn over three runs and removed three allocations (1,408 bytes per turn). The transfer screen still recorded lower upload and a higher worst-account maximum with both reader variants. Keep the bounded checkpoint available for throughput comparisons and the public transport for rollback and latency comparisons. Further adoption requires paired runs.

The reported 339 Mbps home upload, and an earlier 1.7 local 15-second LITERAL+ result of 250/240 Mbps in separate phases, establish that short directional transfers can run fast. The current runs expose an upload deficit when both directions must sustain service together. The bounded local application median at idle lands in the range of the best field minima, while the duplex median exceeds the loaded ping summaries on the two strongest low-latency home screenshots. Differences in clocks, exit, grant, test duration and simultaneous load prevent a quantitative claim of improvement over those field releases. [Earlier local screen](https://github.com/Septonious/itom/blob/2de89a97d6f37d6b49f41907fbe3056efc5fb745/src/qualification/README.md)

**Why writer admission comes next.** During the bounded reference's duplex interval, traces captured 232 submitted pinned requests and 232 replies. The client recorded a wait before submission on 95 requests and the server on 96 replies. Application and feedback APPENDs accounted for **9.60 of 10.34 seconds** of classified pre-submission wait summed across endpoints. This is 92.8% of the observed writer wait. Those intervals cover only part of each full RTT. Some component times overlap across endpoints and concurrent work. The result localizes a delay that transport scheduling can change. The field mailbox observations in section 3 also demonstrate an independent service delay. [Writer attribution and rotation evidence](https://github.com/Septonious/itom/blob/2de89a97d6f37d6b49f41907fbe3056efc5fb745/docs/research-1.7.0/transport-outlook/implementation-review.md)

The fixed-rate per-mailbox harness and writer-admission checkpoint are now on main. The 27 MB/s bounded desktop experiment is the next RTT reference. It sustained the revised throughput floor in three home runs and reduced loaded breach frequency. One ordinary reply still took 532.4 ms. Compare stream-credit scheduling against this reference before promoting a pacing policy. [Measurements and reproduction](writer-admission-and-pacing.md)

### RC1 implementation order

1. **Calibrate the measurement path.** Freeze the public and bounded controls, grant, fixture parameters, application bytes, crypto, route and process resource limits. Reproduce the quiet-to-burst transition, stream churn and throughput collapse as separate workloads. Record monotonic enqueue, physical writer admission, literal start, tag, independent body discovery, verification and sink consumption. The current pinned harness waits for a reply before scheduling the next account. Add a fixed-rate schedule with bounded outstanding work per account and an explicit result for every missed issue time or deadline. Run against the existing sampling mode at the same offered rate and against ordinary application echoes. A stalled lane must appear in its own distribution without suppressing observations on the other seven. [Current measurement path](https://github.com/Septonious/itom/blob/2de89a97d6f37d6b49f41907fbe3056efc5fb745/src/qualification/worker/main.go)

2. **Compare two ways to keep an interactive writer available.** On each granted account, try (A) limiting how much deferrable publication the shared CONTROL writer may admit, then (B) reserving a physical writer opportunity for OPEN, first response bytes, latency-sensitive short writes and time-critical feedback. In B, shift eligible routine receipts and cleanup onto an available role only when mailbox ownership and command ordering permit it. Use the same physical socket cap, directional flight, custody limits and offered payload in both arms. An APPEND already on a connection must finish or resolve through the existing failure contract. Guarantee bounded progress for queued credit and receipts under sustained interactive demand. Exercise one account first, then all eight, including pinned echo and ordinary TLS streams. Select on client *and* reply-writer wait, breaches per mailbox, application RTT, sink goodput and starvation. Promotion requires improvement for ordinary application traffic as well as pinned probes.

3. **Isolate discovery and provider delay where spikes survive.** With the better writer policy fixed, compare the selected UID-range reader with a bounded SEARCH plus body FETCH reference. Wake active discovery when traffic is expected. Test a missed EXISTS, a quiet first packet, late visibility, rotating slots and a slow fetch on one account. Preserve contiguous authenticated processing and custody proof. Use RC17/20 command windows and the raw-infra observations to bound the actual visibility interval between the last empty request and the first positive observation. If a quiet, uncontended provider leg itself consumes the budget, record that deployment limit. An operator-owned store adapter with a local commit signal is a separate deployment experiment. Rambler qualification continues through public IMAP.

4. **Recover upload and short-test ramp.** Compare fixed directional pacing against adaptation driven by verified sink progress, with the selected interactive path held constant. Change one of bulk service time per record, pipeline depth or admission rate per child experiment. At 200 Mbps the receiver must consume more than 25 MB/s in each direction, equivalent to more than 3.125 MB/s per account if eight share evenly. At a hypothetical 150 ms feedback interval, 25 MB/s requires 3.75 MB of useful payload outstanding per direction. Charge actual authenticated record, MIME and mailbox bytes in their respective ledgers. Measure asymmetric load first, then simultaneous flow with a slow consumer and an intermittent provider stall. Report time to first useful bytes, five-second ramp, worst ten-second interval, unique delivered bytes and both RTT series including after load.

5. **Validate allocation, startup and recovery on the selected combination.** Start Wi-Fi and cellular with eight of fifteen baseline grants. Check first usable traffic while other roles warm. On increased useful demand, add accounts in configured order after peer proof. Under correlated stalls, stop assigning new work to a draining account, retain in-flight custody and release it after verified completion or bounded reconciliation. Verify disjoint initial grants and sharing under load for two users, fairness across devices, a bearer overlap on the same origin stream and a complete outage with explicit stream outcomes. Repeat cold starts with refusal, tag loss, quota pressure and failed readiness. RC6/8's synthetic success and field startup failures make cold startup part of selection. [Historical failure evidence](https://github.com/Septonious/itom/blob/ad0e0810ae955c4973a9f43e587b99949f350fd3/docs/research-1.7.0/ISSUE-RANKING.md)

**Workload.** Replay idle, then rapid alternating 100 kbps, 500 kbps and 2 Mbps bursts separated by true zero offered application traffic; include 5 Mbps stress and post-load recovery. Compare 1, 4, 8, 32 and 128 simultaneous OPENs/closes at the same useful byte rate. Vary stream assignment independently of offered load. Run asymmetric download and upload first, then simultaneous duplex with a slow consumer on one stream. Include delayed control APPENDs from RC17/20, the 8.6 s mobile FETCH and simultaneous one-second writes. Force first-command EOF after a quiet interval, lost tagged responses, UIDVALIDITY change, auth denial, quota exhaustion and a leg that never becomes ready. Run a direct-exit control with the same destination; count only tunnel sink bytes in tunnel results.

**Selection and holdout.** Use three paired development repetitions, alternating parent and candidate order. Estimate ordinary run variation by repeating the unchanged control. Freeze candidates, thresholds and workloads before at least five paired selection repetitions. Reserve complete field sessions or contiguous joint event windows for holdout, keeping their endpoint, account, command order and common stalls together. The current home profile gives individual accounts deterministic service tails. A second correlated replay must exercise the multi-account stalls seen on cellular. Keep historical versions that passed early-visibility screens and failed cold startup as negative controls. Promote the simplest candidate that repeats its improvement in the targeted delay and breach count with preserved sink integrity and directional goodput within measured control variation. Apply the full gates below to the combined release candidate. Keep every failure and per-run distribution, including timeouts and missing accounts. [Provider model](https://github.com/Septonious/itom/blob/2de89a97d6f37d6b49f41907fbe3056efc5fb745/src/qualification/provider/field_profile.go)

| Qualification profile | Decision rule |
|---|---|
| Healthy 500 Mbps home fixture, eight active accounts out of fifteen | Target near 150 ms. Any application or pinned per-account RTT **above 200 ms**, timeout, missing account or missed scheduled observation fails the qualifying phase. Require **at least 150 Mbps in each direction** over the whole verified transfer, four consecutive half-second buckets at or above 150 Mbps within 5 s, and at least 150 Mbps in every complete sliding 10 s interval after the first 5 s. Prefer 200 Mbps each way. Above the acceptance floor, rank candidates by RTT breaches, tail latency and then typical latency. Preserve the existing stall and integrity checks. Run 120 s idle, burst/idle cycles, separate download/upload, 60 and 180 s simultaneous duplex, then recovery in both literal modes. Record direct and encrypted exit results separately with their path parameters. |
| Recorded cellular and impaired Wi-Fi | Score matched-workload tail, incremental queue wait, recovery, verified rate relative to the replayed link and the number of survivors. Complete the fault scenarios with integrity and bounded buffers. Expose a physically missed 200 ms target in the results. An impossible ceiling must never trigger unlimited expansion or a synthetic pass. |
| Five-account Rambler experiment already conducted | Dedicated capacity-mode criterion was two unpaced 12 s duplex windows per layout at ≥50 Mbps each direction, traffic on all five accounts both ways, at least five successful remote echoes per account per qualifying window, p95 ≤650 ms and zero failed echoes. The supplied auto-mode bursts cannot settle this criterion. |
| Release evidence | Report cold-start success and first byte, counts and **min / median / p95 / max RTT** per account, app, phase and trial, plus deadline misses, failed and invalid samples. Retain p99 for sufficiently populated series. Include verified unique payload, backlog, mailbox bytes and socket counts. Check deduplication, authentication and bounds with race and fault tests. Mark local qualification and physical Android/field evidence separately. |

A low-cost field probe can miss rare spikes. For local latency qualification, sample phases independently of user arrivals, timestamp at scheduled submission even if a request is stuck, and report deadline misses. Distinguish idle before first use, lightly active, fully loaded and recovery. Report completion rate alongside latency. A test that stops measuring during a stall or starts after the ramp can approve the exact regression seen in the field.

## 10. Evidence index and interpretation

- **Probe captures.** Raw-infra 1.3, 30 November UTC. Wi-Fi starting 22:03 and 22:23 has SHA-256 prefixes b7c439f174c21c and d0d5178a44f47a. Cellular starting 22:07 and 22:17 has 9339c083067cc9 and 2bd8af967932da. The earlier five-account Wi-Fi 1.2 capture has prefix 6c9422524aafcc. Tables above group samples by capture, observation method, phase and payload. The per-account and aggregate copies of a row count once.
- **Earlier evidence.** The user’s Speedtest screenshots supply the application-level results. The 1.5.0 client/server NDJSON event exports give operation times in microseconds, divided by 1,000 for the tables. The frozen repository review distinguishes exact source, retrospective field reports, native counters, early/late-visibility lab screens and ambiguous builds. [Historical rankings](https://github.com/Septonious/itom/blob/ad0e0810ae955c4973a9f43e587b99949f350fd3/docs/research-1.7.0/PERFORMANCE-RANKING.md) · [Failure evidence](https://github.com/Septonious/itom/blob/ad0e0810ae955c4973a9f43e587b99949f350fd3/docs/research-1.7.0/ISSUE-RANKING.md)
- **Measurement definitions.** The raw-infra code defines wall times, payload denominators, verified bodies, loaded echo and capacity-mode thresholds. The data offers no measurement of provider-internal commit, global provider quota or sustained eight-account bandwidth on the current deployment. [Probe implementation](https://github.com/Septonious/itom/tree/9f5feaf5d92114c6deb72c11669972bbf354a0ec/raw-infra)
- **Design inputs.** The submitted transport design, clean-sheet architecture and development plan, RC10 handoff and T01–T42 test matrix inform the branches and failure controls. In particular T01–03 cover generation, lifecycle and credit; T33–37 cover capacity, monitoring and resources; T39–42 distinguish local evidence from device/field qualification. These are engineering proposals. [Repository design review](https://github.com/Septonious/itom/blob/ad0e0810ae955c4973a9f43e587b99949f350fd3/docs/research-1.7.0/METHODS-AND-DESIGN-CHOICES.md)

**Field comparison provenance.** The 1.5.0 client ZIP SHA-256 prefixes for RC15 through RC20, in order, are `044f039d51fdcda5`, `cfec5708b92985e1`, `b1c8c2fcf04e29ab`, `18aabf9f1e1ab5da`, `b764d44491c2d9dc` and `47ab9b4fa3a08136`. Read all rotations of `transport-trace.jsonl`, match the build in `diagnostics.json`, deduplicate by outer `SampledAtMS` and sort by time. Use `Client.RTTMillis` and eligible `Client.Lines[].RTTMillis` for the two columns in section 3. For load and churn, require both adjacent snapshots to qualify, a positive interval of at most 3 s, and nondecreasing `Native.Upload` and `Native.Download`. Compare `Client.TCP` at each end. Sections 2 and 3 label the few historical figures available only as peaks, sampled p95s, or screenshot summaries.

**Reproducing the two current controls.** Use Go 1.27.1 and Python 3, a clean worktree at the public commit for each control, and a fresh output directory for each run. For bounded pacing, save the reference patch to `/tmp` and apply it in the second worktree. Compare the output of `git write-tree` with the bounded tree below. The four `result.json` SHA-256 prefixes in table order are `0a31b5aa065780e3`, `87ab7f740344d552`, `de4af4e431d39160` and `6cd9177c19385974`. A repeat produces new timings and hashes. The runner writes its exact parameters, binary hashes, raw attempts, transfer counters and gate verdict. [Bounded reference patch](https://raw.githubusercontent.com/Septonious/itom/main/docs/research-1.7.0/transport-outlook/bounded-pacing-reference.patch) · [Home runner](https://github.com/Septonious/itom/blob/2de89a97d6f37d6b49f41907fbe3056efc5fb745/src/qualification/run_home.py)

```text
Public commit   2de89a97d6f37d6b49f41907fbe3056efc5fb745
Bounded commit  2e8d864e1b386dda32992cc7f5cee0c6981ede36
Bounded tree    e4e69f506e4b83e405af0dbd871f49c148cbd89d
```

```sh
git apply --index --unidiff-zero /tmp/bounded-pacing-reference.patch
git write-tree
```

Run the same workload in each worktree with its own output path.

```sh
python3 src/qualification/run_home.py /tmp/itom-rc1-screen \
  --screen --screen-seconds 60 --screen-duplex \
  --screen-literal plus --encrypted-exit
```
