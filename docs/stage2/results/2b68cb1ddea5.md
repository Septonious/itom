# Stage II qualification

Shared offline **PASS** · Independent demand **FAIL** · Integration **NOT ASSESSED** · Field **NOT ASSESSED**

Commit `2b68cb1ddea5f7ec45b12f7b70938539494a925e` · go1.27.1 · dirty checkout False
Engine `65f8f222f40010fef7eb5e0805a2f3e0105ba6d3`

| Check | Result | Seconds |
|---|---|---:|
| runner | PASS | 0.161 |
| modules | PASS | 0.144 |
| vet | PASS | 0.318 |
| regression | PASS | 63.309 |
| sensitivity | PASS | 7.354 |
| benchmarks | PASS | 6.938 |
| race | PASS | 135.9 |
| loopback | PASS | 31.378 |
| adapter | PASS | 5.38 |
| persistence | PASS | 2.0 |
| lifecycle | PASS | 1.592 |
| estimator | PASS | 1.451 |
| fuzz-AuditRateArithmetic | PASS | 10.224 |
| fuzz-AuditLiteralTotals | PASS | 10.305 |
| fuzz-AuditSequenceWindow | PASS | 11.225 |
| fuzz-DataAuditByteOracle | PASS | 16.176 |
| fuzz-DataAuditSendOracle | PASS | 16.184 |
| fuzz-ReceiveOverlap | PASS | 10.264 |
| fuzz-AuditCanonicalSnapshot | PASS | 16.209 |
| fixed | FAIL | 19.096 |
| additional | PASS | 5.16 |
| alternating | FAIL | 5.385 |
| owners | FAIL | 65.81 |

## Independent demand

Studies `39ce32d4da93e361d06efc58a6742c72c2e39417`. Each miss counts a duplex case once. The two minimum ten-second windows are in Mbps. See the CSV files for all per-direction counts, timings and waits.

| Schedule | Missed / cases | Writes | Lost | Late | Min up | Min down |
|---|---:|---:|---:|---:|---:|---:|
| fixed | 6 / 84 | 3717696 | 0 | 40369 | 154.980 | 154.980 |
| additional | 0 / 24 | 1100640 | 0 | 0 | 182.033 | 182.033 |
| alternating | 4 / 24 | 1152000 | 0 | 6150 | 208.667 | 208.667 |
| owners | 141 / 288 | 13335040 | 0 | 614028 | 154.980 | 154.980 |

No automatic standalone promotion. Integration and field checks remain separate.


317 tests and 8 fuzz seed suites passed across 11 packages.

## Home ready to receipt

RTT in milliseconds. Late means over 200 ms.

| Case | Attempts | Replies | Lost | Late | Min | Median | p95 | p99 | Max |
|---|---:|---:|---:|---:|---:|---:|---:|---:|---:|
| 15s/1ms | 38985 | 38985 | 0 | 0 | 118 | 150 | 175 | 180 | 186 |
| 60s/1ms | 123279 | 123279 | 0 | 0 | 118 | 151 | 175 | 180 | 186 |
| 15s/500µs | 39171 | 39171 | 0 | 0 | 117 | 149.5 | 173 | 178 | 185 |
| 60s/500µs | 123991 | 123991 | 0 | 0 | 117 | 149.5 | 174 | 179 | 185 |

Slowest complete home service window 242.378 Mbps.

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
| BenchmarkAuditTimingSnapshot/paths_1 | 13218 | 10880 | 1 |
| BenchmarkAuditTimingSnapshot/paths_8 | 110009 | 90112 | 1 |
| BenchmarkAuditTimingSnapshot/paths_32 | 416872 | 344064 | 1 |
| BenchmarkReceiveOrdered1K | 256.2 | 1024 | 1 |
| BenchmarkReceiveOrdered16K | 2044 | 16384 | 1 |
| BenchmarkReceiveReverse16x1K | 3850 | 17344 | 20 |
| BenchmarkReceivePartialTail | 221862 | 1.0496e+06 | 2 |
| BenchmarkAuditSnapshotEncoding/128_records/legacy | 78257 | 27682 | 8 |
| BenchmarkAuditSnapshotEncoding/128_records/single | 48342 | 27331 | 4 |
| BenchmarkAuditSnapshotEncoding/1024_records/legacy | 987951 | 216352 | 8 |
| BenchmarkAuditSnapshotEncoding/1024_records/single | 439780 | 217482 | 4 |
| BenchmarkAuditSnapshotEncoding/8192_records/legacy | 5.25615e+06 | 1.81929e+06 | 11 |
| BenchmarkAuditSnapshotEncoding/8192_records/single | 2.75454e+06 | 1.72064e+06 | 5 |
