# Stage II offline estimator audit

Base: 4c3fdfa4a9185b5d9083fcca38ad137a16c52f10. Scope: offline measurement integrity and literal-size diagnostic grouping. No active measurements, scheduling, packet routing, transport, runtime or provider changes.

The literal totals validator previously accepted an invalid size-class enum with count=0 and bytes=0 because the zero-count shortcut preceded the enum check. Reject unknown enum values before that shortcut. Existing SizeUnknown is a valid explicit sentinel for unavailable sizes; it remains distinct from invalid enum values. ClassifyLiteral is a size grouping helper; caller must validate MaxLiteralBytes before classifying. No change to bins or public interfaces.

Added regressions for every bin endpoint, invalid enum values, overflowing count/byte bounds, path/direction/kind/phase isolation, exact TTL edges, unobserved cohorts and transactionality of rejected counter samples. Independent big integer arithmetic oracles check rate arithmetic and cohort validation via fuzzing. Existing tests retain generation, deduplication, allocation and snapshot coverage.

The branch named work-2.0-passive-classifier at c9892df1078d6161d7450ffcb0363d14713f85cd contains the design, not a standalone Go packet classifier. The reconciled Stage II plan defers packet classification to Stage III; literal-size classification here is not packet classification. Before a separate implementation is reviewed, require tests for truncated and malformed headers, invalid lengths, protocol/version mismatches, fragments, ambiguous traffic, bounded memory, expiry, generation isolation and no payload inspection. Do not equate this offline audit with classifier qualification or a production transport result.

CI must be checked at the exact revision. Finite fuzzing cannot establish absence of defects.

Second checkpoint adds sequence-window reference-model fuzzing, uint64 rollover boundaries, late callbacks, isolated snapshots across reset, atomic rate-overflow rejection and a populated snapshot benchmark at 1, 8 and 32 paths. These are local diagnostic tests, not runtime performance acceptance.
