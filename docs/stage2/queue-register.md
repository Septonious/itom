# Stage II queue experiments and quiet reader results

See the [study](queue-study.md) for definitions and provenance. All rates use verified application Mbps. All RTT entries give minimum / median / nearest-rank p95 / maximum in milliseconds (replies, lost, replies above 200 ms). A dash indicates a clock outside its scheduled phase. Skipped opportunities have no RTT. A veto counts each failed check, including each pinned path. Each run used a direct route and eight granted accounts. Command counts cover the entire run, whose duration varies with service. The fixture counts POLL callbacks inside commands. They are not additional client requests.

| Capture | Worker | Down | Up | SELECT | IDLE | POLL | FETCH | DATA APPEND | Vetoes |
|---|---|---:|---:|---:|---:|---:|---:|---:|---:|
| rc22-cell | stock | 18.19 | 28.89 | 24722 | 25389 | 125170 | 93350 | 838 | 7 |
| rc22-cell | flight | 14.07 | 27.21 | 27186 | 28111 | 140303 | 105047 | 1028 | 3 |
| rc22-cell | burst | 23.40 | 29.26 | 22708 | 24225 | 124626 | 92326 | 2178 | 2 |
| rc22-cell | drain | 18.44 | 29.79 | 25900 | 26603 | 130591 | 97424 | 886 | 6 |
| rc22-home | stock | 124.11 | 124.25 | 23045 | 25309 | 128234 | 94113 | 2252 | 1 |
| rc22-home | idle | 119.31 | 120.16 | 9379 | 11237 | 113743 | 93902 | 2109 | 1 |
| rc22-cell | early | 13.56 | 27.38 | 29636 | 30564 | 151861 | 113738 | 1035 | 2 |
| rc22-cell | pair | 22.59 | 25.17 | 25230 | 26299 | 129899 | 96508 | 1229 | 1 |
| rc22-cell | earlyround | 14.49 | 29.23 | 11936 | 12746 | 129640 | 109486 | 1017 | 2 |
| rc22-cell | paced | 21.12 | 30.19 | 10374 | 11432 | 114475 | 95945 | 1269 | 5 |
| rc22-cell | bounded | 16.22 | 28.62 | 11198 | 11917 | 120520 | 101609 | 925 | 4 |
| rc22-cell | paired | 16.56 | 27.95 | 11004 | 12047 | 120786 | 101427 | 1217 | 1 |
| rc22-cell | paired+2 | 17.26 | 29.75 | 10435 | 11503 | 114719 | 96175 | 1200 | 2 |
| rc22-cell | final | 15.25 | 29.96 | 11027 | 12138 | 121636 | 102195 | 1231 | 3 |
| rc22-home | final | 85.17 | 126.52 | 10065 | 11799 | 115372 | 95106 | 1969 | 1 |

## rc22-cell · stock

Grant a01, a02, a03, a04, a05, a06, a09, a10. Skipped adaptive / pinned opportunities and dropped records were 2/200/0.

Additional FETCH delays were applied to 13081 phone and 20483 server commands. The writer used 1906 phone and 2727 server observations.

The download sink verified 64,649,216 bytes in 28.43 seconds. Largest receiver gap after ramp was 886.9 ms.

The upload sink verified 65,142,784 bytes in 18.04 seconds. Largest receiver gap after ramp was 176.6 ms.

Phone recorded 1/50 snapshots under a control hold and 10/50 with the shared queue guard. Largest observed early recovery count was 0. Estimated empty control FETCH per second was 123.

Server recorded 8/75 snapshots under a control hold and 11/75 with the shared queue guard. Largest observed early recovery count was 0. Estimated empty control FETCH per second was 583.

Vetoed by udp/upload median above 400 ms, paths/upload/a01 median above 400 ms, paths/upload/a02 median above 400 ms, paths/upload/a03 median above 400 ms, paths/upload/a04 median above 400 ms, paths/upload/a06 median above 400 ms, paths/upload/adaptive median above 400 ms.

| Clock | Idle | Download | Upload | Recovery |
|---|---|---|---|---|
| Application | 131.50 / 176.41 / 248.70 / 298.40 (89, 0, 12) | 151.06 / 251.48 / 413.64 / 840.61 (101, 0, 82) | 177.33 / 369.08 / 632.75 / 1068.80 (45, 0, 44) | 143.75 / 176.43 / 198.91 / 199.06 (24, 0, 0) |
| UDP | — | 167.76 / 282.48 / 873.17 / 1210.83 (1350, 0, 1224) | 191.92 / 435.52 / 656.99 / 1044.65 (720, 0, 714) | — |
| adaptive | 139.28 / 179.76 / 254.94 / 360.38 (153, 0, 33) | 165.90 / 266.03 / 620.45 / 992.27 (113, 0, 103) | 212.07 / 415.86 / 693.59 / 1050.29 (73, 0, 73) | 151.19 / 189.29 / 265.32 / 289.79 (42, 0, 11) |
| a01 | 154.95 / 228.19 / 374.68 / 426.30 (22, 0, 18) | 192.78 / 273.27 / 400.71 / 400.71 (11, 0, 10) | 219.64 / 401.42 / 522.68 / 522.68 (5, 0, 5) | 196.91 / 232.11 / 289.27 / 289.27 (5, 0, 3) |
| a02 | 206.50 / 312.78 / 444.18 / 446.17 (20, 0, 20) | 235.44 / 365.38 / 382.54 / 382.54 (12, 0, 12) | 285.49 / 521.19 / 560.27 / 560.27 (4, 0, 4) | 182.00 / 218.74 / 271.86 / 271.86 (5, 0, 4) |
| a03 | 142.32 / 176.63 / 271.75 / 271.75 (18, 0, 4) | 214.35 / 284.36 / 345.21 / 345.21 (9, 0, 9) | 202.22 / 417.89 / 604.45 / 604.45 (4, 0, 4) | 170.49 / 181.34 / 230.24 / 230.24 (5, 0, 1) |
| a04 | 175.47 / 232.46 / 304.83 / 304.83 (18, 0, 15) | 195.22 / 327.86 / 419.37 / 419.37 (9, 0, 8) | 221.28 / 411.39 / 667.25 / 667.25 (5, 0, 5) | 195.14 / 214.88 / 241.72 / 241.72 (5, 0, 4) |
| a05 | 166.89 / 202.48 / 280.90 / 280.90 (18, 0, 10) | 166.63 / 283.76 / 417.83 / 417.83 (7, 0, 5) | 219.24 / 235.91 / 245.57 / 245.57 (3, 0, 3) | 171.73 / 199.56 / 231.55 / 231.55 (5, 0, 2) |
| a06 | 162.74 / 202.76 / 319.00 / 319.00 (18, 0, 9) | 247.82 / 317.26 / 981.52 / 981.52 (10, 0, 10) | 339.04 / 538.78 / 661.61 / 661.61 (5, 0, 5) | 165.20 / 226.84 / 258.89 / 258.89 (6, 0, 5) |
| a09 | 171.23 / 212.14 / 308.37 / 308.37 (18, 0, 14) | 192.69 / 263.66 / 357.35 / 357.35 (10, 0, 9) | 216.88 / 323.14 / 744.61 / 744.61 (7, 0, 7) | 152.22 / 196.30 / 353.75 / 353.75 (6, 0, 3) |
| a10 | 154.50 / 204.75 / 345.09 / 345.09 (18, 0, 9) | 198.05 / 256.99 / 408.86 / 408.86 (10, 0, 9) | 191.24 / 360.93 / 549.96 / 549.96 (5, 0, 4) | 193.93 / 235.62 / 285.33 / 285.33 (5, 0, 4) |

First echo after TLS setup was 159.49 / 327.59 / 488.28 / 489.52 (32, 0, 31).

## rc22-cell · flight

Grant a01, a02, a03, a04, a05, a06, a09, a10. Skipped adaptive / pinned opportunities and dropped records were 1/191/0.

Additional FETCH delays were applied to 13663 phone and 20355 server commands. The writer used 1926 phone and 2778 server observations.

The download sink verified 68,450,304 bytes in 38.92 seconds. Largest receiver gap after ramp was 826.4 ms.

The upload sink verified 59,834,368 bytes in 17.59 seconds. Largest receiver gap after ramp was 232.0 ms.

Phone recorded 5/54 snapshots under a control hold and 7/54 with the shared queue guard. Largest observed early recovery count was 0. Estimated empty control FETCH per second was 133.

Server recorded 5/55 snapshots under a control hold and 6/55 with the shared queue guard. Largest observed early recovery count was 0. Estimated empty control FETCH per second was 593.

Vetoed by paths/upload/a04 median above 400 ms, paths/upload/a05 median above 400 ms, paths/upload/a06 median above 400 ms.

