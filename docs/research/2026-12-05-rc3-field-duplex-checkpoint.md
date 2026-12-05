# RC3 field preparation — duplex holdout and retirement correctness

2026-12-05, source baseline c75b677261e9863697ad243228d7113d00f12ce2 (src bff0bf3fec2a8f631952e8d017eb120c64e47f81). Go 1.27.1 offline bundle verified. Runtime label remains RC2 in this benchmark because version identities were bumped afterward; the field branch preserves measured production behavior. Field source checkpoint 483a77c39d7f31825fdb04540ab7faa1deb2f684, src 949c7f160dbd356acbd25b133c912fa99ab59c62.

## Independent duplex holdout

Fresh 15-account TLS IMAP provider, production grant 8, LITERAL-, late-visibility rc2-home-service-v1, modeled 500/500 Mbps link, 10/15ms fetch delay, real native-TUN, encrypted 20ms exit. Eight streams per direction, simultaneously offered 60s; complete measured phase 61.541s.

- Receiver verified DL 1,586,233,344 bytes / 206.202 Mbps, UL 1,480,523,776 bytes / 192.460 Mbps. Eight verified streams each way. Maximum receiver gaps DL/UL 132.114/109.068 ms.
- Aligned 10s windows at 0.5s increments after 5s through offered phase: minimum DL 207.408 Mbps, UL 192.859 Mbps. This is sampled-window evidence, not proof for every unaligned interval.
- Startup 1274ms; app idle median/P95/max 164.208/176.836/217.009ms; duplex 204.242/291.938/414.571ms. Pinned idle 145.949/257.326/404.846ms; duplex 202.070/359.886/453.325ms. 663 valid probes, zero failed/invalid.
- All six legacy worker built-in targets passed; these use 100 Mbps not the stricter 150 Mbps rolling and absolute 200ms release criteria. The full-phase 150 Mbps interim floor passed, absolute RTT did not. No claim of field readiness or complete release qualification.
- Client DATA reserve/confirm 1.727/1.872ms, server 1.646/1.719ms. Eight workers throughout active windows. 375 matched pinned stage traces, 5 incomplete. Duplex median ping/pong literal-to-first UID 82.32/90.89ms; P95 133.43/166.32ms. Client/server admission median 0.41/0.28ms, P95 74.59/69.59ms. Idle admission P95 <0.35ms on both sides. Visibility timestamps are observations, not provider commit timestamps.

Archive /ITOM/development/2026-12-05-RC3/ITOM-RC3-duplex-evidence.zip (sha256 4037f3d10763f4960e05769f4fd147b908d8dc4080ab0503a54a6440a863f80d) includes raw traces, result JSON, binary hashes, commands and stage summaries. Earlier sequential repeats 202.63/195.73 and 202.27/195.36 Mbps remain separate evidence.

## Correctness and build gating

6eafbdab2d6cfbfe7e5c3eb3bcba45bbeb559ad5 bumps matching RC3 revision/versionCode 10711 and corrects carrier fixture teardown to exercise production CompactConnection.Close. The earlier canceled-role MAILSTREAM_CLOSED is not silently discarded: forced closed DATA writer test proves a charged APPEND is audited via fresh connection, exact folder removed, and fenced lease released. Both new forced recovery and original rotation tests passed five race repetitions. Production cleanup path unchanged; direct retirement/conflict tests retained.

be74bfb54c4638e3b8c214860796c5b5873c7278 prepares dedicated branch-only Actions build, gated by existing exact-source local qualification receipt. No full Go suites in Actions. Android routing data provenance, SDK/NDK and Go versions preserved. No trigger receipt yet.

Initial full enabled suite failed TestRC3ApplicationPipelineAdmission because isolated test never entered quiet epoch. It was stopped after known failure; no partial pass receipt. 483a77c39d7f31825fdb04540ab7faa1deb2f684 adjusts five test fixtures to enter real quiet policy, preserving isolated historical CONTROL hedge behavior and cellular/bulk/pinned exclusion checks. All nine affected tests passed three race repetitions. Full corrected local qualification remains required before packaging, and strict latency gate remains separate.
