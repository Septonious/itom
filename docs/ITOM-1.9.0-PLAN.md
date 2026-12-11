# ITOM 1.9.0 — Architecture & Structural Plan

Status: **validated draft** (reconciled against current source, RC history, field measurements, the ChatGPT planning assets, and the wire math) · Base revision: `itom-1-7-0-rc41` (`cc871c9`) · Branch target: `dns-transport-4.2.3` → `1.9.0`

This plan is grounded in the current source tree, the RC40/RC41 field captures, and
the historical RC field record. Every quantitative claim cites a constant or a
measurement; invented numbers are marked as estimates with their derivation.

**Companion assets (reconciled here).** Two ChatGPT-authored planning docs on the
`rc41` branch are inputs to this plan and are cited inline:
`docs/ITOM-1.9.0-architecture.md` (device-admission model, qualification matrix,
increment plan) and `docs/ITOM-RC41-wire-overhead-audit.md` (byte-level framing
inventory and the compact-wire bit-widths). Where they differ from this plan:
this document leads with the **6-RC controller-expansion regression** as the
headline defect (diagnosed from the live RC41 trace: the `COOLDOWN` trap), and
assigns the **Conductor's stability *contract and design*** — not only its
review — to the deep-reasoning model. Byte-level targets and the multi-device
lifecycle are adopted from the audit; the wire audit's 10-user/50-device widths
are superseded by the 5-user/20-device widths used here.

---

## 0. Why 1.9.0 exists (the evidence)

### 0.1 The chronic defect
ITOM's throughput and latency have been gated for six release candidates by **one
recurring failure: the account controller will not expand under load.**

| Revision | Result | Controller note |
|---|---|---|
| RC6/7 (8 acct) | 121/128 Mbps, 139/154/156 ms | accepted baseline |
| RC12 | 105/97.5 Mbps, 158/190/197 ms | "no autonomous expansion in 104 records despite large backlog" |
| RC13 | — | introduces "cautious trial +2 accounts; **failed trials have a 20-second cooldown**" |
| RC19 | 220/207 Mbps home; wifi 100/170 @ 137 ms | expanded 8→10→12 *late*; "trial/cooldown cycles present" |
| RC41 | **64/80 Mbps @ 201 ms on a 500 Mbps line** | **pinned at 8 the entire load window, 11/15 s in `COOLDOWN`, 7 spare accounts unused, 9 MB queue backup** |

The RC41 field capture is the clearest instance yet (see `docs/RC40-field-findings.md`
and the trace analysis): during the only sustained download, `TargetAccounts`
held at `8` (ceiling `15`) while the peer queue grew to **9 MB** and the delivered
rate climbed to 14.7 MB/s. The expansion gate (`adaptive.go:360`,
`!now.Before(p.cooldown)`) was closed because every +2 trial rolled back and
re-armed a 20 s cooldown via `rollback()` → `Abort()` (`adaptive.go:438`).

**Root cause is architectural, not a single bug:** account count, carrier mode,
congestion shed, and pacing are decided by *separate* modules
(`accountpolicy/adaptive.go`, `mailstream/auxiliary.go`, `mailstream/aux_budget.go`,
`mailstream/latency_scheduler.go`, `mailstream/pacing.go`, the `rc35_*` scheduler
set, `tunnel/cellular.go`) that each hold their own cooldowns and congestion
signals. They conflict. RC41 is a conflict: the congestion machinery (added for
cellular) armed a cooldown that the expansion logic reads as "stay put."

### 0.2 The second ceiling: the carrier never carried — and couldn't have
RC41 ran `CarrierMode:1` (IMAP-only) for **199/200** samples. The DNS carrier was
`mode:"feedback"`, `capacity_bps:0`, zero data lanes open, for all 93 client
samples — because `hybrid_data` was not granted. `DeriveCarrierMode` correctly
refused hybrid (capacity 0), but that left a **10 ms-RTT, 32/35-healthy DNS path
completely idle** while every byte crawled through IMAP at 245 ms exit RTT.

**And even if it had been granted, it was throttled to irrelevance.** The hybrid
data lane is capped in code at `const hybridDNSWireQPS = 32` (`dns_carrier.go:241`)
— ~1.5% of the `EmbeddedMaxQueryRate ≈ 2056 q/s` ceiling. The field's
`actual_wire_qps:31.7` was ITOM hitting its *own* 32 q/s cap, not a resolver
limit. At 121 B WRITE / 768 B READ RPC sizes that cap yields only **~31 kbps↑ /
197 kbps↓** (per the wire audit). So the DNS carrier in 1.9.0 must both be
*granted* (§0 fix) *and* graduated off the 32 q/s floor toward measured-safe
rates (§3.5) before it can carry meaningful data.

### 0.3 The third gap: UDP is dropped
`native/mobile.go:560` blocks every non-DNS UDP flow (`LocalPort != 53 → close`).
The RC41 capture shows `UDPBlocked: 1420`. Gaming, WebRTC, QUIC/HTTP-3 and VoIP
cannot traverse ITOM at all today.

### 0.4 Design envelope (the constraints that shape every decision)
- **Scale is small:** ≤5 concurrent online users, ≤20 concurrent devices per
  server profile. This is a *license to simplify*: no decision needs to scale to
  thousands of flows; O(flows) tables and per-flow state are affordable; the
  account ceiling is small, so expansion is cheap and low-risk.