| Clock | Idle | Download | Upload | Recovery |
|---|---|---|---|---|
| Application | 137.94 / 174.41 / 241.70 / 272.38 (88, 0, 16) | 157.88 / 248.66 / 371.20 / 978.07 (141, 0, 123) | 180.54 / 306.88 / 707.16 / 805.93 (53, 0, 49) | 135.24 / 176.97 / 211.64 / 230.49 (24, 0, 4) |
| UDP | — | 153.94 / 266.06 / 862.46 / 1730.77 (1350, 0, 1144) | 163.00 / 332.30 / 805.76 / 964.68 (720, 0, 676) | — |
| adaptive | 130.85 / 184.01 / 252.00 / 295.71 (152, 0, 40) | 146.94 / 280.49 / 505.64 / 844.58 (155, 0, 130) | 165.12 / 304.45 / 713.25 / 1042.60 (70, 0, 67) | 145.70 / 182.26 / 264.67 / 316.45 (43, 0, 11) |
| a01 | 172.27 / 214.60 / 353.55 / 408.27 (20, 0, 14) | 199.85 / 274.53 / 378.77 / 378.77 (17, 0, 16) | 166.50 / 274.05 / 448.86 / 448.86 (8, 0, 7) | 178.96 / 213.66 / 234.09 / 234.09 (5, 0, 3) |
| a02 | 218.98 / 303.79 / 511.96 / 511.96 (18, 0, 18) | 203.17 / 270.29 / 430.20 / 430.20 (17, 0, 17) | 296.75 / 356.68 / 479.45 / 479.45 (7, 0, 7) | 182.68 / 214.03 / 300.41 / 300.41 (5, 0, 4) |
| a03 | 144.17 / 176.78 / 243.22 / 243.22 (19, 0, 4) | 165.70 / 251.46 / 1002.01 / 1002.01 (16, 0, 13) | 216.09 / 256.16 / 357.65 / 357.65 (4, 0, 4) | 170.05 / 212.65 / 225.72 / 225.72 (5, 0, 3) |
| a04 | 183.62 / 252.74 / 314.33 / 314.33 (18, 0, 15) | 241.89 / 287.24 / 609.26 / 609.26 (12, 0, 12) | 234.96 / 414.21 / 530.48 / 530.48 (6, 0, 6) | 192.38 / 205.01 / 385.08 / 385.08 (6, 0, 4) |
| a05 | 168.03 / 202.31 / 295.41 / 295.41 (18, 0, 9) | 164.29 / 245.85 / 364.28 / 364.28 (14, 0, 10) | 230.35 / 411.53 / 629.95 / 629.95 (4, 0, 4) | 161.68 / 183.54 / 203.84 / 203.84 (6, 0, 1) |
| a06 | 148.50 / 201.12 / 260.50 / 260.50 (18, 0, 10) | 215.80 / 324.78 / 578.33 / 578.33 (18, 0, 18) | 237.74 / 409.91 / 755.12 / 755.12 (4, 0, 4) | 208.09 / 232.34 / 310.29 / 310.29 (5, 0, 5) |
| a09 | 177.78 / 225.87 / 349.71 / 349.71 (18, 0, 14) | 177.55 / 266.52 / 464.87 / 464.87 (12, 0, 11) | 293.46 / 301.99 / 364.88 / 364.88 (5, 0, 5) | 184.95 / 197.37 / 354.47 / 354.47 (5, 0, 2) |
| a10 | 150.48 / 204.09 / 365.72 / 365.72 (18, 0, 12) | 153.11 / 244.36 / 332.63 / 332.63 (14, 0, 12) | 219.77 / 330.94 / 541.19 / 541.19 (5, 0, 5) | 182.81 / 235.74 / 285.72 / 285.72 (5, 0, 3) |

First echo after TLS setup was 148.89 / 257.05 / 350.70 / 352.26 (32, 0, 21).

## rc22-cell · burst

Grant a01, a02, a03, a04, a05, a06, a09, a10. Skipped adaptive / pinned opportunities and dropped records were 1/190/0.

Additional FETCH delays were applied to 13013 phone and 20452 server commands. The writer used 1953 phone and 2951 server observations.

The download sink verified 76,445,696 bytes in 26.14 seconds. Largest receiver gap after ramp was 654.4 ms.

The upload sink verified 67,043,328 bytes in 18.33 seconds. Largest receiver gap after ramp was 248.2 ms.

Phone recorded 5/49 snapshots under a control hold and 7/49 with the shared queue guard. Largest observed early recovery count was 0. Estimated empty control FETCH per second was 121.

Server recorded 5/49 snapshots under a control hold and 8/49 with the shared queue guard. Largest observed early recovery count was 0. Estimated empty control FETCH per second was 585.

Vetoed by paths/upload/a04 median above 400 ms, paths/upload/a06 median above 400 ms.

| Clock | Idle | Download | Upload | Recovery |
|---|---|---|---|---|
| Application | 143.35 / 172.69 / 231.44 / 315.86 (89, 0, 10) | 167.32 / 265.56 / 443.79 / 1252.35 (88, 0, 82) | 172.01 / 323.10 / 520.98 / 663.87 (55, 0, 51) | 153.40 / 172.51 / 196.76 / 196.82 (24, 0, 0) |
| UDP | — | 151.73 / 297.02 / 904.07 / 1476.48 (1350, 0, 1184) | 171.40 / 371.38 / 582.80 / 1030.55 (720, 0, 693) | — |
| adaptive | 126.59 / 182.26 / 294.62 / 405.73 (153, 0, 43) | 154.32 / 301.40 / 633.00 / 1286.03 (104, 0, 96) | 179.78 / 354.87 / 515.78 / 920.22 (73, 0, 71) | 152.28 / 186.34 / 291.46 / 342.01 (42, 0, 12) |
| a01 | 170.76 / 217.94 / 409.79 / 413.17 (20, 0, 13) | 185.99 / 286.21 / 456.01 / 456.01 (12, 0, 11) | 210.45 / 351.04 / 510.49 / 510.49 (7, 0, 7) | 172.17 / 208.27 / 222.68 / 222.68 (5, 0, 3) |
| a02 | 224.08 / 314.13 / 629.92 / 629.92 (19, 0, 19) | 221.80 / 315.78 / 393.67 / 393.67 (9, 0, 9) | 286.63 / 372.65 / 508.48 / 508.48 (8, 0, 8) | 209.59 / 221.03 / 273.30 / 273.30 (5, 0, 5) |
| a03 | 150.12 / 182.04 / 251.54 / 251.54 (19, 0, 4) | 164.78 / 220.20 / 273.50 / 273.50 (5, 0, 4) | 281.88 / 319.82 / 583.93 / 583.93 (7, 0, 7) | 156.21 / 187.96 / 226.46 / 226.46 (5, 0, 2) |
| a04 | 176.59 / 238.88 / 362.84 / 362.84 (19, 0, 16) | 219.34 / 286.37 / 449.18 / 449.18 (8, 0, 8) | 235.55 / 413.67 / 539.91 / 539.91 (5, 0, 5) | 187.27 / 218.74 / 227.69 / 227.69 (5, 0, 4) |
| a05 | 168.79 / 212.51 / 438.52 / 438.52 (18, 0, 11) | 173.90 / 233.97 / 350.57 / 350.57 (8, 0, 5) | 195.00 / 260.68 / 566.02 / 566.02 (5, 0, 4) | 176.04 / 183.68 / 325.91 / 325.91 (6, 0, 2) |
| a06 | 145.61 / 213.65 / 265.33 / 265.33 (18, 0, 11) | 243.70 / 354.57 / 631.74 / 631.74 (9, 0, 9) | 277.67 / 451.75 / 478.26 / 478.26 (5, 0, 5) | 188.95 / 222.27 / 233.69 / 233.69 (6, 0, 4) |
| a09 | 188.92 / 223.82 / 302.12 / 302.12 (18, 0, 14) | 216.37 / 291.08 / 392.31 / 392.31 (7, 0, 7) | 229.91 / 370.40 / 461.57 / 461.57 (6, 0, 6) | 167.37 / 189.97 / 412.59 / 412.59 (5, 0, 1) |
| a10 | 169.88 / 201.80 / 368.84 / 368.84 (18, 0, 9) | 205.18 / 272.59 / 372.41 / 372.41 (9, 0, 9) | 240.63 / 388.86 / 642.43 / 642.43 (6, 0, 6) | 163.57 / 264.09 / 298.07 / 298.07 (5, 0, 3) |

First echo after TLS setup was 218.72 / 313.19 / 610.80 / 613.68 (32, 0, 32).

## rc22-cell · drain

Grant a01, a02, a03, a04, a05, a06, a09, a10. Skipped adaptive / pinned opportunities and dropped records were 1/214/0.

Additional FETCH delays were applied to 13052 phone and 20701 server commands. The writer used 1848 phone and 2733 server observations.

The download sink verified 67,401,728 bytes in 29.24 seconds. Largest receiver gap after ramp was 787.5 ms.

The upload sink verified 69,402,624 bytes in 18.64 seconds. Largest receiver gap after ramp was 198.5 ms.

Phone recorded 7/51 snapshots under a control hold and 6/51 with the shared queue guard. Largest observed early recovery count was 0. Estimated empty control FETCH per second was 124.

Server recorded 9/51 snapshots under a control hold and 9/51 with the shared queue guard. Largest observed early recovery count was 0. Estimated empty control FETCH per second was 592.

Vetoed by udp/upload median above 400 ms, paths/upload/a04 median above 400 ms, paths/upload/a06 median above 400 ms, paths/upload/a09 median above 400 ms, paths/upload/a10 median above 400 ms, paths/upload/adaptive median above 400 ms.

