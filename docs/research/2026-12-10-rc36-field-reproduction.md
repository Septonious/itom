# RC36 checkpoint — RC35 Stage P evidence recovery

Status: not qualified; no transport or production cleanup change, no RC36 binary promoted.

Base field commit: d4b695bc1db004f2cbbcac9aa07b1c5c9677ff7b. Source export: 3c1907a13f85d7fafc95a09c6215d52a6722dcf0. Toolchain: Go 1.27.1, original offline archive, pinned github.com/miekg/dns v1.1.68 recovered with go.sum verification. Local generated loopback-only fixtures.

## Acceptance

Median <150 ms (target ~100); P95 <200 ms; verified receiver goodput >150 Mbps in each direction. The explicitly approved near-field evaluation band is median <=165 ms, P95 <=220 ms, goodput >=135 Mbps. Proposed startup <3 s, near <=3.3 s. No integrity or safety tolerance. Existing stricter home qualification remains separate.

## Evidence

Field RC35 adaptive 494 successes/1 failure, median 163.437 ms, nearest-rank P95 229.217 ms. Speedtest 130/376 Mbps, not controlled sink goodput. Startup 5.048 s.
Original CI Go worker artifacts, direct: adaptive 82.54/118.94 ms median/P95, verified 212.33/178.46 Mbps, startup 4906 ms. Encrypted: 80.90/114.31 ms, 206.96/152.99 Mbps, startup 5964 ms. Both miss startup. These fixture conditions do not reproduce the field latency distribution.
New local encrypted Go smoke, 3s phases: adaptive median 82.971 ms, P95 125.057 ms, verified 124.629/104.643 Mbps; startup 4881 ms. New local generated provider-delay sensitivity holdout, 6s phases: median 168.11 ms, P95 199.34 ms, 129.23/122.97 Mbps; startup 6261 ms. The latter is a sensitivity experiment, not an identified provider model; the durations differ. No new candidate has passed. A longer local home screen timed out and had no result file.
Original Go worker artifact run: https://github.com/Septonious/itom/actions/runs/48421094594
Offline source export / baseline correctness: https://github.com/Septonious/itom/actions/runs/48427886307
Pinned dependency export: https://github.com/Septonious/itom/actions/runs/48428212885

## Storage

Complete manual purge log: 350 compact folders (320 session-specific, 30 persistent control), 13 distinct historical sessions. Later partial purge includes another 13 session-specific folders and 4 persistent control folders across first two accounts. Logs show existence, not pre-purge message counts. Existing retention tests explicitly forbid DELETE due to provider lock risk. Require a separate owned-mailbox lifecycle test including repeat sessions, abrupt disconnect, restart, stalled/unknown cleanup result, preservation of unrelated mail, persistent control and ownership, and no new growth. Do not remove ownership or active-session safety fences.

## Qualification harness fix

Prior RC35 home screen compared RC35 results against a hardcoded RC34 identity. Allow an explicit intended revision passed independently by the runner, preserving the original default and all existing numeric/functional gates. Local targeted revision boundary test and full Python qualification suite (16 tests) passed. This does not turn RC35 home failures into success: throughput/ramp failures remain.

No transport speedup or automatic DELETE was implemented. Not suitable for a new field release.
