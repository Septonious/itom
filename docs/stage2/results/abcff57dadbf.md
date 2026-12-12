# Stage II qualification

Offline **PASS** · Integration **NOT ASSESSED** · Field **NOT ASSESSED**

Commit `abcff57dadbfb2fe64d243103fc66838621419b8` · go1.27.1 · dirty checkout False
Engine `b7bdf41d63029f729a9250f3c5d779102482f32f`

| Check | Result | Seconds |
|---|---|---:|
| runner | PASS | 0.101 |
| modules | PASS | 0.182 |
| vet | PASS | 0.307 |
| regression | PASS | 42.986 |
| sensitivity | PASS | 7.04 |
| benchmarks | PASS | 6.651 |
| race | PASS | 132.189 |
| loopback | PASS | 2.163 |
| adapter | PASS | 5.272 |
| persistence | PASS | 1.924 |
| lifecycle | PASS | 1.545 |
| estimator | PASS | 1.348 |
| fuzz-AuditRateArithmetic | PASS | 10.204 |
| fuzz-AuditLiteralTotals | PASS | 10.245 |
| fuzz-AuditSequenceWindow | PASS | 11.173 |
| fuzz-DataAuditByteOracle | PASS | 16.177 |
| fuzz-DataAuditSendOracle | PASS | 16.186 |
| fuzz-ReceiveOverlap | PASS | 10.225 |
| fuzz-AuditCanonicalSnapshot | PASS | 16.203 |

255 tests and 8 fuzz seed suites passed across 11 packages.

## Home ready to receipt

RTT in milliseconds. Late means over 200 ms.

| Case | Attempts | Replies | Lost | Late | Min | Median | p95 | p99 | Max |
|---|---:|---:|---:|---:|---:|---:|---:|---:|---:|
| 15s/1ms | 38998 | 38998 | 0 | 0 | 118 | 150 | 175 | 180 | 187 |
| 60s/1ms | 123319 | 123319 | 0 | 0 | 118 | 151 | 176 | 180 | 187 |
| 15s/500µs | 39182 | 39182 | 0 | 0 | 117 | 149 | 173 | 179 | 184.5 |
| 60s/500µs | 124027 | 124027 | 0 | 0 | 117 | 149.5 | 174.5 | 179.5 | 185.5 |

Slowest complete home service window 242.483 Mbps.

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
| 1000 / 0 / 40 | 123319 | 123319 | 0 | 0 | 118 | 151 | 176 | 180 | 187 |
| 500 / 0 / 40 | 124027 | 124027 | 0 | 0 | 117 | 149.5 | 174.5 | 179.5 | 185.5 |
| 250 / 0 / 40 | 124575 | 124575 | 0 | 0 | 116 | 148.25 | 173.25 | 178.25 | 184 |
| 100 / 0 / 40 | 124922 | 124922 | 0 | 0 | 115.4 | 147.7 | 172.7 | 176.1 | 181.9 |
| 1000 / 35 / 40 | 123309 | 123309 | 0 | 0 | 118 | 151 | 176 | 180 | 186 |
| 1000 / 125 / 40 | 123311 | 123311 | 0 | 0 | 118 | 151 | 176 | 180 | 186 |
| 1000 / 225 / 40 | 123308 | 123308 | 0 | 0 | 118 | 151 | 176 | 180 | 186 |
| 250 / 125 / 40 | 124570 | 124570 | 0 | 0 | 116 | 148.25 | 173.25 | 178.25 | 184 |
| 1000 / 0 / 41 | 122166 | 122166 | 0 | 0 | 120 | 153 | 178 | 180 | 187 |
| 1000 / 0 / 45 | 117022 | 117022 | 0 | 0 | 128 | 161 | 186 | 190 | 197 |
| 250 / 0 / 45 | 118426 | 118426 | 0 | 0 | 126 | 158.75 | 183 | 187.25 | 197.75 |

## Median local benchmarks

| Benchmark | ns/op | B/op | Allocations/op |
|---|---:|---:|---:|
| BenchmarkAuditTimingSnapshot/paths_1 | 12852 | 10880 | 1 |
| BenchmarkAuditTimingSnapshot/paths_8 | 107578 | 90112 | 1 |
| BenchmarkAuditTimingSnapshot/paths_32 | 418567 | 344064 | 1 |
| BenchmarkReceiveOrdered1K | 241.1 | 1024 | 1 |
| BenchmarkReceiveOrdered16K | 2267 | 16384 | 1 |
| BenchmarkReceiveReverse16x1K | 4438 | 17344 | 20 |
| BenchmarkReceivePartialTail | 187258 | 1.0496e+06 | 2 |
| BenchmarkAuditSnapshotEncoding/128_records/legacy | 74896 | 27725 | 8 |
| BenchmarkAuditSnapshotEncoding/128_records/single | 48933 | 27329 | 4 |
| BenchmarkAuditSnapshotEncoding/1024_records/legacy | 592709 | 213552 | 8 |
| BenchmarkAuditSnapshotEncoding/1024_records/single | 337875 | 217629 | 4 |
| BenchmarkAuditSnapshotEncoding/8192_records/legacy | 5.07466e+06 | 1.78784e+06 | 10 |
| BenchmarkAuditSnapshotEncoding/8192_records/single | 2.82529e+06 | 1.62234e+06 | 5 |