| Clock | Idle | Download | Upload | Recovery |
|---|---|---|---|---|
| Application | 133.54 / 172.89 / 221.11 / 244.67 (90, 0, 8) | 152.24 / 257.36 / 397.40 / 940.64 (102, 0, 87) | 192.34 / 397.33 / 753.78 / 935.85 (44, 0, 42) | 152.46 / 175.49 / 193.32 / 218.21 (24, 0, 1) |
| UDP | — | 147.69 / 274.04 / 919.42 / 1442.22 (1350, 0, 1187) | 167.08 / 480.05 / 947.98 / 1108.10 (720, 0, 701) | — |
| adaptive | 127.74 / 178.63 / 259.32 / 361.05 (153, 0, 37) | 160.16 / 272.63 / 692.09 / 1492.69 (118, 0, 102) | 193.27 / 473.91 / 1071.60 / 1299.08 (77, 0, 76) | 156.28 / 191.35 / 248.53 / 277.25 (43, 0, 18) |
| a01 | 156.29 / 216.23 / 349.48 / 431.71 (20, 0, 13) | 171.25 / 264.38 / 408.85 / 408.85 (13, 0, 11) | 293.87 / 293.87 / 293.87 / 293.87 (1, 0, 1) | 158.79 / 222.43 / 235.53 / 235.53 (6, 0, 5) |
| a02 | 201.02 / 290.20 / 437.90 / 491.41 (20, 0, 20) | 225.55 / 301.77 / 396.27 / 396.27 (14, 0, 14) | 287.62 / 373.44 / 459.25 / 459.25 (2, 0, 2) | 184.00 / 221.22 / 351.74 / 351.74 (6, 0, 4) |
| a03 | 142.36 / 176.92 / 199.52 / 202.52 (20, 0, 1) | 219.91 / 265.49 / 345.53 / 345.53 (12, 0, 12) | 214.05 / 386.93 / 541.67 / 541.67 (5, 0, 5) | 151.77 / 175.94 / 268.23 / 268.23 (5, 0, 1) |
| a04 | 196.38 / 226.48 / 296.59 / 296.59 (19, 0, 18) | 257.52 / 304.64 / 392.04 / 392.04 (8, 0, 8) | 271.88 / 408.34 / 591.80 / 591.80 (4, 0, 4) | 199.31 / 205.43 / 290.96 / 290.96 (5, 0, 4) |
| a05 | 165.03 / 202.40 / 274.15 / 274.15 (18, 0, 10) | 173.05 / 269.60 / 534.88 / 534.88 (9, 0, 8) | 229.12 / 256.81 / 641.55 / 641.55 (5, 0, 5) | 148.82 / 199.70 / 219.79 / 219.79 (5, 0, 2) |
| a06 | 148.89 / 197.18 / 268.05 / 268.05 (18, 0, 8) | 241.84 / 341.52 / 558.21 / 558.21 (9, 0, 9) | 272.89 / 534.63 / 925.60 / 925.60 (7, 0, 7) | 162.35 / 235.71 / 255.25 / 255.25 (5, 0, 4) |
| a09 | 174.66 / 214.06 / 299.36 / 299.36 (17, 0, 13) | 230.96 / 300.62 / 372.49 / 372.49 (11, 0, 11) | 270.31 / 504.49 / 925.44 / 925.44 (6, 0, 6) | 182.71 / 192.86 / 355.75 / 355.75 (5, 0, 1) |
| a10 | 158.47 / 208.03 / 353.01 / 353.01 (18, 0, 9) | 173.00 / 260.91 / 413.90 / 413.90 (13, 0, 11) | 220.87 / 476.83 / 678.81 / 678.81 (5, 0, 5) | 188.94 / 233.95 / 278.97 / 278.97 (2, 0, 1) |

First echo after TLS setup was 204.54 / 271.10 / 486.14 / 486.15 (32, 0, 32).

## rc22-home · stock

Grant a01, a02, a03, a04, a05, a06, a09, a10. Skipped adaptive / pinned opportunities and dropped records were 1/125/0.

Additional FETCH delays were applied to 23665 phone and 17101 server commands. The writer used 2687 phone and 2954 server observations.

The download sink verified 278,493,184 bytes in 17.95 seconds. Largest receiver gap after ramp was 114.4 ms.

The upload sink verified 257,687,552 bytes in 16.59 seconds. Largest receiver gap after ramp was 130.0 ms.

Phone recorded 0/37 snapshots under a control hold and 3/37 with the shared queue guard. Largest observed early recovery count was 0. Estimated empty control FETCH per second was 430.

Server recorded 0/38 snapshots under a control hold and 0/38 with the shared queue guard. Largest observed early recovery count was 0. Estimated empty control FETCH per second was 556.

Vetoed by paths/download/a04 median above 400 ms.

| Clock | Idle | Download | Upload | Recovery |
|---|---|---|---|---|
| Application | 94.97 / 126.81 / 224.85 / 405.25 (67, 0, 4) | 118.42 / 183.11 / 355.40 / 391.99 (70, 0, 29) | 112.46 / 167.09 / 233.61 / 332.37 (66, 0, 13) | 112.88 / 132.94 / 174.68 / 241.09 (24, 0, 1) |
| UDP | — | 112.57 / 236.40 / 408.08 / 846.82 (1350, 0, 968) | 105.92 / 155.96 / 272.45 / 378.87 (720, 0, 136) | — |
| adaptive | 99.83 / 132.64 / 252.08 / 417.37 (105, 0, 17) | 106.39 / 194.97 / 412.40 / 562.53 (71, 0, 33) | 105.43 / 139.96 / 260.04 / 333.55 (66, 0, 14) | 123.03 / 144.87 / 251.10 / 296.87 (39, 0, 4) |
| a01 | 136.39 / 219.47 / 670.84 / 670.84 (14, 0, 11) | 213.73 / 347.57 / 576.02 / 576.02 (7, 0, 7) | 123.60 / 210.17 / 513.38 / 513.38 (8, 0, 5) | 118.32 / 125.64 / 132.06 / 132.06 (5, 0, 0) |
| a02 | 142.74 / 214.05 / 491.63 / 491.63 (14, 0, 9) | 175.16 / 240.66 / 388.06 / 388.06 (6, 0, 5) | 176.91 / 208.65 / 280.10 / 280.10 (5, 0, 3) | 156.09 / 214.13 / 316.56 / 316.56 (5, 0, 3) |
| a03 | 102.31 / 128.13 / 354.85 / 354.85 (13, 0, 3) | 129.51 / 149.14 / 210.06 / 210.06 (5, 0, 1) | 108.50 / 127.64 / 375.60 / 375.60 (7, 0, 2) | 127.69 / 157.85 / 182.34 / 182.34 (4, 0, 0) |
| a04 | 144.03 / 191.74 / 592.87 / 592.87 (13, 0, 5) | 239.97 / 469.33 / 631.16 / 631.16 (6, 0, 6) | 157.14 / 211.80 / 298.03 / 298.03 (6, 0, 4) | 139.83 / 158.90 / 391.07 / 391.07 (5, 0, 2) |
| a05 | 126.76 / 187.00 / 504.71 / 504.71 (12, 0, 6) | 299.16 / 392.73 / 662.01 / 662.01 (6, 0, 6) | 134.65 / 176.42 / 305.48 / 305.48 (7, 0, 2) | 117.17 / 206.60 / 226.48 / 226.48 (5, 0, 4) |
| a06 | 111.68 / 130.16 / 248.51 / 248.51 (12, 0, 2) | 173.22 / 241.70 / 316.03 / 316.03 (4, 0, 3) | 129.21 / 156.48 / 250.67 / 250.67 (5, 0, 1) | 114.97 / 129.18 / 230.70 / 230.70 (5, 0, 1) |
| a09 | 121.73 / 189.52 / 330.29 / 330.29 (12, 0, 6) | 141.72 / 188.60 / 292.96 / 292.96 (6, 0, 2) | 127.56 / 205.89 / 406.84 / 406.84 (7, 0, 4) | 121.55 / 139.28 / 263.53 / 263.53 (5, 0, 2) |
| a10 | 108.24 / 170.01 / 254.92 / 254.92 (11, 0, 2) | 149.67 / 206.60 / 301.86 / 301.86 (6, 0, 3) | 111.66 / 156.82 / 283.32 / 283.32 (7, 0, 2) | 120.00 / 167.98 / 217.60 / 217.60 (5, 0, 2) |

First echo after TLS setup was 121.69 / 205.52 / 377.94 / 578.01 (32, 0, 22).

## rc22-home · idle

Grant a01, a02, a03, a04, a05, a06, a09, a10. Skipped adaptive / pinned opportunities and dropped records were 0/169/0.

Additional FETCH delays were applied to 23204 phone and 17322 server commands. The writer used 2673 phone and 2908 server observations.

The download sink verified 260,536,320 bytes in 17.47 seconds. Largest receiver gap after ramp was 110.9 ms.

The upload sink verified 247,463,936 bytes in 16.47 seconds. Largest receiver gap after ramp was 227.3 ms.

Phone recorded 0/37 snapshots under a control hold and 1/37 with the shared queue guard. Largest observed early recovery count was 0. Estimated empty control FETCH per second was 428.

Server recorded 0/37 snapshots under a control hold and 0/37 with the shared queue guard. Largest observed early recovery count was 0. Estimated empty control FETCH per second was 552.

Vetoed by paths/download/a04 median above 400 ms.

