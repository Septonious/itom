# Stage II qualification

Shared offline **PASS** · Independent demand **NOT RUN** · Integration **NOT ASSESSED** · Field **NOT ASSESSED**

Commit `445fe5ccaaf4e0d96d1425fe4ec9c214c38516fd` · go1.27.1 · dirty checkout False
Engine `0569abfd867359de40e38df205739b0190e3f4f6`

| Check | Result | Seconds |
|---|---|---:|
| runner | PASS | 0.241 |
| modules | PASS | 0.061 |
| vet | PASS | 11.439 |
| regression | PASS | 45.378 |
| sensitivity | PASS | 3.636 |
| benchmarks | PASS | 11.18 |
| race | PASS | 126.28 |
| loopback | PASS | 40.205 |
| adapter | PASS | 5.154 |
| persistence | PASS | 3.791 |
| lifecycle | PASS | 1.487 |
| estimator | PASS | 3.695 |
| fuzz-AuditRateArithmetic | PASS | 17.217 |
| fuzz-AuditLiteralTotals | PASS | 10.225 |
| fuzz-AuditSequenceWindow | PASS | 11.153 |
| fuzz-DataAuditByteOracle | PASS | 16.951 |
| fuzz-DataAuditSendOracle | PASS | 16.149 |
| fuzz-ReceiveOverlap | PASS | 11.146 |
| fuzz-AuditCanonicalSnapshot | PASS | 19.228 |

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
| BenchmarkAuditTimingSnapshot/paths_1 | 10263 | 10880 | 1 |
| BenchmarkAuditTimingSnapshot/paths_8 | 81957 | 90113 | 1 |
| BenchmarkAuditTimingSnapshot/paths_32 | 339899 | 344064 | 1 |
| BenchmarkReceiveOrdered1K | 243.8 | 1024 | 1 |
| BenchmarkReceiveOrdered16K | 2522 | 16384 | 1 |
| BenchmarkReceiveReverse16x1K | 4273 | 17344 | 20 |
| BenchmarkReceivePartialTail | 199665 | 1.04961e+06 | 2 |
| BenchmarkAuditValidationOrder/interleave | 194774 | 301392 | 39 |
| BenchmarkAuditValidationOrder/sparse | 46404 | 5840 | 6 |
| BenchmarkAuditValidationOrder/backwards | 145338 | 8232 | 10 |
| BenchmarkAuditValidationOrder/interleaved-sparse-reversed | 289496 | 303784 | 43 |
| BenchmarkAuditSnapshotEncoding/128_records/legacy | 73318 | 27727 | 8 |
| BenchmarkAuditSnapshotEncoding/128_records/single | 40490 | 13945 | 5 |
| BenchmarkAuditSnapshotEncoding/1024_records/legacy | 516151 | 224677 | 8 |
| BenchmarkAuditSnapshotEncoding/1024_records/single | 275579 | 116731 | 5 |
| BenchmarkAuditSnapshotEncoding/8192_records/legacy | 4.37882e+06 | 2.6932e+06 | 19 |
| BenchmarkAuditSnapshotEncoding/8192_records/single | 2.49526e+06 | 1.56982e+06 | 12 |
| BenchmarkAuditRetentionValidation/128/pending | 559.8 | 0 | 0 |
| BenchmarkAuditRetentionValidation/128/mixed | 623.9 | 0 | 0 |
| BenchmarkAuditRetentionValidation/128/complete | 605.2 | 0 | 0 |
| BenchmarkAuditRetentionValidation/1024/pending | 4407 | 0 | 0 |
| BenchmarkAuditRetentionValidation/1024/mixed | 5007 | 0 | 0 |
| BenchmarkAuditRetentionValidation/1024/complete | 4790 | 0 | 0 |
| BenchmarkAuditRetentionValidation/8192/pending | 37310 | 5840 | 6 |
| BenchmarkAuditRetentionValidation/8192/mixed | 41350 | 5840 | 6 |
| BenchmarkAuditRetentionValidation/8192/complete | 41722 | 5840 | 6 |
