# ITOM 2.0 — Full Engine Rework: Architecture & Structural Plan

Status: **validated draft** · Base revision: `itom-1-7-0-rc41` (`cc871c9`) · 1.9.0 is **skipped**; this supersedes the 1.9.0 incremental plan.

2.0 is a **full rework of the engine**, not another release candidate. Six RCs of
patch-on-patch have proven that the problems are structural: the fix is a clean
core built from first principles, reusing only the field-hardened *protocol*
pieces and deleting the accreted control machinery. Every quantitative claim
below cites a source constant or a measurement.

**Companion assets (reconciled).** Two ChatGPT-authored docs on the `rc41` branch
are inputs and are cited inline: `docs/ITOM-1.9.0-architecture.md` (multi-device
admission, qualification matrix) and `docs/ITOM-RC41-wire-overhead-audit.md`
(byte-level framing inventory, compact-wire bit-widths). Their 10-user/50-device
widths are superseded by the 5-user/20-device scale used here.

---

## 0. What six RCs taught us (the evidence for a rework, not a patch)

### 0.1 The controller is a patchwork that fights itself
Throughput and latency have been gated for **six RCs** by one failure: the
account controller will not expand under load.

| Revision | Result | Controller note |
|---|---|---|
| RC6/7 (8 acct) | 121/128 Mbps, 139/154/156 ms | accepted baseline |
| RC12 | 105/97.5 Mbps, 158/190/197 ms | "no autonomous expansion in 104 records despite large backlog" |
| RC13 | — | introduces "cautious +2 trial; **failed trials have a 20-second cooldown**" |
| RC19 | 220/207 Mbps home; wifi 100/170 @ 137 ms | expanded 8→10→12 *late*; "trial/cooldown cycles present" |
| RC41 | **64/80 Mbps @ 201 ms on a 500 Mbps line** | **pinned at 8 all load window, 11/15 s in `COOLDOWN`, 7 spare accounts idle, 9 MB queue** |

The mechanism (RC41 live trace): expansion is gated on `!now.Before(p.cooldown)`
(`adaptive.go:360`); every +2 trial rolls back and re-arms a 20 s cooldown via
`rollback()`→`Abort()` (`adaptive.go:438`). But the *root* cause is that account
count, carrier mode, congestion shed and pacing live in **separate modules**
(`accountpolicy/adaptive.go`, `mailstream/{auxiliary,aux_budget,latency_scheduler,
pacing}.go`, the `rc35_*` set, `tunnel/cellular.go`), each with its own cooldown
and congestion signal. They deadlock. You cannot patch a conflict out of a system
whose conflict *is* its structure — hence a rework.

### 0.2 The DNS carrier never carried, and was throttled so it couldn't
RC41 ran `CarrierMode:1` (IMAP-only) for **199/200** samples; the DNS lane was
`mode:"feedback"`, `capacity_bps:0`, zero data lanes — `hybrid_data` ungranted.
And even granted, the hybrid data lane is pinned at `hybridDNSWireQPS = 32`
(`dns_carrier.go:241`), ~1.5% of the `EmbeddedMaxQueryRate ≈ 2056 q/s` ceiling:
~31 kbps↑/197 kbps↓. A **10 ms-RTT, 32/35-healthy** path sat idle while every
byte crawled through IMAP at 245 ms exit RTT.

### 0.3 UDP is dropped entirely
`native/mobile.go:560` closes every non-DNS UDP flow (`LocalPort != 53`); RC41
shows `UDPBlocked: 1420`. Gaming, WebRTC, QUIC/HTTP-3 and VoIP cannot traverse
ITOM at all.

### 0.4 The deployment is the rework's biggest gift
≤5 concurrent users, ≤20 devices per profile, and clients+server already update
as a **matched APK+BIN pair**. That means 2.0 can be a **flag day**: break wire
compatibility outright, with **no dual-revision negotiation, no compat shims, no
migration grammar**. Every compaction the wire audit proposes — compact routing,
full-counter redesign, lane re-layout, envelope minimization, account bitsets —
can land at once. A tiny matched fleet is a license to simplify hard.

---

## 1. The 2.0 premise