| Clock | Idle | Download | Upload | Recovery |
|---|---|---|---|---|
| Application | 100.90 / 129.99 / 249.63 / 299.66 (67, 0, 5) | 109.82 / 177.51 / 373.30 / 427.87 (69, 0, 28) | 104.86 / 163.09 / 267.87 / 299.92 (66, 0, 14) | 117.21 / 130.59 / 283.98 / 310.63 (24, 0, 2) |
| UDP | — | 110.46 / 241.41 / 509.36 / 1089.65 (1350, 0, 940) | 102.06 / 151.93 / 266.98 / 414.60 (720, 0, 147) | — |
| adaptive | 99.43 / 131.86 / 250.31 / 381.02 (106, 0, 12) | 113.51 / 204.71 / 346.26 / 463.06 (70, 0, 37) | 104.48 / 135.68 / 264.84 / 301.11 (66, 0, 13) | 121.01 / 132.04 / 265.22 / 367.69 (39, 0, 4) |
| a01 | 131.84 / 249.19 / 699.38 / 699.38 (14, 0, 13) | 342.75 / 377.58 / 463.79 / 463.79 (4, 0, 4) | 105.27 / 181.61 / 471.27 / 471.27 (8, 0, 3) | 121.58 / 134.74 / 161.88 / 161.88 (5, 0, 0) |
| a02 | 144.41 / 223.44 / 426.96 / 426.96 (14, 0, 9) | 177.24 / 177.24 / 177.24 / 177.24 (1, 0, 0) | 152.69 / 304.19 / 355.71 / 355.71 (3, 0, 2) | 159.34 / 213.03 / 225.82 / 225.82 (5, 0, 3) |
| a03 | 101.38 / 126.37 / 297.44 / 297.44 (14, 0, 2) | 120.94 / 149.32 / 164.16 / 164.16 (4, 0, 0) | 104.09 / 128.36 / 289.04 / 289.04 (7, 0, 2) | 117.29 / 148.13 / 166.07 / 166.07 (5, 0, 0) |
| a04 | 136.27 / 207.31 / 377.99 / 377.99 (14, 0, 7) | 286.01 / 456.22 / 663.99 / 663.99 (6, 0, 6) | 158.10 / 216.48 / 275.33 / 275.33 (6, 0, 4) | 133.74 / 153.05 / 156.90 / 156.90 (4, 0, 0) |
| a05 | 139.93 / 215.39 / 465.93 / 465.93 (13, 0, 7) | 275.87 / 341.60 / 459.20 / 459.20 (4, 0, 4) | 122.50 / 206.56 / 402.12 / 402.12 (6, 0, 3) | 127.87 / 264.93 / 416.70 / 416.70 (4, 0, 3) |
| a06 | 115.30 / 133.46 / 236.47 / 236.47 (12, 0, 2) | 192.78 / 241.43 / 290.08 / 290.08 (2, 0, 1) | 127.35 / 149.03 / 261.78 / 261.78 (5, 0, 1) | 125.05 / 136.76 / 316.47 / 316.47 (5, 0, 1) |
| a09 | 124.69 / 181.37 / 330.25 / 330.25 (12, 0, 4) | 167.78 / 167.78 / 167.78 / 167.78 (1, 0, 0) | 139.57 / 184.98 / 270.81 / 270.81 (8, 0, 2) | 120.90 / 142.50 / 282.75 / 282.75 (5, 0, 1) |
| a10 | 113.71 / 174.99 / 244.66 / 244.66 (12, 0, 4) | 203.18 / 251.42 / 299.66 / 299.66 (2, 0, 2) | 116.77 / 123.56 / 182.91 / 182.91 (5, 0, 0) | 124.71 / 205.33 / 301.33 / 301.33 (5, 0, 3) |

First echo after TLS setup was 160.77 / 250.13 / 346.91 / 352.57 (32, 0, 25).

## rc22-cell · early

Grant a01, a02, a03, a04, a05, a06, a09, a10. Skipped adaptive / pinned opportunities and dropped records were 3/201/0.

Additional FETCH delays were applied to 13441 phone and 20380 server commands. The writer used 1923 phone and 2719 server observations.

The download sink verified 73,693,184 bytes in 43.49 seconds. Largest receiver gap after ramp was 407.1 ms.

The upload sink verified 71,958,528 bytes in 21.03 seconds. Largest receiver gap after ramp was 271.7 ms.

Phone recorded 4/59 snapshots under a control hold and 3/59 with the shared queue guard. Largest observed early recovery count was 0. Estimated empty control FETCH per second was 134.

Server runtime trace missing. Exclude from paired trace conclusions.

Vetoed by paths/upload/a05 median above 400 ms, paths/upload/a06 median above 400 ms.

| Clock | Idle | Download | Upload | Recovery |
|---|---|---|---|---|
| Application | 141.06 / 173.99 / 251.60 / 372.60 (88, 0, 17) | 160.32 / 252.90 / 364.44 / 1023.28 (163, 0, 149) | 164.43 / 307.38 / 573.45 / 706.24 (65, 0, 58) | 147.24 / 178.31 / 201.78 / 207.45 (24, 0, 5) |
| UDP | — | 148.56 / 246.53 / 891.00 / 1187.84 (1350, 0, 1134) | 152.34 / 344.22 / 683.07 / 850.51 (720, 0, 665) | — |
| adaptive | 130.10 / 183.14 / 266.13 / 361.42 (153, 0, 48) | 155.21 / 268.96 / 476.21 / 1100.68 (174, 0, 159) | 147.58 / 333.83 / 626.92 / 904.86 (87, 0, 84) | 155.66 / 191.87 / 278.42 / 352.58 (42, 0, 17) |
| a01 | 167.90 / 224.95 / 327.00 / 428.45 (20, 0, 14) | 186.14 / 292.90 / 624.89 / 624.89 (18, 0, 16) | 280.08 / 342.87 / 500.98 / 500.98 (8, 0, 8) | 168.90 / 239.38 / 281.21 / 281.21 (5, 0, 4) |
| a02 | 192.56 / 293.13 / 587.91 / 587.91 (19, 0, 18) | 223.88 / 273.79 / 508.17 / 646.96 (20, 0, 20) | 278.46 / 373.96 / 502.44 / 502.44 (7, 0, 7) | 203.88 / 206.32 / 305.92 / 305.92 (5, 0, 5) |
| a03 | 131.71 / 179.72 / 212.24 / 212.24 (19, 0, 2) | 152.41 / 267.45 / 394.79 / 394.79 (15, 0, 12) | 206.84 / 290.01 / 458.38 / 458.38 (7, 0, 7) | 145.36 / 195.73 / 231.35 / 231.35 (5, 0, 2) |
| a04 | 184.59 / 240.77 / 413.63 / 413.63 (19, 0, 18) | 203.60 / 279.66 / 458.80 / 458.80 (17, 0, 17) | 193.41 / 338.26 / 468.11 / 468.11 (10, 0, 9) | 196.25 / 211.23 / 217.12 / 217.12 (5, 0, 4) |
| a05 | 171.26 / 206.36 / 370.14 / 370.14 (19, 0, 12) | 160.91 / 253.91 / 424.76 / 424.76 (19, 0, 15) | 257.01 / 420.18 / 749.09 / 749.09 (10, 0, 10) | 153.87 / 195.03 / 234.56 / 234.56 (5, 0, 2) |
| a06 | 158.59 / 227.54 / 289.50 / 289.50 (19, 0, 14) | 182.31 / 295.92 / 732.54 / 732.54 (18, 0, 16) | 249.93 / 430.09 / 728.01 / 728.01 (7, 0, 7) | 196.33 / 216.91 / 263.97 / 263.97 (5, 0, 4) |
| a09 | 181.03 / 215.47 / 352.97 / 352.97 (18, 0, 14) | 179.18 / 287.24 / 362.42 / 362.42 (15, 0, 14) | 275.89 / 357.61 / 507.15 / 507.15 (6, 0, 6) | 163.33 / 212.61 / 373.97 / 373.97 (6, 0, 4) |
| a10 | 155.57 / 208.50 / 424.77 / 424.77 (17, 0, 9) | 167.81 / 270.11 / 567.59 / 567.59 (17, 0, 16) | 231.39 / 382.59 / 462.85 / 462.85 (5, 0, 5) | 181.41 / 230.59 / 287.41 / 287.41 (5, 0, 4) |

First echo after TLS setup was 164.60 / 215.79 / 315.67 / 393.28 (32, 0, 22).

## rc22-cell · pair

Grant a01, a02, a03, a04, a05, a06, a09, a10. Skipped adaptive / pinned opportunities and dropped records were 2/219/0.

Additional FETCH delays were applied to 12883 phone and 20912 server commands. The writer used 1944 phone and 2815 server observations.

The download sink verified 74,872,832 bytes in 26.52 seconds. Largest receiver gap after ramp was 393.3 ms.

The upload sink verified 67,371,008 bytes in 21.41 seconds. Largest receiver gap after ramp was 165.8 ms.

Phone recorded 5/51 snapshots under a control hold and 10/51 with the shared queue guard. Largest observed early recovery count was 0. Estimated empty control FETCH per second was 122.

Server recorded 8/51 snapshots under a control hold and 10/51 with the shared queue guard. Largest observed early recovery count was 0. Estimated empty control FETCH per second was 594.

Vetoed by udp/upload median above 400 ms.

