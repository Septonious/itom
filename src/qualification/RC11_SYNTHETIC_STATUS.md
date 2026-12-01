# RC11 synthetic experiment checkpoint
Source commit acc8498cc03e2dec45e81bf898657ba569b6165a; all seven edited blobs match the local tested tree. RC10 production tuning remains unchanged. 111 carrier trials in 37 groups of three, real compact-carrier HTTPS payload integrity, Go 1.27.1, GOMAXPROCS=2 and GOFLAGS=-p=1.
 
| Fixture | Variant | Mean per-run loaded P95 ms | Mean Mbps |
|---|---|---:|---:|
| Ordinary upload | baseline | 56.37 | 243.33 |
| Ordinary upload | ledger batching | 47.90 | 244.60 |
| Ordinary download | baseline | 72.34 | 231.06 |
| Ordinary download | ledger batching | 51.27 | 240.38 |
| Early visibility upload, 67.1 MB | baseline | 85.58 | 230.11 |
| Early visibility upload, 67.1 MB | feedback_coalesce | 64.29 | 235.33 |
| Late visibility upload, 67.1 MB | baseline | 191.33 | 174.81 |
| Late visibility upload, 67.1 MB | piggyback_coalesce | 176.83 | 177.89 |
| Early visibility download, 134.2 MB | baseline | 80.03 | 196.19 |
| Early visibility download, 134.2 MB | piggyback_coalesce | 82.92 | 224.94 |
| Early visibility upload repeat | baseline | 78.04 | 230.02 |
| Early visibility upload repeat | piggyback_coalesce | 83.00 | 235.11 |

Piggyback/coalescing passed both numerical gates in each of the three fresh early upload and three longer download trials, but slightly regressed P95 compared with their baselines. Two feedback writers/coalescing regressed late visibility and longer early download, so not selected as an unconditional production default. Ledger batching remains test-only. Mixed late variants failed the 200 Mbps gate. Late visibility imposes 45 ms APPEND service delay before commit and 10 ms FETCH service delay; the early variant delays the APPEND confirmation instead. Neither profile establishes actual provider visibility timing. The per-run P95 averages are not pooled percentiles. Short transfers are not sustained field tests.

Six existing targeted correctness tests passed three times (18 passes), including RC10 startup, receipt-before-APPEND-result, CONTROL isolation, rotation, two-device isolation and multipath receipts, using existing default tuning. No full qualification matrix or race requalification. No field release, Actions build or production default change.

Next: use a field-calibrated visibility model and retain the exact RC10 baseline. Require repeatable both-direction gains without a tail-latency regression, then qualify startup, bursts, sustained traffic, failure recovery and cellular under the candidate tuning before publishing binaries.