- **The network is hostile and fast-moving:** cellular raw TLS RTT swings
  30–200 ms within seconds under light load; most links are 5–20 Mbps; abrupt
  dropouts (underground) and handovers are normal. Controllers must react in
  *one to two* ticks, not over 20 s cooldowns.
- **Two carriers, asymmetric:** IMAP = high capacity, high latency, elastic.
  DNS = low latency, scarce and metered bandwidth, must carry control *and*
  realtime data. (Budgets below.)
- **DNS budget is a sustained recommendation, not a hard wall:** 10 Mbps down /
  5 Mbps up are the *sustained-load* ceilings; momentary bursts may exceed them
  briefly. Real cellular measured a **13/8.6 Mbps peak** (user-supplied). Size by
  *sustained verified delivery* at the configured ceilings and the live access
  estimate; treat peaks as feasibility evidence, not an allocation target.

---

## 1. Target outcomes (acceptance, restated)

Carried forward from the historical gate, with a two-verdict split so near-term
progress is measurable against the same manifests:
- **Home/fat-pipe — two verdicts on the same samples:**
  - *1.9 acceptance:* ≥**150 Mbps** useful each direction, **≤200 ms** max app
    RTT in the accepted window, aiming for ~150 ms or lower.
  - *Strict (historical, unchanged):* >**200 Mbps** each direction on every
    post-ramp sliding 10 s window, stable median **<125 ms**, sustained ramp
    **≤5 s** (goal ≤2 s to first byte), with the exact account / complete-sample
    / quiet-p95 / per-account checks retained.
- **Cellular (5–20 Mbps):** RTT and bandwidth **proportionate to the live link** — within a bounded factor of a VLESS reference on the same link, not an absolute number. RC16–RC21 relative download efficiency was 28–40%; target ≥70%.
- **Realtime (new):** UDP/gaming/WebRTC/VoIP traverse ITOM; interactive RTT over the DNS path within ~2× raw link RTT when DNS is healthy.
- **Startup:** first usable byte ≤2 s; full carrier warm ≤5 s.
- **No logical conflicts:** a single controller owns every rate/route/count decision; no two modules can disagree.

---

## 2. Architecture overview

```
                      ┌──────────────────────────────────────────┐
  tun ingress ──────▶ │  CLASSIFIER (per-flow, O(1), once/flow)   │
  (TCP + UDP, L3/L4)  │  proto · port · size · rate · timing      │
                      └───────────────┬──────────────────────────┘
                                      │ class = {realtime|interactive|bulk|control}
                                      ▼
                      ┌──────────────────────────────────────────┐
                      │       CONDUCTOR  (single controller)      │
                      │  one passive network model → one Plan:    │
                      │  {accounts, carrierMode, pacerBPS,        │
                      │   laneSplit, admitRealtime?}  per tick     │
                      └───────┬───────────────────────┬──────────┘
                              │ route                 │ route
                      ┌───────▼────────┐      ┌───────▼─────────┐
                      │  DNS carrier   │      │  IMAP carrier   │
                      │ low-latency,   │      │ high-capacity,  │
                      │ metered        │      │ elastic         │
                      │ control+realtime│     │ bulk+control-fb │
                      └────────────────┘      └─────────────────┘
```

The two carriers and the wire framing already exist and are field-exercised. 1.9.0
**adds** the classifier and **replaces** the scattered decision logic with one
Conductor fed by **passive** estimators. It **deletes** the messenger. It
**minimizes** the DNS-path envelope so small packets are affordable.

---

## 3. Subsystem plans

### 3.1 The Conductor — one controller, no conflicts  *(highest priority)*

**Problem:** N modules, N cooldowns, N congestion signals, emergent deadlock.

**Design:** a single `Conductor` runs on one tick (adaptive 250 ms–1 s; faster
when conditions move). Each tick it:
1. Reads **one** immutable `NetworkModel` snapshot (§3.6, passive estimators).
2. Computes **one** `Plan{Accounts, CarrierMode, PacerBPS[dir], LaneSplit, AdmitRealtime}`
   as a pure function of the model + a small bounded hysteresis memory.
3. Applies it atomically. No module outside the Conductor arms a cooldown or
   holds a private congestion flag.

**Expansion, fixed at the root.** Replace "trial + 20 s cooldown" with a
**continuous target** from measured demand vs delivered throughput and BDP:

```
target_accounts = clamp(
    ceil( demand_BDP / per_account_BDP ),      # how many parallel accounts the
    floor = IMAP_min,                           # pipe's delay×bandwidth needs
    ceiling = min(configured, 20_device_cap) )
```

where `demand_BDP = measured_rate × measured_RTT` and `per_account_BDP` is the
observed per-account delivery×RTT. A **growing queue with a non-zero rate is an
unambiguous expand signal** — the exact RC41 condition. Hysteresis is a short
dwell (≤2 ticks) and a rate-limit on *shrink*, never a 20 s lockout on *growth*.
Because the ceiling is ≤15–20 and users ≤5, over-shooting costs little; bias
toward expanding first and trimming slowly.