| Clock | Idle | Download | Upload | Recovery |
|---|---|---|---|---|
| Application | 134.57 / 171.48 / 205.67 / 282.37 (90, 0, 7) | 166.98 / 264.43 / 521.53 / 863.41 (92, 0, 80) | 174.07 / 304.12 / 756.77 / 1165.53 (57, 0, 53) | 140.61 / 175.51 / 198.07 / 204.28 (24, 0, 1) |
| UDP | — | 156.61 / 291.43 / 821.92 / 1175.05 (1350, 0, 1269) | 202.10 / 435.45 / 1000.47 / 1251.11 (720, 0, 720) | — |
| adaptive | 133.05 / 180.80 / 289.20 / 433.44 (153, 0, 35) | 160.33 / 291.69 / 611.33 / 918.08 (107, 0, 99) | 173.73 / 394.42 / 826.77 / 1177.58 (85, 0, 83) | 138.22 / 189.61 / 249.61 / 328.81 (42, 0, 13) |
| a01 | 152.05 / 204.98 / 519.90 / 526.49 (20, 0, 12) | 197.77 / 299.98 / 434.78 / 434.78 (9, 0, 8) | 251.44 / 326.68 / 557.89 / 557.89 (6, 0, 6) | 161.89 / 229.69 / 265.50 / 265.50 (5, 0, 4) |
| a02 | 199.02 / 298.25 / 458.23 / 597.93 (20, 0, 19) | 283.64 / 342.48 / 402.75 / 402.75 (9, 0, 9) | 216.11 / 348.67 / 476.43 / 476.43 (5, 0, 5) | 180.57 / 206.41 / 305.44 / 305.44 (5, 0, 4) |
| a03 | 148.65 / 172.71 / 211.89 / 246.03 (20, 0, 3) | 274.42 / 300.97 / 397.23 / 397.23 (8, 0, 8) | 265.96 / 344.28 / 823.49 / 823.49 (9, 0, 9) | 161.77 / 184.67 / 223.83 / 223.83 (5, 0, 1) |
| a04 | 168.98 / 236.03 / 349.12 / 349.12 (19, 0, 16) | 285.97 / 317.13 / 387.49 / 387.49 (7, 0, 7) | 236.99 / 246.07 / 266.85 / 266.85 (3, 0, 3) | 177.17 / 224.41 / 276.23 / 276.23 (5, 0, 4) |
| a05 | 180.12 / 203.91 / 312.37 / 312.37 (19, 0, 12) | 177.22 / 286.83 / 341.16 / 341.16 (8, 0, 6) | 178.17 / 330.94 / 641.54 / 641.54 (5, 0, 4) | 176.09 / 198.09 / 207.92 / 207.92 (6, 0, 3) |
| a06 | 165.54 / 206.04 / 290.66 / 290.66 (18, 0, 10) | 256.23 / 274.18 / 596.22 / 596.22 (7, 0, 7) | 178.93 / 271.78 / 520.13 / 520.13 (3, 0, 2) | 172.47 / 218.57 / 298.61 / 298.61 (6, 0, 5) |
| a09 | 188.56 / 222.11 / 413.64 / 413.64 (17, 0, 14) | 204.36 / 271.19 / 423.34 / 423.34 (11, 0, 11) | 282.67 / 358.00 / 620.61 / 620.61 (6, 0, 6) | 161.50 / 235.51 / 367.81 / 367.81 (6, 0, 4) |
| a10 | 147.69 / 203.96 / 381.73 / 381.73 (18, 0, 10) | 259.47 / 326.66 / 440.63 / 440.63 (7, 0, 7) | 200.78 / 336.12 / 513.60 / 513.60 (6, 0, 6) | 192.53 / 215.36 / 305.21 / 305.21 (5, 0, 4) |

First echo after TLS setup was 171.66 / 250.41 / 566.32 / 566.87 (32, 0, 28).

## rc22-cell · earlyround

Grant a01, a02, a03, a04, a05, a06, a09, a10. Skipped adaptive / pinned opportunities and dropped records were 1/227/0.

Additional FETCH delays were applied to 13666 phone and 20742 server commands. The writer used 1926 phone and 2830 server observations.

The download sink verified 69,236,736 bytes in 38.21 seconds. Largest receiver gap after ramp was 693.2 ms.

The upload sink verified 79,167,488 bytes in 21.67 seconds. Largest receiver gap after ramp was 210.4 ms.

Phone recorded 2/56 snapshots under a control hold and 8/56 with the shared queue guard. Largest observed early recovery count was 0. Estimated empty control FETCH per second was 129.

Server recorded 2/57 snapshots under a control hold and 2/57 with the shared queue guard. Largest observed early recovery count was 1. Estimated empty control FETCH per second was 602.

Vetoed by paths/upload/a04 median above 400 ms, paths/upload/a10 median above 400 ms.

| Clock | Idle | Download | Upload | Recovery |
|---|---|---|---|---|
| Application | 133.87 / 173.93 / 237.91 / 308.50 (89, 0, 10) | 151.48 / 254.52 / 379.40 / 794.92 (139, 0, 115) | 183.75 / 308.19 / 470.63 / 649.21 (67, 0, 64) | 143.74 / 175.01 / 196.43 / 196.60 (24, 0, 0) |
| UDP | — | 150.25 / 257.63 / 817.88 / 1478.91 (1350, 0, 1152) | 182.17 / 331.93 / 535.78 / 821.41 (720, 0, 688) | — |
| adaptive | 138.00 / 184.69 / 266.68 / 339.89 (153, 0, 46) | 156.71 / 264.62 / 453.44 / 960.66 (152, 0, 134) | 190.51 / 335.19 / 531.55 / 617.21 (87, 0, 85) | 146.39 / 194.23 / 256.83 / 279.32 (43, 0, 14) |
| a01 | 165.96 / 219.43 / 409.79 / 427.31 (20, 0, 14) | 195.99 / 269.25 / 380.36 / 380.36 (16, 0, 15) | 317.89 / 385.19 / 492.38 / 492.38 (6, 0, 6) | 173.35 / 220.32 / 295.10 / 295.10 (5, 0, 4) |
| a02 | 195.88 / 321.87 / 470.67 / 470.67 (19, 0, 18) | 189.83 / 288.72 / 464.34 / 464.34 (15, 0, 14) | 220.02 / 352.21 / 591.75 / 591.75 (8, 0, 8) | 192.74 / 215.67 / 277.67 / 277.67 (5, 0, 3) |
| a03 | 150.93 / 174.97 / 251.50 / 269.67 (20, 0, 4) | 150.69 / 256.19 / 363.42 / 363.42 (12, 0, 10) | 202.00 / 258.64 / 389.47 / 389.47 (4, 0, 4) | 160.86 / 178.00 / 204.34 / 204.34 (5, 0, 1) |
| a04 | 175.02 / 240.16 / 301.40 / 301.40 (19, 0, 15) | 221.21 / 291.81 / 381.49 / 381.49 (16, 0, 16) | 319.29 / 403.67 / 540.76 / 540.76 (7, 0, 7) | 203.80 / 218.11 / 259.64 / 259.64 (6, 0, 6) |
| a05 | 176.02 / 205.77 / 277.33 / 277.33 (18, 0, 11) | 213.55 / 278.93 / 405.24 / 405.24 (11, 0, 11) | 217.52 / 366.64 / 489.37 / 489.37 (8, 0, 8) | 160.56 / 222.39 / 261.19 / 261.19 (6, 0, 4) |
| a06 | 161.18 / 204.07 / 272.01 / 272.01 (18, 0, 11) | 194.22 / 279.73 / 671.72 / 671.72 (14, 0, 13) | 246.21 / 394.42 / 534.88 / 534.88 (6, 0, 6) | 165.41 / 221.78 / 272.05 / 272.05 (6, 0, 5) |
| a09 | 178.70 / 224.65 / 312.79 / 312.79 (18, 0, 14) | 162.48 / 274.81 / 356.65 / 356.65 (15, 0, 14) | 201.88 / 321.66 / 740.86 / 740.86 (8, 0, 8) | 166.74 / 183.31 / 459.75 / 459.75 (5, 0, 1) |
| a10 | 148.21 / 211.75 / 360.78 / 360.78 (17, 0, 10) | 187.73 / 288.88 / 440.70 / 440.70 (15, 0, 14) | 324.17 / 403.93 / 452.84 / 452.84 (5, 0, 5) | 195.25 / 212.45 / 292.69 / 292.69 (5, 0, 4) |

First echo after TLS setup was 156.17 / 311.99 / 468.52 / 469.37 (32, 0, 28).

## rc22-cell · paced

Grant a01, a02, a03, a04, a05, a06, a09, a10. Skipped adaptive / pinned opportunities and dropped records were 1/180/0.

Additional FETCH delays were applied to 13012 phone and 20505 server commands. The writer used 1906 phone and 2819 server observations.

The download sink verified 76,445,696 bytes in 28.95 seconds. Largest receiver gap after ramp was 877.9 ms.

The upload sink verified 68,026,368 bytes in 18.03 seconds. Largest receiver gap after ramp was 151.6 ms.

Phone recorded 5/51 snapshots under a control hold and 7/51 with the shared queue guard. Largest observed early recovery count was 0. Estimated empty control FETCH per second was 121.

