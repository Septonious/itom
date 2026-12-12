# Stage 2 · Controlling outstanding work on fixed IMAP grants

## Decision

Keep the directional byte limits for standalone trials. The selected policy substantially reduced delay in the changing-link fixture. It traded roughly 20% of completed bytes for lower delay. Simulated download peaks still reached 1.57 seconds. Field performance remains open.

This work extends the [published recheck](ITOM-2.0-stage2-recheck.md) at `730226a3` on an isolated branch. The [checkpoint 14 archive](../continuation.md) was unavailable. Reconcile this module with the later estimator and controller work before integration. No change to device permissions, live mailboxes, grants, application credit, folder cleanup or other carriers.

## Controller contract

The scheduler owns one [Flight](../engine/conductor/flight.go) per epoch. Reserve useful bytes before dispatch. A rejected request stays with the scheduler. Settle the opaque ticket once on verified unique completion, timeout or ambiguity. A retired ticket cannot settle replacement work. An ambiguous write remains charged to the separate retention ledger. Join the old owners before rebinding.

Upload and download share a revision and have independent limits. No network probes or internal timers are needed. A tick takes a local monotonic timestamp, scans up to 16 entries per granted path per direction, updates both limits and returns a detached record. The hot-path allocation test covers admission, settlement and the decision together.

- Two new slow operations or corroborating consecutive slow windows can trigger a cut. New pressure must be at least one quarter of the verified completion count. An overdue request is signalled once. A cut drains existing work without cancelling it.
- During a cut, retain at least half the current budget, a bounded reserve for small messages, and 80% of one latency target at the recent verified delivery rate plus one whole message. Never raise the limit during a cut. Delivery rate describes completed work and supplies no independent evidence of spare capacity.
- A window above 90% of the target blocks growth. Recovery needs two busy or four sparse healthy windows with evidence of blocked demand. A single previously signalled delay can coexist with recovery if at least two fresh on-time deliveries continue. A gap over one second resets the streak.
- The scheduler must supply a trusted delivery decision. This module cannot establish identity or prove uniqueness on its own. Its bytes count useful bodies. The mailbox ledger charges the complete literal.

## Experiment and selection

The initial halving policy reduced delay but starved the first cellular trials. Preserving recent delivery and a small reserve improved recovery. The intermediate policy at `70e611aa` still had 14 of 96 download comparisons with a worse peak than fixed admission. The last comparison used 96 seeds for selection and 96 additional seeds to check the tradeoff. All experiments use the same published link shapes. The second group tests new loss draws only.

| Candidate on seeds 1–96 | Download p99 ms | Download max ms | Mean download Mbps |
|---|---:|---:|---:|
| Intermediate | 1,602 | 2,168 | 7.46 |
| 85% drain allowance | 1,199 | 2,185 | 7.03 |
| Only block growth above 85% of target | 1,531 | 2,091 | 7.42 |
| 90% drain allowance, block growth above 90% | 1,332 | 1,922 | 7.32 |
| Selected 80% drain allowance, block growth above 90% | 1,057 | 1,569 | 7.06 |

The allowance alternatives changed the original exact budget test. The final unit case checks the recalculated drain budget, reserve and growth veto. The comparative response and throughput requirements were preserved.

## Matched model results

[Tests](../engine/conductor/link_test.go) use the saturated portions of the existing campaigns, one direction at a time. Both policies start at the same ceiling. A 64-byte observer every 250 ms shares the FIFO with bulk transfers. Controller feedback comes only from bulk work. Each elapsed time includes serialization, propagation, a peer RTT and one completion delay. The return direction is uncongested. The model omits TCP, real IMAP commands, cryptography and retransmissions.

The four-account cellular slice spans 10–50 seconds of the campaign, with 16 KiB units and four outstanding per account at baseline. The path drops to 1 Mbps each way with 200 ms raw RTT and 3% operation loss before recovering. The home slice uses eight accounts, eight 64 KiB units each and a 40 ms service delay. The 15-second home result is an idealized control. It does not qualify the application.

Counts are attempts / replies / lost / late replies. Late means over 750 ms. RTT columns give pooled minimum / median / p95 / p99 / maximum in milliseconds, nearest rank, including late replies. Rates are means across equal-length runs. Per-run evidence logs include the full series in ns with -1 for loss.

