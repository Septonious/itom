# ITOM 1.5.1 transport qualification

Run on Linux with Go 1.27.1 and Python 3.10 or later. Each trial creates a local TLS IMAP provider, a real server, a native Go client attached to a userspace TCP/IP stack, a TLS echo service, and an HTTPS transfer origin. Test identities, certificates and mailbox contents are generated for that trial. The only destination exception in the worker permits its two local application services.

```sh
python3 src/qualification/run_home.py /tmp/itom-home-screen --screen
python3 src/qualification/run_home.py /tmp/itom-home-matrix
```

Use a fresh output directory for each invocation. The screen runs the short LITERAL- case. Add `--screen-literal both` to also record the short LITERAL+ case. Add `--screen-duplex` for simultaneous transfers and `--screen-seconds 60` or `--screen-seconds 180` for a longer screen. The full matrix runs 15- and 60-second sequential phases and 60- and 180-second simultaneous duplex in both literal modes, five independent times. Each full-matrix run starts with 120 seconds of diagnostic idle observation. It stops at the first failing trial and retains its measurements in the output directory. `gate.json` records both binary hashes and the decision. A provider-service holdout follows the full matrix. Run the gate logic unit tests with `python3 -m unittest test_home_gate` in this directory.

Pass `--rambler-delete-audit` with a 60-second duplex screen to exercise the field 1 mailbox rotation failure on the native path. The provider returns a named plain NO for missing DATA slots. A successful screen requires at least one scoped inventory audit before the worker shuts down, in addition to the ordinary traffic and latency gates. The full matrix also enables this response in its final provider-delay holdout.

Each home, cellular, and handover trial writes `rtt.json` with the minimum, median, nearest-rank p95, and maximum RTT in milliseconds. It includes valid sample counts, failed attempts, and invalid measurements. Application and same-account RTT are grouped by phase, with individual mailbox distributions under `same_account_by_phase_and_id`. The worker JSON retains the raw samples.

The current home worker offers one named-account echo every 250 ms, staggered across the grant. With eight accounts, each mailbox gets one slot every two seconds and can have one echo outstanding. A stall on one mailbox leaves the others on schedule. The recorded RTT starts at the nominal issue time, and the worker also records the issue delay and transport call duration. A missed slot or timed-out reply stays in the phase where it was due and fails qualification. The gate checks every account and timestamp against the reported schedule. Older revision comparisons retain their original sampling cadence.

The provider provisions 15 independent mailboxes. All 15 are configured in ITOM, and the production handshake must negotiate an eight-account grant, with four sockets at each endpoint per active mailbox. The remaining seven keep server control readers warm and may briefly open one client bootstrap reader; no unallocated client DATA or writer may remain active. The client link has independent 500 Mbps upstream and downstream serialization, shared across its sockets. Client-to-provider RTT varies between 15 and 30 ms. The server link uses a shared 1 Gbps serialization queue and 20–40 ms RTT. These are model inputs. The fixture does not measure a telephone, carrier or public mailbox service.

Two cycles exercise 50 kbps, 100 kbps, 500 kbps, 2 Mbps and 5 Mbps of application payload in each direction. Each burst opens one, four or eight TCP streams, checks every echoed byte, closes those streams and returns to three seconds with zero workload traffic. Application and account probes continue during each transition. Short and sustained speed tests then download and upload checked bytes over eight HTTPS streams.

The home release gate requires all of the following.

- Fresh replies on each of the eight named mailboxes in every phase. Each probe starts before admission and requires an authenticated echo on the same account. Timeouts fail.
- At most 200 ms for every application and same-account RTT. For 1.7 the 200 ms ceiling applies to every sample. The separate historical comparison retains its sub-100 ms p95 criterion for earlier revisions.
- At least 150 Mbps of receiver-verified application payload in each direction over the whole phase, including ramp and drain. Every complete sliding ten-second interval after the first five seconds must also sustain at least 150 Mbps. The preferred speed is 200 Mbps each way. Once the throughput floor is met, prioritize lower ordinary and per-account RTT. Eight transfers must verify in each direction, ramp within five seconds, and receiver stalls after ramp must stay below 500 ms.
- Successful native TCP transfers, bidirectional bytes on all eight accounts and zero unexpected provider logins.

The fixed grant isolates transport performance. Dynamic account allocation, Android routing, upgrade compatibility and physical-device field results require separate verification before distribution.

An additional `python3 src/qualification/run_home.py /tmp/itom-relay-screen --screen --encrypted-exit` run exercises the real TLS 1.3 exit and the native TCP frontend with a fresh 15-to-8 grant. The relay is local; this tests correctness and goodput, not the actual inter-VPS WAN latency. The ordinary screen remains independent.

The native handover gate is `python3 src/qualification/run_handover.py /tmp/itom-handover`. It negotiates eight active accounts out of fifteen. The overlapping case sends verified echoes on the original TLS stream while the client migrates its provider sockets. The outage case blocks new provider sockets for eight seconds and then models a 49.1/4.52 Mbps cellular bearer. Fresh authenticated TLS application echoes must verify within eight seconds of restoration. The runner repeats both cases with direct and encrypted exits, and `--case overlap --repeat 1` runs only the two overlap checks.

## 1.7 development checkpoint

The 384 KiB carrier batches and same-account cleanup on idle data writers completed the short home screen in both literal modes. Each run used an encrypted exit with 20 ms of modeled inter-VPS RTT, eight active accounts out of fifteen, and the 500 Mbps client link in each direction.

| Mode | Verified download / upload | Ramp down / up | Idle app median / max | Light-load app max | Loaded app max | Same-account max |
|---|---:|---:|---:|---:|---:|---:|
| LITERAL- | 247.0 / 214.8 Mbps | 3.5 / 3.0 s | 140.1 / 188.6 ms | 200.5 ms | 244.2 ms | 416.1 ms |
| LITERAL+ | 250.0 / 240.0 Mbps | 3.5 / 3.0 s | 136.0 / 187.7 ms | 198.8 ms | 250.4 ms | 402.4 ms |

Both short runs met the throughput and ramp targets and failed the 200 ms RTT ceiling. The 60-second matrix and Android field qualification remain open. The native handover fixture preserved the existing TLS stream in both overlap cases. With an eight-second outage, the fresh-session tests verified six echoes 6.9 seconds after restoration with a direct exit and 7.1 seconds with the encrypted exit.