**Rebuild the engine around a clean core; reuse the proven protocol pieces;
delete the control patchwork.** A *rework* (better structure) is not a
*rewrite-in-a-new-language*: the field value of the IMAP/Noise/DNS cores is years
of accumulated edge-case fixes, not their syntax. We keep those and rebuild the
layers that fought each other.

**Design envelope (shapes every decision):**
- **Small scale is a license to simplify:** ≤5 users / ≤20 devices. O(flows)
  state is affordable; the account ceiling is small, so expansion is cheap and
  low-risk; no decision must scale to thousands.
- **Hostile, fast-moving network:** cellular raw TLS RTT swings 30–200 ms within
  seconds; most links 5–20 Mbps; dropouts and handovers are normal. React in one
  to two ticks, never over a 20 s cooldown.
- **Two asymmetric carriers:** IMAP = high capacity, high latency, elastic.
  DNS = low latency, scarce metered bandwidth, carries control *and* realtime.
  DNS 10/5 Mbps down/up are **sustained recommendations** — bursts may exceed;
  cellular peaked **13/8.6 Mbps**. Size by sustained verified delivery.

**Language policy (decided, unchanged): Go + Kotlin, one JNI boundary, no third
language.** Go owns the whole reworked engine; Kotlin owns the whole Android app.
Even as a full rework, the engine stays **Go** — the bottleneck is network
service time (§8 Amdahl ≈1.1× CPU ceiling), and the field-hardened IMAP/Noise/
Rev4 cores are the last things to rewrite from scratch in any language. **Rust is
gated**: it could only ever replace the *entire* Go engine at once, as a decision
taken *after* the energy audit (§8) shows a material, language-attributable
battery/jitter blocker — never a sprinkled-in unit. (§8.)

---

## 2. Target architecture (the clean engine)

```
                      ┌──────────────────────────────────────────┐
  tun ingress ──────▶ │  CLASSIFIER  (per-flow, O(1), once/flow)  │
  (TCP + UDP, L3/L4)  │  proto · port · size · rate · timing      │
                      └───────────────┬──────────────────────────┘
                                      │ class = {realtime|interactive|bulk|control}
                                      ▼
                      ┌──────────────────────────────────────────┐
                      │       CONDUCTOR  (single controller)      │
                      │  one passive NetworkModel → one Plan:     │
                      │  {accounts, carrierMode, pacerBPS,        │
                      │   laneSplit, admitRealtime} per tick      │
                      └───────┬───────────────────────┬──────────┘
                              │ route                 │ route
                      ┌───────▼────────┐      ┌───────▼─────────┐
                      │  DNS carrier   │      │  IMAP carrier   │
                      │ low-latency,   │      │ high-capacity,  │
                      │ metered;       │      │ elastic;        │
                      │ control+RT     │      │ bulk+ctrl-fb    │
                      └───────┬────────┘      └───────┬─────────┘
                              └───────────┬───────────┘
                                          ▼
                              ┌───────────────────────┐
                              │  SESSION  (identity,   │
                              │  device lease, epochs, │
                              │  sequencing, routes)   │
                              └───────────┬───────────┘
                                          ▼
                              configured exit / egress
```

**Target package topology** (clean; retires the `rc*_` sprawl):
```
engine/           (Go, gomobile → libgojni)
  session/        identity, device lease, epochs, stream/datagram sequencing
  conductor/      the one controller: NetworkModel → Plan (was accountpolicy +
                  auxiliary + aux_budget + cellular + rc35_* schedulers)
  classify/       per-flow classifier + UDP admission
  carrier/
    imap/         mailstream engine (reuses go-imap pin, reclamation contract)
    dns/          multidns Rev4 lanes (reuses transport/v4 codec)
  crypto/         Noise NNpsk0, AEAD, key contexts (reused)
  wire/           the 2.0 compact framing (flag-day)
  estimate/       passive NetworkModel folds
  trace/          togglable zero-overhead ring
app/              (Kotlin/Compose, VpnService, lifecycle, diagnostics UI)
```

