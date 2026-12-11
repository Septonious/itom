# Server-authoritative per-client carrier mode

Decided design (field-driven, RC41+). The **server decides, per client**, which
carrier each client uses, and pushes the decision down the authenticated channel
so both ends route identically. The server itself never needs DNS-only; it is a
per-client judgment from signals the server already holds.

## The three modes (`mailstream.CarrierMode`)

- **Hybrid** (default, healthy): mail primary, DNS fast-path for interactive-first
  DATA + feedback. Current behavior.
- **DNS-only**: the client's mail path is congested at the IMAP floor
  (`CONGESTED_FLOOR`) *and* its DNS lane is healthy → DNS primary for all DATA,
  mail as fallback.
- **IMAP-only**: the client's DNS lane is not trustworthy → never route DATA to
  DNS (avoids the "stranded on a dead DNS lane" failure, e.g. 0 healthy resolvers).

Mail is the fallback in every mode; a failed DNS admission never strands a packet.

## Requirements captured

- **Server authoritative, per client.** Different clients see different networks;
  each gets its own mode.
- **Prompt, bilateral.** Client↔server already exchange capacity reports every
  cycle; the mode must reach the client right away.
- **Fast adaptation.** Cellular swings 1–100 Mbps in a few steps (e.g. entering an
  underground area). Switch toward protection (DNS-only / shed) quickly on
  sustained signal; confirm briefly before climbing back, to avoid flapping.
- **Gated + reversible.** DNS-only only while DNS is healthy; auto-revert to
  hybrid when mail recovers.

## Increments

1. **DONE — mode-aware routing.** `CarrierMode` type, `IMAPLink.carrierMode`
   atomic (0 = Hybrid), `SetCarrierMode`/`CarrierMode`, `sendHybrid` branches by
   mode. Hybrid unchanged. (`auxiliary.go`, `imap.go`, test `TestCarrierModeRouting`.)
2. **DONE — account shed + floor signal.** Controller sheds baseline→`IMAPMinimum`
   (4) under sustained congestion (wall-clock, freshness-independent) and raises
   `CONGESTED_FLOOR`. (`accountpolicy/adaptive.go`.)
3. **DONE — server derivation.** Each capacity tick the server derives the mode
   from the controller decision (`CONGESTED_FLOOR`) and the client's DNS health,
   read from the authority carrier (`aux.Status()`, fed by the client's capacity
   reports): `State=="ready"`, `Healthy >= quorum`, `CapacityBPS>0`. (`DeriveCarrierMode`.)
4. **DONE — signal to client.** Frame-kind space is full (`frameDNSCapacity=31`),
   so the mode rides a leading byte on `frameGrantUpdate` (server→client,
   authenticated), resent on mode change even when the account set is unchanged
   (`ensureActive` is a no-op there). Client applies `SetCarrierMode`.
5. **DONE — transition tuning.** `updateMode` debounces: leave Hybrid within a
   tick (protect fast), return after ~3 s (confirm recovery), so 1–100 Mbps swings
   switch fast without flapping.

## Server data path (RC40 completion, found during RC41 review)

Hybrid DATA could never have carried on account-bearing sessions, independent of
the grant: the server created `aux = authority.Carrier(uid)` but never bound it
to the mail session (only the DNS-only profile used it), so the client's DNS
uplink DATA reached the authority with nothing joined to the tunnel. RC41 binds
it with `link.SetAuxiliary(aux)` before serving (the client and the hybrid test
already did this), completing both directions. `PacketLanes.Close` is idempotent,
so the authority and the link sharing the carrier is safe.

Enablement unchanged: `"hybrid_data": true` on the server; both ends RC41.