Server recorded 4/51 snapshots under a control hold and 2/51 with the shared queue guard. Largest observed early recovery count was 0. Estimated empty control FETCH per second was 587.

Vetoed by paths/upload/a02 median above 400 ms, paths/upload/a04 median above 400 ms, paths/upload/a05 median above 400 ms, paths/upload/a09 median above 400 ms, paths/upload/a10 median above 400 ms.

| Clock | Idle | Download | Upload | Recovery |
|---|---|---|---|---|
| Application | 139.21 / 172.63 / 236.09 / 290.49 (89, 0, 8) | 154.35 / 266.09 / 424.51 / 952.40 (102, 0, 89) | 160.50 / 311.85 / 624.66 / 1133.89 (50, 0, 47) | 144.72 / 171.76 / 193.01 / 223.25 (24, 0, 1) |
| UDP | — | 163.64 / 282.25 / 906.32 / 1365.99 (1350, 0, 1185) | 196.90 / 393.48 / 797.54 / 941.00 (720, 0, 707) | — |
| adaptive | 133.82 / 185.16 / 267.63 / 445.63 (153, 0, 48) | 159.20 / 285.43 / 771.99 / 975.63 (121, 0, 111) | 172.31 / 373.60 / 694.53 / 1017.48 (73, 0, 71) | 154.84 / 190.29 / 240.81 / 279.74 (42, 0, 10) |
| a01 | 146.93 / 205.32 / 345.52 / 443.37 (20, 0, 12) | 195.42 / 261.91 / 468.80 / 468.80 (12, 0, 11) | 249.43 / 336.60 / 521.37 / 521.37 (8, 0, 8) | 187.38 / 209.39 / 239.02 / 239.02 (5, 0, 4) |
| a02 | 196.07 / 301.16 / 475.76 / 475.76 (19, 0, 18) | 195.35 / 299.09 / 437.18 / 437.18 (10, 0, 9) | 269.27 / 446.40 / 587.42 / 587.42 (8, 0, 8) | 174.60 / 217.12 / 293.77 / 293.77 (6, 0, 5) |
| a03 | 146.58 / 171.57 / 222.59 / 222.59 (19, 0, 1) | 174.78 / 261.84 / 484.64 / 484.64 (11, 0, 10) | 208.04 / 308.61 / 376.86 / 376.86 (5, 0, 5) | 172.34 / 191.70 / 314.05 / 314.05 (6, 0, 3) |
| a04 | 180.60 / 241.98 / 443.60 / 443.60 (19, 0, 14) | 183.77 / 289.08 / 460.95 / 460.95 (10, 0, 9) | 312.46 / 523.37 / 576.26 / 576.26 (3, 0, 3) | 195.16 / 204.07 / 307.54 / 307.54 (5, 0, 4) |
| a05 | 161.94 / 212.43 / 368.79 / 368.79 (19, 0, 12) | 183.53 / 283.08 / 441.48 / 441.48 (11, 0, 10) | 191.84 / 408.85 / 889.95 / 889.95 (6, 0, 5) | 179.61 / 231.77 / 268.35 / 268.35 (5, 0, 3) |
| a06 | 146.85 / 202.28 / 290.87 / 290.87 (19, 0, 10) | 184.16 / 307.41 / 523.51 / 523.51 (13, 0, 11) | 189.28 / 385.44 / 867.26 / 867.26 (4, 0, 3) | 173.39 / 222.04 / 257.83 / 257.83 (5, 0, 4) |
| a09 | 185.94 / 221.75 / 301.60 / 301.60 (19, 0, 15) | 242.45 / 307.19 / 408.06 / 408.06 (9, 0, 9) | 305.71 / 414.30 / 620.36 / 620.36 (6, 0, 6) | 160.61 / 194.14 / 363.39 / 363.39 (5, 0, 1) |
| a10 | 140.81 / 190.70 / 342.47 / 342.47 (18, 0, 7) | 178.53 / 259.27 / 633.49 / 633.49 (12, 0, 11) | 206.77 / 410.58 / 568.05 / 568.05 (7, 0, 7) | 184.98 / 215.22 / 289.95 / 289.95 (5, 0, 4) |

First echo after TLS setup was 139.43 / 271.20 / 573.84 / 574.68 (32, 0, 29).

## rc22-cell · bounded

Grant a01, a02, a03, a04, a05, a06, a09, a10. Skipped adaptive / pinned opportunities and dropped records were 0/202/0.

Additional FETCH delays were applied to 13247 phone and 20740 server commands. The writer used 1923 phone and 2798 server observations.

The download sink verified 67,270,656 bytes in 33.18 seconds. Largest receiver gap after ramp was 496.3 ms.

The upload sink verified 72,220,672 bytes in 20.19 seconds. Largest receiver gap after ramp was 454.8 ms.

Phone recorded 4/53 snapshots under a control hold and 4/53 with the shared queue guard. Largest observed early recovery count was 0. Estimated empty control FETCH per second was 125.

Server recorded 6/54 snapshots under a control hold and 8/54 with the shared queue guard. Largest observed early recovery count was 0. Estimated empty control FETCH per second was 594.

Vetoed by udp/upload median above 400 ms, paths/upload/a04 median above 400 ms, paths/upload/a05 median above 400 ms, paths/upload/a06 median above 400 ms.

| Clock | Idle | Download | Upload | Recovery |
|---|---|---|---|---|
| Application | 126.96 / 172.51 / 211.55 / 319.14 (89, 0, 10) | 163.03 / 262.71 / 351.92 / 946.29 (122, 0, 108) | 154.23 / 358.90 / 615.43 / 768.49 (55, 0, 52) | 146.22 / 172.40 / 210.58 / 216.06 (24, 0, 3) |
| UDP | — | 165.48 / 268.82 / 861.17 / 1179.44 (1350, 0, 1225) | 154.25 / 415.49 / 757.18 / 883.33 (720, 0, 691) | — |
| adaptive | 134.19 / 185.31 / 255.84 / 387.90 (153, 0, 45) | 149.72 / 273.17 / 587.58 / 1180.42 (134, 0, 121) | 151.89 / 358.79 / 547.36 / 867.97 (81, 0, 78) | 148.61 / 184.24 / 210.19 / 264.51 (42, 0, 12) |
| a01 | 158.46 / 224.14 / 350.53 / 421.75 (20, 0, 14) | 178.89 / 261.49 / 408.29 / 408.29 (15, 0, 10) | 159.04 / 320.85 / 405.92 / 405.92 (4, 0, 3) | 174.74 / 209.35 / 331.22 / 331.22 (5, 0, 3) |
| a02 | 197.32 / 292.79 / 467.91 / 500.18 (20, 0, 19) | 213.01 / 303.59 / 410.96 / 410.96 (14, 0, 14) | 237.71 / 365.61 / 496.03 / 496.03 (7, 0, 7) | 181.67 / 229.86 / 329.79 / 329.79 (5, 0, 3) |
| a03 | 137.03 / 172.46 / 219.24 / 219.24 (18, 0, 2) | 187.04 / 282.96 / 418.17 / 418.17 (14, 0, 12) | 242.70 / 330.25 / 640.21 / 640.21 (6, 0, 6) | 147.24 / 190.69 / 195.12 / 195.12 (5, 0, 0) |
| a04 | 170.91 / 241.72 / 299.05 / 347.64 (20, 0, 18) | 212.06 / 281.15 / 352.82 / 352.82 (15, 0, 15) | 279.88 / 419.73 / 718.71 / 718.71 (6, 0, 6) | 194.97 / 221.39 / 290.57 / 290.57 (6, 0, 5) |
| a05 | 168.97 / 210.19 / 306.40 / 306.40 (19, 0, 11) | 168.24 / 272.75 / 597.70 / 597.70 (13, 0, 9) | 279.92 / 446.94 / 725.47 / 725.47 (7, 0, 7) | 161.18 / 236.23 / 273.30 / 273.30 (6, 0, 4) |
| a06 | 170.80 / 205.27 / 325.63 / 325.63 (18, 0, 11) | 239.78 / 295.94 / 747.25 / 747.25 (12, 0, 12) | 336.15 / 537.20 / 762.49 / 762.49 (4, 0, 4) | 189.70 / 232.08 / 246.88 / 246.88 (5, 0, 4) |
| a09 | 195.77 / 236.36 / 323.59 / 323.59 (17, 0, 14) | 178.98 / 281.17 / 428.21 / 428.21 (9, 0, 8) | 365.73 / 382.62 / 583.16 / 583.16 (6, 0, 6) | 174.68 / 225.64 / 473.78 / 473.78 (6, 0, 3) |
| a10 | 171.83 / 193.08 / 280.80 / 280.80 (17, 0, 7) | 178.89 / 308.31 / 419.61 / 419.61 (13, 0, 12) | 200.44 / 392.71 / 583.16 / 583.16 (6, 0, 6) | 193.55 / 266.17 / 305.82 / 305.82 (5, 0, 4) |

First echo after TLS setup was 180.71 / 229.24 / 300.38 / 314.73 (32, 0, 25).

## rc22-cell · paired

Grant a01, a02, a03, a04, a05, a06, a09, a10. Skipped adaptive / pinned opportunities and dropped records were 1/233/0.

Additional FETCH delays were applied to 13764 phone and 20763 server commands. The writer used 1959 phone and 2891 server observations.

The download sink verified 69,695,488 bytes in 33.67 seconds. Largest receiver gap after ramp was 717.0 ms.

