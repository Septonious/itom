# RC5 session evidence

[Investigation and decision](rc6-investigation.md) · [Trial register](rc6-results.md)

Only relative times, numbered slots and aggregate counters are included. Each session was processed separately.

## Selective forwarding
### Phone observations

Windows are seconds from the first phone startup event. Boundaries are inferred from the transfer counters. Measurements belong to the window in which the request started. The application probe in the phone log measures ingress. Speedtest uses its own remote endpoint. Pinned checks run opportunistically, so their small counts under load cannot establish a full per-account latency distribution. Times are milliseconds. Coarse clocks and the two-second snapshot interval preclude precise one-way attribution.

| Window | Scope | Replies / attempted | Min / median / p95 / max | Above 200 ms |
|---|---|---:|---:|---:|
| Idle 0–18 | adaptive path | 57 / 57 | 199.2 / 237.8 / 310.5 / 474.3 | 56 |
| Idle 0–18 | pinned | 102 / 102 | 209.4 / 261.4 / 402.9 / 526.7 | 102 |
| Idle 0–18 | ingress | 3 / 3 | 198.8 / 200.9 / 238.4 / 238.4 | 2 |
| Opening 18–41 | adaptive path | 90 / 90 | 205.5 / 234.1 / 312.8 / 396.3 | 90 |
| Opening 18–41 | pinned | 139 / 139 | 199.0 / 268.7 / 404.9 / 847.6 | 138 |
| Opening 18–41 | ingress | 4 / 4 | 205.1 / 212.4 / 260.5 / 260.5 | 4 |
| Download 41–59 | adaptive path | 72 / 72 | 218.4 / 304.8 / 415.7 / 960.1 | 72 |
| Download 41–59 | pinned | 10 / 10 | 221.0 / 291.6 / 396.7 / 396.7 | 10 |
| Download 41–59 | ingress | 3 / 3 | 292.5 / 310.8 / 318.9 / 318.9 | 3 |
| Transition 59–62 | adaptive path | 12 / 12 | 223.8 / 265.4 / 582.5 / 582.5 | 12 |
| Transition 59–62 | pinned | 6 / 6 | 244.9 / 280.4 / 374.5 / 374.5 | 6 |
| Transition 59–62 | ingress | 0 / 0 | — | 0 |
| Upload 62–80 | adaptive path | 71 / 71 | 216.6 / 309.8 / 414.2 / 542.5 | 71 |
| Upload 62–80 | pinned | 7 / 7 | 215.3 / 252.7 / 368.2 / 368.2 | 7 |
| Upload 62–80 | ingress | 3 / 3 | 289.3 / 406.8 / 413.5 / 413.5 | 3 |
| Recovery 80–92 | adaptive path | 39 / 39 | 207.4 / 236.7 / 323.4 / 990.0 | 39 |
| Recovery 80–92 | pinned | 66 / 66 | 211.4 / 264.6 / 400.0 / 1218.7 | 66 |
| Recovery 80–92 | ingress | 2 / 2 | 206.2 / 206.8 / 207.3 / 207.3 | 2 |
| Whole 0–92 | adaptive path | 341 / 341 | 199.2 / 253.4 / 397.3 / 990.0 | 340 |
| Whole 0–92 | pinned | 330 / 330 | 199.0 / 264.6 / 400.0 / 1218.7 | 329 |
| Whole 0–92 | ingress | 15 / 15 | 198.8 / 238.4 / 413.5 / 413.5 | 14 |

### Sender and receiver snapshots

Each cell gives min / median / p95 / max in ms across ready, allocated line observations. Absent and zero values are excluded here. A last observation or moving average may persist across adjacent snapshots. These observations can be correlated. Adding their percentiles would misrepresent the elapsed time. Server times use reported UTC relative to the phone without attempting a clock correction.

