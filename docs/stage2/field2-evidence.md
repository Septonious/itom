# Field 2 integration record

[Setup and field checks](field2.md) · [Tested revision](https://github.com/Septonious/itom/commit/07e3c38c5df6cd0d9e57faa1ebb2383750918c61) · [Integrated build](https://github.com/Septonious/itom/actions/runs/49107464321) · [Shared CI qualification](https://github.com/Septonious/itom/actions/runs/49107464346)

## Scope

The original Field 1 binary is a one-account measurement peer. Field 2 uses the live Android VPN and systemd service for the requested application test. The app combines the accepted UI9 home and navigation with the functional screens under `src/android`. The entry points use `src/native`, `src/core` and the authenticated `src/mailstream` session. The server calls Stage II `conductor.PlanAccounts` for authenticated account assignments. Verified adaptive echo results feed a Stage II `estimate.Timing` window. The independent stream scheduler, recovery studies and classifier experiments do not replace the field data path in this build. No DNS carrier or messenger is enabled.

The result can measure application behavior, including the actual exit and resolver paths. It cannot certify the standalone transport architecture, estimate its field throughput or close the independent demand gate. Keep the two data sets separate.

| Component | Git identity |
| --- | --- |
| Tested source | `07e3c38c5df6cd0d9e57faa1ebb2383750918c61` |
| UI9 source before extraction | `94b7edb21521b567ee27578bfd2293591e82299a` |
| App tree after shared UI extraction | `23c4ff194dcfc58e8f340b6fbbc201e443089312` |
| Android field app tree | `9d6bc045c2d97ec23138c0cfbc249f65c6d80ae1` |
| Native bridge tree | `78aefd17f41954630da05bbd4c50dee9eacd5b09` |
| Core tree | `a207ef71f8749f15bc1f5226e7c2be37a1ad5df8` |
| Mailstream tree | `a081ce2c8260276d86e1b66192a118f34ce25fcd` |
| Standalone engine tree | `8d6585028d573b7f898789ba38ba1d205658287a` |
| Routing data source | `9dc6b8a88bbff87e48e68080dd48b35bb0d58195`, SHA-checked RC20 reference APK |

## Changes and failures

* `d7c2047c` attached account planning and 30-second echo statistics without raising provider limits. The planner supports up to 20 accounts. The integrated configuration still caps registrations at two. Admission can be lower under provider and socket budgets.
* `beb09f07` connected the UI9 field app. [The initial build](https://github.com/Septonious/itom/actions/runs/49105129440) exposed obsolete Gradle source registration and preview calls. `09e175a0` corrected those and joined the Android always-on lifecycle and passive network evidence. [The next build](https://github.com/Septonious/itom/actions/runs/49105436846) exposed stale DNS bindings and an ambiguous UI type.
* `4469e636` restored direct DNS defaults, protected resolver sockets and bounded IPv4 datagrams. The initial paired test passed alone but failed when an earlier test initialized Go's process-wide root store with a different temporary certificate. `6b049a3e` gave repeated fixture instances a shared temporary trust root. The test still verifies TLS. That revision also kept admin exports alive across tab changes and tied permission to the current session.
* Android 15 ARM translation failed twice at the same native instruction in [4469e636](https://github.com/Septonious/itom/actions/runs/49106160839) and [6b049a3e](https://github.com/Septonious/itom/actions/runs/49106747244). The native library tried to read `ID_AA64ISAR0_EL1` when OS capability discovery failed. `421b6fb4` builds a temporary copy of pinned `x/sys` v0.48.0, checks the file hash and uses minimum ARMv8 features only on failed capability reads. The module cache and repository dependency pins remain unchanged. The failing instruction sequence was present once in the old JNI and absent from the rebuilt library. [The same emulator navigation test passed](https://github.com/Septonious/itom/actions/runs/49107226501/job/151060386980) after this change.
* `07e3c38c` closed a separate path for authenticated SOCKS CONNECT to port 53. Those requests now share the TUN DNS handler and 64-worker reserve. Both Settings and Diagnostics show the live mode, per-resolver wins, rejected replies and lookup failures. The DNS screen explains the direct 250 ms budget, negative responses and opt-in session fallback.

## Local verification

Go 1.27.1, Linux amd64, `GOWORK=off`, warm dependency cache, `GOPROXY=off`. The fixture uses generated test accounts, a local TLS IMAP provider, a native child process, gVisor TUN, two mapped resolver destinations, loopback HTTPS and a separate pinned TLS exit. No real mail or resolver service was used.

| Check | Result |
| --- | --- |
| Core and native `go test -mod=readonly -p=2 ./... -count=1` | Both passed on the tested source |
| `go vet -mod=readonly ./...` in core and native | Both passed |
| Paired exit and process replacement with `-race -shuffle=on -count=2` | Both passed twice, including the native child |
| Manager, relay, datagram, adminserver, servercfg and accountpolicy with `-race -shuffle=on -count=2` | All passed twice |
| Native DNS and resolver selection with `-race -count=2` | Passed. Full native run also includes direct timeout, cancellation, truncation and fallback rules |
| `src/mailstream` full Go suite | Passed at `4469e636`. Its tree is identical in the tested revision |
| `src/qualification` Go tests and `python3 -m unittest test_home_gate` | Both Go packages and eight Python tests passed on the unchanged harness |

The paired fixture rejects missing and invalid SOCKS credentials. It verifies authenticated DNS requests addressed to a third server, counts the direct win and checks that no transport OPEN occurred. TUN DNS returns a synthetic IPv4 address. The test then transfers datagrams of 1, 64, 512, 1400 and 17 bytes over the paired exit and checks HTTPS upload and download through TUN and SOCKS. Direct DNS tests cover wrong IDs, names, owners, transient errors, bad formats, empty or negative answers and truncated replies. They cannot establish trust in a live resolver.

## Package checks

The [Actions archive](https://github.com/Septonious/itom/actions/runs/49107464321/artifacts/16672894131) matched its API digest. All five manifest entries verified. The setup guide and integration notes in the separate download are supplemental files. Their addition changes the ZIP digest. The APK and binary remain unchanged.

| Artifact | SHA-256 |
| --- | --- |
| Original Actions ZIP | `ac97f904a742614f6b1e4e3f2737ef648423531f8d3eb84b8a95868af3e2e974` |
| Android APK | `a6b3d62c44b6b9c8eb6598e625ba6d64079c8600fd63cb144088507133a910bb` |
| Linux executable | `c14410559d0161fc83c80ab88bd329f65b23a43cd1b8f649c72166a2546ee306` |

CI passed Android domain and unit tests, lint, packaging, APK signature verification and routing asset comparison. The Android package uses a test key, API 29 minimum, package ID `org.itom.client.field2`, version code 20020 and only the arm64-v8a ABI. The downloaded JNI contains the Field 2 engine identifier and lacks the old faulting instruction sequence.

The independent Linux build using Go 1.27.1, CGO disabled and the [workflow flags](https://github.com/Septonious/itom/blob/07e3c38c5df6cd0d9e57faa1ebb2383750918c61/.github/workflows/itom-2-integrated.yml) matched the downloaded executable byte for byte. Both CLI menus, initial empty route status and an isolated exit configuration export passed locally against the packaged binary. The generated private file was owner-only and the exported V2 JSON excluded the private seed and listen address. These checks used temporary state and started no host services.

The [Android 15 launch test](https://github.com/Septonious/itom/actions/runs/49107464321/job/151061006590) ran this packaged ARM64 APK on x86-64 with ARM translation and connectivity disabled. It navigated through the Home planet, empty Profiles, Rules, DNS, VPN networks, SOCKS5 and Diagnostics and returned Home. It checked the native version, both resolver addresses and the direct-only text while IMAP fallback was off. The Go tests exercised traffic separately. This was an offline navigation run.

## Standalone results

[Shared report](results/07e3c38c5df6.md) · [Manifest](results/07e3c38c5df6.json)

All 19 shared checks passed, covering 401 tests and eight fuzz seed suites. These are reproducible model results from the unchanged standalone engine. They do not measure an Android device, the configured public DNS resolvers or a deployed mail server.

| Simulated RTT cohort | Replies | Lost | Min ms | Median ms | p95 ms | Max ms |
| --- | ---: | ---: | ---: | ---: | ---: | ---: |
| Home ready to receipt, 60 s, 1 ms clock | 123279 | 0 | 118 | 151 | 175 | 186 |
| Home ready to receipt, 60 s, 500 µs clock | 123991 | 0 | 117 | 149.5 | 174 | 185 |
| Cellular original, upload observer | 70278 | 1402 | 146 | 267 | 563 | 921 |
| Cellular original, download observer | 70332 | 1348 | 144 | 268 | 568 | 954 |

Cellular ready-to-receipt windows include queueing and can be much longer. The full report preserves those rows, the high percentiles, timeouts, losses and the load schedule. Independent demand is outside the shared Actions workflow.

### Independent demand replay

The separate [local manifest](results/07e3c38c5df6-demand.json) covers the exact committed engine and studies extracted with `git archive`. I used all four commands in `scripts/stage2/demand.py` and its standard parser. The shared CI manifest remains unchanged. Each row below counts a duplex case once if either direction missed a deadline or throughput requirement. The CSV files contain timings in milliseconds by direction, including minimum, median, p95, p99 and maximum. Rates are the lowest complete ten-second windows after ramp-up.

| Schedule | Missed cases | Writes | Lost | Late | Minimum up Mbps | Minimum down Mbps |
| --- | ---: | ---: | ---: | ---: | ---: | ---: |
| [fixed](results/07e3c38c5df6-fixed.csv) | 6/84 | 3,717,696 | 0 | 40,369 | 154.980 | 154.980 |
| [additional](results/07e3c38c5df6-additional.csv) | 0/24 | 1,100,640 | 0 | 0 | 182.033 | 182.033 |
| [alternating](results/07e3c38c5df6-alternating.csv) | 4/24 | 1,152,000 | 0 | 6,150 | 208.457 | 208.457 |
| [owners](results/07e3c38c5df6-owners.csv) | 137/288 | 13,335,040 | 0 | 555,872 | 153.249 | 153.249 |

**147 of 420 cases missed the gate.** All four CSV files matched the archived `9eb1455abe9e` measurement checkpoint byte for byte. The standalone engine tree was unchanged. These results establish a repeatable limitation. They give no evidence of a latency gain from integrating the app.

The largest write delay occurred in the aligned `commonChoose107` upload case with a 1 ms clock, 40 ms store, 20 ms period and 20 ms gap. Its slowest ten-second upload window still delivered 207.094 Mbps. Of 24,000 writes, 20,000 missed 200 ms. All eight paths confirmed 3,000 units. The observer saw no comparable spike.

| Measurement in this case | Minimum ms | Median ms | p95 ms | Maximum ms |
| --- | ---: | ---: | ---: | ---: |
| Observer RTT | 118 | 134 | 155 | 155 |
| Service | 119 | 135 | 156 | 156 |
| Waiting | 0 | 207 | 313 | 316 |
| Write to receipt | 119 | 326 | 452 | 472 |

Compare time spent waiting for a writer with verified delivery time under the same application load in the next field review. A control echo alone misses that queue. Distribution percentiles are reported independently and cannot be summed.

## Acceptance boundary

Physical ARM64, Android VPN consent, OEM lockdown behavior, systemd deployment, public egress, live mail, operator restrictions and field RTT and throughput remain unverified. Only the owner can accept field results. No promotion or change to the original gates is implied.
