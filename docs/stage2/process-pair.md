# Stage II · Recovery across independent local processes

13 December 2026 · [Study 3d30ff33](https://github.com/Septonious/itom/commit/3d30ff339c5aeed2df7fe10dca481e9e59850e68) · [Test](studies/reader/process_pair_test.go) · [Runner](studies/reader/recheck.py) · [Engine and shared evidence](feedback.md)

**Both process-exit cases passed.** The same number of visible messages and the same number of reservations gave different delivery outcomes. A missing terminal reply still blocks collection in both cases.

## Procedure

The parent creates one isolated loopback TLS IMAP fixture. A writer subprocess opens a new persistent test ledger and reserves a full generation of 128 ordinary 1 KiB bodies with 162 bytes of fixture text headers each. The first 127 commands have confirmed sender UIDs. The writer exits with code 73 without closing the database in each of two cases.

1. After the last reservation, before sending the message. The fixture then inserts unrelated mail with the same literal length in the last position.
2. After the mailbox accepts the final message and suppresses the final UID in the tagged response. The writer receives an uncertain result.

A separate reader subprocess gets the loopback endpoint, public test certificate and authorized UIDVALIDITY. It gets its own empty working directory. It receives no writer database, tags, fault selection or sender-provided list of messages. It discovers mail with `ReadNext`, requires the expected folder and validity, strictly increasing UIDs and exact reconstructed contents, then records the matching application operations. This is a bounded deterministic fixture with trusted local test files. Its operation index and confirmation evidence are fixture conventions and have no wire role.

The parent reopens the original ledger and checks the read-only inventory. A stale mailbox validity and an incorrect UID must both leave the snapshot unchanged. It commits 64 verified receipts, closes the ledger, reopens and reapplies the complete proof twice across separate opens. A final reopen checks sender and reader records, total charged bytes and collection eligibility. Replaying receipts creates no new delivery or performance sample.

| Evidence | Before publication with unrelated mail | After acceptance without final UID |
|---|---:|---:|
| Visible messages | 128 | 128 |
| Reservations | 128 | 128 |
| Visible UIDs unmatched before recovery | 1 | 1 |
| Exact bodies verified independently | 127 | 128 |
| Both sender and reader evidence | 127 | 127 |
| Reader evidence alone | 0 | 1 |
| Unresolved reservation alone | 1 | 0 |
| Unmatched UID after recovery | 1 | 0 |
| Charged literal bytes | 151,808 | 151,808 |
| Retirement | Rejected | Allowed |
| Collection eligible | No | No |

All 128 server-side publications are accounted for in each case, including the deliberately unrelated message in the first case. No retransmission, credit release, mailbox deletion or live account access occurs.

## Verification and boundaries

The preliminary overlay passed once and twice with the race detector. After adding explicit operation identity, wrong-validity and wrong-UID controls, five ordinary and three targeted race repetitions passed, along with vet. The existing reader study still passed its twenty race repetitions. The committed command below ran three further race repetitions per case, with exact outcomes checked for every run. Raw console output SHA-256 is `80c4f95a97203c77458631c81c9c09be5c75e613c90d96842a4e4489dee81cea`. The study is supplemental and outside the default CI selection.

```sh
python3 -B docs/stage2/studies/reader/recheck.py --process-pair
```

The parent survives and hosts the test mailbox. The writer and reader run consecutively on a single machine. This checks durable state across writer exit with independent discovery. Concurrent peer restart, power loss, real peer authentication, a signed application pair and field recovery remain open. It makes no RTT or throughput measurement.
