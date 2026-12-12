# Stage II offline estimator audit

Base: 4c3fdfa4a9185b5d9083fcca38ad137a16c52f10. Scope: offline measurement integrity and literal-size diagnostic grouping. No active measurements, scheduling, packet routing, transport, runtime or provider changes.

The literal totals validator previously accepted an invalid size-class enum with count=0 and bytes=0 because the zero-count shortcut preceded the enum check. Reject unknown enum values before that shortcut. Existing SizeUnknown is a valid explicit sentinel for unavailable sizes; it remains distinct from invalid enum values. ClassifyLiteral is a size grouping helper; caller must validate MaxLiteralBytes before classifying. No change to bins or public interfaces.

Added regressions for every bin endpoint, invalid enum values, overflowing count/byte bounds, path/direction/kind/phase isolation, exact TTL edges, unobserved cohorts and transactionality of rejected counter samples. Independent big integer arithmetic oracles check rate arithmetic and cohort validation via fuzzing. Existing tests retain generation, deduplication, allocation and snapshot coverage.

The branch named work-2.0-passive-classifier at c9892df1078d6161d7450ffcb0363d14713f85cd contains the design, not a standalone Go packet classifier. The reconciled Stage II plan defers packet classification to Stage III; literal-size classification here is not packet classification. Before a separate implementation is reviewed, require tests for truncated and malformed headers, invalid lengths, protocol/version mismatches, fragments, ambiguous traffic, bounded memory, expiry, generation isolation and no payload inspection. Do not equate this offline audit with classifier qualification or a production transport result.

CI must be checked at the exact revision. Finite fuzzing cannot establish absence of defects.

Second checkpoint adds sequence-window reference-model fuzzing, uint64 rollover boundaries, late callbacks, isolated snapshots across reset, atomic rate-overflow rejection and a populated snapshot benchmark at 1, 8 and 32 paths. These are local diagnostic tests, not runtime performance acceptance.

## Exact-revision evaluation

Tested source: `a8048ab861d654c90d16bc629f819f536274d62f`. [CI 49026405515](https://github.com/Septonious/itom/actions/runs/49026405515) passed targeted audit tests, full estimator suite (96.1% statement coverage), ten repeated race suites, three fuzz targets, benchmarks and vet. Earlier [CI 49026172988](https://github.com/Septonious/itom/actions/runs/49026172988) passed with 95.7% coverage. Intermediate CI 49026360935 failed before tests because of workflow command quoting; corrected before final qualification.

Final fuzz executions: 430,821 rate arithmetic; 432,374 literal totals; 323,531 sequence window. Earlier rate/literal campaigns: 637,173 and 640,520 respectively. Total across two successful revisions: 2,464,419 executions. Final local timing snapshot benchmarks: 1 path 15.590 µs / 10,880 B; 8 paths 125.909 µs / 90,112 B; 32 paths 566.023 µs / 344,064 B; one allocation in each. See [simulation](estimator-simulation.md) for the later profile and queue freshness qualification (96.6% coverage). These are local results, not network throughput or mobile energy measurements. No standalone packet classifier was implemented.
