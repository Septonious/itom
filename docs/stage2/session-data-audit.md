# Stage II local session data audit

Base: 4bc4a8f7a300c2e86a360716db2cb715b4950dfa. Scope: in-process send credit, receive byte reconstruction, resource accounting and terminal state. The estimator is unchanged. No wire, carrier, network routing, authentication, Android, DNS or production runtime changes.

Send status previously advertised application credit beyond the remaining absolute uint64 offset space. Clamp the advertised credit to the representable offset bound; reservation rejection behavior is unchanged. Test consistent frontiers near offset exhaustion, receiver overflow, final offset, EOF and exact budget release.

An independent byte-level oracle exercises random sequences of inserts, reads and final-offset requests with 1–8 segment slots. It validates unique data, conflict atomicity, moving windows, missing-prefix reservation, exact reconstructed bytes, caller input reuse, and per-operation logical budget accounting. 256 seeded traces of up to 512 operations, plus bounded fuzz inputs. Concurrent reset of independent buffers sharing a budget must release reservations and queued bytes exactly once. Existing overlap and lifecycle tests remain intact.

The receive budget accounts for logical payload rather than exact Go heap use; a sliced backing array can retain previously consumed storage. Production memory overhead, authenticated ownership, full process restart and runtime integration remain outside this local reference audit. Verify results at the exact revision.

Second campaign uses a per-byte send-frontier reference model for 256 seeded traces of 1,024 operations and a bounded fuzz target. Four prescribed local input schedules test ordered and reordered fragments, duplicate input, withheld leading bytes, segment caps of 1 and 8, final offsets before missing data arrives, alternating receipt/consumption order, stale progress and an unrelated stream holding its full window. The fixture supplies known reference bytes independently of previous rejected input. This is reconstruction testing, not a network retry algorithm or throughput simulation. All output bytes are compared with the reference. Existing local buffer benchmarks measure process cost only.

## Exact-revision qualification

Tested revision: `0a9cf1c0647658121421b7781857e37ea9e11368`. [CI 49028401033](https://github.com/Septonious/itom/actions/runs/49028401033) passed all steps: targeted tests, full session suite (94.9% statement coverage), 10 repeated short race suites, three fuzz targets, all eleven engine packages in short mode, local buffer benchmarks and session vet.

Deterministic full campaigns: 131,072 receive oracle operations; 262,144 send oracle operations; 64 paired cases reconstructing 8 MiB byte-for-byte, with 4,096 deliberate leading gaps, 63,471 duplicate inputs and 30,737 segment-budget rejections. Final-revision fuzz executions: 26,183 byte oracle, 249,772 send oracle, 161,513 existing overlap (437,468 total). Fuzz runs are finite, not an exhaustive correctness proof.

The earlier workflow 49028309044 failed its short race-suite assertion that randomized ordering must trigger a segment-budget rejection. Two short seeds did not exercise that boundary. The fixture now forces eight disjoint ranges while reserving a leading slot in the eight-slot profile, then resumes the prescribed input. This was a fixture coverage defect, not a reported data race or corruption.

Local benchmark results (not network throughput):

| Test | ns/op | B/op | allocs/op |
|---|---:|---:|---:|
| Ordered 1 KiB | 350.6 | 1024 | 1 |
| Ordered 16 KiB | 2684 | 16384 | 1 |
| Reverse 16 × 1 KiB | 4859 | 17344 | 20 |

The session data package is qualified for these local reference contracts, not production runtime integration. Actual network profile testing of the assembled engine, authenticated progress, wire decoding, full restart, physical memory and device resource qualification remain open. No new transport implementation or classifier work.