| Window | Endpoint | IMAP command | Mean CONTROL publication | Last interactive queue | Last interactive APPEND |
|---|---|---:|---:|---:|---:|
| Idle | Phone | 6.0 / 7.0 / 28.0 / 40.0 | 87.5 / 116.3 / 234.0 / 318.8 | 0.0 / 0.0 / 32.1 / 32.8 | 84.2 / 105.8 / 206.2 / 412.6 |
| Idle | Server | 1.0 / 2.0 / 31.0 / 54.0 | 80.4 / 103.9 / 121.8 / 126.4 | 0.0 / 0.0 / 32.1 / 120.7 | 78.3 / 102.3 / 148.8 / 195.3 |
| Opening | Phone | 5.0 / 7.0 / 25.0 / 37.0 | 89.2 / 108.8 / 149.4 / 169.8 | 0.0 / 0.0 / 29.3 / 115.9 | 79.8 / 104.5 / 160.6 / 314.3 |
| Opening | Server | 1.0 / 2.0 / 16.0 / 24.0 | 85.0 / 103.2 / 131.4 / 142.9 | 0.0 / 0.0 / 25.9 / 28.3 | 76.3 / 99.2 / 171.6 / 220.4 |
| Download | Phone | 5.0 / 7.0 / 13.0 / 30.0 | 90.8 / 155.7 / 182.6 / 203.4 | 0.0 / 0.0 / 403.5 / 1811.0 | 84.5 / 148.1 / 242.6 / 259.3 |
| Download | Server | 1.0 / 2.0 / 6.0 / 31.0 | 81.1 / 105.8 / 137.4 / 154.5 | 0.0 / 0.0 / 29.1 / 92.6 | 76.7 / 100.2 / 191.5 / 250.2 |
| Transition | Phone | 6.0 / 7.0 / 16.0 / 16.0 | 105.0 / 124.0 / 161.2 / 161.2 | 0.0 / 0.0 / 182.3 / 182.3 | 81.2 / 100.9 / 294.1 / 294.1 |
| Transition | Server | 1.0 / 2.0 / 12.0 / 12.0 | 82.4 / 109.0 / 149.2 / 149.2 | 0.0 / 0.0 / 31.6 / 31.6 | 77.4 / 96.5 / 186.6 / 186.6 |
| Upload | Phone | 5.0 / 6.0 / 32.0 / 50.0 | 99.0 / 140.1 / 189.8 / 221.2 | 0.0 / 0.0 / 755.3 / 990.4 | 85.1 / 131.9 / 251.3 / 307.8 |
| Upload | Server | 1.0 / 2.0 / 20.0 / 37.0 | 83.6 / 104.3 / 134.4 / 156.0 | 0.0 / 0.0 / 236.7 / 464.3 | 77.4 / 98.4 / 153.3 / 368.6 |
| Recovery | Phone | 6.0 / 7.0 / 22.0 / 29.0 | 90.4 / 115.2 / 146.2 / 156.1 | 0.0 / 0.0 / 29.1 / 30.1 | 87.1 / 103.4 / 137.4 / 203.1 |
| Recovery | Server | 1.0 / 2.0 / 22.0 / 26.0 | 84.9 / 101.9 / 120.4 / 121.9 | 0.0 / 0.0 / 26.2 / 26.9 | 81.1 / 99.5 / 137.4 / 195.4 |
| Whole | Phone | 5.0 / 7.0 / 25.0 / 50.0 | 87.5 / 127.5 / 176.0 / 318.8 | 0.0 / 0.0 / 115.9 / 1811.0 | 79.8 / 109.1 / 225.5 / 412.6 |
| Whole | Server | 1.0 / 2.0 / 19.0 / 54.0 | 80.4 / 104.1 / 129.0 / 156.0 | 0.0 / 0.0 / 32.3 / 464.3 | 76.3 / 99.9 / 157.1 / 368.6 |

### Pinned observations by account

Anonymous slots are numbered in sorted trace order. A dash means no replies. Counts for each phase are included before each distribution.

| Slot | Whole session | Download | Upload |
|---|---:|---:|---:|
| 01 | 47 · 223.4 / 278.7 / 402.9 / 847.6 | 1 · 324.1 / 324.1 / 324.1 / 324.1 | 2 · 260.9 / 275.7 / 290.5 / 290.5 |
| 02 | 42 · 288.3 / 332.5 / 426.4 / 462.9 | 1 · 348.9 / 348.9 / 348.9 / 348.9 | 1 · 368.2 / 368.2 / 368.2 / 368.2 |
| 03 | 35 · 209.4 / 229.4 / 312.4 / 343.8 | 1 · 221.0 / 221.0 / 221.0 / 221.0 | 1 · 225.6 / 225.6 / 225.6 / 225.6 |
| 04 | 41 · 244.8 / 262.6 / 343.6 / 396.7 | 2 · 246.0 / 321.4 / 396.7 / 396.7 | 0 · — |
| 05 | 45 · 232.4 / 315.6 / 495.6 / 596.5 | 1 · 395.3 / 395.3 / 395.3 / 395.3 | 1 · 232.4 / 232.4 / 232.4 / 232.4 |
| 06 | 35 · 241.7 / 260.7 / 339.9 / 347.7 | 1 · 259.2 / 259.2 / 259.2 / 259.2 | 0 · — |
| 07 | 41 · 240.0 / 256.7 / 346.2 / 1218.7 | 1 · 248.3 / 248.3 / 248.3 / 248.3 | 1 · 252.7 / 252.7 / 252.7 / 252.7 |
| 08 | 44 · 199.0 / 228.9 / 326.7 / 381.1 | 2 · 223.7 / 302.4 / 381.1 / 381.1 | 1 · 215.3 / 215.3 / 215.3 / 215.3 |

