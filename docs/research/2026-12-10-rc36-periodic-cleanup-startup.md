# RC36 development checkpoint — 2026-12-10

## Verified production changes

- 5fa45a58509f5c3e6a0abc9e4d7024b2dc736b41 fixes the periodic idle sweep cursor reset. The negative control fails on the previous implementation; the patched two-sweep test passes three race-enabled repeats and preserves personal and ownership mail.
- 34ff0bfd5474140d6258ee85ce1e37084e0c8290 enables regression CI for source changes. Workflow 48435749150 completed successfully for all five Go modules and source export. These results apply to the committed cleanup fix, not the experimental startup variants.
- 2a61e2f274113d9f64ceeb93a9f33a5c158db874 adds a separate client_start_ms diagnostic to the worker. Package tests, build and a local smoke run passed (6241 ms client return, 6247 ms full readiness). Existing readiness gates are unchanged.

## Isolated startup experiments

All runs used generated local fixture mailboxes; no external provider accounts were modified. Three short-run full-capacity startup samples (ms) per variant:

| Variant | Samples | <=3300 ms |
|---|---|---|
| Baseline | 6277, 6049, 6327 | 0/3 |
| Parallel bootstrap | 3021, 5052, 3495 | 1/3 |
| Bounded admission retry | 2791, 4756, 6760 | 1/3 |
| Retry plus parallel | 4949, 3855, 2803 | 1/3 |
| Latest experimental candidate | 2963, 3108, 2674 | 3/3 |
| Latest candidate plus parallel | 4723, 3431, 2831 | 1/3 |

Short trials establish startup observations, not full throughput qualification. The experimental candidate's two full-duration trials:

| Fixture | Receiver DL/UL Mbps | Adaptive median/P95 ms | Strict RTT groups | Near RTT groups | READY trace ms | Full worker startup ms |
|---|---|---|---|---|---|---|
| Home | 222.883 / 225.171 | 81.8795 / 119.971 | 128/128 | 128/128 | 4938 | 4956 |
| Delayed provider | 224.3297 / 224.3887 | 117.463 / 156.256 | 127/128 | 128/128 | 2463 | 3107 |

Both full-duration trials passed evidence integrity. The delayed-provider run missed one strict individual-account P95 gate (205.202 ms) and met the earlier diagnostic tolerance; the home run missed startup. Trace READY is not necessarily identical to client return. The combined parallel variant did not improve full-readiness repeatability. Experimental runtime changes were not merged.

## Release decision

Performance and startup repeatability are not fully qualified; no RC36 field release. Message reclamation is fixed, but removal of obsolete empty folders remains unqualified. The historical provider-wide locking behavior during DELETE makes a blind automatic deletion rollout unsafe. The full qualification matrix and isolated provider-specific deletion safety verification remain release blockers. Startup <3000 ms is an engineering target, not a separately confirmed user requirement. The numeric performance acceptance is median <150 ms, P95 <200 ms, and receiver goodput >150 Mbps in each direction; prior tolerance was for diagnostic field evaluation only. No acceptance gate has been relaxed.