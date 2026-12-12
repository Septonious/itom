# Stage II reconciled reference baseline — 2026-12-12

## Scope and status

Task branch from the canonical integration revision `fca88b5ebd40cbf664a4ccfbe6dd23204a91a3bc` (2.0-rework). This is an independently tested reference/correctness candidate for continued development, not an accepted production engine or a merge of the divergent recheck branch. Follow [the main architectural plan](../ITOM-2.0-PLAN.md), [continuation](../../continuation.md) and [the prior independent audit](independent-requalification.md). Stage I remains accepted, Stage II remains open, Stage III remains deferred. No UI, legacy implementation, dependency or rollback changes.

## Reconciled source

- Original CP14 archive SHA-256 `119eab89b4f98a650b5e875188b9b4534b70e21990a41c3b7ffa827dc99584be`; all 294 manifest entries independently verified. Original engine tree `fec76237defdc6e3361e94abae8ee6e519ac726e`.
- Candidate engine tree `5272f58c02726182fd378b3ce77bffd2f6f054c2` (11 files modified); pinned go-imap tree unchanged at `298b5a705cedb62ac6c6636608d72dcaaee6c286`.
- Go 1.27.1 offline bundle SHA-256 `4ef012186c8d1cd078f60ce37fa16823af4ee20c4faf779d583ee28bc7519fba`; inner checksum and module verification passed.
- Preserve CP14 strict JSON, size-conditioned measurements, demand and paired-comparison components, and guarded persistence. The divergent recheck history remains separately available.

The candidate corrects all six audit regressions: contradictory per-account totals (absolute gate and strict paired comparison, on either side), two impossible outage-exchange cases, retained-sample freshness, and exact duplicate receipt/terminal proof persistence. Account byte counters share the current-phase receiver-credit boundary, excluding previous-phase drain bytes accounted in the origin ledger. A complete but underperforming baseline is still retained. Fenced or conflicting proofs remain rejected.

The new tests fail on the original CP14 source and pass on the candidate. Existing fixture counts were made consistent with receiver accounting rather than loosening acceptance.

## Fresh local qualification

| Check | Result |
|---|---|
| Original CP14 full suite | 158 tests + 2 fuzz seed suites passed |
| Candidate full suite | 164 tests + 2 fuzz seed suites passed; all 10 package verdicts pass |
| Original source + six candidate regressions | 6 expected failures |
| Candidate regressions | 6 passed |
| Offline module verification | Pass |
| Candidate go vet | Pass |
| Candidate race, short, count=20 | Pass |
| Candidate race, full, count=1 | Pass |

An initial original-CP14 repeated race invocation hit the execution limit and is inconclusive; the candidate's repeated race invocation completed successfully. Full raw test logs and checksums are retained as a separate evidence archive, SHA-256 `0474599d15a735d0b4eb5bdf7c1dc701152615f520ad7b069b54017d5e32216b`. These tests use offline/local reference fixtures only. No live provider actions occurred; no application goodput, RTT, or field acceptance is claimed.

## Boundaries for continuation

Keep this candidate isolated pending owner-approved integration. The experimental Flight implementation is not promoted, and no new operational transport or tuning logic is added. Neither the accepted UI8 nor the separate reference engine has been connected into a complete runtime. Maintain the existing security, ownership, cancellation and retention invariants. Review evidence collection, end-to-end authorization, bounded resource handling and production integration independently; do not lower or conflate practical and strict qualification targets. The architecture plan and its Stage II/III ordering remain authoritative.