The upload sink verified 62,062,592 bytes in 17.76 seconds. Largest receiver gap after ramp was 165.0 ms.

Phone recorded 3/52 snapshots under a control hold and 4/52 with the shared queue guard. Largest observed early recovery count was 0. Estimated empty control FETCH per second was 128.

Server recorded 6/53 snapshots under a control hold and 3/53 with the shared queue guard. Largest observed early recovery count was 0. Estimated empty control FETCH per second was 600.

Vetoed by paths/upload/a05 median above 400 ms.

| Clock | Idle | Download | Upload | Recovery |
|---|---|---|---|---|
| Application | 139.49 / 171.41 / 213.75 / 256.06 (90, 0, 9) | 166.77 / 248.53 / 404.28 / 894.64 (122, 0, 105) | 174.03 / 329.80 / 489.58 / 748.32 (52, 0, 46) | 150.15 / 171.90 / 192.99 / 200.90 (24, 0, 1) |
| UDP | — | 149.24 / 250.30 / 881.14 / 1260.61 (1350, 0, 1120) | 163.68 / 371.57 / 570.24 / 700.58 (720, 0, 693) | — |
| adaptive | 141.20 / 182.84 / 255.78 / 423.12 (154, 0, 42) | 149.88 / 260.71 / 499.62 / 834.83 (136, 0, 115) | 170.02 / 354.58 / 596.25 / 867.70 (72, 0, 67) | 142.91 / 179.59 / 239.87 / 412.78 (41, 0, 10) |
| a01 | 164.37 / 222.04 / 455.96 / 455.96 (18, 0, 11) | 205.04 / 265.32 / 583.59 / 583.59 (11, 0, 11) | 171.84 / 264.06 / 329.61 / 329.61 (4, 0, 3) | 149.28 / 212.23 / 279.05 / 279.05 (5, 0, 4) |
| a02 | 201.65 / 292.31 / 443.88 / 443.88 (19, 0, 19) | 241.82 / 277.88 / 455.37 / 455.37 (11, 0, 11) | 185.82 / 359.74 / 541.06 / 541.06 (5, 0, 4) | 172.50 / 222.70 / 300.13 / 300.13 (5, 0, 3) |
| a03 | 149.67 / 180.59 / 211.75 / 211.75 (19, 0, 4) | 168.01 / 256.72 / 384.58 / 384.58 (13, 0, 11) | 191.49 / 308.67 / 542.54 / 542.54 (8, 0, 7) | 138.47 / 168.95 / 208.71 / 208.71 (5, 0, 2) |
| a04 | 172.64 / 237.92 / 358.65 / 358.65 (17, 0, 14) | 235.71 / 287.91 / 484.01 / 484.01 (15, 0, 15) | 300.89 / 316.49 / 360.57 / 360.57 (3, 0, 3) | 192.65 / 216.45 / 247.16 / 247.16 (5, 0, 3) |
| a05 | 171.36 / 203.20 / 385.65 / 385.65 (19, 0, 11) | 164.89 / 240.46 / 425.34 / 425.34 (11, 0, 10) | 271.71 / 441.32 / 703.52 / 703.52 (7, 0, 7) | 168.08 / 204.07 / 243.25 / 243.25 (6, 0, 4) |
| a06 | 163.12 / 210.58 / 311.57 / 311.57 (19, 0, 12) | 173.91 / 301.72 / 504.61 / 504.61 (13, 0, 12) | 259.11 / 317.33 / 345.63 / 345.63 (3, 0, 3) | 158.99 / 223.12 / 225.11 / 225.11 (4, 0, 3) |
| a09 | 184.43 / 229.90 / 290.29 / 290.29 (19, 0, 16) | 206.88 / 301.46 / 462.20 / 462.20 (10, 0, 10) | 234.61 / 351.42 / 585.37 / 585.37 (7, 0, 7) | 169.59 / 199.85 / 541.15 / 541.15 (5, 0, 2) |
| a10 | 156.56 / 211.48 / 387.12 / 387.12 (19, 0, 12) | 191.86 / 254.52 / 371.38 / 371.38 (10, 0, 9) | 184.37 / 292.08 / 545.17 / 545.17 (6, 0, 5) | 165.47 / 234.13 / 296.70 / 296.70 (5, 0, 3) |

First echo after TLS setup was 167.29 / 234.58 / 341.82 / 342.14 (32, 0, 28).

## rc22-cell · paired+2

Grant a01, a02, a03, a04, a05, a06, a09, a10. Skipped adaptive / pinned opportunities and dropped records were 1/210/0.

Additional FETCH delays were applied to 13458 phone and 21053 server commands. The writer used 1960 phone and 2863 server observations.

The download sink verified 63,207,424 bytes in 29.30 seconds. Largest receiver gap after ramp was 531.7 ms.

The upload sink verified 65,798,144 bytes in 17.69 seconds. Largest receiver gap after ramp was 125.2 ms.

Phone recorded 2/50 snapshots under a control hold and 2/50 with the shared queue guard. Largest observed early recovery count was 0. Estimated empty control FETCH per second was 127.

Server recorded 5/51 snapshots under a control hold and 4/51 with the shared queue guard. Largest observed early recovery count was 0. Estimated empty control FETCH per second was 595.

Vetoed by paths/upload/a02 median above 400 ms, paths/upload/a06 median above 400 ms.

| Clock | Idle | Download | Upload | Recovery |
|---|---|---|---|---|
| Application | 131.51 / 173.48 / 212.81 / 307.81 (90, 0, 9) | 156.93 / 250.53 / 353.14 / 811.68 (105, 0, 90) | 152.68 / 320.29 / 535.28 / 683.50 (52, 0, 49) | 137.77 / 174.05 / 196.15 / 198.42 (24, 0, 0) |
| UDP | — | 138.31 / 254.77 / 849.59 / 1197.74 (1350, 0, 1119) | 175.54 / 372.55 / 578.99 / 892.33 (720, 0, 719) | — |
| adaptive | 136.20 / 183.89 / 250.99 / 418.85 (154, 0, 43) | 155.43 / 269.59 / 600.33 / 938.06 (117, 0, 98) | 194.06 / 376.55 / 577.07 / 591.03 (71, 0, 70) | 139.31 / 185.79 / 232.31 / 257.86 (42, 0, 12) |
| a01 | 160.56 / 221.16 / 419.23 / 419.23 (18, 0, 14) | 153.71 / 231.99 / 392.37 / 392.37 (11, 0, 7) | 299.99 / 358.71 / 620.91 / 620.91 (3, 0, 3) | 165.44 / 199.04 / 250.77 / 250.77 (5, 0, 2) |
| a02 | 201.45 / 294.04 / 447.31 / 453.81 (20, 0, 20) | 214.08 / 273.29 / 386.07 / 386.07 (7, 0, 7) | 232.66 / 482.40 / 555.90 / 555.90 (7, 0, 7) | 194.64 / 207.74 / 285.61 / 285.61 (5, 0, 3) |
| a03 | 137.81 / 166.62 / 247.44 / 247.44 (19, 0, 3) | 207.12 / 277.70 / 318.95 / 318.95 (9, 0, 9) | 172.03 / 324.86 / 510.59 / 510.59 (3, 0, 2) | 160.22 / 177.79 / 202.57 / 202.57 (3, 0, 1) |
| a04 | 183.85 / 240.66 / 371.92 / 371.92 (19, 0, 17) | 221.54 / 289.50 / 369.54 / 369.54 (12, 0, 12) | 243.88 / 394.92 / 467.81 / 467.81 (5, 0, 5) | 198.00 / 205.17 / 250.21 / 250.21 (5, 0, 4) |
| a05 | 169.35 / 205.24 / 293.23 / 293.23 (19, 0, 12) | 157.96 / 228.69 / 340.51 / 340.51 (9, 0, 8) | 272.38 / 357.88 / 527.27 / 527.27 (6, 0, 6) | 153.81 / 225.76 / 306.90 / 306.90 (6, 0, 4) |
| a06 | 160.39 / 204.40 / 250.67 / 250.67 (19, 0, 12) | 203.60 / 304.53 / 556.03 / 556.03 (12, 0, 12) | 190.12 / 435.43 / 792.89 / 792.89 (6, 0, 5) | 162.87 / 215.05 / 226.84 / 226.84 (5, 0, 3) |
| a09 | 180.55 / 219.73 / 314.70 / 314.70 (19, 0, 14) | 232.65 / 300.56 / 340.82 / 340.82 (9, 0, 9) | 202.28 / 326.87 / 497.01 / 497.01 (8, 0, 8) | 166.20 / 188.94 / 547.48 / 547.48 (5, 0, 2) |
| a10 | 151.54 / 203.18 / 376.22 / 376.22 (18, 0, 10) | 163.03 / 243.98 / 359.57 / 359.57 (8, 0, 5) | 293.12 / 397.38 / 477.30 / 477.30 (5, 0, 5) | 205.09 / 218.27 / 277.11 / 277.11 (5, 0, 5) |

First echo after TLS setup was 166.45 / 265.13 / 406.19 / 408.13 (32, 0, 29).

## rc22-cell · final

Grant a01, a02, a03, a04, a05, a06, a09, a10. Skipped adaptive / pinned opportunities and dropped records were 2/197/0.

