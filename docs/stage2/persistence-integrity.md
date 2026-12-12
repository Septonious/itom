# Stage II local persistence integrity

Base: 48220c55cb7551050a0c2d7e542fdd14b9533cb5 (offline verification). The preceding offline verifier CI run 49023101350 passed all stages.

Local snapshot integrity: version 2 writes include SHA-256 of canonical JSON state. Structurally valid accidental changes to a stored charge now fail checksum verification. Version 1 remains readable with its existing canonical format and semantic checks; opening it does not rewrite it. A subsequent successful mutation writes version 2. A rejected restore never repairs, clears or replaces the stored snapshot. The checksum is not an authentication mechanism, cannot detect valid older snapshots or deliberate changes with a recomputed checksum, and does not provide power-loss certification. Older binaries cannot read v2 snapshots; this is a reference format change requiring an explicit migration/rollback review before deployment.

Targeted tests exercise canonical round-trip, changed charge with unchanged digest, invalid envelope, legacy read and subsequent write, and preservation of a corrupted stored record. CI additionally runs the full local retention tests, repeated targeted race tests and vet. Verify results at the exact revision. No mailbox commands, provider actions, transport runtime, wire, pacing, Android or DNS changes. Stage I is frozen; Stage III remains deferred.

## Exact-revision evaluation

Tested source: `e0a5d748adba146206d65e7463190077e914a151`. [CI 49023838568](https://github.com/Septonious/itom/actions/runs/49023838568) completed successfully, including targeted integrity regressions, full local persistence suite, targeted race regressions and vet. The subsequent [retention resource audit](retention-audit.md) evaluates the encoding optimization and durable reopen tests. The v1/v2 rollback limitation remains.