## Direct connection
### Phone observations

Windows are seconds from the first phone startup event. Boundaries are inferred from the transfer counters. Measurements belong to the window in which the request started. The application probe in the phone log measures ingress. Speedtest uses its own remote endpoint. Pinned checks run opportunistically, so their small counts under load cannot establish a full per-account latency distribution. Times are milliseconds. Coarse clocks and the two-second snapshot interval preclude precise one-way attribution.

| Window | Scope | Replies / attempted | Min / median / p95 / max | Above 200 ms |
|---|---|---:|---:|---:|
| Idle 0–10 | adaptive path | 26 / 26 | 193.2 / 243.6 / 386.8 / 426.7 | 24 |
| Idle 0–10 | pinned | 29 / 29 | 200.2 / 288.1 / 357.9 / 366.4 | 29 |
| Idle 0–10 | ingress | 2 / 2 | 224.7 / 233.9 / 243.1 / 243.1 | 2 |
| Opening 10–32 | adaptive path | 84 / 84 | 198.0 / 230.9 / 300.1 / 375.2 | 82 |
| Opening 10–32 | pinned | 128 / 128 | 191.6 / 255.6 / 358.0 / 520.3 | 126 |
| Opening 10–32 | ingress | 3 / 3 | 212.4 / 227.1 / 233.1 / 233.1 | 3 |
| Download 32–50 | adaptive path | 72 / 72 | 198.2 / 353.7 / 671.9 / 817.4 | 71 |
| Download 32–50 | pinned | 3 / 3 | 198.2 / 242.4 / 243.8 / 243.8 | 2 |
| Download 32–50 | ingress | 3 / 3 | 339.7 / 359.9 / 450.6 / 450.6 | 3 |
| Transition 50–53 | adaptive path | 12 / 12 | 204.2 / 249.1 / 297.3 / 297.3 | 12 |
| Transition 50–53 | pinned | 16 / 16 | 206.6 / 240.9 / 342.1 / 342.1 | 16 |
| Transition 50–53 | ingress | 1 / 1 | 228.0 / 228.0 / 228.0 / 228.0 | 1 |
| Upload 53–71 | adaptive path | 72 / 72 | 203.9 / 280.5 / 428.4 / 630.6 | 72 |
| Upload 53–71 | pinned | 11 / 11 | 216.9 / 244.5 / 339.5 / 339.5 | 11 |
| Upload 53–71 | ingress | 3 / 3 | 263.7 / 271.0 / 384.3 / 384.3 | 3 |
| Recovery 71–81 | adaptive path | 31 / 31 | 205.9 / 235.2 / 280.4 / 289.2 | 31 |
| Recovery 71–81 | pinned | 53 / 53 | 195.6 / 269.8 / 380.6 / 449.9 | 52 |
| Recovery 71–81 | ingress | 1 / 1 | 266.0 / 266.0 / 266.0 / 266.0 | 1 |
| Whole 0–81 | adaptive path | 297 / 297 | 193.2 / 261.5 / 450.2 / 817.4 | 292 |
| Whole 0–81 | pinned | 240 / 240 | 191.6 / 256.8 / 357.9 / 520.3 | 236 |
| Whole 0–81 | ingress | 13 / 13 | 212.4 / 263.7 / 450.6 / 450.6 | 13 |

### Sender and receiver snapshots

Each cell gives min / median / p95 / max in ms across ready, allocated line observations. Absent and zero values are excluded here. A last observation or moving average may persist across adjacent snapshots. These observations can be correlated. Adding their percentiles would misrepresent the elapsed time. Server times use reported UTC relative to the phone without attempting a clock correction.

