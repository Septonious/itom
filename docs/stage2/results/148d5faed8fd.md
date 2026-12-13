# Stage II qualification

Shared offline **PASS** · Independent demand **NOT RUN** · Integration **NOT ASSESSED** · Field **NOT ASSESSED**

Commit `148d5faed8fd7d1765f1684edce1818bec00e66c` · go1.27.1 · dirty checkout False
Engine `0569abfd867359de40e38df205739b0190e3f4f6`

| Check | Result | Seconds |
|---|---|---:|
| runner | PASS | 0.206 |
| modules | PASS | 0.059 |
| vet | PASS | 11.911 |
| regression | PASS | 41.961 |
| sensitivity | PASS | 3.666 |
| benchmarks | PASS | 11.79 |
| race | PASS | 111.146 |
| loopback | PASS | 37.87 |
| adapter | PASS | 5.071 |
| persistence | PASS | 3.328 |
| lifecycle | PASS | 1.453 |
| estimator | PASS | 3.279 |
| fuzz-AuditRateArithmetic | PASS | 17.122 |
| fuzz-AuditLiteralTotals | PASS | 10.228 |
| fuzz-AuditSequenceWindow | PASS | 11.169 |
| fuzz-DataAuditByteOracle | PASS | 16.924 |
| fuzz-DataAuditSendOracle | PASS | 16.144 |
| fuzz-ReceiveOverlap | PASS | 11.146 |
| fuzz-AuditCanonicalSnapshot | PASS | 19.113 |

402 tests and 8 fuzz seed suites passed across 14 packages.

## Home ready to receipt

RTT in milliseconds. Late means over 200 ms.

| Case | Attempts | Replies | Lost | Late | Min | Median | p95 | p99 | Max |
|---|---:|---:|---:|---:|---:|---:|---:|---:|---:|
| 15s/1ms | 38985 | 38985 | 0 | 0 | 118 | 150 | 175 | 180 | 186 |
| 60s/1ms | 123279 | 123279 | 0 | 0 | 118 | 151 | 175 | 180 | 186 |
| 15s/500µs | 39171 | 39171 | 0 | 0 | 117 | 149.5 | 173 | 178 | 185 |
| 60s/500µs | 123991 | 123991 | 0 | 0 | 117 | 149.5 | 174 | 179 | 185 |

Worst complete ten-second rates after the five-second ramp, in Mbps. All starts use simulated receiver arrivals. Aligned starts use whole seconds.

| Case | Upload | Download | Duplex up | Duplex down | Aligned minimum |
|---|---:|---:|---:|---:|---:|
| 15s/1ms | 242.483 | 242.640 | 242.483 | 242.431 | 242.431 |
| 60s/1ms | 242.221 | 242.378 | 242.221 | 242.221 | 242.378 |
| 15s/500µs | 244.213 | 244.213 | 244.213 | 244.108 | 244.108 |
| 60s/500µs | 243.951 | 244.004 | 243.951 | 243.899 | 244.004 |

## Cellular

RTT in milliseconds. Late means over 750 ms.

| Case | Attempts | Replies | Lost | Late | Min | Median | p95 | p99 | Max |
|---|---:|---:|---:|---:|---:|---:|---:|---:|---:|
| asymmetric up observer | 10240 | 10039 | 201 | 13 | 146 | 273 | 546 | 607 | 812 |
| asymmetric up ready | 84138 | 83558 | 580 | 3929 | 171 | 263 | 714 | 1314 | 3156 |
| asymmetric down observer | 10240 | 10059 | 181 | 20 | 144 | 274 | 536 | 608 | 809 |
| asymmetric down ready | 84133 | 83546 | 587 | 3908 | 176 | 263 | 714 | 1305 | 3093 |
| delayed-rtt up observer | 10240 | 10050 | 190 | 12 | 146 | 267 | 569 | 677 | 829 |
| delayed-rtt up ready | 84833 | 84279 | 554 | 3490 | 171 | 263 | 714 | 1356 | 3062 |
| delayed-rtt down observer | 10240 | 10012 | 228 | 23 | 144 | 268 | 572 | 666 | 957 |
| delayed-rtt down ready | 85043 | 84490 | 553 | 3428 | 176 | 263 | 710 | 1358 | 3323 |
| original up observer | 71680 | 70278 | 1402 | 369 | 146 | 267 | 563 | 671 | 921 |
| original up ready | 592077 | 588130 | 3947 | 24724 | 171 | 263 | 714 | 1356 | 3565 |
| original down observer | 71680 | 70332 | 1348 | 308 | 144 | 268 | 568 | 681 | 954 |
| original down ready | 596307 | 592499 | 3808 | 24697 | 176 | 263 | 703 | 1356 | 3565 |

