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
3. **TODO — server derivation.** In the adaptive-accounts loop, combine the
   controller decision (`CONGESTED_FLOOR`) with that client's DNS carrier health
   (`DNSAuthority.Carrier(uid).Status()`: `State=="ready"`, `FeedbackAdmissible`,
   `Healthy >= quorum`, `CapacityBPS>0`) into a `CarrierMode`; apply to the server
   link and mark for signaling.
4. **TODO — signal to client.** The frame-kind space is full (`frameKindMask=31`,
   `frameDNSCapacity=31`), so carry the mode as a byte on `frameGrantUpdate`
   (server→client, authenticated) and resend on mode change even when the account
   set is unchanged; client applies `SetCarrierMode`.
5. **TODO — transition tuning.** Hysteresis so mode and account shed/restore track
   1–100 Mbps swings fast without oscillation.

Enablement unchanged: `"hybrid_data": true` on the server; both ends RC41.
