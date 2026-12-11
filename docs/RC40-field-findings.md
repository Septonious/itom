# ITOM RC40 DNS startup and fallback

> **BLUF:** Preserve a working mail session while DNS recovers independently. Make the effective carrier mode visible and fix the manager save path. The most useful discovery change is to retain the reason a responding resolver failed verification.

---

## What happened in the field

The Android export contains the successful second VPN generation and zero dedicated startup trace files. That generation reached READY in 9.129 seconds. Across 62 runtime snapshots, the DNS mode was feedback, zero of 35 resolvers were healthy, and DNS scheduled zero application bytes. Six completed discovery generations recorded 69, 68, 69, 68, 70 and 70 wire replies respectively, each from 70 queries. A seventh generation started. A reply still has to carry an acceptable answer to the exact probe and pass authentication.

The server export includes RC39 and RC40. RC40 listener totals combine TXT probes with other queries. They do not establish which response reached the phone. The original startup error, recursive resolver behavior and the exact reason for probe rejection remain unverified. The first and second Speedtest screenshots also lack a carrier identifier.

| Successful RTT observations, milliseconds | Replies / attempts | Min | Median | p95 | Max |
|---|---:|---:|---:|---:|---:|
| Client to exit | 459 / 480 | 183.589 | 493.535 | 1405.466 | 1993.162 |
| Client account probes | 463 / 467 | 171.369 | 403.761 | 1162.776 | 1959.186 |

These are whole-capture distributions. The median averages the middle pair where applicable. The p95 is nearest rank. The 21 exit and four account timeouts are excluded from the latency distribution and counted in the denominators. These probes cannot establish a user-packet loss percentage.

## Alternatives Considered

**Recommended — correct mode persistence and discovery together.** Have the manager preserve the hybrid-data grant during ordinary edits and expose an explicit mode choice. Show the granted mode, number of authenticated resolvers and actual fallback carrier. Record bounded, anonymous discovery outcomes for transport timeout, DNS response code, truncated or unusable TXT answer, and failed proof. Keep a redacted terminal startup summary across an immediate retry while respecting session-trace cleanup. Use staggered, rate-bounded rediscovery and recover within the existing VPN session when a resolver produces valid proof. Keep IMAP available, preserve the existing DNS bandwidth limits, and avoid restarting a healthy mail session. This approach addresses the two observed failure modes independently. The cause of the field proof failures remains to be established.

**Configuration-only correction.** Explicitly selecting hybrid data enables eligible traffic once discovery succeeds. It is the smallest intervention for a misconfigured grant. All six observed discovery generations would still have had zero usable paths unless a separate change corrected the rejection.

**Require DNS before reporting the VPN ready.** This makes sense for a deliberately DNS-only profile. Applied globally, it would have prevented the second startup from providing its working IMAP path. A hybrid profile can instead display “Connected via IMAP · DNS unavailable” and identify the reason.

## Field regression to reproduce

Exercise the normal server-manager save, authenticated grant and client startup in the same test. Use 35 local resolver fixtures and return realistically delayed DNS responses that fail for individually identifiable reasons. After several failed cycles, let one resolver serve valid answers. Check the reported reason counts, bounded discovery traffic, uninterrupted mail stream, automatic DNS recovery, and delivered application bytes in hybrid mode. Run a feedback-only control that admits no application data. Include a failed first start followed by a successful second start and verify both outcomes are explainable from one redacted export. Compare min, median, p95, max and timeout counts against the same network fixture with mail alone.

Four existing Go tests passed with the race detector on the pinned RC40 revision. They cover grant serialization, hybrid carrier failure, independent coexistence and feedback recovery after an outage. The local resolver fixtures send questions directly to the authority handler. That omits the recursive DNS hop where field answers can differ.

## Pinned sources

- The client selects the carrier from the authenticated grant after verifying the mail path. [Client startup](https://github.com/Septonious/itom/blob/1df4289cddbb4241ef961ed9ab05c8bfd30be52d/src/core/tunnel/api.go#L339-L371)
- The manager replaces the DNS configuration on save and omits the hybrid-data switch. [Server manager](https://github.com/Septonious/itom/blob/1df4289cddbb4241ef961ed9ab05c8bfd30be52d/src/core/manager/dns_transport.go#L10-L52)
- Verification checks both the DNS answer and the authenticated challenge. The resolver health result collapses these failure causes. [Discovery](https://github.com/Septonious/itom/blob/1df4289cddbb4241ef961ed9ab05c8bfd30be52d/src/multidns/core/rev4_client.go#L249-L303) · [Answer parser](https://github.com/Septonious/itom/blob/1df4289cddbb4241ef961ed9ab05c8bfd30be52d/src/multidns/core/rev4_dns.go#L116-L145)
- RC40 documents default-off hybrid data and IMAP-first bulk routing. [RC40 field guide](https://github.com/Septonious/itom/blob/1df4289cddbb4241ef961ed9ab05c8bfd30be52d/docs/RC40.md)