## Home sensitivity · grid µs / start shift ms / store ms

RTT in milliseconds. Late means over 200 ms.

| Case | Attempts | Replies | Lost | Late | Min | Median | p95 | p99 | Max |
|---|---:|---:|---:|---:|---:|---:|---:|---:|---:|
| 1000 / 0 / 40 | 123279 | 123279 | 0 | 0 | 118 | 151 | 175 | 180 | 186 |
| 500 / 0 / 40 | 123991 | 123991 | 0 | 0 | 117 | 149.5 | 174 | 179 | 185 |
| 250 / 0 / 40 | 124552 | 124552 | 0 | 0 | 116 | 148.25 | 173.25 | 177.25 | 183.25 |
| 100 / 0 / 40 | 124898 | 124898 | 0 | 0 | 115.4 | 147.7 | 172.6 | 176.1 | 182 |
| 1000 / 35 / 40 | 123275 | 123275 | 0 | 0 | 118 | 151 | 175 | 180 | 186 |
| 1000 / 125 / 40 | 123275 | 123275 | 0 | 0 | 118 | 151 | 175 | 180 | 187 |
| 1000 / 225 / 40 | 123276 | 123276 | 0 | 0 | 118 | 151 | 175 | 180 | 186 |
| 250 / 125 / 40 | 124547 | 124547 | 0 | 0 | 116 | 148.25 | 173.25 | 177.25 | 183.25 |
| 1000 / 0 / 41 | 121523 | 121523 | 0 | 0 | 120 | 154 | 177 | 179 | 186 |
| 1000 / 0 / 45 | 116427 | 116427 | 0 | 0 | 128 | 163 | 186 | 188 | 195 |
| 250 / 0 / 45 | 117930 | 117930 | 0 | 0 | 126 | 160.25 | 183.25 | 185.25 | 195.75 |

## Median local benchmarks

| Benchmark | ns/op | B/op | Allocations/op |
|---|---:|---:|---:|
| BenchmarkAuditTimingSnapshot/paths_1 | 7507 | 10880 | 1 |
| BenchmarkAuditTimingSnapshot/paths_8 | 58639 | 90112 | 1 |
| BenchmarkAuditTimingSnapshot/paths_32 | 229773 | 344064 | 1 |
| BenchmarkReceiveOrdered1K | 159.5 | 1024 | 1 |
| BenchmarkReceiveOrdered16K | 1405 | 16384 | 1 |
| BenchmarkReceiveReverse16x1K | 2696 | 17344 | 20 |
| BenchmarkReceivePartialTail | 148610 | 1.04961e+06 | 2 |
| BenchmarkAuditValidationOrder/interleave | 150907 | 301393 | 39 |
| BenchmarkAuditValidationOrder/sparse | 30568 | 5840 | 6 |
| BenchmarkAuditValidationOrder/backwards | 123590 | 8232 | 10 |
| BenchmarkAuditValidationOrder/interleaved-sparse-reversed | 241995 | 303784 | 43 |
| BenchmarkAuditSnapshotEncoding/128_records/legacy | 56837 | 27712 | 8 |
| BenchmarkAuditSnapshotEncoding/128_records/single | 32495 | 13942 | 5 |
| BenchmarkAuditSnapshotEncoding/1024_records/legacy | 454001 | 225463 | 8 |
| BenchmarkAuditSnapshotEncoding/1024_records/single | 249178 | 114558 | 5 |
| BenchmarkAuditSnapshotEncoding/8192_records/legacy | 3.80507e+06 | 2.36008e+06 | 16 |
| BenchmarkAuditSnapshotEncoding/8192_records/single | 2.28048e+06 | 1.71979e+06 | 14 |
| BenchmarkAuditRetentionValidation/128/pending | 458.9 | 0 | 0 |
| BenchmarkAuditRetentionValidation/128/mixed | 477.1 | 0 | 0 |
| BenchmarkAuditRetentionValidation/128/complete | 488.5 | 0 | 0 |
| BenchmarkAuditRetentionValidation/1024/pending | 3590 | 0 | 0 |
| BenchmarkAuditRetentionValidation/1024/mixed | 3704 | 0 | 0 |
| BenchmarkAuditRetentionValidation/1024/complete | 3615 | 0 | 0 |
| BenchmarkAuditRetentionValidation/8192/pending | 29213 | 5840 | 6 |
| BenchmarkAuditRetentionValidation/8192/mixed | 30276 | 5840 | 6 |
| BenchmarkAuditRetentionValidation/8192/complete | 30269 | 5840 | 6 |
