# ITOM 1.5.1 transport qualification

Run on Linux with Go 1.27.1 and Python 3.10 or later. Each trial creates a local TLS IMAP provider, a real server, a native Go client attached to a userspace TCP/IP stack, a TLS echo service, and an HTTPS transfer origin. Test identities, certificates and mailbox contents are generated for that trial. The only destination exception in the worker permits its two local application services.

```sh
python3 src/qualification/run_home.py /tmp/itom-home-screen --screen
python3 src/qualification/run_home.py /tmp/itom-home-matrix
```

Use a fresh output directory for each invocation. The screen runs the short LITERAL- case. The matrix runs 15 and 60 seconds per transfer direction in both IMAP literal modes, five independent times. It stops at the first failing trial and retains its measurements in the output directory. `gate.json` records both binary hashes and the decision. A provider-service holdout follows the full matrix. Run the gate logic unit tests with `python3 -m unittest test_home_gate` in this directory.

The provider provisions 15 independent mailboxes. All 15 are configured in ITOM, and the production handshake must negotiate an eight-account grant, with four sockets at each endpoint per active mailbox. The remaining seven keep server control readers warm and may briefly open one client bootstrap reader; no unallocated client DATA or writer may remain active. The client link has independent 500 Mbps upstream and downstream serialization, shared across its sockets. Client-to-provider RTT varies between 15 and 30 ms. The server link uses a shared 1 Gbps serialization queue and 20–40 ms RTT. These are model inputs. The fixture does not measure a telephone, carrier or public mailbox service.

Two cycles exercise 100 kbps, 500 kbps, 2 Mbps and 5 Mbps of application payload in each direction. Each burst opens one, four or eight TCP streams, checks every echoed byte, closes those streams and returns to three seconds with zero workload traffic. Application and account probes continue during each transition. Short and sustained speed tests then download and upload checked bytes over eight HTTPS streams.

The home release gate requires all of the following.

- Fresh replies on each of the eight named mailboxes in every phase. Each probe starts before admission and requires an authenticated echo on the same account. Timeouts fail.
- At most 200 ms for every application and same-account RTT. The idle and light-load 95th percentile target is 150 ms for both.
- Strictly greater than 200 Mbps of receiver-verified application payload in each direction over the whole phase, including ramp and drain. Every complete sliding ten-second interval after the first five seconds must also exceed 200 Mbps.
- Successful native TCP transfers, bidirectional bytes on all eight accounts and zero unexpected provider logins.

The fixed grant isolates transport performance. Dynamic account allocation, Android routing, upgrade compatibility and physical-device field results require separate verification before distribution.

An additional `python3 src/qualification/run_home.py /tmp/itom-relay-screen --screen --encrypted-exit` run exercises the real TLS 1.3 exit and the native TCP frontend with a fresh 15-to-8 grant. The relay is local; this tests correctness and goodput, not the actual inter-VPS WAN latency. The ordinary screen remains independent.

### Paired variable-cellular diagnostic

The four-account cellular cycle compares native Android TUN worker builds against
one local IMAP provider binary. Use clean, pinned checkouts and an output path
outside those trees. From the checkout containing this harness, run:

```bash
python3 src/qualification/cellular_cycle.py /tmp/itom-cellular-ab \
  --fixture-sha "$(git rev-parse HEAD)" --account-mode fixed-four --order reference-first \
  --reference /path/to/rc19 --reference-sha "$rc19_commit" --reference-revision itom-2-0-rc19 \
  --candidate /path/to/candidate --candidate-sha "$candidate_commit" --candidate-revision "$candidate_marker"
```

Repeat with a fresh output directory and `--order candidate-first`.
`--seconds 15` (default) or `60` sets each send interval; `--encrypted-exit`
uses the local TLS exit fixture. Provision the Go module cache before running
offline. Both workers use the same test harness, eight HTTPS streams,
download-first order, verified payloads, and four fixed accounts. This exercises
the bearer under pressure; production grant negotiation needs separate coverage.

Each direction has a queue shared across the client sockets. Down/up service
repeats **20/10 → 1/1 → 20/10 Mbps**, with raw path RTT **30 → 200 → 50 ms**.
States last three seconds each. Startup uses the first state and the first load
marker starts the cycle once already committed serialization has finished.
Each run creates a fresh provider state. The server link has zero injected
propagation. Loss injection and DNS-carrier qualification are outside this run.

`comparison.json` records source IDs, binary digests, evidence failures, RTT
distributions, verified useful goodput, and the 70% result per direction.
Efficiency divides useful bits received by the integral of the modeled
directional wire rate over the same transfer interval, including drain time.
The 70% result uses **modeled link capacity**. A field comparison still needs an
independently measured reference on a matched network. The command exits
nonzero for incomplete or inconsistent evidence. An efficiency result below
70% remains visible and does not invalidate a completed measurement. Only this diagnostic collects receiver evidence after a loaded application echo
exceeds its three-second deadline. It closes the failed echo stream and stops
sampling for that phase. At most one new echo stream can serve a later phase.
Corruption and transfer errors still stop the workload. A completed transfer can
therefore have a measured goodput and a failed RTT result; the report records
the failed direction, operation, and returned samples separately. Such a run
exits nonzero and withholds the 70% verdict.
Keep the per-worker logs, traces and raw result files private. No release gate runs here.
