# Stage II · recovery boundaries and optional controller diagnostics

13 December 2026 · [Recovery review](recovery-capacity.md) · [Cellular study](cell-grants.md) · [Offline report](results/086266601ba1.md) · [Manifest](results/086266601ba1.json)

**The scheduler can now explain past decisions without sending probes. The restart tests also cover a process disappearing immediately before or after a database commit.** Both changes preserve the measured workload results. Independent demand failures remain open.

## What survives process exit

[Source df8e2929](https://github.com/Septonious/itom/commit/df8e29293659306ae5d86bdf41bf5a7f22b2c18d) · [Test](../../engine/carrier/imap/retention/process_test.go) · [Shared CI](https://github.com/Septonious/itom/actions/runs/49059117427)

The parent constructs an independent snapshot with 127 messages in one generation, plus 211 bytes of unresolved control debt in another. For each transition and both on-disk formats, a fresh child exits with code 73 either before saving or after bbolt returns from commit, while the caller has yet to publish the new in-memory state.

1. Reserve the final message in a 128-message generation.
2. Record the fixture receipt while the sender still lacks a successful tag.
3. Retire that generation.
4. Accept the exact late writer confirmation.
5. Release the slot after a matching empty audit.
6. Reopen with a different generation number and validity.

All 24 combinations check raw database value bytes, reopen the ledger and compare with the independent model. An uncommitted v1 value stays v1. A committed transition writes v2. Only the pre-commit cases repeat the operation. The unrelated debt stays unresolved. A receipt without a confirmed writer never makes a retired slot eligible. The next record ID stays monotonic.

The first test draft normalized a signed step before the callback read it. All twelve pre-commit cases accidentally saved, and all twelve failed the byte comparison. Capturing the side of the boundary before normalization fixed the fixture. The final subprocess uses explicit test arguments and a private temporary directory. The full matrix ran three times under the race detector. Short mode checks both sides of v2 release only. This does not exercise power loss during a write, failed hardware, production recovery or provider cleanup.

## Decision history

[Source 08626660](https://github.com/Septonious/itom/commit/086266601ba1c7beea8b826df461fbbad5cbc4d1) · [Implementation](../../engine/conductor/history.go) · [Tests](../../engine/conductor/history_test.go) · [Shared CI](https://github.com/Septonious/itom/actions/runs/49059174170)

On the scheduler thread, an attached flight can opt in with `TraceDecisions(true)`. Each existing decision adds local time, span, target, requested and granted counts, starting, usable, draining and failed counts, directional availability and the two credit decisions. The record describes the instant before a subsequent change to the target. No payload, mailbox address, operation ID, identity mask, new timer or extra network message is involved.

`RecentDecisions(dst)` returns the number copied in chronological order and the number omitted, including both wrap and a short destination. Only `dst[:n]` is valid. The ring holds 128 decisions, equivalent to 32 seconds at four ticks per second. Repeated enable keeps the records. Disable, rebind and detach clear the internal history. The caller owns and must clear any copies. Required counters remain active. There is no Android export or user interface in this checkpoint.

Tests compare 400 decisions with tracing on and off, wrap the buffer, vary destination lengths, isolate devices and exercise generation changes and detach. An additional test overlay enabled tracing on the cellular allocation fixture. Its 960 directional outcomes matched the selected controller. This overlay is a diagnostic cross-check outside the clean qualification.

### Cost

Go 1.27.1, Linux amd64, AMD EPYC 9V74, one Go processor, five 400 ms samples per setting. Entries are median ns per scheduler iteration. The second run overlapped qualification on the same host.

| Mode | Development overlay | Clean 08626660 | Steady bytes / allocations per iteration |
|---|---:|---:|---:|
| Off | 422.9 | 570.6 | 0 / 0 |
| Record | 452.4 | 571.7 | 0 / 0 |
| Record and copy four | 466.0 | 511.0 | 0 / 0 |

One enabled ring occupies 41,992 bytes of raw state on this architecture, or 2,099,600 for 50 devices before allocator overhead and caller copies. Enabling allocates the ring. Variation between batches exceeds the measured differences between settings. These tests establish bounded memory and zero steady allocations. They cannot establish CPU savings or battery life on a phone.

## Reproduction and verdict

Run in a clean checkout of 08626660. Each study needs its own new output directory. Preserve outputs even on exit 1.

```sh
go -C engine test -mod=readonly -race -count=3 -run '^TestDiskStoreProcessBoundaries$' ./carrier/imap/retention
go -C engine test -mod=readonly -race -count=5 -run '^TestDecisionHistory' ./conductor
GOMAXPROCS=1 go -C engine test -mod=readonly -run '^$' -bench '^BenchmarkDecisionHistory' -count=5 -benchtime=400ms ./conductor
python3 -B scripts/stage2/qualify.py --with-demand --out /tmp/itom-08626660
```

The [allocation](account-control.md) and [cellular](cell-grants.md) comparisons repeated all 148 home cases and 960 cellular directions on the clean source. All five CSVs matched the previously selected results byte for byte. All 19 shared checks passed locally and both GitHub Actions runs succeeded. The combined local command returned 1. Independent schedules missed 6/84 fixed, 0/24 additional, 4/24 alternating and 141/288 owner cases. All four demand CSVs retained their previous contents. All 23 raw logs matched their manifest digests. The 4,284 transition records and the home, cellular and sensitivity summaries matched the historical 13a02ad9 replay. Standalone promotion stays blocked. Integration and field acceptance remain unassessed.