One session owns identity/sequencing/routes for its life. Carriers own sockets,
publication and delivery observations. The Conductor owns the admissible carrier
set, per-direction budgets, control reservation, account target, live grant and
the minimum health confidence. The classifier returns *intent*; the Conductor
decides; one scheduler applies the single immutable Plan. **No second controller,
no private cooldown, no module-local congestion flag.**

---

## 3. What carries over, what is rebuilt, what is deleted

| Reuse (field-proven; do not rewrite) | Rebuild (clean core) | Delete |
|---|---|---|
| Noise NNpsk0 handshake + per-context keys | The controller → **Conductor** (one loop) | Messenger: `core/chat`, `native/messenger.go`, `mailbox/conversation.go`, `manager/conversations.go`, `ConversationsScreen.kt` |
| Pinned `go-imap` (response/literal grammar) | Scheduler + pacing (fold into Conductor) | The `rc*_` experiment set (dead/superseded) |
| `multidns` Rev4 DNS transport + auth/replay | Carrier-mode selection (Conductor output) | Active probes (ExitProbe/DNS probe) → passive estimation |
| Reclamation safety contract (`REWRITE.md`) | Wire framing → **2.0 compact wire** (flag day) | The 32 q/s hybrid cap as a *fixed* constant |
| Exit relay (`core/relay`) + credit protocol | Startup (parallel, DNS-provisional) | Dual-revision/compat machinery (flag day removes it) |
| Mailstream storage/reclamation mechanics | Diagnostics (togglable ring) | 16 KiB startup echo |
| ServerMessage notices (`wire/notice.go`) | Native tun path → add **UDP** | — |

Reuse means *consume the module behind a clean interface*, not copy its callers.
Delete is net LOC down: the messenger alone is ~1.9k LOC + a UI screen + frame
kinds; the `rc*_` set and active probes are more.

---

## 4. Subsystem designs

### 4.1 Session, identity, and multi-device admission
A revocable **per-device credential** under each user principal, provisioned
independently of route. On admission, atomically reserve a **device lease** across
the DNS-only and mail-backed entry points; keep the **device lease and mail-
resource lease in separate ledgers** so a busy mailbox can deny the mail lease
while an admitted device keeps using healthy DNS. Reject a 6th user / 21st device
**before** reserving resources, on either carrier. Fence all observations by
**network epoch**; after process loss without authenticated resume, reject stale
records and reopen rather than claim continuity.

*Socket reality:* 20 devices × 8 accounts × 4 sockets = **640 client sockets**,
and the hottest of 15 mailboxes then holds ≥11 device-account pairs. So most
devices stay **DNS-first** or share mailbox actors; raising a config ceiling
cannot change the provider budget. Size DNS-only and mail-backed admission
*separately* against measured provider capacity. (Owner: Opus — epoch/ownership/
replay boundary.)

### 4.2 The Conductor — one controller, built right *(keystone)*
Each tick (adaptive 250 ms–1 s; faster when conditions move):
1. read **one** immutable `NetworkModel` (§4.7, passive);
2. compute **one** `Plan{Accounts, CarrierMode, PacerBPS[dir], LaneSplit,
   AdmitRealtime}` as a pure function of the model + bounded hysteresis;
3. apply atomically. No module outside the Conductor holds a cooldown.

**Expansion, fixed at the root** — the design that ends the 6-RC regression:
```
target_accounts = clamp( ceil(demand_BDP / per_account_BDP),
                         floor = IMAP_min, ceiling = min(configured, 20_cap) )
demand_BDP      = measured_rate × measured_RTT
```
A **growing queue with non-zero rate is an unambiguous expand signal** (the exact
RC41 state). Hysteresis is a short dwell (≤2 ticks) and a rate-limit on *shrink*
only — **never a 20 s lockout on growth**. At a ≤15–20 ceiling and ≤5 users,
over-shoot is cheap: bias to expand first, trim slowly. The cellular **shed to a
4-account floor** is kept, but fires on genuine loss/RTT-inflation, not on queue
depth (which on a fat pipe means *under*-provisioning). The two signals are
distinguished by loss/RTT inflation, never by queue length alone.