Additional FETCH delays were applied to 13702 phone and 21092 server commands. The writer used 1947 phone and 2867 server observations.

The download sink verified 66,484,224 bytes in 34.88 seconds. Largest receiver gap after ramp was 910.5 ms.

The upload sink verified 66,191,360 bytes in 17.67 seconds. Largest receiver gap after ramp was 224.8 ms.

Phone recorded 3/53 snapshots under a control hold and 5/53 with the shared queue guard. Largest observed early recovery count was 0. Estimated empty control FETCH per second was 132.

Server recorded 6/53 snapshots under a control hold and 4/53 with the shared queue guard. Largest observed early recovery count was 0. Estimated empty control FETCH per second was 599.

Vetoed by udp/upload median above 400 ms, paths/upload/a02 median above 400 ms, paths/upload/a06 median above 400 ms.

| Clock | Idle | Download | Upload | Recovery |
|---|---|---|---|---|
| Application | 134.47 / 174.26 / 206.29 / 227.67 (90, 0, 9) | 151.79 / 244.33 / 348.34 / 936.87 (127, 0, 106) | 200.74 / 369.72 / 570.50 / 920.30 (46, 0, 46) | 144.54 / 175.71 / 205.03 / 206.44 (24, 0, 3) |
| UDP | — | 153.28 / 248.39 / 888.12 / 1255.53 (1350, 0, 1058) | 198.79 / 406.38 / 641.36 / 1017.19 (720, 0, 714) | — |
| adaptive | 134.36 / 183.09 / 261.64 / 410.90 (153, 0, 35) | 156.79 / 264.20 / 607.80 / 971.23 (139, 0, 119) | 155.45 / 358.83 / 583.07 / 722.16 (71, 0, 68) | 144.34 / 190.27 / 234.69 / 263.18 (43, 0, 16) |
| a01 | 155.41 / 215.69 / 347.95 / 490.34 (20, 0, 14) | 177.45 / 244.83 / 393.31 / 393.31 (14, 0, 10) | 261.38 / 336.04 / 769.89 / 769.89 (5, 0, 5) | 195.69 / 232.92 / 269.69 / 269.69 (6, 0, 5) |
| a02 | 210.28 / 305.84 / 443.76 / 474.15 (21, 0, 21) | 205.57 / 298.00 / 372.10 / 372.10 (15, 0, 15) | 269.24 / 473.73 / 521.55 / 521.55 (6, 0, 6) | 192.86 / 220.92 / 302.53 / 302.53 (5, 0, 4) |
| a03 | 144.55 / 165.38 / 244.47 / 244.47 (19, 0, 1) | 163.30 / 259.82 / 346.24 / 346.24 (14, 0, 12) | 203.28 / 331.43 / 621.95 / 621.95 (7, 0, 7) | 143.34 / 160.21 / 224.56 / 224.56 (5, 0, 1) |
| a04 | 176.97 / 247.65 / 292.29 / 292.29 (19, 0, 14) | 190.11 / 298.54 / 993.76 / 993.76 (9, 0, 8) | 231.28 / 256.72 / 621.18 / 621.18 (5, 0, 5) | 194.46 / 231.88 / 269.84 / 269.84 (5, 0, 4) |
| a05 | 172.17 / 202.79 / 296.17 / 296.17 (18, 0, 10) | 167.22 / 268.68 / 760.17 / 760.17 (11, 0, 8) | 234.31 / 316.97 / 564.46 / 564.46 (7, 0, 7) | 160.82 / 190.57 / 220.51 / 220.51 (5, 0, 2) |
| a06 | 164.52 / 195.04 / 294.25 / 294.25 (17, 0, 8) | 261.69 / 322.80 / 581.82 / 581.82 (14, 0, 14) | 200.46 / 547.78 / 824.70 / 824.70 (6, 0, 6) | 169.45 / 210.13 / 232.21 / 232.21 (4, 0, 3) |
| a09 | 182.13 / 218.83 / 299.19 / 299.19 (18, 0, 15) | 233.67 / 267.30 / 560.68 / 560.68 (13, 0, 13) | 331.44 / 359.64 / 532.48 / 532.48 (5, 0, 5) | 177.50 / 180.81 / 359.22 / 359.22 (6, 0, 1) |
| a10 | 162.13 / 195.05 / 380.35 / 380.35 (18, 0, 8) | 165.75 / 251.34 / 452.23 / 452.23 (15, 0, 13) | 323.74 / 327.58 / 331.42 / 331.42 (2, 0, 2) | 188.08 / 207.24 / 292.91 / 292.91 (5, 0, 3) |

First echo after TLS setup was 179.96 / 243.23 / 331.41 / 351.53 (32, 0, 28).

## rc22-home · final

Grant a01, a02, a03, a04, a05, a06, a09, a10. Skipped adaptive / pinned opportunities and dropped records were 1/150/0.

Additional FETCH delays were applied to 24401 phone and 17816 server commands. The writer used 2700 phone and 2971 server observations.

The download sink verified 190,150,656 bytes in 17.86 seconds. Largest receiver gap after ramp was 155.6 ms.

The upload sink verified 258,670,592 bytes in 16.36 seconds. Largest receiver gap after ramp was 90.2 ms.

Phone recorded 0/37 snapshots under a control hold and 0/37 with the shared queue guard. Largest observed early recovery count was 0. Estimated empty control FETCH per second was 445.

Server recorded 0/37 snapshots under a control hold and 1/37 with the shared queue guard. Largest observed early recovery count was 0. Estimated empty control FETCH per second was 570.

Vetoed by paths/download/a05 median above 400 ms.

| Clock | Idle | Download | Upload | Recovery |
|---|---|---|---|---|
| Application | 96.85 / 119.27 / 199.25 / 268.10 (69, 0, 3) | 114.77 / 174.67 / 394.82 / 576.43 (69, 0, 29) | 121.64 / 154.15 / 254.13 / 317.29 (65, 0, 14) | 106.49 / 123.59 / 146.35 / 148.07 (24, 0, 0) |
| UDP | — | 108.76 / 240.97 / 475.32 / 783.45 (1350, 0, 923) | 102.93 / 149.95 / 259.55 / 382.95 (720, 0, 119) | — |
| adaptive | 89.85 / 133.10 / 204.70 / 437.31 (105, 0, 6) | 113.69 / 192.15 / 336.26 / 417.07 (71, 0, 30) | 97.72 / 139.97 / 260.37 / 288.62 (65, 0, 10) | 112.36 / 132.71 / 266.37 / 323.00 (37, 0, 5) |
| a01 | 127.22 / 228.27 / 548.30 / 548.30 (14, 0, 12) | 248.47 / 314.21 / 352.44 / 352.44 (5, 0, 5) | 152.54 / 198.01 / 716.01 / 716.01 (6, 0, 3) | 122.59 / 131.29 / 157.66 / 157.66 (5, 0, 0) |
| a02 | 160.42 / 218.59 / 344.25 / 344.25 (13, 0, 8) | 202.43 / 233.19 / 271.64 / 271.64 (4, 0, 4) | 161.50 / 271.08 / 408.01 / 408.01 (7, 0, 5) | 165.89 / 225.10 / 275.30 / 275.30 (5, 0, 3) |
| a03 | 99.07 / 120.02 / 187.22 / 187.22 (13, 0, 0) | 124.24 / 135.28 / 141.21 / 141.21 (4, 0, 0) | 119.70 / 143.13 / 155.71 / 155.71 (4, 0, 0) | 121.31 / 156.58 / 186.28 / 186.28 (5, 0, 0) |
| a04 | 137.78 / 181.78 / 240.64 / 240.64 (11, 0, 3) | 262.64 / 328.50 / 431.02 / 431.02 (7, 0, 7) | 152.41 / 251.35 / 343.14 / 343.14 (7, 0, 4) | 141.06 / 152.53 / 161.08 / 161.08 (4, 0, 0) |
| a05 | 127.48 / 202.23 / 430.01 / 430.01 (13, 0, 7) | 545.72 / 554.09 / 617.08 / 617.08 (3, 0, 3) | 151.54 / 180.77 / 333.96 / 333.96 (8, 0, 2) | 117.69 / 220.53 / 231.47 / 231.47 (4, 0, 3) |
| a06 | 122.63 / 141.35 / 209.95 / 209.95 (13, 0, 1) | 149.28 / 207.30 / 243.18 / 243.18 (4, 0, 2) | 109.88 / 185.55 / 267.16 / 267.16 (7, 0, 1) | 115.43 / 131.53 / 181.94 / 181.94 (4, 0, 0) |
| a09 | 126.05 / 178.41 / 341.02 / 341.02 (13, 0, 6) | 141.12 / 209.89 / 316.19 / 316.19 (5, 0, 3) | 152.13 / 189.67 / 336.91 / 336.91 (6, 0, 2) | 123.28 / 145.67 / 187.32 / 187.32 (5, 0, 0) |
| a10 | 105.37 / 164.00 / 208.28 / 208.28 (13, 0, 3) | 128.57 / 164.18 / 183.76 / 183.76 (5, 0, 0) | 107.44 / 146.96 / 250.75 / 250.75 (7, 0, 1) | 119.58 / 181.95 / 261.02 / 261.02 (5, 0, 2) |

First echo after TLS setup was 130.77 / 216.15 / 398.20 / 571.25 (32, 0, 17).
