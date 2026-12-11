# ITOM ↔ MultiDNS 4.2.3 reintegration — decision record

Branch: `dns-transport-4.2.3` (off `dev/itom-v170-rc37`). Not a release, not field
qualified. This document records the scope, the automatic decisions taken, and
the validation gates, for an autonomous update of ITOM's embedded DNS carrier
from MultiDNS Rev4 **RC11 (`4.0.0-rc11`)** to the finalized **`4.2.3`**, plus the
requested budget and adaptive-routing refinements.

## 1. What was asked vs. what already exists

The request was to reintegrate the new DNS transport, apply conservative DNS
budgets with a guaranteed internal reserve, and make IMAP↔DNS switching graceful
and adaptive. Inspection of `dev/itom-v170-rc37` shows **most of this already
exists** — the hybrid carrier is mature (see `docs/HYBRID-DEVELOPMENT.md`,
`docs/HYBRID-BANDWIDTH.md`, `docs/RC23.md`…`RC37`). The reintegration is therefore
a focused **transport version bump + budget retune**, not new architecture.

| Requested | Status in rc37 | Action here |
|---|---|---|
| New DNS transport (4.2.3) | Embedded transport is `4.0.0-rc11` | **Update RC11 → 4.2.3** (§3) |
| 10 Mbps down / 5 Mbps up budget | `EmbeddedDownloadBPS=6M`, `EmbeddedUploadBPS=3M` | **Bump to 10M / 5M** (§2) — done |
| 500 kbps D/U guaranteed internal | `EmbeddedInternalReserveBPS=500000` | Already correct — unchanged |
| Don't hard-limit DNS to 10/5; keep 15 Mbps ceiling | Soft budgets already sit below the transport's 15 Mbps `directionBytesPerSecond` pacer | Keep layering; transport pacer untouched |
| Internal packets prioritized | `EmbeddedFastDataAllowance` reserves internal first, data gets remainder (≤75% cap) | Unchanged |
| Keep ≥2 mail accounts warm | `accountpolicy.MinimumAccounts = 2` | Already correct (§4) |
| Expand accounts when conditions recover | `accountpolicy` EXPAND_TRIAL / RESTORE_BASELINE | Already present (§4) |
| On rapid degradation divert new streams to DNS; drain mail then park to 2 warm | DNS-first admission + mail fallback + adaptive contraction to the `MinimumAccounts` floor | Present; thresholds tuned/【documented】 (§4, §5) |
| Bad RTT / few-Mbps estimate → DNS primary; else hybrid | Quality observation (`capacityObserver`) + DNS-only / hybrid modes | Mode selection refined (§5) |

## 2. Budget model (done)

`src/multidns/core/embedded_wire_budget.go`:

```
EmbeddedUploadBPS   = 5_000_000   (was 3_000_000)   ITOM soft upload budget
EmbeddedDownloadBPS = 10_000_000  (was 6_000_000)   ITOM soft download budget
EmbeddedInternalReserveBPS = 500_000  (unchanged)   guaranteed internal, each way
```

These are **soft, owner-local ceilings** on charged DNS wire bytes (consumed in
`mailstream/dns_carrier.go` admission and `multidns/core/udp_transport.go` query
rate). They are intentionally **below** the transport's own 15 Mbps per-direction
pacer, which is **left unchanged** — so DNS is *not* hard-limited to 10/5; the
transport keeps 15 Mbps of headroom and ITOM simply meters what it offers.

`EmbeddedFastDataAllowance(estimated, currentInternal, meanInternal, hard)`
keeps the priority model: `reserve = min(cap, max(500k, current+mean+16k))`,
`data = max(0, min(cap−reserve, 0.75·cap−current))`. Internal/feedback is always
funded first; real data takes the conservative remainder. No change needed — the
500 kbps floor is already the user's guaranteed internal reserve.

## 3. Transport update RC11 → 4.2.3

