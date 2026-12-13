# Stage II · A stalled consumer on one of two streams

13 December 2026 · [Test source d06d3f00](https://github.com/Septonious/itom/commit/d06d3f00c24355602a097835b081f628ca6b99fc) · [Consumer fixture](studies/reader/consumer_test.go) · [Standalone qualification](results/df04d0464f66.md)

**One consumer filled its window without blocking the other.** A receipt for verified mail released the flight ticket but left the sender's application credit unchanged. With 1,023 bytes consumed, the waiting 1,024-byte reservation was denied. The next byte made exactly one new block eligible.

## Method

The test runs a local TLS IMAP fixture and one writer in the parent. A fresh child process discovers messages through ReadNext. Its inputs are the local fixture address, public certificate and authorized mailbox generation. Both ends independently know a fixed test schedule and regenerate the expected messages. Only the parent owns the disk-backed sender ledger. The child writes test evidence to stdout. This trusted local pipe carries references and progress for the test alone. There is no new format on the carrier.

* The parent gives each stream a 4 KiB SendCredit window. One physical writer has a shared 4 KiB flight ceiling. It records actual command completion separately from verified receipt. The receiving process allocates two 4 KiB windows in one 8 KiB ReceiveBudget. It rejects an extra byte of window admission.
* Every full batch puts the lowest stream offset last. Until that message arrives, the receiver must report a gap. It inserts each block twice, requires zero extra credit on the duplicate and rejects a conflicting byte without changing buffered state. Application reads are compared byte for byte in logical order.
* The sender validates the complete observation against the published references and expected consumption. It rejects progress beyond publication, a wrong UID, and repeat settlement of the same ticket. A stale consumption report cannot shrink the frontier. The sender closes and reopens storage, compares the entire saved state and checks the retained inventory.

| Boundary | First stream consumed | Second stream consumed | Bytes queued across both | First stream available | Another 1 KiB |
|---|---:|---:|---:|---:|---|
| First window received | 0 | 0 | 4,096 | 0 | Denied |
| Second stream completes one window | 0 | 4,096 | 4,096 | 0 | Denied |
| Second stream completes two windows | 0 | 8,192 | 4,096 | 0 | Denied |
| Second stream completes three windows | 0 | 12,288 | 4,096 | 0 | Denied |
| Partial consumption | 1,023 | 12,288 | 3,073 | 1,023 | Denied |
| One additional byte | 1,024 | 12,288 | 3,072 | 1,024 | Granted |
| Last block received and consumed | 5,120 | 12,288 | 0 | 4,096 | Complete |

The peak queued payload was 8,192 bytes before the second stream consumed each batch. Final receipt and consumption were 17,408 useful bytes across 17 messages. The mail ledger retained 20,162 bytes including 2,754 bytes of fixture headers. Both streams reached the exact final offsets and EOF. Reset returned receiver commitments to zero. No mail was deleted.

## Verification

The first pass and the subsequent version with conflicting and stale evidence, duplicate settlement and storage reopen each passed 20 ordinary repetitions, five race repetitions and vet. Five further clean race runs on d06d3f00 each produced exactly 17 verified messages and five credit denials. Six altered transcripts were rejected for each of the two final development logs and the clean log. Three concurrent restart rounds, three original process rounds, five maintenance rounds in each direction and 20 reader rechecks also passed. The outcomes matched the preceding evidence. The engine and qualification scripts remained unchanged from df04d046.

```sh
python3 -B docs/stage2/studies/reader/recheck.py --consumer
python3 -B docs/stage2/studies/reader/recheck.py --overlap
python3 -B docs/stage2/studies/reader/recheck.py --process-pair
python3 -B docs/stage2/studies/reader/recheck.py --maintenance
python3 -B docs/stage2/studies/reader/recheck.py
```

The raw consumer log SHA-256 is `6d629eee122ae2f7d53d000debeefc9fb8259417da3fc766a803da03696015b0`. The test is supplemental. It measures accounting, independent discovery and progress through one controlled application stall. It reports no network RTT, goodput or hardware endurance. The two streams share one local direction. The separate [overlapping process study](timing.md#independent-reader-exit-during-a-live-write) interrupts the reader at an active command. A combined stalled-consumer and restart campaign, authenticated peer progress, a reusable full-duplex pair and field acceptance remain open.
