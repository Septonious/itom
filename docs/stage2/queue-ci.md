# Native and mobile results on GitHub Actions

See the [study](queue-study.md) for the sender decisions and the [local register](queue-register.md) for clock separation. Each row links to one job. All figures come from generated IMAP mailboxes. Rates are verified application Mbps. Each application RTT entry is minimum / median / nearest-rank p95 / maximum in milliseconds (replies, lost). A dash denotes no rate or a phase outside the workload. Missing data cannot pass.

Home trials 1 and 2 are direct. Trials 3 and 4 use the encrypted exit. The last column on those rows gives the number of failed strict / latency checks including pinned paths, light phases, delivery and ramp. A zero is a pass for that policy on that run. Other rows are diagnostic checks only. Mobile uses 5/5 Mbps for slow, file and drain, 20/10 for moderate and 170/88 for fast. Exit indicates the encrypted route. Slow, moderate and fast use the timed cancellation workload. File requires all bytes and drain waits for completion. An unverified upload remains a failure.

## bea35ac8

| Job | Down | Up | Idle | Download | Upload | Recovery | Failures or result |
|---|---:|---:|---|---|---|---|---|
| [home (1)](https://github.com/Septonious/itom/actions/runs/49330631634/job/151798483332) | 234.14 | 231.21 | 45.59 / 68.50 / 87.83 / 96.00 (24, 0) | 49.80 / 75.47 / 103.92 / 115.58 (65, 0) | 51.32 / 76.23 / 109.24 / 116.08 (64, 0) | 55.27 / 72.52 / 109.69 / 113.27 (24, 0) | 1 / 5 |
| [home (2)](https://github.com/Septonious/itom/actions/runs/49330631634/job/151798483591) | 215.80 | 217.29 | 45.54 / 68.05 / 94.30 / 95.36 (24, 0) | 49.10 / 78.22 / 109.70 / 127.08 (65, 0) | 55.25 / 75.06 / 97.27 / 110.39 (63, 0) | 56.76 / 77.17 / 95.86 / 96.42 (24, 0) | 3 / 3 |
| [home (3)](https://github.com/Septonious/itom/actions/runs/49330631634/job/151798483191) | 216.07 | 196.78 | 47.73 / 73.80 / 105.15 / 108.69 (24, 0) | 48.28 / 78.02 / 117.26 / 243.56 (66, 0) | 43.02 / 74.87 / 105.31 / 125.03 (64, 0) | 45.08 / 74.37 / 96.15 / 101.89 (24, 0) | 5 / 5 |
| [home (4)](https://github.com/Septonious/itom/actions/runs/49330631634/job/151798483809) | 225.06 | 219.45 | 52.29 / 75.80 / 91.79 / 95.41 (24, 0) | 41.69 / 76.96 / 112.02 / 120.40 (66, 0) | 51.92 / 77.34 / 107.24 / 114.06 (63, 0) | 55.38 / 71.47 / 93.26 / 97.33 (24, 0) | 2 / 6 |
| [mobile (drain)](https://github.com/Septonious/itom/actions/runs/49330631634/job/151798483303) | 2.78 | — | 69.86 / 143.41 / 236.06 / 275.83 (24, 0) | 95.73 / 312.32 / 506.31 / 980.79 (147, 0) | — | missing | failure |
| [mobile (fast-exit)](https://github.com/Septonious/itom/actions/runs/49330631634/job/151798483359) | 44.42 | 53.22 | 71.52 / 130.01 / 221.01 / 273.39 (24, 0) | 67.59 / 156.99 / 293.15 / 338.21 (60, 0) | 68.14 / 195.16 / 319.41 / 423.93 (67, 0) | 65.71 / 140.61 / 226.35 / 286.73 (24, 0) | success |
| [mobile (file)](https://github.com/Septonious/itom/actions/runs/49330631634/job/151798483622) | 2.83 | 2.27 | 74.78 / 123.97 / 251.13 / 279.49 (24, 0) | 62.42 / 282.56 / 580.60 / 745.15 (37, 0) | 64.29 / 265.87 / 501.79 / 954.64 (46, 0) | 73.54 / 122.37 / 229.97 / 236.54 (24, 0) | failure |
| [mobile (moderate)](https://github.com/Septonious/itom/actions/runs/49330631634/job/151798483128) | 11.32 | 6.86 | 77.54 / 142.76 / 218.18 / 237.82 (24, 0) | 83.63 / 217.01 / 493.06 / 622.74 (55, 0) | 104.42 / 286.29 / 462.00 / 520.88 (86, 0) | 64.05 / 130.10 / 219.41 / 315.93 (24, 0) | success |
| [mobile (moderate-exit)](https://github.com/Septonious/itom/actions/runs/49330631634/job/151798483829) | 11.31 | 6.59 | 70.02 / 138.37 / 219.47 / 244.81 (24, 0) | 65.39 / 213.78 / 407.48 / 437.72 (57, 0) | 62.80 / 307.87 / 486.34 / 742.74 (89, 0) | 69.86 / 139.98 / 186.93 / 316.45 (24, 0) | failure |
| [mobile (slow)](https://github.com/Septonious/itom/actions/runs/49330631634/job/151798483263) | 2.72 | 3.03 | 59.40 / 125.57 / 240.05 / 245.09 (24, 0) | 132.65 / 321.06 / 582.72 / 731.11 (45, 0) | 94.78 / 286.63 / 493.34 / 769.06 (117, 0) | 74.78 / 128.72 / 237.44 / 284.34 (24, 0) | failure |

### Observed service envelopes for bea35ac8

[Source](https://github.com/Septonious/itom/commit/bea35ac877195d904c069bcde7415296cfcf7f1c) · CI provider and worker SHA-256 are 03d58e84439a974a133d26a0592667ee2855685a0e8d3095cdf64ffb9b462289 and a26f3da5a8153aaf4606ebd1d28daa882db171498939cd56ea750dba9b36c00b.

| Capture | Down | Up | Idle | Download | Upload | Recovery | 400 ms and coverage screen |
|---|---:|---:|---|---|---|---|---|
| [rc16-a](https://github.com/Septonious/itom/actions/runs/49330631651/job/151798487445) | 125.12 | 122.61 | 98.62 / 121.15 / 167.09 / 212.20 (107, 0) | 113.46 / 159.23 / 330.78 / 458.11 (70, 0) | 103.74 / 157.04 / 282.89 / 343.42 (66, 0) | 116.31 / 127.58 / 138.90 / 149.85 (24, 0) | paths/download/a01 median above 400 ms, paths/download/a01 incomplete, paths/post_load/a01 median above 400 ms, paths/upload/a01 median above 400 ms |
| [rc16-b](https://github.com/Septonious/itom/actions/runs/49330631651/job/151798487474) | 101.66 | 128.56 | 115.61 / 143.00 / 198.56 / 386.37 (145, 0) | 116.45 / 170.13 / 363.53 / 514.10 (66, 0) | 113.89 / 177.35 / 294.84 / 395.50 (66, 0) | 127.91 / 149.26 / 177.82 / 198.84 (24, 0) | paths/download/a01 median above 400 ms, paths/post_load/a01 median above 400 ms, paths/upload/a01 median above 400 ms |
| [rc22-cell](https://github.com/Septonious/itom/actions/runs/49330631651/job/151798486580) | 17.94 | 30.18 | 129.81 / 173.57 / 201.59 / 229.74 (90, 0) | 153.78 / 233.74 / 455.17 / 948.21 (95, 0) | 201.93 / 409.91 / 635.69 / 1239.49 (42, 0) | 148.41 / 177.36 / 199.39 / 207.44 (24, 0) | application/upload median above 400 ms, udp/upload median above 400 ms, paths/upload/a01 median above 400 ms, paths/upload/a02 median above 400 ms, paths/upload/a06 median above 400 ms, paths/upload/a09 median above 400 ms, paths/upload/adaptive median above 400 ms |
| [rc22-home](https://github.com/Septonious/itom/actions/runs/49330631651/job/151798486440) | 112.97 | 132.61 | 94.56 / 121.56 / 184.09 / 217.86 (70, 0) | 108.98 / 172.04 / 329.25 / 352.13 (70, 0) | 94.73 / 141.74 / 259.83 / 303.68 (65, 0) | 108.00 / 120.60 / 137.97 / 143.99 (24, 0) | paths/download/a04 median above 400 ms, paths/download/a05 median above 400 ms |

### Home and mobile failures for bea35ac8

- Home (1) latency · post_load a03 median 108.111 ms > 100, post_load a14 p95 160.599 ms > 150, burst_5000k a02 median 111.112 ms > 100, burst_5000k a03 median 100.602 ms > 100, idle_after_5000k a02 median 100.418 ms > 100.
- Home (1) strict · post_load a14 p95 160.599 ms > 150.
- Home (2) latency · idle_after_100k a02 median 114.704 ms > 100, idle_after_100k a02 p95 164.589 ms > 150, idle_after_5000k a01 median 109.578 ms > 100.
- Home (2) strict · download failed sustained 200 Mbps ramp within 5s (observed 5.5), upload failed sustained 200 Mbps ramp within 5s (observed 5.5), idle_after_100k a02 p95 164.589 ms > 150.
- Home (3) latency · download app max 243.560 ms > 200, download a03 max 201.024 ms > 200, download a03 p95 201.024 ms > 150, download a05 p95 182.262 ms > 150, burst_500k a09 median 107.305 ms > 100.
- Home (3) strict · download failed sustained 200 Mbps ramp within 5s (observed 5.5), download app max 243.560 ms > 200, upload verified goodput 196.78 Mbps, upload failed sustained 200 Mbps ramp within 5s (observed 6.5), download a03 max 201.024 ms > 200.
- Home (4) latency · post_load a08 p95 172.467 ms > 150, burst_100k a02 median 107.749 ms > 100, idle_after_500k a04 median 103.446 ms > 100, idle_after_500k a05 median 100.717 ms > 100, burst_2000k a07 median 103.022 ms > 100, burst_2000k a08 median 101.771 ms > 100.
- Home (4) strict · upload failed sustained 200 Mbps ramp within 5s (observed 5.5), post_load a08 p95 172.467 ms > 150.
- Mobile drain · worker did not complete, worker exit 1, unverified upload, application/post_load missing RTT, application/upload missing RTT, paths/post_load/a01 missing RTT, paths/post_load/a02 missing RTT, paths/post_load/a03 missing RTT, paths/post_load/a04 missing RTT, paths/post_load/a05 missing RTT, paths/post_load/a06 missing RTT, paths/post_load/a09 missing RTT, paths/post_load/a11 missing RTT, paths/post_load/adaptive missing RTT, paths/upload/a01 missing RTT, paths/upload/a02 missing RTT, paths/upload/a03 missing RTT, paths/upload/a04 missing RTT, paths/upload/a05 missing RTT, paths/upload/a06 missing RTT, paths/upload/a09 missing RTT, paths/upload/a11 missing RTT, paths/upload/adaptive missing RTT.
- Mobile file · paths/burst_2000k/a12 median above 400 ms, paths/burst_2000k/a13 missing RTT, paths/download/a01 median above 400 ms, paths/upload/a02 median above 400 ms.
- Mobile moderate-exit · paths/burst_2000k/a14 missing RTT, paths/burst_500k/a03 missing RTT, paths/upload/a14 median above 400 ms.
- Mobile slow · paths/burst_2000k/a10 missing RTT, paths/download/a09 median above 400 ms, paths/idle_after_500k/a02 missing RTT, paths/upload/a10 median above 400 ms.

## 323014ae

| Job | Down | Up | Idle | Download | Upload | Recovery | Failures or result |
|---|---:|---:|---|---|---|---|---|
| [home (1)](https://github.com/Septonious/itom/actions/runs/49334266000/job/151811603461) | 228.08 | 198.08 | 48.73 / 66.87 / 95.86 / 103.47 (24, 0) | 43.39 / 81.27 / 107.33 / 112.86 (65, 0) | 46.71 / 79.64 / 112.40 / 128.99 (63, 0) | 59.22 / 72.16 / 89.15 / 100.51 (24, 0) | 2 / 3 |
| [home (2)](https://github.com/Septonious/itom/actions/runs/49334266000/job/151811603340) | 234.97 | 212.16 | 55.15 / 69.61 / 97.65 / 103.90 (24, 0) | 45.01 / 77.56 / 107.57 / 121.35 (66, 0) | 51.09 / 77.84 / 105.45 / 124.23 (63, 0) | 49.72 / 69.19 / 89.64 / 91.08 (24, 0) | 1 / 4 |
| [home (3)](https://github.com/Septonious/itom/actions/runs/49334266000/job/151811603474) | 225.79 | 226.43 | 49.79 / 70.87 / 90.33 / 121.80 (24, 0) | 45.18 / 77.10 / 101.64 / 118.80 (66, 0) | 48.24 / 72.20 / 103.09 / 128.87 (64, 0) | 52.71 / 78.09 / 95.82 / 97.29 (24, 0) | 2 / 4 |
| [home (4)](https://github.com/Septonious/itom/actions/runs/49334266000/job/151811603861) | 229.09 | 214.60 | 46.63 / 69.04 / 103.89 / 111.45 (24, 0) | 54.25 / 79.41 / 109.51 / 118.36 (66, 0) | 49.19 / 81.09 / 102.08 / 127.02 (63, 0) | 42.77 / 65.00 / 91.09 / 97.12 (24, 0) | 2 / 0 |
| [mobile (drain)](https://github.com/Septonious/itom/actions/runs/49334266000/job/151811603915) | 2.80 | — | 70.81 / 139.32 / 222.96 / 280.36 (24, 0) | 63.74 / 306.94 / 479.34 / 889.90 (143, 0) | — | missing | failure |
| [mobile (fast-exit)](https://github.com/Septonious/itom/actions/runs/49334266000/job/151811603876) | 21.34 | 26.32 | 72.18 / 134.05 / 245.76 / 289.27 (24, 0) | 70.99 / 143.05 / 239.21 / 328.57 (60, 0) | 77.64 / 152.00 / 269.95 / 322.82 (83, 0) | 68.75 / 119.35 / 219.55 / 220.95 (24, 0) | failure |
| [mobile (file)](https://github.com/Septonious/itom/actions/runs/49334266000/job/151811603468) | 2.94 | 2.63 | 68.48 / 131.90 / 244.27 / 280.66 (24, 0) | 118.64 / 307.16 / 535.10 / 862.89 (34, 0) | 69.14 / 267.61 / 614.76 / 947.79 (38, 0) | 71.28 / 122.39 / 250.75 / 286.15 (24, 0) | failure |
| [mobile (moderate)](https://github.com/Septonious/itom/actions/runs/49334266000/job/151811603346) | 10.71 | 3.92 | 72.21 / 131.65 / 225.63 / 313.17 (24, 0) | 61.86 / 195.39 / 361.81 / 471.09 (59, 0) | 85.69 / 197.72 / 355.44 / 473.06 (116, 0) | 72.95 / 134.49 / 216.37 / 296.76 (24, 0) | failure |
| [mobile (moderate-exit)](https://github.com/Septonious/itom/actions/runs/49334266000/job/151811603826) | 10.04 | 5.48 | 75.83 / 132.16 / 217.11 / 254.94 (24, 0) | 84.14 / 273.23 / 649.79 / 808.16 (46, 0) | 62.37 / 231.36 / 371.26 / 543.66 (109, 0) | 72.92 / 129.29 / 216.06 / 232.29 (24, 0) | failure |
| [mobile (slow)](https://github.com/Septonious/itom/actions/runs/49334266000/job/151811603779) | 2.77 | 2.81 | 72.31 / 139.72 / 215.11 / 258.44 (24, 0) | 91.96 / 314.90 / 592.07 / 875.66 (44, 0) | 100.14 / 306.04 / 512.23 / 1005.11 (117, 0) | 72.74 / 124.72 / 239.89 / 284.26 (24, 0) | failure |

### Observed service envelopes for 323014ae

[Source](https://github.com/Septonious/itom/commit/323014aeee9e919276539e309853f66f904782bf) · CI provider and worker SHA-256 are 21bce283ed318a5c5fda302706eae0c191ccf64ecb8f04ef6c9fce47d680f3bc and e7aee853084b33e2d19ad676804d7a6b6cff31e540af74db9885dc6350a13b2e.

| Capture | Down | Up | Idle | Download | Upload | Recovery | 400 ms and coverage screen |
|---|---:|---:|---|---|---|---|---|
| [rc16-a](https://github.com/Septonious/itom/actions/runs/49334266114/job/151811607381) | 121.94 | 123.75 | 97.82 / 121.25 / 167.29 / 238.88 (107, 0) | 100.15 / 163.01 / 369.44 / 509.47 (69, 0) | 111.23 / 158.67 / 272.93 / 332.93 (65, 0) | 123.18 / 131.34 / 142.38 / 142.77 (24, 0) | paths/download/a01 median above 400 ms, paths/post_load/a01 median above 400 ms |
| [rc16-b](https://github.com/Septonious/itom/actions/runs/49334266114/job/151811607154) | 88.69 | 124.91 | 105.26 / 141.67 / 180.24 / 431.29 (146, 0) | 115.64 / 167.64 / 380.12 / 509.75 (66, 0) | 136.47 / 169.66 / 300.04 / 428.76 (67, 0) | 131.57 / 150.19 / 165.78 / 172.87 (24, 0) | paths/download/a01 median above 400 ms, paths/post_load/a01 median above 400 ms, paths/upload/a01 median above 400 ms |
| [rc22-cell](https://github.com/Septonious/itom/actions/runs/49334266114/job/151811607263) | 20.59 | 29.57 | 133.21 / 172.68 / 206.09 / 214.66 (90, 0) | 157.96 / 248.53 / 391.57 / 971.33 (110, 0) | 185.28 / 326.98 / 591.04 / 812.47 (52, 0) | 161.75 / 184.91 / 203.46 / 276.51 (24, 0) | udp/upload median above 400 ms, paths/upload/a01 median above 400 ms, paths/upload/a02 median above 400 ms, paths/upload/a05 median above 400 ms, paths/upload/a06 median above 400 ms |
| [rc22-home](https://github.com/Septonious/itom/actions/runs/49334266114/job/151811607170) | 118.25 | 133.00 | 99.37 / 120.31 / 159.95 / 182.09 (70, 0) | 108.91 / 174.16 / 286.86 / 306.32 (69, 0) | 96.62 / 156.39 / 250.54 / 315.53 (65, 0) | 110.92 / 123.31 / 135.12 / 136.15 (24, 0) | pass |

### Home and mobile failures for 323014ae

- Home (1) latency · upload a05 median 102.001 ms > 100, post_load a10 p95 154.623 ms > 150, idle_after_100k a07 median 101.044 ms > 100.
- Home (1) strict · upload verified goodput 198.08 Mbps, post_load a10 p95 154.623 ms > 150.
- Home (2) latency · burst_500k a01 median 104.829 ms > 100, idle_after_500k a01 median 107.051 ms > 100, idle_after_2000k a07 median 100.956 ms > 100, idle_after_5000k a04 median 108.420 ms > 100.
- Home (2) strict · upload failed sustained 200 Mbps ramp within 5s (observed 5.5).
- Home (3) latency · burst_100k a06 median 105.329 ms > 100, idle_after_500k a08 p95 155.146 ms > 150, burst_2000k a04 median 106.761 ms > 100, idle_after_5000k a05 median 112.840 ms > 100.
- Home (3) strict · upload failed sustained 200 Mbps ramp within 5s (observed 6.5), idle_after_500k a08 p95 155.146 ms > 150.
- Home (4) strict · download failed sustained 200 Mbps ramp within 5s (observed 5.5), upload failed sustained 200 Mbps ramp within 5s (observed 5.5).
- Mobile drain · worker did not complete, worker exit 1, unverified upload, application/post_load missing RTT, application/upload missing RTT, paths/burst_2000k/a02 missing RTT, paths/burst_500k/a09 missing RTT, paths/post_load/a01 missing RTT, paths/post_load/a02 missing RTT, paths/post_load/a03 missing RTT, paths/post_load/a04 missing RTT, paths/post_load/a05 missing RTT, paths/post_load/a06 missing RTT, paths/post_load/a09 missing RTT, paths/post_load/a13 missing RTT, paths/post_load/adaptive missing RTT, paths/upload/a01 missing RTT, paths/upload/a02 missing RTT, paths/upload/a03 missing RTT, paths/upload/a04 missing RTT, paths/upload/a05 missing RTT, paths/upload/a06 missing RTT, paths/upload/a09 missing RTT, paths/upload/a13 missing RTT, paths/upload/adaptive missing RTT.
- Mobile fast-exit · paths/burst_500k/a09 median above 400 ms.
- Mobile file · paths/burst_5000k/a04 median above 400 ms, paths/idle_after_2000k/a13 missing RTT, paths/idle_after_2000k/a14 missing RTT.
- Mobile moderate · paths/burst_5000k/a03 median above 400 ms, paths/burst_500k/a01 missing RTT, paths/burst_500k/a09 missing RTT.
- Mobile moderate-exit · paths/download/a02 median above 400 ms, paths/idle_after_500k/a10 median above 400 ms.
- Mobile slow · paths/burst_5000k/a10 median above 400 ms.

## 4484815c

| Job | Down | Up | Idle | Download | Upload | Recovery | Failures or result |
|---|---:|---:|---|---|---|---|---|
| [home (1)](https://github.com/Septonious/itom/actions/runs/49340017381/job/151832371356) | 231.42 | 207.08 | 50.03 / 70.85 / 87.17 / 93.94 (24, 0) | 47.29 / 76.96 / 103.98 / 125.75 (66, 0) | 43.70 / 75.43 / 109.08 / 194.81 (63, 0) | 44.29 / 72.35 / 90.63 / 97.44 (24, 0) | 6 / 13 |
| [home (2)](https://github.com/Septonious/itom/actions/runs/49340017381/job/151832371608) | 228.44 | 228.81 | 47.26 / 76.31 / 90.44 / 100.29 (24, 0) | 54.08 / 78.65 / 104.13 / 117.36 (65, 0) | 46.79 / 74.79 / 102.69 / 107.24 (63, 0) | 45.43 / 68.31 / 86.26 / 106.37 (24, 0) | 2 / 5 |
| [home (3)](https://github.com/Septonious/itom/actions/runs/49340017381/job/151832371840) | 218.65 | 225.09 | 48.34 / 67.23 / 99.96 / 106.01 (24, 0) | 46.70 / 79.08 / 106.53 / 116.48 (66, 0) | 48.05 / 75.21 / 102.26 / 117.63 (63, 0) | 49.32 / 67.54 / 96.41 / 100.06 (24, 0) | 1 / 2 |
| [home (4)](https://github.com/Septonious/itom/actions/runs/49340017381/job/151832371543) | 223.44 | 203.80 | 49.57 / 68.10 / 92.86 / 110.55 (24, 0) | 46.63 / 76.41 / 105.26 / 110.08 (66, 0) | 48.38 / 75.95 / 96.65 / 118.14 (63, 0) | 43.16 / 75.10 / 94.29 / 100.24 (24, 0) | 1 / 3 |
| [mobile (drain)](https://github.com/Septonious/itom/actions/runs/49340017381/job/151832371633) | 2.79 | — | 72.27 / 131.25 / 240.38 / 258.83 (24, 0) | 66.19 / 291.74 / 482.37 / 924.04 (147, 0) | — | missing | failure |
| [mobile (fast-exit)](https://github.com/Septonious/itom/actions/runs/49340017381/job/151832371482) | 36.71 | 53.10 | 80.47 / 133.05 / 236.50 / 253.07 (24, 0) | 57.97 / 156.41 / 248.25 / 305.20 (60, 0) | 64.26 / 187.56 / 305.05 / 311.19 (67, 0) | 69.55 / 123.29 / 239.54 / 258.15 (24, 0) | failure |
| [mobile (file)](https://github.com/Septonious/itom/actions/runs/49340017381/job/151832371595) | 2.81 | 3.00 | 69.46 / 134.32 / 253.01 / 254.80 (24, 0) | 117.45 / 274.55 / 742.15 / 894.64 (37, 0) | 104.81 / 311.64 / 835.79 / 951.85 (34, 0) | 81.63 / 124.06 / 232.81 / 326.25 (24, 0) | failure |
| [mobile (moderate)](https://github.com/Septonious/itom/actions/runs/49340017381/job/151832371635) | 10.99 | 4.98 | 67.02 / 127.87 / 235.25 / 288.37 (24, 0) | 80.75 / 235.55 / 322.41 / 413.13 (60, 0) | 84.56 / 220.13 / 368.31 / 533.80 (114, 0) | 66.13 / 131.37 / 237.43 / 251.29 (24, 0) | failure |
| [mobile (moderate-exit)](https://github.com/Septonious/itom/actions/runs/49340017381/job/151832371311) | 11.02 | 5.61 | 71.97 / 133.93 / 203.20 / 324.45 (24, 0) | 62.61 / 213.24 / 377.95 / 799.28 (58, 0) | 89.35 / 233.17 / 396.87 / 621.29 (104, 0) | 76.33 / 127.93 / 250.15 / 263.45 (24, 0) | failure |
| [mobile (slow)](https://github.com/Septonious/itom/actions/runs/49340017381/job/151832371675) | 2.86 | 2.66 | 74.70 / 122.56 / 245.53 / 281.76 (24, 0) | 97.29 / 311.67 / 661.02 / 739.25 (44, 0) | 66.43 / 309.90 / 600.72 / 1117.43 (120, 0) | 73.12 / 125.05 / 205.37 / 299.94 (24, 0) | failure |

### Observed service envelopes for 4484815c

[Source](https://github.com/Septonious/itom/commit/4484815c5f0a20b59cbe9eaa5026e6756376a479) · CI provider and worker SHA-256 are e43b143a6f752801e331681ee4ad57206cbcefb5d7a6defc704d3434a2f2db34 and b0edecf44ba76abea75ef61a5f333f7a3da77ebf9c8da8c9db31c01f87f4a1c4.

| Capture | Down | Up | Idle | Download | Upload | Recovery | 400 ms and coverage screen |
|---|---:|---:|---|---|---|---|---|
| [rc16-a](https://github.com/Septonious/itom/actions/runs/49340017431/job/151832371450) | 117.82 | 121.52 | 100.26 / 121.11 / 166.94 / 180.81 (107, 0) | 120.34 / 163.90 / 326.44 / 545.95 (70, 0) | 102.37 / 176.49 / 269.70 / 324.78 (65, 0) | 114.48 / 123.06 / 133.92 / 135.78 (24, 0) | paths/download/a01 median above 400 ms, paths/post_load/a01 median above 400 ms |
| [rc16-b](https://github.com/Septonious/itom/actions/runs/49340017431/job/151832371381) | 110.54 | 127.40 | 110.54 / 141.73 / 187.28 / 288.91 (146, 0) | 122.47 / 166.81 / 371.40 / 490.99 (64, 0) | 122.81 / 164.18 / 325.47 / 539.45 (66, 0) | 131.73 / 150.85 / 169.98 / 199.07 (24, 0) | paths/download/a01 median above 400 ms, paths/post_load/a01 median above 400 ms, paths/upload/a01 median above 400 ms |
| [rc22-cell](https://github.com/Septonious/itom/actions/runs/49340017431/job/151832371572) | 21.91 | 29.91 | 134.28 / 174.09 / 211.14 / 280.28 (90, 0) | 167.55 / 264.04 / 395.17 / 967.75 (98, 0) | 176.60 / 278.65 / 552.72 / 652.55 (70, 0) | 133.85 / 175.31 / 190.25 / 194.68 (24, 0) | paths/upload/a06 median above 400 ms |
| [rc22-home](https://github.com/Septonious/itom/actions/runs/49340017431/job/151832371410) | 116.30 | 126.87 | 95.80 / 120.73 / 146.48 / 172.02 (70, 0) | 105.48 / 189.69 / 332.33 / 437.65 (69, 0) | 98.43 / 149.12 / 243.79 / 376.31 (68, 0) | 109.89 / 123.35 / 137.39 / 168.44 (24, 0) | paths/download/a04 median above 400 ms, paths/download/a05 median above 400 ms |

### Home and mobile failures for 4484815c

- Home (1) latency · upload failed sustained 150 Mbps ramp within 5s (observed 7.5), download a02 median 101.857 ms > 100, upload a02 p95 152.969 ms > 150, upload a04 max 229.857 ms > 200, upload a04 p95 229.857 ms > 150, upload a05 max 229.306 ms > 200, upload a05 p95 229.306 ms > 150, upload a07 max 202.673 ms > 200, upload a07 p95 202.673 ms > 150, post_load a05 max 224.697 ms > 200.
- Home (1) strict · upload failed sustained 200 Mbps ramp within 5s (observed 7.5), upload a04 max 229.857 ms > 200, upload a05 max 229.306 ms > 200, upload a07 max 202.673 ms > 200, post_load a05 max 224.697 ms > 200, post_load a05 p95 224.697 ms > 150.
- Home (2) latency · post_load adaptive mail-to-exit max 202.994 ms > 200, post_load adaptive mail-to-exit p95 191.607 ms > 150, idle_after_100k a05 median 111.348 ms > 100, idle_after_500k a06 median 106.255 ms > 100, idle_after_2000k a10 median 109.636 ms > 100.
- Home (2) strict · post_load adaptive mail-to-exit max 202.994 ms > 200, post_load adaptive mail-to-exit p95 191.607 ms > 150.
- Home (3) latency · upload a07 median 101.301 ms > 100, idle_after_5000k a01 median 110.622 ms > 100.
- Home (3) strict · download failed sustained 200 Mbps ramp within 5s (observed 6.0).
- Home (4) latency · upload failed sustained 150 Mbps ramp within 5s (observed 5.5), download a03 p95 158.743 ms > 150, idle_after_100k a09 median 106.356 ms > 100.
- Home (4) strict · upload failed sustained 200 Mbps ramp within 5s (observed 6.0).
- Mobile drain · worker did not complete, worker exit 1, unverified upload, application/post_load missing RTT, application/upload missing RTT, paths/burst_2000k/a03 missing RTT, paths/burst_5000k/a15 median above 400 ms, paths/post_load/a01 missing RTT, paths/post_load/a02 missing RTT, paths/post_load/a03 missing RTT, paths/post_load/a04 missing RTT, paths/post_load/a05 missing RTT, paths/post_load/a06 missing RTT, paths/post_load/a14 missing RTT, paths/post_load/a15 missing RTT, paths/post_load/adaptive missing RTT, paths/upload/a01 missing RTT, paths/upload/a02 missing RTT, paths/upload/a03 missing RTT, paths/upload/a04 missing RTT, paths/upload/a05 missing RTT, paths/upload/a06 missing RTT, paths/upload/a14 missing RTT, paths/upload/a15 missing RTT, paths/upload/adaptive missing RTT.
- Mobile fast-exit · paths/idle_after_2000k/a01 missing RTT.
- Mobile file · paths/burst_2000k/a04 missing RTT, paths/burst_2000k/a07 missing RTT, paths/burst_2000k/a08 missing RTT, paths/burst_5000k/a03 median above 400 ms, paths/burst_5000k/a04 median above 400 ms, paths/burst_5000k/a06 median above 400 ms, paths/burst_5000k/a07 median above 400 ms, paths/burst_500k/a09 missing RTT, paths/download/a08 median above 400 ms, paths/download/a09 median above 400 ms.
- Mobile moderate · paths/idle_after_100k/a04 missing RTT, paths/idle_after_500k/a10 missing RTT.
- Mobile moderate-exit · paths/burst_100k/a05 missing RTT, paths/burst_500k/a11 missing RTT.
- Mobile slow · paths/burst_5000k/a01 median above 400 ms, paths/burst_500k/a06 missing RTT, paths/burst_500k/a07 missing RTT.

## Per-account coverage for 4484815c

Each row retains the adaptive probe or one pinned route. Entries use minimum / median / nearest-rank p95 / maximum in milliseconds (replies, lost). A route with no attempted observation has no RTT.

### rc16-a

| Line | Idle | Download | Upload | Recovery |
|---|---|---|---|---|
| a01 | 135.30 / 287.23 / 517.63 / 642.93 (21, 0) | 390.25 / 539.11 / 1329.59 / 1329.59 (5, 0) | 238.83 / 388.31 / 654.86 / 654.86 (9, 0) | 459.49 / 476.30 / 478.12 / 478.12 (4, 0) |
| a02 | 95.97 / 167.29 / 251.93 / 276.86 (20, 0) | 256.68 / 274.89 / 313.50 / 313.50 (5, 0) | 114.52 / 206.25 / 251.10 / 251.10 (5, 0) | 198.18 / 205.98 / 224.74 / 224.74 (4, 0) |
| a03 | 127.17 / 187.00 / 280.76 / 395.19 (20, 0) | 176.19 / 229.09 / 253.18 / 253.18 (3, 0) | 121.94 / 243.78 / 325.80 / 325.80 (6, 0) | 138.62 / 151.55 / 219.48 / 219.48 (5, 0) |
| a04 | 113.67 / 139.36 / 238.16 / 241.29 (20, 0) | 173.24 / 199.48 / 579.92 / 579.92 (4, 0) | 142.37 / 193.42 / 719.70 / 719.70 (6, 0) | 130.60 / 141.50 / 198.50 / 198.50 (5, 0) |
| a05 | 119.46 / 179.81 / 232.41 / 536.34 (20, 0) | 133.27 / 286.50 / 1000.88 / 1000.88 (6, 0) | 154.06 / 248.77 / 396.80 / 396.80 (8, 0) | 254.56 / 346.15 / 355.50 / 355.50 (5, 0) |
| a06 | 132.65 / 169.77 / 210.75 / 216.70 (20, 0) | 148.10 / 174.40 / 426.76 / 426.76 (5, 0) | 145.67 / 229.71 / 282.07 / 282.07 (6, 0) | 188.40 / 193.34 / 206.88 / 206.88 (5, 0) |
| a09 | 106.26 / 179.11 / 367.34 / 458.08 (20, 0) | 142.47 / 172.89 / 191.94 / 191.94 (4, 0) | 115.16 / 166.68 / 258.41 / 258.41 (5, 0) | 109.47 / 121.46 / 129.18 / 129.18 (4, 0) |
| a10 | 125.90 / 206.90 / 359.85 / 359.85 (19, 0) | 127.00 / 196.50 / 408.40 / 408.40 (5, 0) | 134.33 / 158.95 / 231.74 / 231.74 (7, 0) | 128.88 / 134.32 / 147.41 / 147.41 (4, 0) |
| adaptive | 95.77 / 141.15 / 234.90 / 332.42 (161, 0) | 119.64 / 185.33 / 354.74 / 370.64 (71, 0) | 94.03 / 179.72 / 306.40 / 450.01 (66, 0) | 112.84 / 125.36 / 207.45 / 342.86 (37, 0) |

### rc16-b

| Line | Idle | Download | Upload | Recovery |
|---|---|---|---|---|
| a01 | 212.24 / 293.93 / 498.41 / 525.32 (30, 0) | 378.34 / 605.43 / 746.05 / 746.05 (6, 0) | 249.16 / 464.67 / 569.32 / 569.32 (9, 0) | 244.18 / 447.08 / 521.68 / 521.68 (5, 0) |
| a02 | 127.93 / 208.15 / 654.24 / 732.51 (30, 0) | 163.09 / 219.37 / 372.86 / 372.86 (3, 0) | 124.94 / 246.06 / 463.40 / 463.40 (6, 0) | 206.56 / 214.42 / 368.91 / 368.91 (5, 0) |
| a03 | 150.51 / 174.80 / 247.87 / 291.38 (30, 0) | 200.52 / 314.00 / 496.35 / 496.35 (5, 0) | 156.69 / 213.67 / 331.77 / 331.77 (10, 0) | 154.40 / 164.73 / 295.84 / 295.84 (5, 0) |
| a04 | 143.84 / 188.56 / 511.80 / 574.11 (29, 0) | 179.31 / 233.26 / 569.26 / 569.26 (8, 0) | 219.96 / 277.43 / 498.72 / 498.72 (5, 0) | 149.14 / 156.94 / 265.20 / 265.20 (5, 0) |
| a05 | 123.61 / 174.44 / 376.38 / 388.09 (28, 0) | 136.40 / 225.15 / 566.97 / 566.97 (5, 0) | 155.94 / 182.62 / 282.30 / 282.30 (6, 0) | 160.36 / 181.12 / 218.98 / 218.98 (5, 0) |
| a06 | 138.03 / 224.54 / 385.96 / 452.77 (27, 0) | 159.71 / 202.50 / 489.84 / 489.84 (6, 0) | 217.37 / 268.66 / 869.76 / 869.76 (3, 0) | 231.83 / 329.24 / 484.37 / 484.37 (5, 0) |
| a09 | 114.77 / 162.50 / 221.60 / 255.97 (27, 0) | 131.47 / 162.85 / 344.56 / 344.56 (5, 0) | 286.93 / 286.93 / 286.93 / 286.93 (1, 0) | 133.10 / 155.65 / 257.88 / 257.88 (5, 0) |
| a10 | 130.67 / 392.52 / 501.51 / 501.72 (28, 0) | 129.67 / 184.48 / 358.95 / 358.95 (6, 0) | 135.89 / 232.86 / 334.54 / 334.54 (5, 0) | 153.35 / 189.56 / 245.09 / 245.09 (4, 0) |
| adaptive | 119.69 / 164.21 / 269.47 / 473.21 (232, 0) | 123.07 / 172.09 / 406.47 / 488.91 (70, 0) | 122.47 / 201.02 / 323.50 / 399.62 (68, 0) | 137.50 / 161.01 / 216.38 / 219.79 (40, 0) |

### rc22-home

| Line | Idle | Download | Upload | Recovery |
|---|---|---|---|---|
| a01 | 126.21 / 225.83 / 552.04 / 552.04 (14, 0) | 209.37 / 250.15 / 505.67 / 505.67 (3, 0) | 129.90 / 183.86 / 312.59 / 312.59 (7, 0) | 110.35 / 123.94 / 179.66 / 179.66 (5, 0) |
| a02 | 146.50 / 210.51 / 341.52 / 341.52 (13, 0) | 154.00 / 230.93 / 321.05 / 321.05 (4, 0) | 179.66 / 224.48 / 284.16 / 284.16 (6, 0) | 150.85 / 218.06 / 225.01 / 225.01 (4, 0) |
| a03 | 95.44 / 112.68 / 187.24 / 187.24 (13, 0) | 130.26 / 133.53 / 200.73 / 200.73 (4, 0) | 124.64 / 162.67 / 261.23 / 261.23 (6, 0) | 119.22 / 121.72 / 181.53 / 181.53 (3, 0) |
| a04 | 130.86 / 180.29 / 342.49 / 342.49 (13, 0) | 233.68 / 437.61 / 733.13 / 733.13 (6, 0) | 138.93 / 211.06 / 259.92 / 259.92 (4, 0) | 137.71 / 151.61 / 230.80 / 230.80 (5, 0) |
| a05 | 132.14 / 204.50 / 435.10 / 435.10 (13, 0) | 324.86 / 468.86 / 649.42 / 649.42 (6, 0) | 128.66 / 188.10 / 511.79 / 511.79 (7, 0) | 126.49 / 228.36 / 249.44 / 249.44 (5, 0) |
| a06 | 116.16 / 136.56 / 255.15 / 255.15 (13, 0) | 178.82 / 242.08 / 261.09 / 261.09 (4, 0) | 133.81 / 151.26 / 195.14 / 195.14 (5, 0) | 118.66 / 140.60 / 190.16 / 190.16 (5, 0) |
| a09 | 119.67 / 175.88 / 323.35 / 323.35 (13, 0) | 188.88 / 247.18 / 267.24 / 267.24 (4, 0) | 138.13 / 171.57 / 263.24 / 263.24 (6, 0) | 114.00 / 126.76 / 266.71 / 266.71 (5, 0) |
| a10 | 106.53 / 153.31 / 263.07 / 263.07 (13, 0) | 263.64 / 303.71 / 332.47 / 332.47 (3, 0) | 108.64 / 132.41 / 260.26 / 260.26 (4, 0) | 116.35 / 171.19 / 245.29 / 245.29 (5, 0) |
| adaptive | 96.55 / 125.93 / 213.68 / 391.70 (105, 0) | 103.97 / 211.47 / 406.56 / 557.66 (70, 0) | 100.96 / 141.89 / 251.10 / 280.19 (68, 0) | 115.14 / 129.93 / 217.65 / 221.21 (37, 0) |

### rc22-cell

| Line | Idle | Download | Upload | Recovery |
|---|---|---|---|---|
| a01 | 164.89 / 216.99 / 349.98 / 349.98 (19, 0) | 210.09 / 290.29 / 397.30 / 397.30 (10, 0) | 156.54 / 289.61 / 373.68 / 373.68 (4, 0) | 170.18 / 203.29 / 247.66 / 247.66 (4, 0) |
| a02 | 199.41 / 298.06 / 439.57 / 456.11 (20, 0) | 233.16 / 329.49 / 513.25 / 513.25 (10, 0) | 229.38 / 304.97 / 396.48 / 396.48 (8, 0) | 174.74 / 219.05 / 279.69 / 279.69 (5, 0) |
| a03 | 140.02 / 169.96 / 236.75 / 236.75 (19, 0) | 216.60 / 313.18 / 583.37 / 583.37 (8, 0) | 211.79 / 343.04 / 481.39 / 481.39 (6, 0) | 146.84 / 173.52 / 212.22 / 212.22 (5, 0) |
| a04 | 172.71 / 228.94 / 381.81 / 381.81 (18, 0) | 257.56 / 272.35 / 321.25 / 321.25 (8, 0) | 312.23 / 392.89 / 497.77 / 497.77 (8, 0) | 193.29 / 225.88 / 247.56 / 247.56 (5, 0) |
| a05 | 161.08 / 200.79 / 308.07 / 308.07 (19, 0) | 192.13 / 276.13 / 461.01 / 461.01 (10, 0) | 257.30 / 326.88 / 510.67 / 510.67 (5, 0) | 181.15 / 200.40 / 220.26 / 220.26 (6, 0) |
| a06 | 163.96 / 190.08 / 268.45 / 268.45 (19, 0) | 210.08 / 372.93 / 542.00 / 542.00 (10, 0) | 214.58 / 509.91 / 919.70 / 919.70 (6, 0) | 208.11 / 223.97 / 335.53 / 335.53 (5, 0) |
| a09 | 177.00 / 222.08 / 296.70 / 296.70 (18, 0) | 176.26 / 319.91 / 452.46 / 452.46 (12, 0) | 217.31 / 355.16 / 616.99 / 616.99 (6, 0) | 167.03 / 186.42 / 341.30 / 341.30 (5, 0) |
| a10 | 155.39 / 189.47 / 600.93 / 600.93 (18, 0) | 160.60 / 285.53 / 407.35 / 407.35 (12, 0) | 234.28 / 298.23 / 393.87 / 393.87 (5, 0) | 181.39 / 220.72 / 268.77 / 268.77 (5, 0) |
| adaptive | 133.32 / 180.23 / 270.20 / 340.06 (153, 0) | 179.26 / 283.28 / 782.23 / 1373.13 (112, 0) | 204.81 / 313.24 / 485.51 / 644.59 (87, 0) | 148.33 / 187.64 / 263.50 / 306.44 (42, 0) |