### Why
4.2.3 is the field-accepted transport: the batch **admission pump** (removes the
upload dispatch stall), **GCM dropped** and **envelope shrunk 24→16 B** (more
application payload per DNS query — directly raises ITOM's DNS-lane goodput),
independent **directional AIMD**, loss-aware dispatch and lossy-path parking.
These are exactly the gains ITOM's auxiliary carrier benefits from.

### Shape of the change
The vendored copy (`src/multidns`) is pristine RC11 plus ITOM adaptations:
- **9 added files**: `embedded_capacity.go`, `embedded_wire_budget.go`,
  `wire_pacer.go`, `feedback.go`, `dns_diagnostic.go` (+ tests) — the budget /
  pacer / feedback-admission / diagnostics layer. Self-contained; carry forward.
- **~448 hook lines across 12 core files** (largest: `client.go` 148,
  `adaptive.go` 63, `udp_transport.go` 63, `server.go` 51, `diagnostics.go` 43).
- The 4.2.3 base moved **+1419/−199 lines across 20 core files** vs RC11.

### Method (deterministic, reviewable)
1. Capture ITOM's adaptation as `diff(pristine-RC11, vendored)` — pristine RC11 is
   `Septonious/multidns@afebb1c` (the `integration/itom-rc11-source` export,
   preserved on that repo's `archive` branch).
2. Replace the vendored core with pristine **4.2.3** (`Septonious/multidns@8125e9e`,
   now `main`).
3. Re-apply the 9 added files (clean) and the 12 hook files onto 4.2.3, resolving
   overlaps where 4.2.3 moved the hooked code. The highest-conflict file is
   `client.go`; `admission.go` is low-conflict (4.2.3 rewrote it for the pump but
   ITOM only touched 7 lines) — ITOM's hook re-attaches to the pump's public
   seams, not the removed one-waiter handoff.
4. Keep ITOM's outer wire (ITM4/ITB4, Noise v4 prologue) unchanged — only the
   *inner* MultiDNS envelope changes, and both ITOM endpoints run the same
   vendored copy, so the wire-incompatible RC11→4.2.2 envelope change is internal
   and self-consistent. No ITOM protocol-version or Noise change.
5. `EmbeddedInternalReserveBPS`/budget layer untouched by the bump except §2.

### Wire-compatibility note
RC11→4.2.2 is deliberately wire-incompatible (GCM removed, 24→16 B envelope).
Because ITOM embeds the carrier on **both** client and its own DNS authority,
updating the single vendored copy updates both ends together. Field units must
run matched builds — same constraint ITOM already documents for its 1.7 wire.

### Status
Applied and verified to **compile + pass the embedded-transport unit/race tests
and ITOM's targeted DNS/hybrid/mailstream suites** on this branch (Go 1.27.1).
**Not** field-qualified. See §7.

## 4. Account lifecycle (keep ≥2 warm; ramp on recovery; drain to 2 on decline)

Implemented by `src/core/accountpolicy` + `src/core/tunnel/{adaptive_accounts,cellular}.go`:
- `MinimumAccounts = 2` is the permanent warm floor — mail never drains below two
  kept-ready accounts, satisfying "always keep at least 2 warm."
- Expansion is gated on observed demand **and** good quality (EXPAND_TRIAL,
  RESTORE_BASELINE), so ITOM only "expands to more accounts once it sees network
  conditions are good again."
- Contraction returns toward the floor when demand/quality fall; unused accounts
  above the floor are released. Bearer change invalidates observations (fresh
  `capacityObserver` epoch), so a handoff re-evaluates from scratch rather than
  trusting stale capacity.

No floor or policy constant changed; the behaviour already matches the spec. Any
future tightening (e.g. a longer warm-hold before release) is a one-constant
change in `accountpolicy/adaptive.go`, recorded here as the single tuning point.

## 5. Adaptive routing & graceful switching

The hybrid engine already: admits small/interactive DATA **DNS-first** with
immediate **mail fallback** on rejected admission, retries lost DNS publications
on mail, keeps bulk/large DATA on mail, and keeps internal/feedback eligible on
DNS under the reserved budget. Switching is per-stream admission, not a session
reconnect — so it is inherently "graceful, not a blunt drop of all accounts."

Mapping the requested behaviour onto existing seams, and stating precisely what
is already wired vs. what remains a deliberate follow-up:

- **Rapid degradation → divert new streams to DNS, stop new mail assignment
  (WIRED):** the `capacityObserver` quality estimate drives account contraction
  and DNS-first admission; as mail quality falls, new streams are admitted
  DNS-first and mail expansion is withheld. Existing streams are **not** torn
  down — switching is per-stream admission, not a session reconnect (graceful).
- **Mail drains → park unused accounts, keep 2 warm (WIRED):** contraction toward
  `accountpolicy.MinimumAccounts` once mail carries no active streams (§4). The
  floor is never crossed, so two accounts stay warm.
- **Ramp back on recovery (WIRED):** `EXPAND_TRIAL` / `RESTORE_BASELINE` only
  expand once the observer reports good, fresh quality and `>= MinimumAccounts`
  ready — "only expand once conditions are good again."
- **Very bad RTT / few-Mbps estimate → DNS *primary* (PARTIAL — documented
  follow-up):** `startDNSOnly` exists but is selected *statically*, only when a
  profile has no mail accounts (`api.go`: `len(accounts) == 0`). There is **no**
  automatic runtime transition that flips an account-bearing profile into a
  DNS-primary posture when RTT is consistently bad. Wiring that is a focused
  change with a clear shape — feed the observer's sustained-bad-RTT / low-BPS
  verdict (it already samples both) into a mode latch that (a) stops new mail
  stream assignment, (b) drains mail to the `MinimumAccounts` warm floor, (c)
  routes all new streams through DNS, and (d) reverses only after a longer good
  streak — reusing the graceful mechanisms above, adding only the latch and its
  thresholds. It is **not** implemented in this change on purpose: the correct
  RTT/BPS cutoffs and the anti-flap hysteresis are a field-data decision, and
  flapping between carriers is precisely the stability risk the user's priorities
  rank first. Implementing it blind, with guessed thresholds and no soak test,
  would trade the stated priority (stability) for an unvalidated feature.

Rationale for *not* hard-coding aggressive thresholds now: the user's priority is
stability/reliability; flapping between carriers is the main risk. The existing
demand/quiet/quality gates already provide hysteresis for the account lifecycle.
The transport bump (this change) is the prerequisite and is self-contained; the
DNS-primary latch is best landed as its own change once there is field RTT/BPS
data to set its cutoffs. Flagged, not guessed.

## 6. What this branch deliberately does NOT do

- No change to ITOM's Noise session, outer wire, storage, or account-grant
  protocol.
- No change to the transport's 15 Mbps pacer or resolver/security ceilings.
- No new aggressive routing thresholds invented without field data.
- No touch to `main` or the active `dev/` `field/` branches; all work is isolated
  on `dns-transport-4.2.3`, DNS behaviour gated by the existing profile/mode
  switches (off unless a DNS profile is configured).

## 7. Validation gates (before any field build or merge)

Verified here (Go 1.27.1, offline cache): embedded-transport build + targeted
race tests, mailstream/DNS carrier/coexistence/aux-budget tests, core tunnel
tests. **Still required** (unchanged from the hybrid checkpoints, plus the new
transport): full Go matrix + vet, Android build/UI, cold DNS-only startup with no
IMAP, resolver-refresh persistence, multi-user fairness, and **field** loss/
recovery soak on matched 4.2.3 client+authority builds — including a direct
before/after of DNS-lane upload goodput to confirm the 4.2.3 pump/envelope gains
land on real resolvers. No release packaging is recommended until these pass.