Validate against recorded history as fixtures: RC12 (no-expand), RC19
(late-expand), RC41 (cooldown-trap). The reworked Conductor must expand under
each backlog and never lock out.

### 4.3 Carriers — IMAP and DNS, with real roles

**IMAP** (reuse mailstream): bulk and overflow, control-feedback as failover.
Elastic, high latency; the Conductor sets account count and pacer.

**DNS** (reuse Rev4 lanes: feedback 4 / interactive 3 / bulk 2 = 9,
`aux_lanes.go`): low-latency control + realtime data.
- **Graduate the 32 q/s cap.** `hybridDNSWireQPS` becomes a Conductor-controlled
  rate that climbs from a safe floor toward the sustained ceiling under
  `EmbeddedFastDataAllowance` (which already sizes to the live estimate) and
  verified delivery — never a jump to 2056. *This single change turns DNS from a
  feedback channel into a data carrier.*
- **Budget** (`embedded_wire_budget.go`): 5/10 Mbps up/down sustained ceilings,
  500 kbps internal reserve, 512 B DNS size, 96 B wire overhead, ≈2056 q/s
  ceiling. Strict priority `control > interactive > realtime-bulk`, admission
  gated per flow.
- **Control-over-DNS (adopt, DNS-healthy only):** control clocks the whole
  transport; over IMAP it pays a mail round-trip (field interactive-receipt
  115 ms, bulk 191 ms, exit 245 ms), over DNS ~10–70 ms — a 3–20× RTT cut that
  directly lifts throughput and the median. *Cadence-sensitive:* 20 clients at
  50 ms cadence spend 534/650 kbps (over the 500 kbps reserve), so keep idle
  cadence low, coalesce reports, ramp only for real work, and drop the redundant
  IMAP copy during a live ack lease. Failover to IMAP is **Conductor-owned and
  atomic** — one tick — because when DNS degrades (the normal cellular case)
  control must not strand.

### 4.4 Packet classifier + UDP *(new)*
At tun ingress, before carrier assignment. **Unblock UDP** (delete the
`LocalPort != 53` drop). Decide **once per flow**, cache by 5-tuple, O(1), no DPI:

| Signal | Source | Cost |
|---|---|---|
| L4 proto, dst port | IP/L4 header | free |
| first-packet size | first datagram | free |
| rate / inter-arrival | 2–3 timestamps | 1 counter |

