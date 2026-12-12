# Stage 2 IMAP engine recheck · 12 December 2026

**Decision.** Keep these regression tests and corrections on the isolated review branch. Reconcile them against the recovered checkpoint 14 before promoting any engine changes. The published engine passed its original suite even when internally contradictory results could qualify.

## Reproduced scope

| Revision | Top-level tests passed | What was available |
|---|---:|---|
| CP4 `d40bcc0e` | 87 | Standalone reference engine and qualification fixtures |
| CP5 `f0fb0f5b` | 98 | Added timing estimation and a local message-size experiment |
| Review `c866f63c` | 108 | CP5 engine plus ten regression tests and corrections |

The review starts at `0a5e2806`, which adds [continuation.md](../continuation.md) to CP5. CP2 is a report. CP6–14 are described in the handoff but their source and logs were unavailable here. The reported CP14 result of 158 tests belongs to a different source tree. This branch is neither a replacement nor a continuation of that archive.

## Corrections and regression cases

| Boundary | Finding | Correction |
|---|---|---|
| Fixed grants | A fixture credited only two account bytes against millions of verified receiver bytes. Both records passed separately. | Reconcile every interval and direction at the same delivery boundary. Subtract from the verified total to detect overflow, surplus and deficit. |
| Outage recovery | A timeout could hide another successful exchange inside a zero-service window. Even requiring all deadlines inside the outage to time out missed a later deadline. | Use actual send and completion times to reject an impossible success. Preserve legitimate replies after service returns. Only fully covered schedules can claim expected timeouts. |
| Comparison | Two spellings of a single commit could qualify as independent revisions. | Compare hexadecimal identities case-insensitively in both comparison paths. Artifact provenance still needs independent verification. |
| Passive timing | Late callbacks evicted the newest observation while its timestamp continued to make the distribution look fresh. | Derive age from the newest retained valid measurement. Keep historical age separately when no current measurements remain. |
| Receive buffer | A fully drained batch lost reusable descriptor capacity. | Reuse cleared descriptors without holding delivered payloads. |
| Retention | Replaying an identical receipt or confirmation wrote another full snapshot. | Check the fence and UID first, then skip persistence on an exact repeat. A conflicting proof still fails. The reference backend still clones state before checking. |
| Restore | Opening an empty file for restore initialized 16,384 bytes before returning an error. | Reserve exclusive creation for provisioning. Restore requires a nonempty private regular file and matching opened identity. The containing directory must remain trusted. |
| Identity and snapshot | Invalid UTF-8 could change identity across persistence. Duplicate or differently cased JSON keys could change interpretation. | Validate account, folder and session text. Accept only the v1 writer’s exact encoding on restore. This also rejects manually reformatted snapshots. |

## Local receive costs

Five single-CPU trials per case, 250 ms benchmark target. Medians compare `4d6a6e3a` with `c06edd7a` on linux/amd64. Allocation counts were consistent. Timing varied across runs, especially the reversed baseline.

| Batch | Median ns/op before → after | B/op before → after | Allocations before → after |
|---|---:|---:|---:|
| Ordered 1 KiB | 159.9 → 168.6 | 1,024 → 1,024 | 1 → 1 |
| Ordered 16 KiB | 1,890 → 1,776 | 16,384 → 16,384 | 1 → 1 |
| Reversed 16 × 1 KiB | 5,400 → 3,646 | 17,344 → 16,384 | 20 → 16 |

The repeatable benefit is four fewer allocations per reversed batch. The ordered 1 KiB timing increased slightly. These results cannot establish an application RTT or goodput change.

## Local mailbox experiment

TLS loopback with warmed writer and reader, 64 KiB total body per trial, sequential APPEND and byte-verified read. The delayed fixture adds 20 ms **after** storage to each APPEND acknowledgement. It measures the cost of serial waits. It cannot determine provider visibility, an optimal production message size or phone-to-server RTT.

Both columns give min / median / p95 / max in ms from the logged microsecond samples. Median uses the midpoint, p95 uses nearest rank. At these sample counts p95 equals max.

| Mode | Body KiB per message | Trials | First verified message | Full verified batch |
|---|---:|---:|---:|---:|
| memory | 4 | 12 | 0.114 / 0.451 / 1.035 / 1.035 | 3.197 / 5.348 / 8.121 / 8.121 |
| memory | 16 | 12 | 0.206 / 0.381 / 1.046 / 1.046 | 0.703 / 1.461 / 3.421 / 3.421 |
| memory | 32 | 12 | 0.210 / 0.502 / 1.389 / 1.389 | 0.383 / 1.008 / 2.277 / 2.277 |
| memory | 64 | 12 | 0.330 / 0.895 / 2.304 / 2.304 | 0.330 / 0.895 / 2.304 / 2.304 |
| completion-delay | 4 | 4 | 20.982 / 21.875 / 31.128 / 31.128 | 333.779 / 345.500 / 350.647 / 350.647 |
| completion-delay | 16 | 4 | 20.936 / 21.436 / 23.228 / 23.228 | 84.186 / 85.260 / 88.358 / 88.358 |
| completion-delay | 32 | 4 | 20.985 / 21.084 / 21.166 / 21.166 | 41.732 / 42.155 / 44.095 / 44.095 |
| completion-delay | 64 | 4 | 20.916 / 21.206 / 21.623 / 21.623 | 20.916 / 21.206 / 21.623 / 21.623 |

## Reproduction and limits

Go 1.27.1 linux/amd64, offline module cache, local go-imap tree `298b5a705cedb62ac6c6636608d72dcaaee6c286`. The available toolchain was used locally. This run does not attest the original CP14 offline archive. Module verification, vet, ordinary tests, a full race run and 20 short race repetitions passed on the reviewed engine. The short runs omit timed experiments. The command package has no tests on this branch.

```sh
export GOTOOLCHAIN=local GOPROXY=off GOSUMDB=off
go -C engine mod verify
go -C engine vet -mod=readonly ./...
go -C engine test -mod=readonly -count=1 -cover -timeout 90s -json ./... > final.json
go -C engine test -mod=readonly -race -count=1 -timeout 120s ./...
go -C engine test -mod=readonly -race -short -count=20 -timeout 180s ./...
go -C engine test -run '^$' -bench BenchmarkReceive -benchmem -count=5 -benchtime=250ms -cpu=1 ./session
```

## Reconciliation with the later work

1. Verify both CP14 assets against the hashes in the handoff, check the inner manifest and reproduce the archived baseline before importing changes.
2. Run the ten regression cases on that baseline first. The handoff already describes restore and canonical snapshot safeguards. Preserve later implementations wherever they pass, including any updated persistence schema. Port individual corrections only for reproduced failures.
3. Recheck that later collectors credit the same unique receiver bytes per account and interval. Keep uncertain mailbox writes separate from receiver delivery. Verify that delayed estimator callbacks cannot extend a controller decision past the lifetime of the retained evidence.
4. Exercise cancellation, session rotation, send accounting, visibility, controller decisions and audit tools on the recovered implementation. Those later changes have no independent verdict here. A comparison helper alone cannot establish that the controller enforces decisions.
5. Keep the practical eight-account gate open until an integrated matched run demonstrates at least 150 Mbps each way and a maximum application RTT of 200 ms or less on the defined 500/500 Mbps link. Preserve the separate strict and cellular criteria. No external provider, device, historical RC or production workload was measured in this recheck.
