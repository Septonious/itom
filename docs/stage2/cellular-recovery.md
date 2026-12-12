# Stage II simultaneous cellular recovery

12 December 2026 · offline candidate · owner integration pending

## Decision

Keep the new controller opt-in for standalone comparison. It recovered mean simultaneous service from about 2.0 to 4.35 Mbps each way and met the relative rate and delay checks on all 448 paired seeds. It also increased the number of late probes compared with the previous conservative controller. There is still a latency problem on the abrupt rate drop. No field result, Android change, provider test or release is implied.

## Source and controls

The branch starts at [the admission checkpoint](admission.md) on `4b79575c`. Tested source is `7c4ca0d60b3268d672fd652726af984ebbd29ed9`, engine tree `fa5a323318dc4881863bcbdedfd9325d8a171c68`, Go 1.27.1. The source and test fixtures share this tree.

| Checkpoint | Contribution |
|---|---|
| `6ff95e92` | Separate logical loss draws from FIFO order while preserving original submissions |
| `c9aa4699` | Reproduce stalled recovery with two contended links and lost return receipts |
| `35523fc0` | Add an optional passive response floor and bound recovery under high delay |
| `e0b7251f` | Check late delivery after disk ledger and reader restart on localhost TLS |
| `7c4ca0d6` | Exclude carry-in and drain from bulk rates and check recovery separately |

Use the [variable cellular scenario](../../engine/qualification/profiles.go) with four fixed grants, 16 KiB bulk units and a 256 KiB directional ceiling. After five seconds each of idle and light traffic, both directions saturate for 40 seconds then drain for ten seconds. The client steps from 20/10 through 10/5 to 1/1 Mbps down/up, then 5/3 and 20/10. Modeled raw RTT rises from 30 to 200 ms and recovers to 50 ms. Whole-operation loss reaches 3% on the client. The peer link runs at 1 Gbps. A data unit and its 64-byte receipt cross both links, with one modeled store delay in each direction. The test clock advances in 1 ms steps.

The same logical direction, phase, ordinal, observer flag and hop choose the loss draw across policies. A changed serialization phase may apply a different probability to that draw. The scheduler learns about missing receipts only on local timeout at 3 s. Sink arrival and receipt confirmation are separate. A missing receipt never cancels a real sink arrival. No replay or automatic storage refund occurs. The model omits TCP, provider implementation, competing users, cryptography and retry costs. Older one-direction results have a different return path and delay model.

- **Fixed** uses the same ceiling and no adaptive policy updates.
- **Paced** uses the prior flight policy and its original pacing with a 200 ms control threshold.
- **Responsive** uses the same pacing and a direction-specific control threshold. A rolling minimum across four decision windows needs observations in two windows. A low observation or a missed decision interval resets the threshold to target. With an elevated floor, the threshold is bounded by twice the target. Above 1.5 times the target, flight is capped at 1.75 units per grant, pooled by direction. Repeated verified progress can restore capacity around a few already-signalled overdue requests. Old work stays charged. The original 200 ms target still governs the reported Late count.

At the slowest step, client propagation, peer propagation and two modeled store delays alone total 430 ms. Treating every such operation as a growing queue kept the prior controller at a low budget after recovery. The adaptive floor estimates recent service time. It cannot separate provider delay from persistent queueing with certainty.

## Results

Each policy and direction attempted 71,680 fixture probes during bulk. The 64-byte probes share serialization with application units but do not feed the controller. Median, p95 and p99 use nearest rank over successful observations pooled across seeds. Late means a successful reply over 750 ms. Lost probes remain in the denominator. The table reports milliseconds.

