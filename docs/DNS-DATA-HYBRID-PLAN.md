# DNS DATA hybrid routing — staged implementation plan

Status: design, seated in the existing seam. No production behaviour changes
until Stage 1 lands behind a default-off flag. This plan is the program spec for
making DNS carry application data in an account-bearing profile (hybrid), and,
later, booting on DNS when IMAP is unusable.

Motivation (field): on a bad Wi-Fi link (through ITOM: ~1.6↓/0.01↑ Mbps, ping
283/750/1080 ms, jitter 391 ms) IMAP was unusable — bulk delivery ~19 kB/s, bulk
receipt RTT 1134 ms, saturated-round 1850 ms — while the DNS wire was healthy
(RC39 coexistence probe: 21 samples, 0 failures). The DNS lane carried **no
application data** (`DNSWorkers: 0`): in an account-bearing profile the DNS lane
is feedback-only. There is no DNS DATA lane to promote, and no DNS-provisional
boot. This program builds the former and sets up the latter.

## The seam (confirmed in code)
- `IMAPLink.SetAuxiliary(a Auxiliary)` (auxiliary.go:132) installs a standing
  carrier whose `Receive()` joins the one authenticated dispatch (`l.incoming`).
- `Auxiliary` = `TrySend(ctx, []byte, AuxiliaryClass)` / `Receive()` / `Status()`
  / `Close()` (auxiliary.go:101).
- `PacketLanes` implements `Auxiliary` (aux_lanes.go) and already admits DATA
  classes `AuxiliaryInteractive` / `AuxiliaryBulk` under a shared directional
  token bucket with feedback priority and a DATA sub-budget (aux_lanes.go:135–
  174; aux_budget.go). `DNSCarrier` embeds `*PacketLanes` (dns_carrier.go:241).
- Client attach (today test-only, dns_carrier_test.go:331–335): in the
  `SetDNSStartup` hook, `NewDNSCarrier(ctx, cfg, uid, key, protector, hybrid=true)`
  then `client.SetAuxiliary(carrier)` + `carrier.WaitReady`.
- Server attach (today test-only, dns_carrier_test.go:321): `server.SetAuxiliary(
  authority.Carrier(uid))`; `DNSAuthority.Carrier` returns a `*PacketLanes`
  (dns_carrier.go:156).
- Production instead builds `NewDNSFeedbackMonitor` (api.go:346) — feedback only,
  zero DATA — and never calls `SetAuxiliary` on the data path.

## Non-negotiable runtime requirements (from the field analysis)
1. One logical session: DNS and IMAP feed the same authenticated receive path;
   stream IDs, offsets, sequence, receipts, consumed-byte credit and half-close
   live in the session. Apply a duplicated sealed frame once. Receipt ≠ remote
   consumption. Do not charge DNS bytes as mail capacity or tune the mail
   controller from fast DNS receipts.
2. Admission and fallback: distinguish socket health, authenticated liveness,
   feedback admission and DATA admission. Use a short carrier-specific delivery
   deadline (NOT RC39's seconds-long liveness timeout). Fallback shares the
   logical identity — never a second connection or a replayed new write. Never
   put DATA ahead of an unknown OPEN (the receiver RESETs unknown streams).
3. Order and queue isolation: preserve contiguous write visibility and exact FIN
   offset; switch carriers only at clean boundaries. One gated fast prefix per
   direction first. Bounded lanes; test queue isolation under loss before adding
   lanes. Keep feedback and OPEN progressing when DATA stalls.
4. Shared accounting: one directional wire budget across feedback + DATA,
   counting duplicate queries, failed attempts and responses. Protect the control
   reserve. Starting policy: the existing 500 kbps control reserve + 75% data
   formula → at the configured maxima, ≤ 7.5 Mbps down / 3.75 Mbps up of charged
   DATA before overhead. Audit that `auxiliaryBudget.capacity`/`dataRate` is
   actually fed from the embedded 10/5 budget once the lane is attached.
5. Session and exit guarantees: bind the DATA service to the existing session and
   server grant; destination-bearing OPEN and app bytes ride the encrypted ITOM
   envelope (the AuthOnly feedback service is metadata only, no confidentiality).
   Same egress/exit and split-tunnel policy on both routes.

## Stages (each default-off until its gate; each experiment-validated)
- **Stage 1 — production attach, no routing.** Add a default-off flag
  (profile/options). When set, client attaches a hybrid `DNSCarrier` via
  `SetAuxiliary` after `verifyDataPath`; server attaches `authority.Carrier(uid)`.
  Still route only feedback — no DATA offered yet. Audit the aggregate budget
  capacity wiring. Gate: full regression + a production-attach test; default off
  changes nothing.
- **Stage 2 — selective DATA routing.** Session offers OPEN + one bounded fast
  prefix per direction to the aux carrier via `TrySend(AuxiliaryInteractive)`,
  with a short per-frame deadline fallback to mail that reuses the same frame
  identity. Keep bulk and backlog on IMAP. Caps start at 4 KiB up / 4–16 KiB down
  (experiment settings), bounded by queue-time and outstanding-bytes limits, not
  a static size cutoff. Gate: queue-isolation-under-loss tests + the measurement
  harness below.
- **Stage 3 — measurement harness + CI correctness.** Add a carrier-aware
  application-echo probe to the configured exit (not the authority probe). Fix the
  home runner inputs the analysis flags (revision pin, 8-account ceiling, DNS
  fixture on for hybrid screens). Report sample count, min/median/p95/max with
  losses/timeouts counted. Required before claiming any hybrid RTT win.
- **Stage 4 — tuning + anti-flap.** Tune caps/deadlines against provider service
  and mixed traffic; add hysteresis. Only then consider the separate
  DNS-provisional boot design (session proof, provider attachment, recovery
  without mail) — explicitly out of scope until Stages 1–3 are validated.

## Acceptance (first increment earns its place when)
A bounded small exchange actually reaches the configured exit faster through DNS,
the improvement repeats at p95 and max, saturated DNS falls back quickly, and the
same IMAP accounts still carry bulk at the target rate — on the same RC build,
exit, grant, workload and network script.
