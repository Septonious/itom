# RC37 development checkpoint — field latency diagnosis — 2026-12-10

Source: paired client diagnostics and server traces from a field device on wifi and
cellular (build `1.7.0-rc36-testing`, engine `itom-1-7-0-rc36`), compared against a
vless reference on the same cellular link. All analysis used the delivered traces and
local fixtures; no provider accounts were modified.

## Observed

| scenario | down/up Mbps | idle RTT | loaded ping |
|---|---|---|---|
| vless (cellular reference) | 66 / 40 | 54 ms | — |
| ITOM cellular | 28 / 31 | 252 ms | 346 / 333 ms |
| ITOM wifi | 142 / 339 | 157 ms | — |

## Where the main-path latency goes (provider-APPEND bound)

Per-account mail timing (diagnostics `Mail.lines`, medians):

- raw IMAP round-trip (`imap_latency_ms`): 6 ms wifi / 30 ms cell
- control reader poll delay: 1 ms (continuous)
- **APPEND completion (`append_completion_ms`): 73 ms wifi / 107 ms cell**
- interactive APPEND (`interactive_append_last_us`): 64.6 ms wifi / 95 ms cell
- average control message size: 375 B wifi / 297 B cell
- ingress same-account echo p50: 194 ms wifi / 287 ms cell

The **server side shows the same** ~61–67 ms APPEND against a 3 ms NOOP. Control
messages are tiny (≈300–375 B), so the APPEND cost is the mail provider's durable-store
latency, not payload or network. One interactive echo ≈ 2 × APPEND + 2 × read ≈ a
**~140 ms floor on wifi / ~200 ms on cell**, provider-bound and not reducible on mail.
The historical "100–120 ms wifi" was this same floor on faster-APPEND providers. Going
below it requires a DNS data path (DNS probe RTT ≈ 33 ms); that remains deferred.

The rc35 experiment set is **not** the cause: fixture A/B (tags on vs off) shows no RTT
penalty (exit ~56 ms on, ~64 ms off).

## DNS is feedback-only in hybrid mode (context)

In mail+DNS mode the carrier is `imap_with_dns_feedback`: `mode=feedback`,
`data_scheduled_bytes=0`, `interactive_lanes_open=0`. DNS carries only
receipt/window/ping feedback copies (`mail_avoided` 1279 cell / 2609 wifi), never
application data. The mail feedback copy is already suppressed when a DNS lease is taken
and only falls back on deadline (`mail_fallback` 193 / 398). Moving real DATA onto DNS is
the route below the mail floor and is intentionally deferred.

## RC37 change: `itom_rc37_fastlane` (opt-in)

Loaded latency balloons (idle 54 → loaded 189/177; idle 252 → 346/333). One contributor
is `stream.go` interactive-vs-bulk classification: a small write only took the independent
interactive lane when ≥250 ms had elapsed since the last bulk write *on the same stream*.
On a multiplexed connection (e.g. HTTP/2 big resource + a small API call on one stream),
genuine interactive requests that follow bulk traffic are demoted to the bulk lane.

`itom_rc37_fastlane` additionally admits a small write to the interactive lane when it
follows a quiet gap (> `streamBurstQuiet`, 32 ms) on the stream, even inside the 250 ms
window. Bulk framing trailers never clear that gap (they share one sub-32 ms burst), so
the change promotes only real isolated requests and never reclassifies bulk framing. The
classification is extracted into the pure, unit-tested `streamWritePriority`.

- Default (flag off): byte-for-byte rc36 behavior.
- Tests: `TestStreamWritePriorityFastlaneGating` (ablation), plus the existing
  interactive/bulk suite passes in both builds under `-race`.
- CI: `.github/workflows/itom-rc37-local-fixtures.yml` adds `itom_rc37_fastlane` to the
  tagged race matrix across all five modules.

Field A/B (flag on vs off, on-device, wifi + cellular) is required to quantify the loaded-
latency benefit; the fixture cannot reproduce provider APPEND cost. This change does not
affect the idle floor (provider-bound) or bulk download throughput.

## Not changed (and why)

- Idle main-path RTT: provider-APPEND bound; no safe code lever on mail.
- Bulk download vs vless: mail data-plane throughput; the DNS envelope (~3/6 Mbps) cannot
  carry bulk. Separate effort.
- DATA over DNS (the sub-floor path): deferred by request until the mail path is settled.
- Startup repeatability: unchanged; its safe levers remain field-qualification work.