**Shed/cellular behavior kept, subordinated.** The RC41 "shed to a 4-account
IMAP floor on sustained congestion" stays, but as a *Conductor output* on
genuine loss/stall (not queue depth, which means *under*-provisioning on a fat
pipe). Distinguish the two with the loss/RTT-inflation signal, not queue length
alone.

**Deliverable:** collapse `accountpolicy/adaptive.go`, `auxiliary.go`
(carrier-mode), `aux_budget.go`, `cellular.go`, and the live parts of the
`rc35_*` scheduler into `conductor/`. Retire dead `rc*` experiments. Target: one
package, one state struct, one decision function, exhaustively table-tested
against the historical failure traces (RC12 no-expand, RC19 late-expand, RC41
cooldown-trap) as fixtures.

> Ponytail note: this is net **deletion**. ~30 overlapping modules → one. The
> smallest change that actually ends the conflict class is unification, not
> another patch on `adaptive.go`.

### 3.2 Packet classifier / router  *(new)*

**Where:** at tun ingress (`native/mobile.go` `handleTCP`/`handleUDP`), before a
flow is assigned a carrier. **Unblock UDP** (delete the `LocalPort != 53` drop).

**How (O(1), decided once per flow, cached by 5-tuple):**

| Signal | Source | Cost |
|---|---|---|
| L4 proto | IP header | free (already parsed) |
| dst port | L4 header | free |
| first-packet size | first datagram | free |
| arrival rate / IPI | 2–3 packet timestamps | 1 counter |

Rule table (explicit, auditable — no DPI, no payload inspection):

```
UDP :53                         → DNS-resolve (existing)
UDP :3478/5349 (STUN/TURN)      → realtime  (WebRTC)
UDP :443 (QUIC/HTTP-3)          → realtime if small+bursty, else bulk-UDP
UDP common game ports / small   → realtime
UDP VoIP (RTP range, small)     → realtime
TCP :443/:80 bulk, large flows  → bulk (IMAP)
TCP interactive (SSH, small RTT)→ interactive
unknown                         → start interactive, reclassify on rate
```

`realtime`/`interactive` → DNS fast tunnel **iff** the Conductor says DNS is
healthy and `AdmitRealtime` (budget) is true; else: elastic TCP falls back to
IMAP, inelastic UDP realtime is best-effort/dropped (honest: a 200 ms IMAP path
cannot serve a game). `bulk` → IMAP. When DNS cannot admit a tunnel-required
datagram before its deadline, **drop it with a typed reason** and keep explicit
app split-tunnel intact; shed already-expired realtime units rather than feeding
them to the reliable bulk queue. QUIC Initial (1200 B) needs ≥10 full upload RPC
chunks before the inner envelope — size fragmentation (authenticated IDs,
bounded reassembly, expiry, atomic datagram at delivery) against that.

**UDP allowance is a togglable app setting.** A user switch in Settings
(default on, with a one-line explanation) enables/disables bidirectional UDP
tunnelling; off restores today's behavior (non-DNS UDP dropped, apps fall back to
their own non-UDP paths). The toggle gates the classifier's UDP admission and is
surfaced in the diagnostic menu as an imposed restriction when off.

