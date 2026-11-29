# ITOM — transport research

ITOM is an experimental tunnelling protocol built on IMAP. The research objective is reliable network access with predictable latency, sustained throughput, bounded resource use and recovery from transient network or service failures.

The intended deployment model for future work is authorized, operator-controlled IMAP infrastructure. Historical experiments also used external IMAP services; their results and provenance are preserved and must not be represented as measurements of a self-hosted deployment.

## Status

This is a source-review workspace, not a release or a new transport design. No previous release is accepted as the implementation baseline for the planned 1.7.0 RC1. The code here is the unchanged historical 1.5.1 RC7 source, retained for analysis. Recent field tests did not qualify it for the current performance requirements.

## Layout

| Path | Contents |
|---|---|
| `src/mailstream/` | Historical transport implementation and its tests |
| `src/core/` | Core networking, server and relay components |
| `src/native/` | Native client integration |
| `src/android/` | Android application and domain layer |
| `src/qualification/` | Historical test fixtures, gate logic and reproduction guides |
| `docs/` | Historical protocol and deployment research |
| [HISTORY.md](HISTORY.md) | Immutable source provenance and archive locations |
| [REVIEW.md](REVIEW.md) | Review scope, evidence requirements and open questions |

Old build outputs, release packages and publishing automation are intentionally outside this working tree; their original commit, branches and releases remain available. This is a layout-only change, not deletion of history or a change in the project's historical purpose.

## Review and tests

Read [the historical qualification guide](src/qualification/README.md) before running tests. Its thresholds and fixtures describe 1.5.1, not a qualification of 1.7.0. Test on infrastructure and accounts for which you have authorization. Do not infer field performance from a synthetic success alone.

No architecture redesign, protocol change, build or deployment is authorized by this review branch.