| Policy | Direction | Replies | Lost | Late | Min | Median | p95 | p99 | Max |
|---|---|---:|---:|---:|---:|---:|---:|---:|---:|
| Fixed | Up | 70,361 | 1,319 | 13,719 | 184 | 419 | 2,038 | 2,171 | 3,541 |
| Paced | Up | 70,278 | 1,402 | 367 | 146 | 269 | 605 | 705 | 917 |
| Responsive | Up | 70,278 | 1,402 | 801 | 146 | 272 | 610 | 767 | 1,169 |
| Fixed | Down | 70,393 | 1,287 | 13,635 | 183 | 414 | 2,073 | 2,490 | 3,085 |
| Paced | Down | 70,334 | 1,346 | 382 | 144 | 266 | 607 | 701 | 912 |
| Responsive | Down | 70,333 | 1,347 | 865 | 144 | 270 | 612 | 770 | 1,190 |

Only payload offered and received within the bulk interval counts. The last five seconds use the sink clock during the recovered link phase. Rates are decimal Mbps averaged across runs. Minimum shares compare each seed to its own fixed reference.

| Policy | Direction | Mean | Last 5 s | Minimum share | Minimum last 5 s share |
|---|---|---:|---:|---:|---:|
| Fixed | Up | 5.1970 | 9.7088 | 100% | 100% |
| Paced | Up | 1.9999 | 2.5891 | 34.50% | 13.60% |
| Responsive | Up | 4.3449 | 9.7568 | 71.79% | 91.33% |
| Fixed | Down | 5.2074 | 9.7252 | 100% | 100% |
| Paced | Down | 2.0177 | 2.5872 | 34.67% | 17.95% |
| Responsive | Down | 4.3461 | 9.7615 | 70.83% | 84.06% |

For each seed and direction the responsive candidate must retain at least 70% of fixed service over the full interval and the last five seconds. Its p95 and combined late plus lost count must each be below half the fixed reference. All checks passed. The previous paced controller missed the 70% full-interval check on every seed. Responsive late counts are more than double the paced counts. No reduction in the worst cellular spike versus paced is claimed.

The [home comparison](admission.md) also runs the responsive policy. The 60 s campaign with 1 ms resolution again measured 123,465 queue-inclusive data receipts, zero lost or over 200 ms, and 118 / 150 / 176 / 181 / 200 ms min / median / p95 / p99 / max. The slowest post-ramp ten-second window was 242.745 Mbps. The 0.5 ms version again peaked at 197.5 ms. The strict median goal remains open.

## Validation history and work remaining

The initial unbounded recovery experiment produced peaks above two seconds. An early two-unit cap missed the service check in eight of 768 directional cases. The final variant was developed using seeds 1–384. Seeds 1001–1064 were added after selection and passed on the same link schedule. Both sets are now regressions. Independent schedules and field evidence remain necessary.

The separate TLS test restarts a disk ledger and reader after a confirmed write and simulated ticket timeout. It checks stale-owner rejection, exact mailbox validity, UID and body verification, duplicate receipts, durable storage charges and independent application consumption. The application window stays live during this test. Full process recovery and authenticated cross-host reconciliation remain open.

Next isolate queue growth during the sudden drop, compare on independent asymmetric rate schedules and measure application delay across receipt loss and bounded retry. Keep the prior paced mode as the tail-latency comparison. Dynamic grants, multi-user fairness and standalone qualification still precede integration and field acceptance. Stage III stays deferred.

## Reproduction

The full offline run passed 199 top-level tests and two fuzz seed suites. Module verification, vet, 20 short race repetitions and 10 targeted ledger race repetitions passed. The full and targeted runs produced identical cellular summary rows and probe series. The conductor recorded 97.9% statement coverage. Short mode limits cellular seeds and home durations. The manifest command still has no dedicated tests. No remote CI result is asserted.

From `engine/` with the pinned dependencies available locally, retain the verbose output for probe and byte accounting.

```sh
go mod verify
go vet -mod=readonly ./...
go test -mod=readonly -run 'Test(CellularShared|CellularTimeout|HomeShared)' -count=1 -v ./conductor
go test -mod=readonly -race -count=10 -run 'TestFlightDelayedReceipt|TestMailboxRetentionAmbiguous' ./carrier/imap
go test -mod=readonly -p 1 -count=1 -cover -timeout 180s -json ./... > complete.json
go test -mod=readonly -race -p 1 -short -count=20 -timeout 240s ./...
```