| Window | Endpoint | IMAP command | Mean CONTROL publication | Last interactive queue | Last interactive APPEND |
|---|---|---:|---:|---:|---:|
| Idle | Phone | 5.0 / 7.0 / 9.0 / 9.0 | 105.7 / 133.2 / 189.1 / 190.9 | 0.0 / 0.1 / 32.8 / 33.0 | 90.2 / 116.6 / 216.9 / 219.5 |
| Idle | Server | 2.0 / 2.0 / 6.0 / 15.0 | 93.0 / 131.6 / 155.8 / 186.5 | 0.0 / 0.0 / 51.9 / 785.7 | 84.3 / 110.0 / 155.9 / 195.3 |
| Opening | Phone | 5.0 / 7.0 / 17.0 / 28.0 | 97.4 / 117.7 / 154.1 / 158.5 | 0.0 / 0.0 / 30.8 / 31.6 | 89.1 / 114.6 / 189.4 / 226.6 |
| Opening | Server | 2.0 / 2.0 / 9.0 / 27.0 | 90.5 / 110.1 / 147.8 / 159.1 | 0.0 / 0.0 / 28.6 / 131.0 | 83.2 / 105.4 / 178.5 / 200.8 |
| Download | Phone | 5.0 / 7.0 / 58.0 / 118.0 | 130.1 / 199.3 / 337.3 / 418.0 | 0.0 / 0.0 / 3873.2 / 9570.8 | 98.5 / 191.5 / 351.2 / 815.5 |
| Download | Server | 2.0 / 2.0 / 60.0 / 114.0 | 90.1 / 132.0 / 217.8 / 258.9 | 0.0 / 0.1 / 199.3 / 622.7 | 83.8 / 128.1 / 273.0 / 318.8 |
| Transition | Phone | 7.0 / 8.0 / 11.0 / 11.0 | 117.1 / 146.6 / 191.4 / 191.4 | 0.0 / 16.1 / 103.8 / 103.8 | 102.0 / 117.3 / 294.8 / 294.8 |
| Transition | Server | 2.0 / 2.0 / 6.0 / 6.0 | 92.8 / 107.0 / 186.3 / 186.3 | 0.0 / 30.4 / 31.0 / 31.0 | 86.2 / 102.5 / 142.9 / 142.9 |
| Upload | Phone | 5.0 / 6.0 / 13.0 / 19.0 | 107.8 / 153.5 / 202.3 / 230.8 | 0.0 / 0.0 / 1071.4 / 3093.1 | 87.7 / 146.5 / 238.9 / 335.2 |
| Upload | Server | 2.0 / 2.0 / 12.0 / 32.0 | 88.8 / 111.0 / 159.9 / 182.3 | 0.0 / 0.0 / 232.0 / 472.9 | 82.2 / 105.1 / 156.0 / 179.6 |
| Recovery | Phone | 5.0 / 7.0 / 14.0 / 27.0 | 103.3 / 127.1 / 158.2 / 173.1 | 0.0 / 0.0 / 32.4 / 32.9 | 88.4 / 110.8 / 180.5 / 241.7 |
| Recovery | Server | 2.0 / 2.0 / 6.0 / 13.0 | 91.9 / 110.1 / 139.3 / 142.3 | 0.0 / 0.0 / 28.6 / 29.5 | 86.8 / 106.8 / 167.3 / 202.1 |
| Whole | Phone | 5.0 / 7.0 / 17.0 / 118.0 | 97.4 / 142.7 / 235.5 / 418.0 | 0.0 / 0.0 / 918.2 / 9570.8 | 87.7 / 134.7 / 252.6 / 815.5 |
| Whole | Server | 2.0 / 2.0 / 12.0 / 114.0 | 88.8 / 113.5 / 180.8 / 258.9 | 0.0 / 0.0 / 76.6 / 785.7 | 82.2 / 109.0 / 198.7 / 318.8 |

### Pinned observations by account

Anonymous slots are numbered in sorted trace order. A dash means no replies. Counts for each phase are included before each distribution.

| Slot | Whole session | Download | Upload |
|---|---:|---:|---:|
| 01 | 26 · 195.6 / 222.2 / 375.2 / 449.9 | 0 · — | 0 · — |
| 02 | 30 · 281.4 / 311.5 / 450.2 / 520.3 | 0 · — | 0 · — |
| 03 | 32 · 198.2 / 222.9 / 281.5 / 312.7 | 1 · 198.2 / 198.2 / 198.2 / 198.2 | 2 · 216.9 / 225.8 / 234.7 / 234.7 |
| 04 | 29 · 236.2 / 262.8 / 342.1 / 358.9 | 1 · 243.8 / 243.8 / 243.8 / 243.8 | 2 · 284.1 / 294.6 / 305.0 / 305.0 |
| 05 | 33 · 225.1 / 245.5 / 327.9 / 356.3 | 1 · 242.4 / 242.4 / 242.4 / 242.4 | 1 · 226.1 / 226.1 / 226.1 / 226.1 |
| 06 | 32 · 240.2 / 275.7 / 342.2 / 354.2 | 0 · — | 2 · 260.7 / 300.1 / 339.5 / 339.5 |
| 07 | 31 · 234.6 / 263.4 / 366.4 / 380.6 | 0 · — | 2 · 244.5 / 251.4 / 258.3 / 258.3 |
| 08 | 27 · 191.6 / 234.7 / 340.6 / 357.9 | 0 · — | 2 · 217.0 / 226.7 / 236.5 / 236.5 |
