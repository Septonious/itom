# ITOM 2.0 RC1 · Stage II audit

## RC1 decision

**Built for owner testing. Performance acceptance failed.** The [shared CI checks](results/80f2ce2279ac.md) passed 19/19 with 402 tests, 8 fuzz seed suites, seven timed fuzz campaigns and the 42 home sensitivity cases. The [integrated job](https://github.com/Septonious/itom/actions/runs/49112939182) built and verified the signed APK and matching server. Android 15 with ARM translation passed the UI9 navigation, direct DNS default and native engine checks. It did not use a mailbox. The [independent replay](results/80f2ce2279ac-demand.json) missed 147/420 duplex cases. Across both directions there were 19,305,376 offered writes, 602,391 late writes and no lost writes. Treat each schedule as a stress case. These pooled counts cannot estimate the probability of a delay on a phone.

The app is still running the existing mailbox session with Stage II planning and timing. The standalone home result near 242 Mbps is unsuitable for predicting app speed. The most useful next comparison is the same workload through a real device with measured per-account service, writer wait, app round trips, grant changes and resolver counters on one timeline. Never infer a physical RTT guarantee from a controller target.

[Installation and field procedure](rc1.md) · [Code and build hashes](#final-rc1-source-and-artifacts) · [Standalone results](results/80f2ce2279ac.json) · [Raw application RTT observations](results/80f2ce2279ac-screen.json)

## Integrated home network simulation

Each trial used a local TLS provider, native userspace TCP/IP, an HTTPS origin, a 500 Mbps full-duplex client and 1 Gbps peer. Both ran with 15 mailboxes and a ceiling of eight. The workload included two cycles of light bursts and zero workload traffic, with 1, 4, 8 and 4 application streams respectively at 100 kbps, 500 kbps, 2 Mbps and 5 Mbps. The short download and upload phases had eight streams each, with 15 seconds of offered load. These are separate directions. The original LITERAL− short gate stops on failure. No extrapolation to the longer matrix, a physical smartphone, cellular service or exit-server WAN performance is warranted. The two-vCPU host can contribute scheduling delay. A 768 MiB Go soft memory limit and a separate process-group memory stop bounded the runs. Earlier temporary output was lost on a workspace restart. The two complete trials below were recorded after that restart.

All latency values are milliseconds. Application median uses the sample median and p95 uses nearest rank. The rate is receiver-verified useful payload across the complete phase including ramp and drain. Each row describes a different set of replies. A skipped probe supplies no RTT.

| Source and app phase | Replies | Min | Median | p95 | Max | Over 200 | Mbps |
|---|---:|---:|---:|---:|---:|---:|---:|
| 207b62a5 idle | 24 | 50.609 | 83.974 | 113.1 | 148.739 | 0 | — |
| 207b62a5 download | 71 | 52.825 | 128.916 | 250.279 | 412.214 | 11 | 117.549 |
| 207b62a5 upload | 67 | 55.424 | 114.152 | 251.736 | 306.772 | 8 | 96.363 |
| 207b62a5 post-load | 24 | 57.467 | 93.948 | 133.369 | 202.002 | 1 | — |
| 80f2ce22 idle | 24 | 50.555 | 87.084 | 183.979 | 234.317 | 1 | — |
| 80f2ce22 download | 71 | 63.256 | 128.519 | 251.517 | 330.061 | 12 | 100.822 |
| 80f2ce22 upload | 67 | 68.506 | 134.501 | 275.024 | 429.019 | 13 | 77.295 |
| 80f2ce22 post-load | 24 | 60.733 | 84.218 | 155.187 | 197.428 | 0 | — |

Both runs completed with eight accounts granted and zero provider connection rejections. Neither met the speed or latency thresholds. Each revision has one completed run, so the difference between them cannot be attributed to an individual change. Startup took 3,940 ms on the earlier build and 3,337 ms on RC1. The RC1 client confirmed the new server settings had arrived.

Across the light bursts and intervening idle periods, 3 of 160 application samples exceeded 200 ms on the earlier build. On RC1, 1 of 159 exceeded 200 ms, reaching 226.151 ms after the second 500 kbps burst. For the separate path measurements each run skipped one adaptive probe. The earlier and RC1 runs skipped 134 and 111 pinned probes respectively and each reported zero dropped probes. These skips limit the evidence for individual paths under pressure.

RC1's slow ramp accounts for only part of the gap. The first second delivered 15.20 Mbps down and 61.34 Mbps up. The weakest complete ten-second intervals after ramp delivered 110.62 and 76.65 Mbps respectively. The final five seconds of download had already fallen to 96.47 Mbps. Upload was still rising at 81.26 Mbps in its last five seconds. The logs do not establish which part of the pipeline limited useful throughput.

Release checks and all light-load results are available for [207b62a5](results/80f2ce2279ac-home-gate.json) and [80f2ce22](results/80f2ce2279ac-release-gate.json). The [earlier](results/80f2ce2279ac-home.csv) and [RC1](results/80f2ce2279ac-release.csv) tables include the two light workload cycles in order, followed by separate adaptive and named-account measurements grouped by phase name. Repeated phase names in account tables combine the two cycles. See also the [earlier](results/80f2ce2279ac-home-ramp.json) and [RC1](results/80f2ce2279ac-release-ramp.json) ramp records.

### Delivery and acceptance

The 200 ms ceiling applies to individual samples. It cannot be passed by averaging the fastest path together with slower ones. The quiet and light-load p95 goal is 150 ms. Preserve the 200 Mbps speed target. The conditional 150 Mbps allowance requires a substantial latency improvement as well. A ten-second interval at 150 Mbps requires 187.5 MB of verified payload. At 200 Mbps it requires 250 MB. At a 150 ms receipt interval a fully occupied pipeline requires 2.8125 MB and 3.75 MB respectively, before overhead and retries. With eight equally loaded accounts that is about 352 kB and 469 kB outstanding per account. These lower bounds describe outstanding payload. Buffer sizing requires separate measurements. A 64 KiB write alone serializes in 104.86 ms on a 5 Mbps uplink, 26.21 ms at 20 Mbps and 1.05 ms at 500 Mbps. A physical outage or common mailbox stall can consume the entire remaining budget. The startup metadata request is an asynchronous, once-per-session transfer. There is no continuous resolver-settings polling.


## What runs in the app

UI9 home and navigation enter the Android service in `src/android`. The service uses the Go bridge in `src/native`, the tunnel client and server in `src/core` and the established authenticated transport in `src/mailstream`. Both entry points depend on `engine/conductor` and `engine/estimate`. The server consumes the account planner and the live timing window observes verified samples. The standalone session, retention store, full passive model, virtual links and flight scheduler are separate. Stage III, the experimental classifier, the DNS data carrier and messenger remain outside this build.

| Subsystem | Checks and findings |
|---|---|
| A · Qualification | Re-ran the unchanged Field 2 independent replay before editing and after the scheduler change. The four CSVs matched byte for byte. One duplex case counts once if either direction misses. The full command intentionally returned 1 for the independent verdict. |
| B · IMAP | Pinned fork, TLS loopback, truncated response, window, writer, cancellation, overlapping owners, blocked consumer, maintenance, opposite direction, account and process budgets. Eight extra reader study modes passed with race instrumentation. The fork's ACL test skipped on the fixture server. |
| C · Physical retention | Journal, wallet, disk close/reopen, reservation and uncertain outcomes, corrupted snapshots, process interruption, readmission, and serializer fuzz. A delivery receipt alone never grants physical credit. The audit initiated no maintenance or deletion on real accounts. Local storage timings cannot predict provider durability. |
| D · Session | Epoch fences, overlap, receive storage, ordered and reversed writes, cancellation, terminal frames, reset accounting and process replacement. Persistent TUN does not guarantee survival of an individual TCP connection when replacing the provider session. |
| E · Passive measurements | Rate arithmetic, byte totals, sequence window, memory reuse, late samples, clock and generation tests. Added a bounded, nearest-rank per-account distribution on the same successful 3 s window, up to 16 observations. Failures are counted separately. With 16 or fewer replies p95 and p99 equal the maximum. |
| F · Flight and admission | Added a 50,000-step seeded reference check for lowest-slot reuse, exhaustion, out-of-order settlement and duplicate completion. The sustained home test and transition sweep passed. Fixed-demand and correlated outages still miss. |
| G · Accounts and capacity | The 20-slot limit now fails at both runtime entry points before any mailbox login. The server still permits partial setup before issuing invitations. Tested rotation, grant ceilings, stale ownership, vacancy, changing links and repeated eligibility. The live server retains the established two-registration and provider session limits. |
| H · Endpoints and delivery | The local TLS provider exercised TUN and authenticated SOCKS HTTPS, UDP through paired TLS, resolver remapping, a killed process and replacement. The Android readiness inputs were asserted on the actual native snapshot. Long outages, reconnect churn and real mailbox behavior remain field questions. |
| I · App and server | Checked manager roles, pairing, credentials, protected resolver handoff, direct and tunneled route separation, command decoding, per-user budget, trace bounds and CLI. Synthetic application traffic uses Linux and a TUN surrogate. The Android launch check covers JNI and navigation without credentials. |
| J · Field | No live mailbox, production resolver, handset, carrier, installation on a remote server or acceptance test was performed. Owner testing is separate. |

## Repairs and performance evidence

* **c5499f9058047b1f29da504a195620f04b00644b**. Android was looking for five absent fields in a large diagnostic export. Defaults of zero hid stalled application traffic. The normal client snapshot now carries acknowledged OPEN and DATA, nonduplicate received payload, pending count and monotonic age, plus control backlog. Tests reject progress from abandoned packets, duplicate data, probes and management streams. A new demand after idle cannot inherit all the previous silence. Recovery no longer serializes full diagnostics for this check.
* Android requires a negotiated grant, two usable accounts, eight active sockets and a current physical network outside rebind. Startup waits up to three seconds for link properties and reconciles switches during login. Selection uses a linear scan, skips suspended links, prefers usable links over captive ones and preserves the stop-on-disallowed policy. Neither old RTT nor offline time should force a last-resort restart.
* **963e7535822c288684957142a2a9f9d295b80f8e**. A network change closes the old resolver generation, discards address and reply caches and detaches coalesced requests. The old owner cannot erase the new one. Live callers share a retry inside a five-second operation deadline. A canceled race cannot newly latch mail fallback. Default direct DNS still races the two configured addresses. Explicit session fallback and persistent fake-IP identity retain their lifetimes. New VPN opens fail closed during replacement. The existing per-session TCP stream can still close.
* A counted interactive reservation replaces a scan of all pending packets per priority DATA enqueue. Enqueue, ACK and reset update it under the same lock. The 960-entry microbenchmark measured 6,668 ns for the scan versus about 0.76 ns for the counter read, both with zero allocations. This isolated comparison excludes counter updates, snapshot scans and network I/O.
* In the standalone flight scheduler, a 16-bit occupied mask per direction and path replaces two free-slot scans. Ticks visit outstanding tickets only. Cost is 80 additional bytes of mask storage across 20 paths and two directions before padding. A five-repeat near-full slot benchmark improved from a median 38.24 to 32.36 ns per cycle, a 15.4% reduction, with zero allocations. Timed streams changed from 135.9 to 131.7 ns. Ready-offer results varied in both directions. The 8-path zero-work case rose from 69.51 to 77.29 ns. These shared-host results do not establish end-to-end speedup.
* **b07e036b9308ebb113e9ce5f800ce4117c08da84**. Added direct tests for the five previously untested core packages. R8 crashed twice with index -1 and length 23 during optimization. Moving the initial DNS wait and limiting the optimizer workaround to service classes also failed. D8 failed on the same runSession method at `207b62a5e3a9634cbedf49d38aaaa0a75e93f9c4`. At `86949926712f02e8b0ae13fdb6ed9bbf94f3a121` the VPN lifetime, login locking and sampling were split into smaller functions. R8 and resource shrinking were restored and the optimized build passed. An earlier emulator job failed before install when the phone service was missing. A bounded retry now requires both network-disable commands to succeed. Its rerun passed.

## Measurement boundaries

The shared engine report uses ready-to-verified-receipt durations. Home uses 8 of 15, 500 Mbps at the client and 1 Gbps at the peer, with 15–30 and 20–40 ms RTT schedules and two mailbox store delays. Loads include quiet periods, 100/500 kbps and 2/5 Mbps bursts, changing stream counts, single direction and simultaneous transfers. Counts below are replies. RTT is in milliseconds.

| Shared case | Replies | Lost | Late | Min | Median | p95 | p99 | Max |
|---|---:|---:|---:|---:|---:|---:|---:|---:|
| Home 60 s phases, 1 ms clock, 40 ms store | 123279 | 0 | 0 | 118 | 151 | 175 | 180 | 186 |
| Home 60 s phases, 0.5 ms clock | 123991 | 0 | 0 | 117 | 149.5 | 174 | 179 | 185 |
| Home 45 ms store, 1 ms clock | 116427 | 0 | 0 | 128 | 163 | 186 | 188 | 195 |
| Original cellular up | 588130 | 3947 | 24724 | 171 | 263 | 714 | 1356 | 3565 |
| Original cellular down | 592499 | 3808 | 24697 | 176 | 263 | 703 | 1356 | 3565 |

Late means over 200 ms at home or over 750 ms for the cellular study. The 60 s home 1 ms clock minimum complete ten-second duplex rate was 242.221 Mbps each way after the five-second ramp. The field thresholds remain separate. The owner permits 150 Mbps only for a substantial latency gain.

### Independent schedules and a physical lower bound

| Schedule | Missed cases | Total |
|---|---:|---:|
| Fixed | 6 | 84 |
| Intermediate grid | 0 | 24 |
| Alternating | 4 | 24 |
| Writers | 137 | 288 |
| Total | 147 | 420 |

At second 10 both legs have RTTs of 30 and 40 ms. A full outbound and return trip also pays two stores of at least 40 ms. Ignoring serialization and all software overhead, service alone is at least 150 ms in that second. The first path-zero write is ready 0, 13 or 17 ms after the outage starts. Consequently a simultaneous 73 ms hold costs at least 73 − 17 + 150 = **206 ms** on at least one write. A 107 ms hold gives **240 ms** or more. If that first write only finishes in the following second it has already failed. The bounds explain all 48 + 64 simultaneous-outage cases. The remaining 35 misses include 7 without outage, 8 with one 73 ms outage, 10 with one 107 ms outage, 6 fixed and 4 alternating. None have been excluded.

Eight 65,536-byte writes every 20 ms offer 209.7152 Mbps. With one writer per path and a 20 ms release interval the capacity bound is identical. A missed slot cannot be recovered during ongoing full-rate demand. In the worst recorded direction the observed 24,000 writes had min 119, median 326, p95 452 and max 472 ms, including 20,000 late writes and up to 316 ms wait. The 4 MiB flight ceiling can cover only 160 ms at that offered rate. At a 19 ms period the offered rate rises to 220.753 Mbps and the same ceiling covers 152 ms. More concurrency alone cannot repair the shared hold.

Two scratch changes were rejected. A faster clean-service cadence when the flight was at least half full failed 14 of 42 home transition cases. Reducing the spacing span at three-quarters occupancy preserved transitions but left the 147 misses unchanged. Neither entered RC1.

Separate adaptive allocation runs missed 10/64 base, 36/36 validation and 25/48 holdout cases. The corresponding cellular grant comparison missed 111/320 and 335/640 **directions**. The fixed eight-account control compares to itself. For the eight-account start the one, two and four-account minima missed 128, 116 and 26 of 128 validation directions respectively. A four-account floor also missed 2/64 in the base sample. The 200 consecutive-stream rows are observational. The one-account case remains a historical comparison only. Live profiles and grants now require at least two. Examine the 35 unproven home misses and loss of useful service after contraction before revisiting live policy.


## Profiles and recovery

At `0e65f57ca512966819dcb51d4d5f397c17b8c8df` the integration adds the changes below.

* Both manager exports issue only E2 links. Zlib compresses the varying fields before AES-256-GCM. The encoded link includes a random 12-byte nonce and a full 16-byte tag. A fresh 32-byte key is transferred separately. The version is authenticated. For N compressed bytes the exact link length is 17 + ceil(4 × (N + 28) / 3) characters. The separate key has 43 characters. No credential entropy is discarded. Usernames, nonconsecutive account IDs, individual passwords, pins, ports, resource settings, namespace, legacy carrier configuration, reserved resolver slots and expiry are included. Android reproduces deterministic IDs and then validates the complete invitation. No invitation overhead is added to data packets.
* A synthetic 15-account sample with mostly repeated passwords measured 451 characters for E2 versus 1,095 for Z1 and 10,768 for the original URL. That is about 59% shorter than Z1 excluding the separate key. Expiry and secret entropy change compression. This sample does not predict the length for 15 independently random passwords. Go tests check account ordering and rejection of altered authentication tags. A Go-produced synthetic E2 fixture is compared field by field against the previous version on the JVM, allowing the renewed expiry. Historic JSON, Z1 and E1 inputs remain readable. The tooling-only JSON writer retains its 0600 output.
* Android validates imported and edited profiles before accepting them. Entries stored by an older version can still be opened for repair. Live code requires at least two enabled accounts. On an established server removing the second-to-last mailbox is refused. Empty or partial server setup remains available before service and export. The planner ceiling is 20. Both sides retain the existing grant and provider resource checks. The adaptive controller normally retains four under sustained pressure where its existing policy applies. A minimum-sized profile has no cold spare.
* Storage repair used to abandon the entire proposal when there were too few unused replacements. After three observations, the server can retain the healthy subset, choose unused eligible replacements and share a suitable account to preserve the minimum if the existing participant reservation allows it. Another user's grant is unchanged. If fewer than two are possible the service retains its previous grant and reports degraded health. Negotiation still prepares replacements before retiring old members. A single ranking per repair replaces one sort per failed account and healthy ticks avoid both the occupied map and grant copy. Scans are bounded by 20 accounts. The controller test spans 190 combinations of account count and ceiling × 2 admission positions × 360 ticks. The observations include missing peer reports, handoffs, one ready path and recovery.
* Each new session starts one asynchronous request to the session-local readiness service on logical port 2, after the initial mail path verification. It has an eight-second deadline and a 16 KiB response bound. The server selects the notice from the authenticated identity. Versioned settings are session-scoped, never interpreted as an admin operation, and excluded from application progress. An old peer, cancellation or invalid response cannot reroute direct DNS. The state is refreshed from the running server on the next authenticated session. A stored invitation is a snapshot. The reserved resolver pair defaults to blank. The server's future DNS fields have no active routing behavior or editable carrier controls in Stage II. The concurrent-user test verifies different messages on the same two mailboxes and identical resolver updates without exceeding the 32-socket fixture limit.

## Reproduction and limits

Run the following on a clean checkout with the pinned toolchain and dependencies. A failing independent or live timing gate should stay visible.

```sh
export GOWORK=off
python3 scripts/stage2/qualify.py --with-demand --out /tmp/itom-rc1-full
for dir in src/core src/native src/mailstream src/core/third_party/go-imap src/qualification
do
  (cd "$dir" && go vet -mod=readonly ./... && go test -mod=readonly -p=2 -count=1 ./...)
done
(cd src/core && go test -race -count=2 -shuffle=on ./tunnel -run 'TestNativeVPN(PairedExit|ProcessUsesReplacement)')
GOMAXPROCS=2 GOMEMLIMIT=768MiB python3 src/qualification/run_home.py /tmp/itom-rc1-screen --screen --account-ceiling 8 --expected-revision itom-2-0-rc1
```

I ran the independent replay on Field 2 and `963e7535822c288684957142a2a9f9d295b80f8e`. A workspace restart lost the first local files. I repeated the four commands and manifest checks in `scripts/stage2/demand.py` on clean `80f2ce22`. The [final manifest](results/80f2ce2279ac-demand.json) includes SHA-256 digests. The files matched the archived [fixed](results/07e3c38c5df6-fixed.csv), [additional](results/07e3c38c5df6-additional.csv), [alternating](results/07e3c38c5df6-alternating.csv) and [writer](results/07e3c38c5df6-owners.csv) CSVs byte for byte. The shared CI report is a separate run. Static review, loopback and model tests cannot cover every phone, upstream service, mailbox retention policy or handoff. No external provider tests were performed.


## Final RC1 source and artifacts

[Source](https://github.com/Septonious/itom/commit/80f2ce2279acbdc68e635add85edb61fd20145db) · [Build and launch](https://github.com/Septonious/itom/actions/runs/49112939182) · [Qualification](https://github.com/Septonious/itom/actions/runs/49112939189) · [Instructions](rc1.md)

| Item | Identifier |
|---|---|
| Field source | `80f2ce2279acbdc68e635add85edb61fd20145db` |
| Shared app tree | `23c4ff194dcfc58e8f340b6fbbc201e443089312` |
| Android tree | `f05013f5b3de601dbc99db4e36b34300ac2d4d4a` |
| Go mobile tree | `610d39505a138da040379acf46c44377c05a30d4` |
| Core tree | `ceb58f2f959f4661fd029702d969aecb1bd64b9e` |
| Mailstream tree | `49e67b7c96877217baec3b98eefdf2713564c3d0` |
| Standalone engine | `0569abfd867359de40e38df205739b0190e3f4f6` |
| [Original CI pair ZIP](https://github.com/Septonious/itom/actions/runs/49112939182/artifacts/16675982420) | SHA-256 `c1440664a98d465b3f5e04ac40bde7e9cc7d0073e5c023e234efa4fa35e2117c` |
| itom-2.0-rc1-arm64.apk | SHA-256 `3e99c66c0d7377b0c9fb8cdf332e71e3eac8c0967238657470e8f29359e6b5f2` |
| itom-2.0-rc1-linux-amd64.bin | SHA-256 `249e97aee1440b74cabb7fb87d938796e231e9b2594f99901a5c641fa038139a` |

The previous Android test run on `0e65f57c` failed a TLS assertion because the one-account fixture now failed the account check first. The corrected test presents a two-account profile with certificate verification disabled. The final Android change also rejects duplicate mailbox usernames under different row IDs at import, edit and startup. Versions `0e65f57c` and `80f2ce22` have identical Go trees. Use the final checkpoint for field testing.

The integrated workflow ran domain and Android JVM tests, lint, R8, packaging, APK signature verification and routing-data comparisons. The non-debuggable field app uses a test signature, package `org.itom.client.rc1`, version code 20021, Android API 29 minimum and only the arm64-v8a ABI. The downloaded APK passed ZIP and JNI checks including absence of the previously faulting ARM instruction sequence. The asset test checked 25,365 Russian IP prefixes, 236,199 advertising and tracker suffixes and 373,012 malware suffixes from the APK. The reference is pinned to `9dc6b8a88bbff87e48e68080dd48b35bb0d58195`. Local Linux compilation matched the CI binary byte for byte. Both manager modes ran against disposable state. The exit produced a version 2 pairing document with no private seed or listen address. Installation and systemd service operations were not run on the host.

### Test coverage

The [uncached module ledger](results/80f2ce2279ac-go.csv) records the package result on rows with an empty test name. Only top-level test functions count in the totals. At `0e65f57c` the local suite passed Go vet and 456 enabled tests. The pinned IMAP fork's ACL test required unsupported server functionality. The other seven skips were executed separately. Alternate build flags did not enter the release binary.

| Module | Passed by default | Additional coverage |
|---|---:|---|
| Core | 141 | All 19 packages including the admin invitation RPC, allocation and local TLS pairs |
| Native bridge | 53 | One more passed with the final APK's routing data |
| Mailstream | 225 | Six opt-in RC35 tests passed under their respective build tags. Diagnostic socket closure and command input checks ran five times using temporary test overlays. |
| IMAP dependency | 34 | ACL skipped on the fixture server |
| Integration qualification | 3 | Also 16 Python unit tests for the gates and trace analysis |

The earlier targeted race pass covered resolver ownership, handover, TCP, UDP, admission, live grant updates, the session progress counters and CLI operations. The exact final Go trees were also exercised by two shuffled race runs on server configuration, admin RPC, account changes, paired TLS, concurrent identities and process replacement. The RTT history excludes unanswered probes. Before interpreting a percentile, check the corresponding count and skipped or failed observations.