Rule table (explicit, per-row tested): UDP :3478/5349 STUN/TURN, small game
ports, RTP-like, QUIC-small → **realtime**; ACK/OPEN/DNS/first-short-request →
**interactive**; large/sustained/QUIC-bulk/uploads → **bulk**; unknown → start
interactive, demote on a rate crossing (one reclassification per flow). realtime/
interactive → DNS iff Conductor says healthy + `AdmitRealtime`; else elastic TCP→
IMAP, inelastic realtime best-effort/**dropped with a typed reason** (a 200 ms
IMAP path cannot serve a game). Fragment tunnel-required UDP with authenticated
IDs, bounded reassembly, expiry, atomic datagram at delivery (QUIC 1200 B Initial
needs ≥10 upload chunks). Misclassification degrades safely (wrong→bulk never
corrupts, only adds latency).

**UDP allowance is a togglable app setting** (default on, one-line explanation);
off restores today's drop and shows as an imposed restriction in diagnostics.

### 4.5 The 2.0 compact wire *(flag day)*
No compatibility with ≤1.x; the matched fleet upgrades together.
- **Frame kinds:** messenger removal frees kinds; the 2.0 registry is defined
  clean within the 5-kind-bit tag (1 tag byte: 5 kind + stream/offset presence +
  compact flag, as today in `protocol.go`). A single `frameExtended` escape
  reserves growth at one extra byte for rare kinds only.
- **Compact addressing (5 u / 20 d):** 3 UID bits + 5 session-slot bits; one
  routing byte `[flags:3|session:5]`, 31 usable slots (one reserved). A short
  slot **never** authenticates — keep independent per-device/generation/
  direction/service keys.
- **Minimal DNS envelope:** today's data envelope is ~80 B + folder
  (`data_envelope.go`: magic4 + key + 2 + folder + nonce24 + tag16 + 4 + body +
  sha256-32) — catastrophic in a 512 B DNS message. Inside an authenticated,
  identity-bound lane, drop magic (−4), the trailing sha256 (AEAD tag already
  authenticates, −32), derive the nonce from lane sequence (−24), drop folder.
  **Target ≈16–24 B** vs ~80 B. A 100 B realtime packet goes 276 B → 216 B wire
  and batches more packets per response.
- **Measured candidate savings** (shipping serializer, wire audit): feedback poll
  **34 → 14 B**, WRITE header **23 → 18 B**, reply **17 → 13 B**, resolver proof
  **71 → 53 B**, account membership comma-strings+JSON → **2 B bitmap (15 acct) /
  3 B (20)**.
- **Full 32-bit counters** (16-bit = **15.9 s** half-range at 2056 q/s, too
  fragile under loss/sleep/hedge + the 8192-entry replay window; 32-bit covers
  ~24 days, key lifetime 24 h). Compressed counters and single-layer AEAD are
  deferred until they pass loss/restart cases — but, flag-day, the *frame layout*
  is designed clean now so adding them later needs no renegotiation.
- Security strength unchanged: Noise records for user data; ≥8 B DNS auth tag +
  16 B AEAD tag; never leave application plaintext under only an outer HMAC/XOR.

### 4.6 Mail lifecycle & folder safety
- Reader-independent reclamation, no premature EXPUNGE, verified-before-reuse
  (`REWRITE.md`) is a **data-loss boundary — kept whole**, not minimized.
- No plaintext payload at rest (`plaintext_payload:false`); minimum IMAP-legal
  MIME headers; single-char quota folders.
- **Folder-alias reuse gated on a real DELETE lifecycle.** RC40/41 empty but
  **forbid automatic DELETE** (provider DELETE stalls the whole account). Reuse a
  short alias only after: persist an exact-name tombstone (profile/account/
  generation/inventory/UIDVALIDITY), stop writes, join readers, fence ambiguous
  APPENDs, verify ownership, DELETE exact folders, audit absence, delete the
  ownership marker last. Serialize destructive work per account, rate-bound,
  outside latency pools; on stalls defer to quiescent windows with visible
  cleanup debt + backpressure. Never release storage credit on timeout/wildcard.
  Qualify DELETE against a provider model + authorized trials before enabling.
- Revisit 128-container generations downward for the ≤20-device scale.

### 4.7 Passive estimators — zero added load
No active probes (today's ExitProbe 718 + DNS probe 9619 samples are load and
battery). Derive the whole `NetworkModel` from traffic that already flows: RTT
from receipt/ACK and DNS query→response pairs; bandwidth from delivered-bytes/
interval; loss from retransmit counters + RTT inflation. Tag each observation
with route/direction/phase/generation; dedupe by operation; sparse → "unknown"
(cannot justify expansion). A single minimal keepalive per carrier only when
idle. The estimator is a pure fold over existing counters on the Conductor tick —
**zero extra packets**, which is also a real battery win.

### 4.8 Diagnostics — togglable, zero-overhead, detailed
Off = **one atomic-bool branch, zero allocation** (no map build, no formatting,
no trace thread, no probe). On = preallocated **ring of typed records** (not
`map[string]any`), binary-encoded, flushed off the hot path, with dropped-event
counts. Runtime-togglable per category (conductor/carrier/classify/storage). Move
`TraceExport.kt` to an application-scoped job with progress/cancel; retain over
unfinished copies; traces clear on VPN-session end / server restart. Structured
fields feed the diagnostic UI (§4.10).

### 4.9 Startup — parallel, DNS-provisional
Dial all accounts' sockets concurrently; serve on the first ready account; warm
the rest in background. Defer DATA reader/writer + spare accounts behind control-
reader + one APPEND. **Replace the 16 KiB echo** (`tunnel/api.go`) with a
**64–256 B authenticated challenge** over the same DATA roles (~31.5 KiB saved
bidirectionally); run full path/MTU off the critical path. **DNS-provisional
boot** for immediate connectivity while IMAP warms — but needs its own
provisioned, expiring, revocable pre-mail capability; a cached authority speeds
reachability but cannot restore an expired grant; if DNS is down, mail determines
readiness. Split READY / expanding / fully-available. Target ≤2 s first byte
(≤3 s where provider is slow), ≤5 s full warm; report cold/warm P50/P95/P99.

### 4.10 UI & theme — full redesign *(Opus-owned, per user direction)*
Keep the four-screen layout (Home, Profiles, Rules, Settings); remake the visual
system. Near-black navy surfaces, restrained cyan/green accents, **gradients only
in active/live areas**, translucent **liquid-glass** on the active card/nav (with
an opaque fallback for low-end/high-contrast/reduced-motion), **IBM Plex Mono for
metrics** with readable Geist/Inter text, minimal visual noise. Contrast tokens,
48 dp targets, TalkBack order, dynamic type, no color-only status, **no live
chart recomposition when hidden**. Enforce via `ThemeContrastTest`/
`UiLayoutContractTest`.
**Diagnostic menu, visual:** per-direction capacity chart with freshness/
confidence (**Unknown/Stale** when evidence is sparse, with units + sample age),
observed rate vs aged capacity estimate, current **classification** (traffic
class + carrier shares, realtime admitted/declined), **per-account RTT min/
median/p95/max** + sample count, mail/DNS health, and a **plain-text reason for
each imposed restriction** (account count + why, pacer rate, carrier mode, DNS
budget headroom, UDP toggle state) — read straight from §4.8's structured trace.
Trace toggle, **UDP-allowance toggle**, copyable summary, export progress.
Follow the `dataviz` skill for the gauges/sparklines.

---

## 5. Acceptance targets & test realism

**Two verdicts on the same manifests:**
- *2.0 acceptance:* ≥**150 Mbps** each direction, **≤200 ms** max app RTT, aiming
  ~150 ms or lower; realtime (UDP/gaming/WebRTC/VoIP) traverses, interactive RTT
  over healthy DNS within ~2× raw link RTT.
- *Strict (historical, unchanged):* >**200 Mbps** each direction on every
  post-ramp sliding 10 s window, stable median **<125 ms**, ramp **≤5 s**, exact
  account / complete-sample / quiet-p95 / per-account checks retained.
- *Cellular (5–20 Mbps):* RTT/bandwidth proportionate to the live link — within a
  bounded factor of a VLESS reference (RC16–21 relative efficiency 28–40%; target
  ≥70%). Report the excess ITOM adds.
- *No logical conflicts:* one controller owns every rate/route/count; no two
  modules can disagree.

**Synthetic realism (built first, Phase 0):** variable cellular model (RTT walking
30–200 ms over seconds; bandwidth 5–20 Mbps with step changes incl. underground
drop to ~1 Mbps and back; bursty loss); scale model (≤5 u / ≤20 d sharing one
profile + one DNS authority); the RC12/RC19/RC41 traces as deterministic
regression fixtures the Conductor must pass; a mixed traffic case (HTTPS+QUIC
bulk, WebRTC-like UDP, sparse game, short TCP/DNS, simultaneous speedtest). Report
min/median/p95/p99/max RTT, timeouts, goodput, startup. A green synthetic run is
**not qualification** until a matched field capture agrees.

---

## 6. Build order (clean build; old system = rollback/reference)

The reworked engine is built behind the gomobile boundary while the RC41 engine
remains the shippable fallback until the rework passes the gate.

**Phase 0 — harness & baselines.** Hostile-network model + RC12/19/41 fixtures;
energy baseline (Perfetto, low+mid phone, idle vs load). No behavior change.

**Phase 1 — engine core.** `session` + `conductor` + `carrier/{imap,dns}` +
`crypto` + the 2.0 compact `wire`, with passive `estimate`. The keystone: ends
the controller conflict, removes active probes, lands the flag-day wire. Gate on
the regression fixtures + hostile model before any field build.

**Phase 2 — classifier + UDP.** `classify` + native UDP path + DNS realtime
admission under the Conductor budget; graduate the DNS qps cap.

**Phase 3 — control-over-DNS + folder lifecycle.** Conductor-owned failover;
tombstone/DELETE lifecycle behind the safety contract.

**Phase 4 — multi-device admission.** Device credential/lease ledgers; 5u/20d
enforcement across carriers; provider-concurrency published.

**Phase 5 — startup + diagnostics.** Parallel/DNS-provisional boot; small echo;
togglable trace ring.

**Phase 6 — UI/theme + diagnostic visuals.** Depends on §4.8 structured trace.

Each phase ships a matched APK+BIN, passes the hostile-model gate, and is **not
"qualified" until a matched field capture agrees**. Cutover from the RC41 engine
happens only after Phase 1–3 pass field.

---

## 7. Work split — GPT-6.2 (Sol / Astra) vs Opus 4.8 High

Spend the deep model where a mistake is **expensive to reverse and hard to
detect** (the RC41 class). Opus owns contracts + review; Sol leads high-volume
implementation; Astra runs breadth. Per user direction, **Opus also owns the UI**.

| Work item | Lead | Opus 4.8 High (owner / reviewer) |
|---|---|---|
| §4.2 Conductor — stability contract, expansion invariant, epochs | **Opus** (design+contract) | owns; Sol implements to spec |
| §4.5 Compact wire + key/nonce/counter/replay invariants | Sol | **Opus owns** auth/replay contract |
| §4.1 Multi-device admission & lease ledgers | Sol | **Opus owns** ownership/epoch races |
| §4.3 Control-over-DNS + atomic failover | Sol | **Opus owns** failover/data-loss boundary |
| §4.7 Passive estimators | Sol | Opus reviews (feeds every decision) |
| §4.4 Classifier + UDP | **Sol / Astra** | Opus spot-reviews the data-path touch |
| §4.8 Trace ring + encoders | **Sol** | — self-contained |
| §3 Messenger/`rc*_` deletion (inventory + migration) | **Astra** | Opus reviews ServerMessage isolation |
| §4.9 Startup parallelization | Sol | Opus reviews ordering/cancellation |
| §4.10 UI/theme + diagnostic visuals | **Opus** | owns — per user direction |
| §5 Synthetic model + fixtures | **Astra** | Opus supplies RC12/19/41 traces |
| §8 profiling spike to estimate `f` (no shipped Rust) | **Astra** | Opus signs off any whole-engine language change |
| Final integration critique on pinned source | — | **Opus** |

Rule: **never split ownership of a live controller or wire contract across models
concurrently.** Author and reviewer work from the same pinned source in separate
contexts; promote by repeatable evidence. *(Split by task nature — depth/blast-
radius vs throughput/breadth — not a benchmark of relative coding quality.)*

---

## 8. Language policy & energy (the Rust gate)

**Decided: Go engine + Kotlin app, one JNI boundary, no third language** — a full
rework does not change this. Why Go even when rebuilding:
- **Amdahl:** max speedup `1/(1−f+f/S)`. If `f=0.20` is replaceable and `S=2`, the
  CPU-path gain is **1.11×**; Rust cannot remove resolver/mailbox service time,
  which dominates a 180 ms exchange.
- **Risk:** the IMAP/Noise/Rev4 cores are valuable for their accumulated field
  fixes, not their code; rewriting them in a new language discards that at the
  riskiest moment.
- **The architectural energy wins are in this plan already**, at a fraction of
  the risk: killing active probes (§4.7), batching wakeups and fewer goroutines
  via the single Conductor loop, GC tuning (`GOGC`, ballast).

**The Rust gate (2.x, not 2.0):** only a **whole-engine** Go→Rust replacement,
never a partial unit, and only if the energy audit shows a material language-
attributable blocker, meeting noninferiority: ≥20% lower transport CPU per
delivered MB **or** ≥10% lower energy on a controlled repeated session, with
equivalent delivery, p95 within 5 ms, startup p95 within 100 ms, on ≥5 paired
trials per phone. A no-code profiling spike to estimate `f` is allowed; shipping
any partial Rust is not. Android UI stays Kotlin/Compose regardless.

**2.0 action:** the energy/CPU audit (probe removal + wakeup batching + GC
tuning) with before/after battery numbers, idle measured separately from load.

---

## 9. Risks (rework-specific)

- **A rework is riskier than a patch.** Mitigation: the RC41 engine stays the
  shippable fallback until the rework passes field; the historical regression
  traces are hard acceptance gates; cutover is staged (Phase 1–3 field-gated).
- **Flag-day break.** Acceptable only because the fleet is tiny and matched;
  enforce matched APK+BIN and refuse mixed revisions with a clear message (not a
  compat shim). A stale client must fail closed, never silently misparse.
- **New critical paths** (UDP, DNS data graduation, control-over-DNS failover)
  get their true test in the field; each is Conductor-owned and gated, and the
  IMAP-only path remains a safe floor when DNS is unhealthy.
- **Reused cores behind new interfaces** must keep their validation (reclamation,
  replay windows, provider quirks) — reuse the module, not a reimplementation.

---

## 10. Open decisions (auto-decided, per standing instruction)

1. **Release:** skip 1.9.0; ship **2.0 as a full engine rework**, flag-day wire,
   RC41 engine as rollback until field-gated.
2. **Language:** Go engine + Kotlin app, one boundary, no third language; Rust
   only as a whole-engine 2.x decision gated on the energy audit.
3. **Controller:** one Conductor; continuous BDP-target expansion; **the 20 s
   trial-cooldown is deleted**; cellular shed fires on loss/RTT-inflation only.
4. **DNS data qps:** graduate `hybridDNSWireQPS` from a safe floor under
   `EmbeddedFastDataAllowance`; never jump to 2056.
5. **Control-over-DNS:** adopt, DNS-healthy only, Conductor-owned IMAP failover.
6. **UDP:** on by default, **togglable in app Settings**.
7. **Wire:** flag-day compact framing; **full 32-bit counters first**; compressed
   counters / single-layer AEAD deferred but laid out clean now.
8. **Classifier:** header/port/size/timing only — **no DPI**; one reclassify per
   flow on a rate crossing.
9. **Folder DELETE:** stays disabled until qualified against a provider model.
10. **Messenger:** removed; client-specific ServerMessage notices retained.

---

### Appendix A — key constants
- Wire frame: 1 tag byte, 5 kind bits, kinds 1..31 full (`mailstream/protocol.go`).
- Data envelope ≈ 80 B + folder (`wire/data_envelope.go`).
- DNS lane: 5/10 Mbps up/down **sustained** (bursts exceed; cellular peak 13/8.6),
  500 kbps reserve, 512 B size, 96 B overhead, ≈2056 q/s ceiling
  (`multidns/core/embedded_wire_budget.go`). Hybrid cap `hybridDNSWireQPS = 32`
  (`dns_carrier.go:241`) ≈31 kbps↑/197 kbps↓ — graduate upward.
- Aux lanes: feedback 4 / interactive 3 / bulk 2 = 9 (`mailstream/aux_lanes.go`).
- Compact addressing: 3 UID + 5 session bits; account 2 B (15) / 3 B (20);
  full 32-bit counters (16-bit = 15.9 s half-range at 2056 q/s).
- Startup echo today 16 KiB each way (`tunnel/api.go`) → 64–256 B challenge.
- UDP dropped today at `native/mobile.go:560`.
- Code size: ~55k LOC Go + 6.8k Kotlin.
- Scale: ≤5 users, ≤20 devices/profile. Cellular 5–20 Mbps, TLS RTT 30–200 ms.

### Appendix B — field/historical anchors
- RC6/7: 121/128 Mbps @ 139/154/156 ms (accepted, 8 acct).
- RC19: home 220/207 Mbps @ 79 ms median; real wifi 100/170 @ 137 ms.
- RC41: 64/80 Mbps @ 201 ms on a 500 Mbps line; pinned at 8, 11/15 s COOLDOWN,
  9 MB queue; DNS idle (`mode:feedback`, `capacity_bps:0`, `CarrierMode:1` ×
  199/200); `UDPBlocked:1420`.
- Targets: 2.0 accept ≥150 Mbps / ≤200 ms; strict ≥200 Mbps / <125 ms / ≤5 s ramp.