**Correctness is critical** (user: "imperative that packets are correctly
classified"): the rule table is unit-tested per row; misclassification degrades
gracefully (wrong→bulk never corrupts, only adds latency). Reclassification is
allowed exactly once per flow on a rate threshold crossing, to catch QUIC bulk
masquerading as small.

### 3.3 Framing & encryption minimization

Current wire frame is already tight: 1 tag byte (5 kind bits + stream/offset
presence + compact flag), varints omitted when zero (`protocol.go`). Two problems
remain:

1. **Kind space is exhausted (31/31, `frameDNSCapacity`).** Removing the
   messenger (§3.8) frees its frame kinds; reclaim them rather than widening the
   tag. If more are ever needed, add one `frameExtended` escape kind carrying a
   second kind byte — pay the extra byte only on rare kinds.

2. **The data envelope is too heavy for small DNS packets.** `DataEnvelopeSize`
   (`wire/data_envelope.go`): `magic(4) + key + 2 + folder + nonce(24) +
   tag(16) + 4 + body + sha256(32)` ≈ **80 B + folder** of overhead. Fine for
   IMAP bulk (amortized over ≤64 KiB batches); **catastrophic** on DNS, where the
   whole DNS message is ≤512 B.

   **DNS-path minimal envelope (new):** inside an already-authenticated,
   identity-bound DNS lane most of that is redundant.
   - drop `ITE2` magic (lane identity is implicit) → −4 B
   - drop the trailing `sha256` (the AEAD tag already authenticates) → −32 B
   - derive the nonce from the lane sequence (implicit) → −24 B (or 8 B explicit)
   - no `folder` on the DNS path → −(folder+2)
   - keep AEAD tag 16 B.
   **Target DNS envelope overhead ≈ 16–24 B** vs ~80 B today.

3. **Compact addressing for the small scale (5 users / 20 devices).** Per the
   wire audit (`ITOM-RC41-wire-overhead-audit.md`), the scale needs only
   **3 UID bits + 5 session-slot bits** — one routing byte `[flags:3|session:5]`
   on an established DNS request, with 31 usable slots (one reserved) covering 20
   admitted sessions plus transition headroom. A short slot **never**
   authenticates identity; keep independent per-device/generation/direction/
   service keys and **full logical counters**. Measured candidate savings
   (shipping Go serializer, verified at the 512 B boundary):
   - empty feedback poll **34 → 14 B** binary (103 → 71 DNS bytes in-zone),
   - embedded WRITE header **23 → 18 B**, DNS reply **17 → 13 B**,
   - resolver proof **71 → 53 B**,
   - account membership **comma-strings+JSON → a 2-byte bitmap (15 acct) / 3-byte
     (20 acct)** on `ACCOUNT_SET`/`GRANT_UPDATE`.

   **Counters stay full-width through the first RC.** A 16-bit truncated counter
   is only a **15.9 s** unambiguous half-range at the 2056 q/s ceiling (loss,
   sleep, hedge, retries and the 8192-entry replay window all eat into it); a
   full 32-bit counter covers ~24 days and the key lifetime is 24 h. Adopt
   fixed-counter first; measure whether a 2-byte reduction justifies the resync
   machinery before shortening. **Lowest-risk start: the 20 B/feedback-poll and
   5 B/WRITE savings at fixed counters** — take those first, defer compressed
   counters and single-layer AEAD until they pass the loss/restart cases.

   *Why it matters (math):* a 100 B realtime packet today costs
   `100 + 80 (envelope) + 96 (DNS wire) = 276 B` wire → **176% overhead**. With
   the minimal envelope: `100 + 20 + 96 = 216 B` → 116%, and crucially **more
   packets batch into one 512 B response** (≈ `(512−96)/ (payload+20)`), raising
   effective realtime pps per query. The fixed 96 B DNS cost is unavoidable;
   shrinking the ITOM envelope is the only lever, and it is worth ~25% wire and a
   higher batch factor on exactly the small packets realtime traffic is made of.

### 3.4 Mail folder & message minimization and safety

- **Fewer, smaller containers:** the current logical generation is 128 MIME
  containers (`REWRITE.md`); audit whether that granularity is needed at ≤20
  devices. Smaller generations reduce retained-byte pressure
  (`reserved_retention_bytes` was 304 MB server-side in the field).
- **Shorter folder names** (single-char quota folders) → fewer IMAP metadata
  bytes per APPEND and per envelope (`folder` is in `DataEnvelopeSize`).
- **Safety unchanged:** reader-independent reclamation, no premature EXPUNGE,
  verified-before-reuse (the `REWRITE.md` contract) is a trust/data-loss boundary
  — **not** a minimization target. Keep every validation.
- **Minimize at rest:** ensure no plaintext payload ever lands in a folder
  (`plaintext_payload:false` already asserted); compact MIME headers to the
  minimum IMAP-legal set.
- **Folder-alias reuse is gated on a real DELETE lifecycle.** RC40/41 *empty*
  obsolete folders and deliberately **forbid automatic DELETE** because provider
  DELETE stalls the whole account (`REWRITE.md`). A short folder alias may be
  reused only after a durable, provider-aware deletion lifecycle: persist an
  exact-name tombstone (profile, account, generation, folder inventory,
  UIDVALIDITY), stop writes, join readers, fence ambiguous APPENDs, verify
  ownership, DELETE exact retired folders, audit absence, delete the ownership
  marker last. Serialize destructive work per physical account, rate-bound it,
  run it outside latency-sensitive pools; on stalls defer to quiescent windows
  with visible cleanup debt and admission backpressure. **Never** release storage
  credit on a timeout or a wildcard. Qualify DELETE against a provider model and
  short authorized trials before enabling it in production.

**Multi-device admission (new, the real ≤5-user/≤20-device enforcement).** The
limit must be enforced across *both* carriers, not just configured. Today
`servercfg` accepts only two users and a mail link serves one session per
identity (`tunnel/server.go`); the donor DNS engine has separate 128-total /
16-per-user limits. 1.9.0 adds:
- a revocable **per-device credential** under each user principal, provisioned
  independently of the current route;
- an atomic **device lease** reserved across the DNS-only and mail-backed entry
  points, with the **device lease and mail-resource lease kept in separate
  ledgers** — a busy mailbox can deny the mail lease while an admitted device
  keeps using healthy DNS;
- reject a 6th concurrent user / 21st device **before** reserving resources,
  regardless of carrier.
*Socket reality:* 20 devices × 8 accounts × 4 client sockets = **640 client
sockets** before standby, and the hottest of 15 mailboxes then holds ≥11
device-account pairs. So most devices must stay **DNS-first** or share mailbox
actors; raising a config ceiling cannot change the provider's socket/folder
budget. Size DNS-only and mail-backed admission *separately* against measured
provider capacity. (Owner: Opus — this is an ownership/epoch/replay boundary.)

### 3.5 DNS carrier role — control-over-DNS, realtime, and the budget

**The budget (from `multidns/core/embedded_wire_budget.go`, real constants):**
- Upload lane ceiling `EmbeddedUploadBPS = 5 Mbps`; download `= 10 Mbps` —
  *sustained recommendations*, not hard walls; bursts may briefly exceed, and
  cellular peaked at 13/8.6 Mbps.
- `EmbeddedInternalReserveBPS = 500 kbps` reserved for control/feedback.
- `EmbeddedDNSMaxSize = 512 B`, `EmbeddedWireOverhead = 96 B` →
  `EmbeddedMaxResponseCharge = 608 B`; `EmbeddedMaxQueryRate ≈ 2056 qps`
  (matches field `wire_qps_limit: 2055`).

**The real throttle is a code cap, not the resolver or the ceiling.** The hybrid
data lane is pinned at `hybridDNSWireQPS = 32` (`dns_carrier.go:241`): ~31 kbps↑
/197 kbps↓, which is why the field saw `actual_wire_qps:31.7` and
`capacity_bps:0`-grade throughput. **1.9.0 must graduate this cap in measured
steps** toward the sustained ceilings, gated by `EmbeddedFastDataAllowance`
(which already sizes to the live estimate) and verified delivery — never jump to
2056. This graduation is the single change that turns DNS from a feedback channel
into a data carrier.

**Should control move from IMAP to DNS? — Yes, when DNS is healthy. Evaluation:**
- *Latency win (large):* control over IMAP pays a mail round-trip
  (field `interactive_receipt_rtt_ms:115`, `bulk_receipt_rtt_ms:191`, exit
  245 ms). Over DNS: field `probe_rtt_ms:10`, resolver RTT 70 ms. Control RTT
  drops ~3–20×. Since control (grants, receipts, window/ACK, pings) **clocks the
  whole transport**, cutting its RTT directly lifts throughput and cuts the
  median — the RC41 acceptance miss is partly a control-latency miss.
- *Bandwidth cost (small, but cadence-sensitive):* field
  `feedback_copies.offered ≈ 3580` over the capture ≈ 12 msg/s/user × ~50 B × 8
  ≈ **~5–8 kbps/user** at a low cadence. But cadence dominates: per the wire
  audit, 20 clients polling at 100 ms cost ~267/325 kbps up/down with the current
  +96 B/leg, and at **50 ms cadence 534/650 kbps — over the 500 kbps reserve.**
  So control-over-DNS is cheap *only with a low idle cadence*: keep idle polling
  slow, coalesce eligible reports, ramp cadence only for real pending work, and
  suppress the redundant IMAP copy during a live acknowledgement lease. The
  compact feedback envelope (§3.3, 34→14 B) directly widens this margin.
- *Risk:* when DNS degrades (the normal cellular case — RTT 30→200 ms,
  resolver refusals, the field's 64 timeouts/9976 queries), control **must**
  fail to IMAP within one tick or the session stalls. This failover is a
  Conductor decision (§3.1), not a per-module one — which is exactly why the
  unified controller must land first.

**Recommendation:** control-plane → DNS when `CarrierMode ∈ {hybrid, dns-only}`
and DNS health ≥ threshold, with atomic IMAP failover owned by the Conductor.
Keep a feedback copy on IMAP only as the failover path, not in steady state.

**Realtime data on DNS (the scarce part):** control + realtime share the lane.
Strict priority: `control > interactive > realtime-bulk`, admission gated by
`EmbeddedFastDataAllowance(estimated, current, mean, hard)`. Conservative
sizing: at a realistic sustained ~300–600 usable qps (well below 2056, above the
idle 31.7) × ~300 B usable ≈ **0.7–1.4 Mbps of realtime payload** after the
500 kbps control reserve. That comfortably carries gaming (tens of kbps) + VoIP
(~50 kbps) + WebRTC audio; WebRTC video is marginal and must be admission-gated,
never allowed to starve control. The estimator decides per-flow; the classifier
only *proposes* a flow for DNS.

### 3.6 Estimators — zero added load (passive only)

User constraint: estimators must not add network or overhead of their own.
Today ITOM runs **active** probes (field `ExitProbe.Samples:718`,
`DNS probe_samples:9619`) — these are load and battery.

**Redesign:** derive the `NetworkModel` entirely from traffic that already
flows:
- **RTT:** from receipt/ACK timestamps on real data and from DNS query→response
  pairs already carrying control — no dedicated probe.
- **Bandwidth:** delivered-bytes / interval on the data path (goodput), and the
  DNS lane's observed qps×size.
- **Loss/congestion:** retransmit counters (`retransmissions` already tracked)
  and RTT inflation.
- **Idle only:** a single minimal keepalive per carrier when there is no
  traffic, at the lowest rate that keeps NAT/resolver state warm.

This both satisfies the constraint and removes a real battery cost. The estimator
is a pure fold over existing counters, updated on the Conductor tick.

### 3.7 Diagnostics / trace — togglable, zero-overhead, detailed

Today: `trace.record(map[string]any{...})` builds a map per event even when it
may be dropped, gated only by `trace != nil`.

**Redesign:**
- **Off = one atomic-bool branch, zero allocation.** No map build, no counter
  work beyond what the transport needs for its own control.
- **On = preallocated ring of typed records** (fixed structs, not
  `map[string]any`), binary-encoded, flushed off the hot path by a separate
  goroutine. Bounded memory, no per-event GC churn.
- **Detailed and descriptive:** structured fields (per-flow class, Conductor
  Plan, estimator snapshot, carrier decisions, imposed restrictions) so the
  trace explains *why*, not just *what* — feeding the diagnostic UI (§3.10).
- **Fully runtime-togglable** per category (controller / carrier / classifier /
  storage) from the app, no rebuild.

### 3.8 Messenger removal → client-specific server messages only

Pure deletion. Remove:
`src/core/chat/` (chat, roster, shards, cache ≈ 1.9k LOC), `src/native/messenger.go`,
`src/core/mailbox/conversation.go`, `src/core/manager/conversations.go`,
`src/android/.../ConversationsScreen.kt` and its routing/refs in
`VaultStore.kt`, `ItomVpnService.kt`, `cmd/itom/main.go`.

**Keep** `ServerMessage` (the client-specific server→client notice already in
`ServerMessageText.kt` / `wire/notice.go` / `frameNotice`) exactly as older
revisions had it. This frees frame-kind space (§3.3), code, folders, and attack
surface.

> Ponytail note: deletion beats addition. This is the single largest
> simplification in 1.9.0 and reduces the protocol, the UI, and the mailbox
> footprint at once.

### 3.9 Startup — deferred + parallel

Current startup requires bidirectional encrypted DATA echo + mailbox ping + four
sockets/account. Field startup was ~4 s (RC19 note: "Startup 4.073s").

- **Dial all accounts' sockets concurrently;** serve on the first ready account,
  warm the rest in the background.
- **Defer non-critical roles:** control reader + one APPEND is enough to pass
  first traffic; DATA reader/writer and spare accounts attach after.
- **Replace the 16 KiB startup echo.** Current startup echoes **16 KiB in each
  direction** to prove the DATA path (`tunnel/api.go`). A **64–256 B
  authenticated challenge over the same DATA roles** proves readiness and saves
  **~31.5 KiB bidirectionally** off the critical path; run the full path/MTU
  check *after* service is usable. Measure how often the small echo passes before
  a bulk transfer would.
- **DNS-provisional boot** (from RC40 findings): bring the low-latency DNS lane
  up first for immediate connectivity while IMAP warms — but a DNS-first boot
  needs its own provisioned, expiring, revocable pre-mail capability; a cached
  authority can speed reachability but **cannot** restore an expired grant. If
  DNS is unavailable, the mail path determines VPN readiness. Split READY /
  expanding / fully-available states.
- **Target:** ≤2 s to first byte (≤3 s where the provider is slow), ≤5 s full
  warm. Report cold/warm P50/P95/P99 first-byte and per-stage latency.

### 3.10 UI & theme redesign

Keep the layout (user: "decently usable"), **remake the theme and the diagnostic
menu**. Restyle `Theme.kt` + `UiComponents.kt`:
- Darker, higher-contrast palette; gradients in active/interactive areas;
  translucent "liquid-glass" (blurred, layered) surfaces for active panels;
  monospace/console typeface for data and metrics; strip visual noise.
- Enforce via `ThemeContrastTest.kt` (contrast ratios) and
  `UiLayoutContractTest.kt`.
- **Diagnostic menu, visual:** per-direction capacity chart with freshness and
  confidence (show **Unknown/Stale** when passive evidence is sparse, with units
  and sample age), observed delivery rate vs aged usable-capacity estimate, the
  current **classification** (traffic class + carrier shares, realtime
  admitted/declined), **per-account RTT min/median/p95/max** with sample count,
  mail/DNS health, and a **plain-text reason for each imposed restriction**
  (account count + why, pacer rate, carrier mode, DNS budget headroom, **UDP
  toggle state**) — read straight from the §3.7 structured trace. Include an
  obvious trace toggle, the **UDP-allowance toggle** (§3.2), a copyable summary
  and export progress. No live chart recomposition while hidden. Follow the
  `dataviz` skill for the gauges/sparklines.

---

## 4. Language policy, energy/CPU, and the Rust question

**Language policy (decided): two languages, one boundary — not a mashup.**
ITOM is **Go + Kotlin** and stays that way for 1.9.0.
- **Go owns the whole engine** — transport, Conductor, both carriers, crypto,
  server (~55k LOC) — compiled to a native library via gomobile/JNI.
- **Kotlin owns the whole Android app** — Compose UI, `VpnService`, lifecycle
  (~6.8k LOC). These are Android/JVM APIs; Go cannot own them.
- There is exactly **one cross-language seam**, the gomobile/JNI line, and it
  already exists. That is a clean two-layer design (the standard shape for an
  Android app with a native core), not fragmentation.

**No Rust in 1.9.0 — and no partial Rust ever.** Dropping a Rust unit beside Go
behind JNI is precisely the three-language sprawl to avoid, and the Amdahl math
below shows the payoff is ~1.1×. The *only* way Rust could enter is a **whole-
engine replacement** (all of Go → Rust at once), evaluated as a **2.0 decision**
after a measured energy audit — never a sprinkled-in codec or parser. The Android
UI stays Kotlin/Compose regardless.

**Energy/CPU — recommend the architectural wins now; defer any language change.**

- *Scope:* ~55k LOC Go (core+mailstream+native) + 6.8k Kotlin, plus the pinned
  `go-imap`, the gomobile/JNI bridge, Noise, and `multidns`. A full Rust port is
  person-months to years and discards field-proven transport logic at exactly the
  moment the controller is being re-unified.
- *Where Rust genuinely helps:* no GC pause → smoother tail latency under load;
  lower memory and steady-state CPU; deterministic teardown; smaller binary.
  Crate coverage is good (tokio, quinn, `snow` for Noise, `hickory-dns`).
- *But the bigger mobile-energy wins are architectural and already in this plan,*
  at a fraction of the risk: **killing active probes** (§3.6) removes a constant
  radio/CPU cost; **batching wakeups** and **fewer goroutines** via the single
  Conductor loop cut scheduler churn; GC tuning (`GOGC`, ballast) is a one-line
  experiment. Measure these first.
**The math (why even a wholesale port is a weak bet).** By Amdahl, max speedup is
`1/(1−f+f/S)` for a replaceable fraction `f` at isolated speedup `S`. If `f=0.20`
of time is in encoding/classification and `S=2`, the CPU-path gain is **1.11×**;
if encoding is 2 ms of a 180 ms exchange, halving it saves 1 ms. Rust cannot
remove resolver or mailbox service time, which dominates. The GC-jitter benefit
is real but bounded, and the plan's passive-estimator + single-loop changes
capture much of the same tail-latency and wakeup win without a port.

**If a whole-engine 2.0 port is ever evaluated**, gate it on **measured
noninferiority** of the complete Rust engine vs the Go engine: ≥20% lower
transport CPU per delivered MB **or** ≥10% lower energy on a controlled repeated
session, with equivalent delivery, p95 within 5 ms and startup p95 within 100 ms,
on ≥5 paired trials per phone. A one-off profiling spike to *estimate* `f` (no
shipped Rust, no new build dependency) is fine; shipping any partial Rust is not.

**Action for 1.9.0:** an energy/CPU audit (probe removal + wakeup batching +
GC tuning) with before/after battery numbers (Perfetto, one low- and one
mid-tier phone, screen-off idle measured separately from load). Treat "rewrite
in Rust" as a **2.0 decision**, informed by that audit, not a 1.9.0 commitment.

---

## 5. Synthetic test realism

The current gates (home 500/500, path-qualification screens that fail by design
on CI) do not model the hostile network. Make them representative so the
Conductor is validated against the *real* failure mode:
- **Variable cellular model:** RTT walking 30–200 ms over seconds, bandwidth
  5–20 Mbps with step changes (handover, underground dropout to ~1 Mbps and
  back), bursty loss.
- **Scale model:** ≤5 users / ≤20 devices sharing one server profile and one DNS
  authority — the real contention, not a single flow.
- **Regression fixtures from history:** encode RC12 (no-expand), RC19
  (late-expand), and RC41 (cooldown-trap) as deterministic traces the Conductor
  must now pass (expand under backlog, don't lock out).
- Keep raw goodput + RTT P50/P95/P99 reporting; a green synthetic run is still
  "not qualification" until a matched field capture agrees.

---

## 6. Work split — GPT-6.2 (Sol / Astra) vs Opus 4.8 High

Split by task character, and by **where a mistake is expensive to reverse and
hard to detect** — which is exactly the RC41 class (a silent controller conflict
that only shows up as a field miss). Opus 4.8 High is the scarce deep-reasoning
resource; spend it on the *contracts and the review*, not on bulk typing that a
faster model does well. GPT-6.2 Sol leads high-volume implementation; Astra runs
breadth and parallel work. This matches the allocation in the ChatGPT
architecture asset, with two refinements: **Opus also owns the Conductor
stability *contract and design*, not only its review** — the 6-RC expansion
regression is precisely the kind of invariant that must be specified by the deep
model before anyone implements it — and, **per user direction, Opus 4.8 High owns
the UI/theme + diagnostic-visualization work** (§3.10) rather than Astra: the
diagnostic surface is where the Conductor and estimator state is made legible, so
the model that owns those contracts also shapes how they are shown.

| Work item | Lead | Deep-reasoning owner / reviewer (Opus 4.8 High) |
|---|---|---|
| §3.1 Conductor — stability contract, expansion invariant, epoch/ownership | **Opus 4.8 High** (design + contract) | owns; Sol implements against the spec |
| §3.3 Framing/envelope + key/nonce/counter/replay invariants | Sol (implement) | **Opus owns** the auth/replay contract + review |
| §3.4 Multi-device admission & lease ledgers | Sol (implement) | **Opus owns** ownership/epoch/cross-carrier races |
| §3.5 Control-over-DNS + atomic IMAP failover | Sol (implement) | **Opus owns** the failover/data-loss boundary |
| §3.6 Passive estimators | Sol | Opus reviews (feeds every decision) |
| §3.2 Classifier rule table + UDP plumbing | **Sol / Astra** | Opus spot-reviews the data-path touch |
| §3.7 Trace ring buffer + encoders | **GPT-6.2 Sol** | — self-contained |
| §3.8 Messenger removal (inventory + migration) | **Astra** (mechanical inventory) | Opus reviews the ServerMessage-isolation boundary |
| §3.9 Startup parallelization | Sol | Opus reviews ordering/cancellation |
| §3.10 UI/theme + diagnostic visuals + accessibility | **Opus 4.8 High** | owns — per user direction; the diagnostic surface must read the Conductor/estimator state faithfully |
| §5 Synthetic model + fixtures | **Astra** | Opus supplies the RC12/19/41 regression traces |
| §4 profiling spike to estimate `f` (no shipped Rust) | **Astra** | Opus signs off on any whole-engine 2.0 language change |
| Final integration critique, accept/reject on pinned source | — | **Opus 4.8 High** |

Rule: **never split ownership of a live controller or wire contract across models
concurrently.** Author and reviewer work from the same pinned source in separate
contexts; promote by repeatable evidence; a second model or engineer reproduces
any critical claim. *(The split is by task nature — depth/blast-radius vs
throughput/breadth — and names the models to those roles; it asserts no benchmark
of their relative coding quality.)*

---

## 7. Sequencing, risk, and validation

**Phase 0 — measurement & test realism** (§5, §4 audit). *No behavior change.*
Build the hostile-network model and the historical regression fixtures first, so
every later phase is validated against the real failure mode. Energy baseline
captured here.

**Phase 1 — the Conductor** (§3.1, §3.6). The keystone: ends the 6-RC expansion
conflict and removes active probes. Validate against RC12/RC19/RC41 fixtures +
the hostile model before any field build. *Risk: central; mitigated by
table-testing against recorded field traces.*

**Phase 2 — classifier + UDP + DNS realtime** (§3.2, §3.5 realtime). Unblock
UDP, add the classifier, admit realtime on DNS under the Conductor's budget.
*Risk: misrouting; mitigated by graceful-degrade (wrong→bulk is safe) and
per-row tests.*

**Phase 3 — framing/envelope + control-over-DNS** (§3.3, §3.5 control). Minimal
DNS envelope and control migration, behind Conductor-owned failover. *Risk:
protocol regression; mitigated by fuzz/round-trip tests already in `wire/`.*

**Phase 4 — messenger removal + startup + trace toggle** (§3.8, §3.9, §3.7).
Large simplification; mostly deletion. *Risk: low; ServerMessage retention
tested.*

**Phase 5 — UI/theme + diagnostic visuals** (§3.10). Last; depends on the
structured trace from Phase 1/4.

Each phase ships matched APK+BIN, passes the hostile-model gate, and is **not
"qualified" until a matched field capture agrees** (the standing rule).

---

## 8. Open decisions (auto-decided, per standing instruction)

1. **Language:** ITOM stays **Go (engine) + Kotlin (Android app)**, one JNI
   boundary — no third language. **No Rust in 1.9.0 and no partial Rust ever**;
   Rust could only ever replace the whole Go engine at once, as a measured 2.0
   decision. 1.9.0 does the energy audit and the architectural energy wins
   instead.
2. **Control-over-DNS:** adopt, DNS-healthy only, Conductor-owned IMAP failover,
   IMAP feedback kept only as failover.
3. **Classifier depth:** header/port/size/timing only — **no DPI** (overhead +
   privacy). Reclassify once per flow on a rate crossing.
4. **Account expansion:** continuous BDP-target with slow-shrink hysteresis;
   **the 20 s trial-cooldown is removed.**
5. **MIME generation size:** revisit 128-container generations downward for the
   ≤20-device scale (Phase 4, behind the safety contract).
6. **UDP allowance:** on by default, **togglable in app Settings**; off restores
   today's non-DNS-UDP drop.
7. **DNS data qps:** graduate `hybridDNSWireQPS` upward from 32 in measured
   steps under `EmbeddedFastDataAllowance`; never jump to the 2056 ceiling.
8. **Compact counters & single-layer AEAD:** deferred until they pass the
   loss/sleep/restart cases; ship fixed 32-bit counters first.
9. **Automatic folder DELETE:** stays disabled until qualified against a provider
   model + authorized trials; empty-but-retain remains the default.

---

### Appendix A — key constants referenced
- Wire frame: 1 tag byte, 5 kind bits, kinds 1..31 full (`mailstream/protocol.go`).
- Data envelope ≈ 80 B + folder (`wire/data_envelope.go`).
- DNS lane: 5/10 Mbps up/down **sustained** ceilings (bursts may exceed; cellular
  peaked 13/8.6 Mbps), 500 kbps internal reserve, 512 B DNS size, 96 B wire
  overhead, ≈2056 qps ceiling (`multidns/core/embedded_wire_budget.go`).
- **Hybrid data lane code cap: `hybridDNSWireQPS = 32`** (`dns_carrier.go:241`) ≈
  31 kbps↑/197 kbps↓ — the real throttle; must be graduated upward.
- Aux lanes: feedback 4 / interactive 3 / bulk 2 = 9 (`mailstream/aux_lanes.go`).
- Compact addressing: 3 UID bits + 5 session-slot bits for 5 users/20 devices;
  account membership 2 B (15 acct) / 3 B (20 acct); full 32-bit counters (16-bit
  = 15.9 s half-range at 2056 qps).
- Startup echo today: 16 KiB each way (`tunnel/api.go`) → 64–256 B challenge.
- Scale: ≤5 online users, ≤20 devices/profile. Cellular 5–20 Mbps, TLS RTT 30–200 ms.

### Appendix B — field/historical anchors
- RC6/7: 121/128 Mbps @ 139/154/156 ms (accepted, 8 acct).
- RC19: home 220/207 Mbps @ 79 ms median; real wifi 100/170 @ 137 ms.
- RC41: 64/80 Mbps @ 201 ms on a 500 Mbps line; controller pinned at 8,
  11/15 s in COOLDOWN, 9 MB queue; DNS idle (`mode:feedback`, `capacity_bps:0`,
  `CarrierMode:1` × 199/200); `UDPBlocked:1420`.
