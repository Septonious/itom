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

## ARM64 field pair

The paired package uses [9eb1455a](https://github.com/Septonious/itom/commit/9eb1455abe9ec4ca41e5dc9c9455b9b113b787ce). The [field build](https://github.com/Septonious/itom/actions/runs/49101996270) and [shared checks](https://github.com/Septonious/itom/actions/runs/49101996271) passed. Use the [field guide](field-guide.md) for the single-account trial. The trial does not carry other applications' traffic.

| Source | Git object |
|---|---|
| Package and peer | `9eb1455abe9ec4ca41e5dc9c9455b9b113b787ce` |
| Integrated app | `5c5b5ed0579ab49bf500b9202dbe56a1d69d845a` |
| Engine | `8d6585028d573b7f898789ba38ba1d205658287a` |
| Mail fork | `298b5a705cedb62ac6c6636608d72dcaaee6c286` |
| Field test overlays and checker | `25bbb3bcabbd01f38236292916732959f26a7abf` |

### Held build and cancellation correction

The [4ec1d511 run](results/4ec1d5110450.md) passed 400 ordinary tests but failed the cancellation subtest in the race suite. The older two-ABI emulator job also stopped before launching Android because the runner could not locate its virtual device. Do not use that package.

The caller could cancel an IDLE wait while the bounded operation was still propagating cancellation. A successful DONE then allowed an empty read to escape as `ErrNoMessage`. The real caller check failed once in 100 repetitions. A deterministic test isolated the gap before connection teardown and failed all three repetitions on the old implementation. [5795a8b4](https://github.com/Septonious/itom/commit/5795a8b4ae2042b1d66a6704df90af911dbfa62d) still joins the IDLE worker and now checks the caller context after joining. Both the deterministic and ordinary cancel cases passed 300 repetitions each under the race detector. No deadlines were extended.

### Build verification

The build uses Go 1.27.1, the pinned Android NDK, a checked host JNI invocation, all three debug unit test variants, field release lint, shrinking and APK signature verification. The field APK has package ID `org.itom.client.field`, minimum API 29, version code 20010 and APK Signature Scheme v2 with a test certificate. Only `arm64-v8a` appears in the APK. Both native libraries are under that directory. The extracted engine has 16 KiB ELF load alignment, the full source ID and exported revision, begin, cancel and execute bridge methods. The Linux peer is `amd64` with GOAMD64 v1. A separate local build from the clean detached revision matched it byte for byte.

| Download | SHA-256 |
|---|---|
| GitHub artifact 16671387379 | `0a63cd566bdecba1e6d03bba6f26318f1e6ac4e302c6189589a5d433e030840f` |
| itom-2.0.0-field1-arm64-v8a.apk | `eb5486426f522e8c462ad74d9869d46659a8e8c9a9771c50f95eb320f9890d73` |
| itom-field-linux-amd64 | `1c1c27a3fdf1edbc6fc458773f87d01f6f7f3cb3d562c705bfe2f78dd1312064` |
| Test signing certificate | `d1cd808d0aa3293f12b430334b0f0988a11ea56a08936bd96985181d4e77ca0e` |

The downloaded ZIP matched GitHub's digest. All eight checksums verified on extraction. The packaged checker accepted two opposite-role reports from the same local TLS session with the embedded source ID. It rejected a repeated phone report in the peer slot. The checker validates consistency only.

### Exact-source replay

Run `python3 -B docs/stage2/field-tests/field_delivery.py` from the package revision. All nine owner exit and restart cases passed. The table shows serial RTT in milliseconds. Each row has 20 attempts, 20 verified replies and zero lost. The first two rows are from the separate unshaped local TLS test with the release revision injected. The remaining rows used a rate-limited local fixture during background qualification. Scheduling and disk timing vary. A silent reader gets no notification.

| Mbps | Wake | Role | Over 200 ms | Min | Median | p95 | p99 | Max |
|---|---|---|---:|---:|---:|---:|---:|---:|
| Unshaped | Normal | Phone | 0 | 0.438 | 1.576 | 21.980 | 122.467 | 122.467 |
| Unshaped | Normal | Linux | 0 | 0.479 | 1.475 | 11.724 | 15.104 | 15.104 |
| 2 | Normal | Phone | 5 | 16.698 | 92.666 | 479.390 | 575.009 | 575.009 |
| 2 | Normal | Linux | 10 | 21.661 | 152.515 | 305.002 | 370.351 | 370.351 |
| 2 | Silent | Phone | 9 | 75.640 | 153.277 | 510.852 | 511.169 | 511.169 |
| 2 | Silent | Linux | 10 | 81.548 | 172.588 | 376.137 | 390.471 | 390.471 |
| 5 | Normal | Phone | 5 | 13.224 | 72.017 | 251.758 | 254.030 | 254.030 |
| 5 | Normal | Linux | 0 | 15.311 | 104.296 | 182.591 | 185.818 | 185.818 |
| 5 | Silent | Phone | 5 | 69.615 | 88.282 | 238.829 | 252.652 | 252.652 |
| 5 | Silent | Linux | 3 | 81.486 | 124.509 | 205.714 | 230.949 | 230.949 |

There were 47 late observations among 160 overlapping endpoint measurements on the two constrained links. This is one more than in the earlier recorded pass. No comparative latency gain is claimed. No physical phone, live mailbox, multi-account application or external network was exercised by these fixtures.

### Qualification across the fix

Both clean revisions ran `python3 -B scripts/stage2/qualify.py --with-demand`. The [older report](results/4ec1d5110450.md) failed the shared race check. The [package report](results/9eb1455abe9e.md) passed 19 shared checks including 401 ordinary tests and 8 fuzz seed suites. The combined command returned 1 both times because the independent matrix remained red. The home, cellular and sensitivity series match exactly. All four independent CSVs are byte-identical between revisions. The independent totals are 19,305,376 writes, zero lost and 602,391 over 200 ms. The miss count is 147 of 420 duplex cases. The fix addresses cancellation only.

For the additional exact-source checks run the following from the engine directory.

```bash
go test -race -count=300 -run '^TestInventoryCancelBeforeOwnerTeardown$|^TestWaitNextWakeAndRepair$/^cancel$' ./carrier/imap
go test -race -count=8 -run 'TestWaitNextWakeAndRepair|TestReadNext|TestFieldPair|TestInventoryCancel|TestStopBeforeDispatch' ./carrier/imap ./field ./internal/fieldhost
go test -count=1 -ldflags="-X itom.local/engine/field.Revision=$(git rev-parse HEAD)" -run '^TestFieldPair$/^complete$' -v ./field
python3 -B ../docs/stage2/field-tests/test_verify_pair.py
```

### Android launch checks

The [Android 11 check](https://github.com/Septonious/itom/actions/runs/49102511410) verified the package, installed it and found the UI9 Home action. Opening Diagnostics failed with SIGILL on a worker thread. The recorded stack includes the x86-64 emulator's `libndk_translation.so` instruction decoder. The packaged library reports `GOOS=android`, `GOARCH=arm64` and `GOARM64=v8.0`. These facts cannot establish whether a physical device will reproduce the failure. An independent test harness issue also expected Home after one Back press. Diagnostics belongs to Settings in UI9 and the updated check follows both steps.

The [Android 15 check](https://github.com/Septonious/itom/actions/runs/49102794648) downloaded the same artifact from run 49101996270. It verified all eight checksums, installed only the ARM64 APK on a translation-capable image, launched Home, opened Diagnostics through the planet, read **Engine 9eb1455abe9e** from the native bridge and returned through Settings to Home. Wi-Fi and mobile data were disabled in the emulator before installation. No account data was entered. The harness changes at `c3808ec60db9face1797101a5ff6dc9f198be6e9` leave the app and engine trees identical to the package source. This test covers launch and JNI loading. Physical ARMv8 execution and mailbox delivery remain unverified.

An offline walkthrough of the Linux instructions used synthetic input for the Python prompt, confirmed mode 0600 and the two expected keys, and replaced the fixture with an empty JSON object before invoking the packaged executable. The peer rejected that object with exit 2 before creating any trial state. No login was attempted.
