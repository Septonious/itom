# Stage II · Account decisions driven by loopback mailbox events

13 December 2026 · [Source 94c59c0a](https://github.com/Septonious/itom/commit/94c59c0a5d1c56b4a382eb132f6affdad94b7c66) · [Fixture](../../engine/carrier/imap/profile_feedback_test.go) · [Combined report](results/94c59c0a5d1c.md) · [Manifest](results/94c59c0a5d1c.json) · [Shared CI](https://github.com/Septonious/itom/actions/runs/49072756935)

**The controller expanded after two busy windows, ignored a single uncertain outcome as grounds for a cut, then reduced after a second.** A surviving account delivered another message. The two failed owners stayed charged until joined. Their mailbox records still lacked terminal evidence after independent reads. This is a test-only integration of the existing interfaces. It changes no runtime default.

## What the test exercises

Three isolated local TLS IMAP servers implement three account slots, with four scheduler-owned roles each. On one monotonic clock the test scheduler feeds distinct APPEND, read and verified-delivery timings into a single device estimator. Each event is submitted twice to check deduplication. Counters are independent of latency observations. They include verified useful bytes and literal size, with no inference about physical wire rate. Upload is loaded and download is explicitly idle. All payloads are ordinary generated test messages.

A burst of five 1 KiB bodies is eligible after startup. In each busy window two independent readers discover and verify the bodies before the servers release the writer responses. The other work remains pending. The test attempts another grant while both commands are occupied. It must fail even after the receipt has returned flight credit. No traffic is added for estimation. A fresh device snapshot and tick lead to one versioned target change or a hold. Repeating a tick or applying a prior profile revision fails.

| End of interval | Observed | Result |
|---|---|---|
| Startup | Two grants verified, no application work | Keep two, eight sockets |
| First busy interval | Two bodies verified, two writers occupied | Hold at two |
| Second busy interval | Same evidence in a new window | Request three. The third gains no usable capacity until verification |
| First missing confirmation | Third path accepted a body but omitted its UID in the reply | Keep target three pending, two usable |
| Second missing confirmation | A different path produced the same uncertainty | Reduce to one. Two draining reservations keep the total at twelve sockets |

The surviving writer carries a seventh body. Final counts are five verifications credited to the scheduler, two ambiguous outcomes and seven independently checked application bodies including the two later audits. There are exactly ten successful server-side APPEND operations including three setup publications. Verified bodies from the later audits cannot retroactively turn the ambiguous outcomes into successful on-time delivery. The two records have receipt UIDs and no confirmed sender UIDs. No automatic retry or cleanup occurs. At shutdown there are zero leased roles and zero charged sockets.

## Evidence and limits

The first fixture passed an individual run and five race repetitions with handoff. After adding explicit window consistency, size, outcome and duplicate assertions, it passed eight targeted race repetitions with the handoff, timing and missing-UID controls. Vet, five targeted conductor repetitions and 14 Python runner tests passed. The shared runner now includes this case in all three non-short loopback race repetitions.

The complete shared checks passed on the clean revision. There were 369 tests and eight seed suites in 11 packages. The combined command exited 1. The independent schedules still missed 6/84 fixed, 0/24 additional, 4/24 alternating and 137/288 writer cases. All 23 local log hashes checked. All 4,284 transition records, the home, sensitivity and cellular sections and the four demand CSVs were identical to [489a1e75](refill.md).

There is one scheduler process and one loaded direction. Holds are deliberate. This checks the relationship between readiness, measurement and authority. It does not measure throughput or RTT on a carrier and cannot demonstrate a deployed authenticated pair. The reference ledger here uses a no-op persistence callback. [Process recovery](history-restart.md) is separate. The [scope estimate](progress.md) is unchanged.

```sh
go -C engine test -mod=readonly -race -count=8 -run '^Test(ProfileMailbox(Handoff|Feedback)|LoopbackObservedTiming|CommittedAppendWithoutUID)$' ./carrier/imap
python3 -B scripts/stage2/qualify.py --with-demand --out "$OUT/feedback"
```
