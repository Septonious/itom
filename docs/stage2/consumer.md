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

## Reverse progress while the upload reader is down

[Clean source 69b07fee](https://github.com/Septonious/itom/commit/69b07fee4db8feea2e5abc58fc1500ecc9df244b) · [Go fixture](studies/reader/opposite_test.go) · [Transcript check](studies/reader/opposite_results.py)

**All 510 download messages reached the application during the upload interruption.** Across 30 clean race cases, 3,840 upload messages were verified after counting the saved prefix and subsequent recovery together. There was no repeat publication. The two directions used the same local account and distinct pre-existing folders. A shared server and deliberately blocked reply make the order observable without comparing clocks between processes.

1. The upload owner stores durable intent. The server commits message 64 and withholds the response. The upload reader exits after verifying this body. It has synchronized a record of either 63 or 64 observations. The parent confirms the exit and checks both the server counters and the saved record.
2. The download writer uses its own folder, credit and ledger. A separate process consumes the two streams from the preceding study. This runs once with no download exit and once for each of the four possible interruptions. The same UID can occur in both folders. The body content differs by direction. The server chooses a counter by the selected folder before counting a FETCH.
3. A new upload reader may start only after the download stream offsets, application evidence and reopened ledger have passed. The server must still be withholding response 64, with all 17 reverse publications and at least one FETCH for each already recorded. Only then can the original upload command return. No sleep establishes this ordering.
4. The upload finishes with the final successful tag hidden. The receiving process verifies the body, the sender exits and reconciliation repeats against disk. Each case ends with 127 records with both sources of evidence and one with receipt only. This last record prevents reuse. Every FETCH is reconciled against its expected folder and UID, including the one repeated forward read when the saved prefix ended at 63.

| Clean race sample | Unique messages | Total FETCH | Additional FETCH | Reader exits |
|---|---:|---:|---:|---:|
| Upload | 3,840 | 3,855 | 15 | 30 |
| Download | 510 | 594 | 84 | 24 |

The 84 additional download reads are six repetitions each of two four-read exits and two three-read exits. The five credit denials per case sum to 150. The application oracle covers the two download streams, totaling 522,240 bytes. The forward oracle checks exact message bodies and saved receipts. It does not assert a durable upload application sink.

### Reproduction and controls

Run from the clean source with the same Go version as [qualification](results/df04d0464f66.md). Save the log outside the checkout.

```sh
log=$(mktemp)
python3 -B docs/stage2/studies/reader/recheck.py --opposite > "$log" &&
python3 -B docs/stage2/studies/reader/opposite_results.py "$log"
```

The development fixture and the revision adding per-UID checks before releasing the blocked response each passed vet, five ordinary rounds and three race rounds. The clean repeat passed three rounds of ten cases. The clean log SHA-256 is `ca10c7f75ff76fba3410cf4dbd9ed7216a4bc36bdc153a6d4896addf6594b298`. The transcript verifier rejected 17 altered or incomplete logs per input. Temporary Go overlays deliberately removed the last reverse read from the count, added an extra read to either folder or released the blocked response early. Each failed at the intended assertion. These negative controls are excluded from the passing case count.

The [five prior commands](#verification) all passed again. Their outcome counts matched the preceding recovery checkpoint. The shared engine and qualification scripts still match df04d046. This test uses distinct owners and a trusted harness to impose the pause. Separate local ledgers cannot establish the behavior of one deployed profile scheduler or a production account-wide quota. It measures causal ordering, integrity and command counts. It provides no RTT or service-rate measurements. The following study tests a single scheduler with a shared ledger in one process.

## One decision owner and one account ledger

[Clean source 3b3e7d65](https://github.com/Septonious/itom/commit/3b3e7d650c3af164c5791176c686b46e2db6b6df) · [Local TLS fixture](studies/reader/account_budget_test.go) · [Sample verifier](studies/reader/budget_results.py)

**The same ledger preserved both missing confirmations while ordinary data hit its exact capacity.** After the upload owner failed, neither direction could admit new work. A download already in progress could finish. Its response was required before the account could drain, even though its receipt had already arrived. A separate profile test would miss the shared liability.

### Boundaries tested

* One local scheduler owns a single profile, one active account, one flight and both directional writers. Two independent endpoint lifecycles each acquire four real TLS connections. The profile counts the four roles at its endpoint. The fixture independently checks the other four. This is eight loopback connections across the two endpoints, with no provider cap inferred.
* Each case runs two cycles in four pre-created folders. Both directions require cross-endpoint verification on the control roles before the data writers can become ready. The only account cannot voluntarily drain without a spare. All records use one disk store, one account name and increasing generations. Directional UIDs can repeat in other folders.
* The server withholds the upload tag while the download direction sends 17 bodies. The upload reader checks its message either immediately or only after those 17 download reads. The two cycles reverse this order. Both directions have verified the final data before the server hides the upload confirmation. The download response is deliberately still pending.
* During failure the test rejects new work, premature join and replacement. After the reverse command returns, the test reviews current and prior inventories, joins workers, closes both sets of sockets and releases the roles. It reopens and compares the entire ledger. Retry requires an explicit new decision. The earlier owner's late callbacks cannot change the new assignment.
* Each case retains four setup publications and 36 unique data messages at 1,186 literal bytes each. Of 40 records, 38 have both tag and receipt evidence and two have receipt evidence only. None may be collected. The fixture's 48,626-byte limit leaves 1,186 bytes protected after the 47,440 bytes of ordinary charges. Each folder rejects a further one-byte data reservation, with no mutation. A copy admits one control reservation filling that space and rejects one additional byte. No control body is sent in this check. The original store is reopened again.

### Clean samples

These are local monotonic times in milliseconds from writer grant through verified read, including the reader scheduling delay chosen by the test. The fixture runs entirely on loopback. The upload delay in the second row explicitly includes 17 reverse operations. Within each stream verified and ordered times agreed for every sample. The independent script checks individual durations and both sets of reported percentiles before pooling. Late means over 200 ms. Ordinary and race runs stay separate.

| Run and read order | Attempts | Verified | Lost | Late | Min | Median | p95 | p99 | Max |
|---|---:|---:|---:|---:|---:|---:|---:|---:|---:|
| Ordinary, upload first | 40 | 40 | 0 | 0 | 0.117 | 0.272 | 0.407 | 0.475 | 0.475 |
| Ordinary, upload after downloads | 40 | 40 | 0 | 0 | 63.804 | 65.995 | 68.167 | 73.864 | 73.864 |
| Ordinary, download | 1,360 | 1,360 | 0 | 0 | 0.118 | 0.359 | 0.547 | 1.035 | 15.122 |
| Race, upload first | 10 | 10 | 0 | 0 | 1.099 | 1.509 | 2.192 | 2.192 | 2.192 |
| Race, upload after downloads | 10 | 10 | 0 | 0 | 66.175 | 68.085 | 74.506 | 74.506 | 74.506 |
| Race, download | 340 | 340 | 0 | 0 | 1.100 | 1.604 | 2.186 | 2.939 | 10.135 |

The forced delay separates a possible source of waiting from the physical link. No claim follows about how often a real reader is scheduled this way. The result supports tracking independently when a reader can begin, when it actually starts and when it verifies the body. Waiting for a writer response before starting unrelated reads would add another unmeasured delay.

### Checks and limits

The first temporary overlay omitted the shared helper file and failed to compile. The runner now includes it. Vet, 20 ordinary and five race rounds passed, then passed again from clean source. The six prior reader suites also passed on the clean revision. Four isolated negative tests reduced the reserve by one byte, left roles unreleased, returned an unexpected successful tag and withheld the final reverse completion. Each failed at its intended guard. Eighteen malformed records per development and clean log were rejected.

```sh
log=$(mktemp)
python3 -B docs/stage2/studies/reader/recheck.py --account-budget > "$log" &&
python3 -B docs/stage2/studies/reader/budget_results.py "$log"
```

To reproduce the ordinary timing run from the checkout, create the same read-only overlay in a temporary directory.

```sh
work=$(mktemp -d)
python3 -B - "$work" <<'PYTHON'
from pathlib import Path
import json, sys
root = Path.cwd()
source = root / "docs/stage2/studies/reader"
dest = root / "engine/carrier/imap"
files = ("account_budget_test.go", "process_pair_test.go")
assert not any((dest / name).exists() for name in files)
mapping = {str(dest / name): str(source / name) for name in files}
(Path(sys.argv[1]) / "overlay.json").write_text(json.dumps({"Replace": mapping}))
PYTHON
go -C engine test -mod=readonly -overlay="$work/overlay.json" -v -count=20 -run='^TestSharedAccountDebt$' ./carrier/imap > "$work/run.log" &&
python3 -B docs/stage2/studies/reader/budget_results.py "$work/run.log" --rounds 20
```

The ordinary log uses the same test selection without race instrumentation. Its SHA-256 is `ed15cd52e2b555b87c28bacef0c9a60790ff1c4c485686ee1ef192b4ccadf117`. The race log SHA-256 is `aee7cb3c2e6ac9d27daa32475572d49352e3e08afdcbf09534304cc1c220cbd0`. The local scheduler can directly observe both endpoint lifecycles in one process. The preceding independent-process study has separate ledgers. A durable account budget shared across truly independent owners, end-to-end authenticated feedback and device persistence timing remain unproven.
