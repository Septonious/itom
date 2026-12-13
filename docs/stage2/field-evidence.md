# Stage II field path and limits

## Source identity

The frozen Android app on [work-2.0-ui-final](https://github.com/Septonious/itom/tree/94b7edb21521b567ee27578bfd2293591e82299a/app) supersedes the older UI8 app on the integration baseline. [Run 49020816671](https://github.com/Septonious/itom/actions/runs/49020816671) built UI9 clean and simulation from `cfc4d1ddd08007629565f2dda2578d376571f43e`. Two source commits then adjusted network captions, statistics and removed the Home traffic heading. [The import](https://github.com/Septonious/itom/commit/ae53924049b1c8ff104d4544431000a47c19ca6f) reproduces the full final app tree `09353e2357d705d27bae8accdb2e118dad6dd1fa` on the dedicated Stage II branch. It preserves the source-only changes.

The field variant is isolated from the clean and simulation implementations. No classifier, DNS carrier, notification service, fake session or legacy VPN is connected. The preview profiles and network preferences have no effect on a trial. The in-memory foreground owner cancels on screen exit or activity stop and rejects a second worker until the first returns. Android credentials are supplied for one trial and never saved to profiles. Managed strings cannot be guaranteed to have been erased. The private phone ledger and replay markers survive process exit. The CLI uses a private file and never accepts a password on the command line.

- [8e4d0e54](https://github.com/Septonious/itom/commit/8e4d0e542735a3f3a7a9ee345b6f5112b22bebda) introduced the bounded pair and Linux peer. [Standalone CI](https://github.com/Septonious/itom/actions/runs/49099608875) passed.
- [89e10f2d](https://github.com/Septonious/itom/commit/89e10f2d5c3f56e5eafabc004ed62fe5f3d1686c) corrected reader timing and separated readiness. The pre-existing nonwaiting reader still performs one inventory. A bounded wait can use IDLE, followed by another generation and UID check after a signal or expiry. The timeout remains a recovery path when notifications are missing. The worker joins IDLE before reuse.
- [e304308a](https://github.com/Septonious/itom/commit/e304308a591e54c9488ed5d706a9ff84792f98f1) connected the third flavor, native bridge, lifecycle tests and paired build. [The first build](https://github.com/Septonious/itom/actions/runs/49100338635) passed the host JNI test but Gradle rejected a directory Provider in the Android source set. [dc7bed79](https://github.com/Septonious/itom/commit/dc7bed7917fc2f17d89fca2eafa4a5f6450f4340) resolves that directory before registration without relaxing the build checks.
- [ca36886d](https://github.com/Septonious/itom/commit/ca36886df9b213dc039bec4db39b58fbfbc23a6f) adds the two studies below, with overlay tree `7796315b98a40e611c13dfd6febb3dfe5eef6640`. Engine `7351cc686d95a1313243d901b35d4220b2990b13` and mail fork `298b5a705cedb62ac6c6636608d72dcaaee6c286` match the clean full qualification at e304308a.

## One trial

Both endpoints use the pinned IMAP adapter with verified TLS, two owned connections each, one fixed account and one outstanding data item. The Linux invitation and a ready exchange precede 20 measured turns each. Each response authenticates a fixed corpus and preceding receipt under a fresh 128-bit pairing key. HMAC-SHA256 binds the build, account, endpoint, both dedicated folder generations, sequence and preceding UID. No arbitrary traffic enters the corpus. Exact message bytes must match. The adapter checks UIDVALIDITY, UID and literal size separately. A modified body or receipt stops the trial. A provider that rewrites the literal may therefore stop a trial. This intentionally conservative measurement protocol makes no production wire-format decision.

Each owner exercises the one-grant Conductor flight, send credit, ordered receive buffer, disk-backed reservation, tagged APPEND, receipt and passive timing APIs. A peer returns a response only after verifying and consuming the data. A tag alone does not grant application credit. The reported timer begins before admission and stops after local response verification. The local receipt update follows it. Clock domains remain separate. Exact replies, unresolved charges and elapsed times remain visible on failure. The protocol is serial. A successful sender cannot prove that the other endpoint observed the final control. The Linux and phone reports must agree.

A per-sender field ledger has 4 MiB total charge, 64 KiB control reserve, one slot and 128 records. A trial requires 22 free records. The worst-case total at that record limit with this fixed mix stays inside the field budget. No release, automatic folder mutation beyond APPEND, restart re-send, replay after a used code or recovery by empty replacement is allowed. Earlier retained charges survive a manual mailbox clear. Separate field ledgers do not provide a global profile allocator.

## Reader experiment

One local TLS run before and after the change, with no added network delay. Each row has 20 attempts, 20 replies and zero lost. Times are milliseconds with nearest-rank percentiles. These development runs used the source immediately before each engine checkpoint. The final change also bounded the ready response wait. The original 500 ms operator poll entered the first phone RTT. The revised path includes it in setup and readiness. Neither result predicts provider performance.

| Version and originating endpoint | Late | Min | Median | p95 | p99 | Max |
|---|---:|---:|---:|---:|---:|---:|
| Initial phone | 1 | 40.716 | 41.553 | 43.473 | 526.353 | 526.353 |
| Initial Linux | 0 | 40.611 | 41.309 | 41.835 | 42.128 | 42.128 |
| Revised phone | 0 | 0.469 | 0.905 | 3.681 | 6.123 | 6.123 |
| Revised Linux | 0 | 0.449 | 1.515 | 3.585 | 5.331 | 5.331 |

## Independent process interruption

The closed-loop field test uses the same credentials only inside an ephemeral local fixture. No external login takes place. Run `python3 -B docs/stage2/field-tests/field_delivery.py` on ca36886d using Go 1.27.1 with the pinned modules. It adds two test files with a Go overlay without modifying production sources. The first test runs with the race detector three times. A separate process owns the phone workload. The fixture stalls an actual APPEND at the selected boundary and the parent terminates the child without cleanup. The replacement observer knows the original account, directory and limits. It receives no crash label or prior in-memory state.

| Cut | Reservations | Visible up messages | Confirmed with receipt | Ambiguous |
|---|---:|---:|---:|---:|
| Before first data publication | 2 | 1 | 1 | 1 |
| First data visible, no tag | 2 | 2 | 1 | 1 |
| Prior receipt durable, next publication withheld | 3 | 2 | 2 | 1 |

All nine checks passed. The first record is the ready control. The third cut proves the receipt survived through the next reservation. A visible body did not turn an unresolved reservation into a successful write. Every reopened ledger refused collection. This tests the field decision owner's ledger, not simultaneous loss of the multi-account profile scheduler. It does not resume a live stream.

## Phone link serialization and missed hints

The second study on ca36886d uses a loopback TLS server. It charges actual TLS bytes once per direction on the two phone sockets, with one shared clock for each direction. The peer connects first. The model serializes reads and writes with wall-clock timers, without a radio propagation floor, loss model, provider delays or device storage. In the silent case the fixture suppresses all IDLE hints. Each row records a single run, 20 attempts, 20 replies, no loss, late strictly above 200 ms, times in ms. Both endpoints consumed 335,000 bytes per run. Tests assert accounting and completion. They preserve late samples without promoting a latency pass.

| Mbps | Hints | Origin | Late | Min | Median | p95 | p99 | Max |
|---:|---|---|---:|---:|---:|---:|---:|---:|
| 2 | Normal | Phone | 6 | 15.354 | 35.563 | 488.277 | 498.279 | 498.279 |
| 2 | Normal | Linux | 10 | 19.839 | 99.243 | 321.235 | 347.975 | 347.975 |
| 2 | Silent | Phone | 10 | 73.328 | 98.071 | 491.457 | 526.618 | 526.618 |
| 2 | Silent | Linux | 10 | 81.778 | 178.467 | 338.548 | 367.889 | 367.889 |
| 5 | Normal | Phone | 4 | 11.568 | 72.966 | 237.210 | 248.723 | 248.723 |
| 5 | Normal | Linux | 0 | 13.081 | 101.243 | 180.815 | 184.189 | 184.189 |
| 5 | Silent | Phone | 5 | 70.556 | 128.665 | 249.364 | 260.868 | 260.868 |
| 5 | Silent | Linux | 1 | 41.179 | 127.153 | 175.591 | 208.053 | 208.053 |

The 160 overlapping endpoint observations include 46 late samples. With a 49,152-byte phone challenge and equal reply, payload serialization alone costs at least `2 × 49,152 × 8 / 2,000,000 = 393.216 ms` at 2 Mbps and 157.2864 ms at 5 Mbps. The 200 ms perfect-network criterion cannot describe the first link. The serial phone test is deliberately sensitive to the two directions. A down-first sample can have a different reply size. Compare raw rows and avoid deriving bulk throughput from this experiment. Two earlier exploratory runs also completed 160/160 with 48 and 46 late, respectively.

## Remaining gates

The field instrument can check real account timing, reachability, cancellation and repeated performance. It cannot certify application forwarding, concurrent eight-account scheduling, durable restart of the whole allocator, production credentials, handover, TCP, speed, battery or device stability. The independent home cases and cellular comparisons remain mandatory. No production promotion or Stage III work follows from a successful build.

## Offline and package verification

[Shared qualification](results/e304308a591e.md) passed 19 checks at e304308a. The independent suite failed 147 of 420 cases. No timing threshold or load was changed. The [first successful pair](https://github.com/Septonious/itom/actions/runs/49100658184) and [shared CI](https://github.com/Septonious/itom/actions/runs/49100658198) used dc7bed79. The change between these two source revisions affects only the Gradle field directory.

Artifact 16670667384 matched GitHub's SHA-256 `1ef86a8f931d63e0d1e3114030ba987373bd33dc4c5a7e508f2a26bce25c850e`. Its binary, APK and source checksums verified. The Linux executable reported the expected source revision. The APK carried the ARM64 and x86-64 engine libraries with 16 KiB ELF alignment. Inspection also found two 32-bit graphics libraries with no matching engine. This package was held for correction.