| Scenario | Direction | Policy | Counts | RTT ms | Mbps |
|---|---|---|---:|---:|---:|
| cellular-lossless | up | fixed | 160 / 160 / 0 / 33 | 100.05 / 411.96 / 2076.88 / 2136.53 / 2149.18 | 5.410 |
| cellular-lossless | up | adaptive | 160 / 160 / 0 / 0 | 100.05 / 204.13 / 490.91 / 520.74 / 698.80 | 4.466 |
| cellular-lossless | down | fixed | 160 / 160 / 0 / 31 | 100.03 / 204.81 / 2060.80 / 2098.77 / 2103.28 | 8.946 |
| cellular-lossless | down | adaptive | 160 / 160 / 0 / 4 | 100.03 / 189.27 / 502.94 / 1306.54 / 1556.03 | 7.419 |
| cellular-variable | up | fixed | 30720 / 30437 / 283 / 6157 | 100.05 / 408.52 / 2051.57 / 2111.22 / 2149.18 | 5.387 |
| cellular-variable | up | adaptive | 30720 / 30403 / 317 / 0 | 100.05 / 204.04 / 474.56 / 520.97 / 725.80 | 4.329 |
| cellular-variable | down | fixed | 30720 / 30436 / 284 / 5789 | 100.03 / 199.57 / 2030.98 / 2090.34 / 2186.43 | 8.759 |
| cellular-variable | down | adaptive | 30720 / 30414 / 306 / 580 | 100.03 / 187.59 / 492.42 / 1057.06 / 1568.69 | 7.065 |
| home-15s | down | fixed | 60 / 60 / 0 / 0 | 75.00 / 90.29 / 110.58 / 110.92 / 110.92 | 359.207 |
| home-15s | down | adaptive | 60 / 60 / 0 / 0 | 75.00 / 90.29 / 110.58 / 110.92 / 110.92 | 359.207 |
| home-15s | up | fixed | 60 / 60 / 0 / 0 | 75.00 / 90.29 / 110.58 / 110.92 / 110.92 | 359.207 |
| home-15s | up | adaptive | 60 / 60 / 0 / 0 | 75.00 / 90.29 / 110.58 / 110.92 / 110.92 | 359.207 |

All 384 variable-link comparisons reduced p95 and combined late or lost requests by over half. The lowest throughput retained against fixed admission was 73.1% up and 71.1% down. This compares policies on the same virtual FIFO. The project’s 70% field efficiency gate needs a separate matched underlying-link measurement.

Lost probes increased from 567 to 623. The same probe ID uses the same deterministic draw, but the model applies the loss probability at serialization. Changed queueing can shift an observation into another phase. The no-loss control independently shows the delay effect. No claim of improved packet loss follows.

## TLS mailbox verification and next work

[Local integration tests](../engine/carrier/imap/flight_integration_test.go) used three independent TLS fixtures, one writer and one reader each. They verified all 96 bodies (98,304 useful bytes), each UID and generation, and both ledger proofs. The test deliberately delayed APPEND replies by 20 ms, using a 40 ms controller target to exercise pressure. The ordinary run produced two cuts. Dispatch to verified readback took 20.41 / 51.46 / 93.41 / 93.84 / 93.84 ms (min / median / p95 / p99 / max). This is local operation time. The fixture shares exact references through a bounded local channel. Missing acknowledgements and cancellation after storage preserved charges without retrying the write or crediting delivery.

The next priorities are measuring the delay of work already admitted when the link changes, integrating the verified receiver with an authenticated peer lifecycle, and covering concurrent duplex demand and per-account tail delay. Sudden service drops can still leave seconds of already queued work. The scheduler cannot withdraw bytes already submitted. Neither the simulation nor the local channel establishes production readiness.

## Reproduction

Source `502f4a6ee0d166b97d8210b22da11aaaf893d469`, Go 1.27.1 linux/amd64, unchanged module pins and local IMAP fork. All 123 top-level tests passed. Vet, module verification, one full race run and 20 short race repetitions passed. Short mode limits cellular seeds to three and skips timed mailbox experiments.

```sh
export GOTOOLCHAIN=local GOPROXY=off GOSUMDB=off
go -C engine mod verify
go -C engine vet -mod=readonly ./...
go -C engine test -mod=readonly -count=1 -cover -timeout 90s -json ./... > latest.json
go -C engine test -mod=readonly -race -count=1 -timeout 180s ./...
go -C engine test -mod=readonly -race -short -count=20 -timeout 180s ./...
```
