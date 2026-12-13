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

The raw consumer log SHA-256 is `6d629eee122ae2f7d53d000debeefc9fb8259417da3fc766a803da03696015b0`. The test is supplemental. It measures accounting, independent discovery and progress through one controlled application stall. It reports no network RTT, goodput or hardware endurance. The two streams share one local direction. The separate [overlapping process study](timing.md#independent-reader-exit-during-a-live-write) interrupts the reader at an active command. The follow-up below combines the stall and exit on one direction.

## Recovery at the credit boundary

[Initial study 8a8b6757](https://github.com/Septonious/itom/commit/8a8b67570c9d728a8962d26fae8980932019c78b) · [Clean source fe9925af](https://github.com/Septonious/itom/commit/fe9925afaeeaa66044dd4a80abc78f0025de6923) · [Reader restart fixture](studies/reader/consumer_restart_test.go)

**The same replacement reader handled all four exit points.** The original control told the replacement whether the parent saw the previous progress update. This could conceal duplicate credit. The revised study launches every replacement with the same arguments. It restores what the application actually consumed and reports that position again. When the parent already has that position, applying it to both send windows must leave their complete states unchanged, even when the sender has since published the next block.

The second stream finishes three windows before the interruption. The first stream consumes 1,023 or 1,024 bytes from its first window. The child synchronizes the test application outputs and an independent checkpoint of mailbox generation, cursor, retained references and both absolute offsets. It exits with code 75 immediately before or after writing its progress to the local pipe. The parent verifies the exit, number of reports and both file lengths before relaunching. The new owner checks the saved state and starts a fresh receive buffer relative to the committed application offset.

| Exit relative to progress report | First stream consumed | Pending bytes recovered | Total FETCH commands | Repeated progress applied | Final useful bytes |
|---|---:|---:|---:|---:|---:|
| Uninterrupted | — | — | 17 | 0 | 17,408 |
| Before | 1,023 | 3,073 | 21 | 0 | 17,408 |
| After | 1,023 | 3,073 | 21 | 1 | 17,408 |
| Before | 1,024 | 3,072 | 20 | 0 | 17,408 |
| After | 1,024 | 3,072 | 20 | 1 | 17,408 |

One unread byte requires one additional whole-message fetch. At the grant boundary the fourth UID is fully consumed and stays out of the recovery set. The fixture counts every FETCH independently at the server. All 12 messages for the unaffected stream were fetched once. The application outputs matched byte for byte with no gaps, replays or cross-stream data. Each run required exactly five denied requests, the original 20,162 literal bytes in storage and zero receiver commitments at the end. The restarted owner does not send another receipt for recovered messages.

The saved state validator rejects missing or duplicate references, a wrong folder, changed epoch, regressed cursor, wrong offsets and a retained block that was fully consumed. These assertions depend on the isolated dense UID sequence and fixed body order. The synchronized files and stdout are private test evidence. This does not cover power loss during a write, general sparse mapping, authenticated production progress or a new transport format.

### Verification of the restart study

Run the [five reader commands](#verification) at fe9925af. The first control passed vet, 20 ordinary and five race rounds across three cases. The revised five cases passed vet, 20 ordinary and five race rounds, then five more race rounds from the clean commit. The last 25 cases include 20 forced exits. The validator rejected ten altered records per initial log and twelve per revised log. All four related suites matched the previous check counts and outcomes. Clean consumer log SHA-256 is `7850b60c3a6f43d5b65e249eb5433770bec84cad497941215998a4cdaa49706a`. The engine and qualification scripts still match df04d046. No simulated latency or data-rate results were inferred from fixture execution time.
