# ITOM hybrid transport development checkpoint

Not a release or a field-qualified binary. Source basis: ITOM RC22 commit `090fb630109210afe59cd354824d28586420042c`, source tree `ed1a4e698f04859d27561b01f20ed4966f32792b`; MultiDNS Rev4 RC11 commit `b0afcfbe22953c3f8b9602148890e670aa2d686c`. Embedded MultiDNS adaptations are restricted authority dialing, health snapshot, and local feedback admission class. Go 1.27.1. No legacy wire compatibility: ITM4/ITB4 and Noise v4 prologue. Existing storage debt remains preserved. The RC22 build marker is not a new qualified release identifier.

## Implemented

- Compact frame headers, exact delta/range receipts (maximum 32), common WINDOW encoding, bounded per-lane reversible record header elision with original authenticated ciphertext and 16-byte tag.
- Optional server-managed DNS profile, menu item 20 (stop service first), export in regular invitation; authoritative resolver configuration is refreshed in encrypted READY_ACK. Client opens account one first, starts DNS before full DATA attach, with a 3 s escape for a stalled primary and 1.5 s optional DNS readiness wait.
- Embedded restricted Rev4 DNS authority; only authenticated fixed ITOM packet lanes can be dialed, never generic proxy destinations. Per-user DNS root key derived from ITOM PSK, separate from Noise split keys. Both UDP and TCP on explicit local listen IP:port. Manager accepts resolver IPs, not arbitrary hostnames. Use only owned/authorized resolver infrastructure.
- DNS-only profile (zero mail accounts), regular mail-only profile, and established hybrid session. Four feedback, three interactive, two bulk lanes share one engine. Duplicated eligible feedback; DNS-first admitted small DATA, immediate mail fallback for rejected admission, mail-first retry for lost DNS publications. Physical IMAP account measurements/storage proofs remain on mail. Lower-class admission blocked when feedback queues are pending or quality is poor; embedded DNS physical scheduler prefers eligible feedback. No extra physical credits or cipher/tag reductions.
- One recovery attempt per complete outage; fewer than ceil(N/2) usable configured resolvers after retry latches DNS failed until a new connection. Existing session and IMAP remain independent.
- Android source changes: optional imported DNS settings (no client editor), independent dot/mail colors, D glyph, DNS-aware readiness. Android has not been built or visually checked in this environment.

## Local verification

Logs in `docs/hybrid-test-evidence/`. All tests used recovered Go 1.27.1 and offline module cache. New real DNS-only test verifies 16,384 bytes round trip. Real TLS IMAP+Rev4 hybrid test verifies authenticated server grant, staged client startup, and existing stream survival after shutting down DNS sockets. Real partial availability test leaves one of four endpoints alive and verifies failure latch. Compact tests verify exact sparse/range membership, malformed inputs, reconstruction and encryption authentication. Repeated targeted mailstream/RC22 regressions (three repetitions), targeted Rev4 race tests including feedback admission, server-owned invitation tests, native DNS/cancel/rebind tests passed. The older native protected-network startup fixture timed out at the imposed 25-second suite limit; it has not been declared passing. All core packages compiled with tests selected off; a subsequent combined command was stopped at its external deadline, so full manager and vet completion are not asserted for that invocation. No complete Go/Android/field qualification claimed.

## Remaining gates

The later bandwidth checkpoint implements authenticated expiring server capacity reports; see `HYBRID-BANDWIDTH.md` for current status. The list below records the original checkpoint limits.


Full regression, longer native startup suite, Android build/UI/invitation import verification, same-profile cold DNS-only startup when all IMAP paths are unavailable, live quality report to server (server-side interactive admission currently uses an initial conservative fixed estimate), real provider multi-user and field performance, runtime authoritative resolver refresh persistence into the saved Android vault, and loss/recovery soak testing. Existing hybrid session can fall back to DNS for bulk when no verified mail route; this is not yet a proof of all hybrid IMAP-outage scenarios. Existing DNS-first accepted packets use ordinary ITOM retransmission timing if they subsequently fail. No release packaging or installation recommended.
