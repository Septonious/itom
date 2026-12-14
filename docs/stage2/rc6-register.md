# ITOM 2.0 RC6 · Native test register

All RTT cells show **minimum / median / p95 / maximum** in milliseconds. Rates use decimal Mbps, verified payload and full elapsed time including drain. P95 uses nearest rank. Missing measurements appear as —. These are local generated endpoints and isolated CI machines. None of these figures measures a new live provider run.

The **home** verdict names every complete passing policy. A miss can be caused by ramp time, sustained throughput, latency, a single account or coverage. Other tables are diagnostic only. A complete run in those tables never awards a home acceptance gate. The supplemental screen flags any observed phase median above 400 ms and reports missing or lost replies. The register applies the additional first-echo veto retrospectively. Original CI JSON is preserved, including the original verdict. Archived controls use their original harness.

The evidence ZIP includes all-phases.csv for phases, per-account measurements, sample counts and UDP, plus misses.csv for individual checks. The original CI JSON from the final two sweeps preserves recorded samples and source and build identities. Historical checkpoints appear in the CSV tables.

## Builds

- c1 uses f9ee27f15d60c8c56e27626690658825f85ae412. This intermediate development build still reports RC5.
- rc uses 9b7388833a80ba26c3eec692054178c023e52000.
- field uses f9fe584a523c52946ae2d784adf46fde0998b8eb. Only the exact version test changed between rc and field. Archive rows 8–9 and 12–13 are historical controls. Source hashes are stored individually.
- next is the RC6 field candidate at fda57290cc5cc3b32ac2a79809324272614f5509. The field prefix identifies an earlier trial build.
- audit uses 7d994c47ed525cf15700ceb53dde123d1a33d927 with the identical product and Go worker code. This repeat includes first-echo timing in the automatic decision.
- Ordinary 500 Mbps home tests have 15 configured accounts and a ceiling of eight. Each test includes two cycles of light bursts and idle intervals. The delayed holdout adds service and fetch delays. All mobile runs include one burst cycle, with 30–150 ms client command RTT and a varying server path.
- Timed mobile tests cancel downloads at 15 seconds and verify progress, subsequent upload and fresh HTTPS. File tests require eight complete 512 KiB objects in each direction. Drain uses the original uncapped sending application with a 45-second per-request timeout. No failed run contributes a zero speed to an average.

## Final candidate · native home

| ID | Model | Mbps ↓ / ↑ | Download RTT | Upload RTT | Verdict |
|---|---|---:|---|---|---|
| next-h1 | Direct · LITERAL− · 15s | 220.7 / 233.6 | 42.2 / 78.9 / 110.4 / 128.0 | 46.5 / 76.1 / 103.5 / 111.6 | Miss |
| next-h2 | Direct · LITERAL− · 15s | 213.5 / 227.4 | 39.3 / 77.5 / 109.9 / 119.4 | 45.9 / 71.9 / 103.6 / 113.2 | latency |
| next-h3 | Exit · LITERAL− · 15s | 212.4 / 226.0 | 46.9 / 81.1 / 114.0 / 123.2 | 44.6 / 76.0 / 116.7 / 124.5 | Miss |
| next-h4 | Exit · LITERAL− · 15s | 228.8 / 197.5 | 41.8 / 75.6 / 104.0 / 121.1 | 47.3 / 77.2 / 118.2 / 197.8 | Miss |
| next-h5 | Direct · LITERAL+ · 15s | 236.4 / 236.8 | 46.4 / 78.1 / 110.3 / 118.6 | 50.3 / 73.1 / 98.7 / 112.2 | Miss |
| next-h6 | Exit · LITERAL+ · 15s | 219.8 / 230.8 | 46.2 / 75.6 / 111.2 / 118.0 | 50.2 / 74.3 / 97.1 / 121.7 | Miss |
| next-h7 | Direct · LITERAL− · 60s | 246.0 / 242.4 | 43.2 / 77.4 / 105.1 / 135.7 | 44.7 / 78.0 / 112.3 / 138.7 | Miss |
| next-h8 | Exit · LITERAL− · 60s | 240.2 / 237.8 | 48.7 / 77.6 / 112.5 / 134.5 | 49.5 / 81.7 / 108.7 / 130.5 | Miss |
| next-h9 | Direct · LITERAL+ · 60s | 247.2 / 233.5 | 47.7 / 76.8 / 109.0 / 140.1 | 47.1 / 75.4 / 108.4 / 139.6 | Miss |
| next-h10 | Exit · LITERAL+ · 60s | 229.0 / 240.3 | 46.2 / 79.1 / 112.2 / 718.8 | 47.9 / 77.4 / 110.1 / 125.7 | Miss |
| next-h11 | Direct · delayed LITERAL− · 15s | 183.8 / 153.4 | 58.0 / 99.5 / 134.6 / 158.9 | 58.9 / 98.9 / 137.4 / 161.7 | Miss |
| next-h12 | Exit · delayed LITERAL− · 15s | 214.1 / 213.2 | 61.9 / 99.9 / 140.2 / 165.7 | 69.2 / 102.0 / 142.2 / 168.6 | Miss |

## Final candidate · cellular

| ID | Model | Mbps ↓ / ↑ | Download RTT | Upload RTT | Verdict |
|---|---|---:|---|---|---|
| next-mobile-drain | drain 5/5 | 2.7 / — | 85.3 / 307.6 / 533.9 / 610.6 | — | Incomplete |
| next-mobile-fast-exit | fast-exit 170/88 | 39.6 / 53.8 | 72.6 / 160.9 / 274.7 / 318.5 | 93.2 / 195.2 / 330.2 / 400.1 | Complete |
| next-mobile-file | file 5/5 | 3.0 / 3.0 | 87.3 / 345.7 / 642.8 / 661.6 | 104.9 / 292.0 / 643.2 / 984.4 | Miss · paths |
| next-mobile-moderate | moderate 20/10 | 11.8 / 6.7 | 63.4 / 245.4 / 563.9 / 762.2 | 112.9 / 289.2 / 481.7 / 843.6 | Miss · paths |
| next-mobile-moderate-exit | moderate-exit 20/10 | 10.7 / 6.8 | 92.0 / 204.9 / 522.2 / 703.1 | 83.8 / 302.6 / 512.3 / 753.1 | Complete |
| next-mobile-slow | slow 5/5 | 2.8 / 3.0 | 63.4 / 311.9 / 610.3 / 864.3 | 97.0 / 323.4 / 511.2 / 1010.3 | Complete |

## Final candidate · field sensitivity

| ID | Model | Mbps ↓ / ↑ | Download RTT | Upload RTT | Verdict |
|---|---|---:|---|---|---|
| next-s1 | Home trace | 180.5 / 189.4 | 115.9 / 147.4 / 177.7 / 248.6 | 117.2 / 152.9 / 178.0 / 252.4 | Complete |
| next-s2 | Home trace | 187.1 / 183.3 | 118.6 / 151.2 / 182.8 / 210.9 | 112.8 / 153.0 / 186.3 / 197.0 | Complete |
| next-s3 | Dynamic | 207.4 / 220.5 | 126.9 / 156.6 / 191.6 / 213.5 | 123.2 / 158.7 / 196.2 / 201.0 | Complete |
| next-s4 | 32 opens | 125.0 / 122.2 | 159.9 / 203.7 / 251.9 / 282.6 | 161.6 / 206.8 / 260.4 / 285.0 | Miss · paths |
| next-s5 | 32 opens | 127.8 / 125.6 | 157.3 / 205.2 / 277.4 / 311.9 | 157.7 / 202.7 / 259.7 / 279.5 | Complete |
| next-s6 | Packet train | 123.5 / 126.8 | 157.0 / 222.3 / 279.8 / 364.7 | 179.7 / 225.3 / 278.7 / 303.9 | Complete |
| next-s7 | Packet train | 127.4 / 127.7 | 161.4 / 227.3 / 279.3 / 408.8 | 157.8 / 225.9 / 280.3 / 321.1 | Complete |
| next-s8 | RC4 archive | 64.9 / 33.1 | 155.8 / 251.3 / 372.9 / 512.8 | 163.4 / 259.9 / 454.7 / 697.3 | Miss · udp |
| next-s9 | RC4 archive | 59.8 / 42.9 | 155.8 / 276.7 / 428.6 / 564.7 | 156.1 / 283.9 / 457.7 / 565.5 | Miss · udp |
| next-s10 | Mixed direct | 116.1 / 134.8 | 157.9 / 241.7 / 299.0 / 326.3 | 158.2 / 228.8 / 285.0 / 293.5 | Complete |
| next-s11 | Mixed exit | 126.5 / 132.0 | 161.2 / 238.4 / 296.9 / 361.7 | 163.1 / 228.6 / 293.3 / 298.2 | Complete |
| next-s12 | RC5 archive | — / — | — | — | Incomplete |
| next-s13 | RC5 archive | — / — | — | — | Incomplete |
| next-s14 | Direct tail | 41.4 / 130.0 | 147.3 / 296.8 / 507.3 / 926.6 | 152.9 / 215.2 / 263.9 / 335.7 | Miss · opening_waves |
| next-s15 | Exit tail | 102.8 / 129.4 | 145.8 / 241.3 / 323.0 / 363.5 | 148.4 / 219.6 / 265.8 / 323.3 | Complete |
| next-s16 | Direct early | 92.4 / 130.4 | 88.6 / 174.3 / 323.5 / 625.7 | 83.6 / 120.2 / 147.8 / 221.8 | Complete |
| next-s17 | Exit early | 110.8 / 128.4 | 86.4 / 134.5 / 222.7 / 468.4 | 93.4 / 123.2 / 167.0 / 266.0 | Complete |
| next-s18 | Direct on exit timing | 104.1 / 123.5 | 171.9 / 248.8 / 368.3 / 457.7 | 156.9 / 216.8 / 271.5 / 292.7 | Complete |
| next-s19 | Exit on direct timing | 40.8 / 125.8 | 147.0 / 301.7 / 591.2 / 918.0 | 150.8 / 212.4 / 268.1 / 287.7 | Miss · opening_waves |

## Audit repeat · same product code

| ID | Model | Mbps ↓ / ↑ | Download RTT | Upload RTT | Verdict |
|---|---|---:|---|---|---|
| audit-h1 | Direct · LITERAL− · 15s | 221.1 / 222.1 | 45.9 / 77.5 / 104.8 / 116.7 | 39.5 / 72.0 / 100.9 / 109.9 | Miss |
| audit-h2 | Direct · LITERAL− · 15s | 192.9 / 187.2 | 53.8 / 78.1 / 128.8 / 207.7 | 44.3 / 76.1 / 106.4 / 453.4 | Miss |
| audit-h3 | Exit · LITERAL− · 15s | 216.6 / 227.1 | 45.8 / 77.4 / 100.8 / 117.1 | 42.2 / 77.3 / 107.6 / 138.9 | Miss |
| audit-h4 | Exit · LITERAL− · 15s | 216.2 / 230.7 | 49.8 / 76.9 / 107.7 / 119.0 | 47.3 / 77.9 / 97.7 / 118.8 | Miss |
| audit-h5 | Direct · LITERAL+ · 15s | 231.9 / 228.6 | 52.2 / 76.5 / 105.3 / 111.5 | 50.0 / 72.5 / 102.7 / 114.1 | Miss |
| audit-h6 | Exit · LITERAL+ · 15s | 235.8 / 232.8 | 48.0 / 77.5 / 102.6 / 119.8 | 46.9 / 75.5 / 110.3 / 119.2 | strict |
| audit-h7 | Direct · LITERAL− · 60s | 245.7 / 244.5 | 49.1 / 78.0 / 105.4 / 124.0 | 44.4 / 77.9 / 105.4 / 146.4 | Miss |
| audit-h8 | Exit · LITERAL− · 60s | 240.7 / 235.3 | 43.2 / 75.9 / 103.4 / 124.7 | 48.4 / 77.0 / 110.0 / 129.3 | Miss |
| audit-h9 | Direct · LITERAL+ · 60s | 247.0 / 247.6 | 45.4 / 77.5 / 105.2 / 126.5 | 50.3 / 77.1 / 112.1 / 136.5 | Miss |
| audit-h10 | Exit · LITERAL+ · 60s | 245.3 / 197.2 | 39.7 / 78.2 / 101.7 / 127.5 | 43.5 / 73.7 / 114.2 / 466.3 | Miss |
| audit-h11 | Direct · delayed LITERAL− · 15s | 175.4 / 118.3 | 61.6 / 104.5 / 139.4 / 153.4 | 58.1 / 96.2 / 131.3 / 154.7 | Miss |
| audit-h12 | Exit · delayed LITERAL− · 15s | 198.9 / 213.3 | 67.1 / 111.4 / 144.2 / 154.1 | 58.5 / 104.7 / 138.1 / 163.1 | Miss |
| audit-mobile-drain | drain 5/5 | 2.8 / — | 75.6 / 276.1 / 490.9 / 953.4 | — | Incomplete |
| audit-mobile-fast-exit | fast-exit 170/88 | 40.6 / 53.3 | 71.4 / 151.0 / 270.8 / 289.7 | 70.7 / 212.0 / 361.8 / 424.5 | Complete |
| audit-mobile-file | file 5/5 | 2.9 / 1.6 | 105.4 / 290.3 / 709.7 / 869.6 | 60.4 / 198.5 / 528.5 / 948.4 | Miss · paths |
| audit-mobile-moderate | moderate 20/10 | 11.4 / 6.4 | 65.3 / 225.5 / 483.8 / 633.0 | 102.0 / 282.6 / 485.9 / 618.1 | Complete |
| audit-mobile-moderate-exit | moderate-exit 20/10 | 11.7 / 6.9 | 120.3 / 213.2 / 429.1 / 686.2 | 92.1 / 328.1 / 488.4 / 619.3 | Complete |
| audit-mobile-slow | slow 5/5 | 2.8 / 2.9 | 90.5 / 261.4 / 559.5 / 936.4 | 92.1 / 302.0 / 530.3 / 993.1 | Complete |
| audit-s1 | Home trace | 185.3 / 182.4 | 122.6 / 145.0 / 180.0 / 192.6 | 123.3 / 152.0 / 190.3 / 215.2 | Complete |
| audit-s2 | Home trace | 184.6 / 174.9 | 121.5 / 151.4 / 194.9 / 240.9 | 114.6 / 148.7 / 193.1 / 247.9 | Complete |
| audit-s3 | Dynamic | 181.1 / 200.6 | 121.5 / 149.8 / 184.4 / 229.4 | 117.7 / 154.7 / 186.8 / 268.4 | Complete |
| audit-s4 | 32 opens | 119.1 / 129.8 | 160.4 / 212.5 / 271.4 / 288.0 | 155.3 / 203.2 / 250.9 / 290.1 | Complete |
| audit-s5 | 32 opens | 120.8 / 131.8 | 161.7 / 212.5 / 254.6 / 343.9 | 158.9 / 207.7 / 259.6 / 273.2 | Complete |
| audit-s6 | Packet train | 123.9 / 121.9 | 166.4 / 224.6 / 267.5 / 328.6 | 176.9 / 240.6 / 291.3 / 357.2 | Complete |
| audit-s7 | Packet train | 122.5 / 123.2 | 164.5 / 224.0 / 279.2 / 388.2 | 163.7 / 233.2 / 286.9 / 436.5 | Complete |
| audit-s8 | RC4 archive | 72.1 / 51.0 | 170.9 / 276.2 / 424.8 / 546.5 | 189.6 / 298.1 / 435.2 / 709.5 | Miss · udp |
| audit-s9 | RC4 archive | 71.3 / 46.1 | 166.3 / 240.8 / 440.0 / 709.7 | 159.1 / 286.9 / 463.3 / 545.8 | Miss · udp |
| audit-s10 | Mixed direct | 109.3 / 130.5 | 163.3 / 233.9 / 307.7 / 378.1 | 163.7 / 227.3 / 293.0 / 300.9 | Complete |
| audit-s11 | Mixed exit | 120.5 / 123.3 | 164.2 / 239.1 / 296.8 / 408.7 | 166.9 / 227.0 / 277.8 / 298.8 | Complete |
| audit-s12 | RC5 archive | — / — | — | — | Incomplete |
| audit-s13 | RC5 archive | — / — | — | — | Incomplete |
| audit-s14 | Direct tail | 31.0 / 129.2 | 141.5 / 306.4 / 622.2 / 919.3 | 156.1 / 216.6 / 264.9 / 279.5 | Miss · opening_waves |
| audit-s15 | Exit tail | 94.4 / 125.5 | 141.0 / 233.1 / 371.0 / 426.9 | 151.0 / 214.2 / 262.4 / 297.1 | Complete |
| audit-s16 | Direct early | 63.8 / 131.1 | 95.2 / 167.8 / 319.3 / 750.4 | 85.6 / 121.8 / 155.9 / 295.3 | Complete |
| audit-s17 | Exit early | 125.7 / 131.1 | 81.1 / 136.2 / 211.9 / 324.2 | 87.2 / 118.2 / 155.8 / 183.2 | Complete |
| audit-s18 | Direct on exit timing | 92.7 / 129.0 | 162.2 / 226.1 / 369.8 / 424.9 | 159.8 / 212.1 / 268.0 / 283.1 | Complete |
| audit-s19 | Exit on direct timing | 44.6 / 129.8 | 162.7 / 307.7 / 570.9 / 690.5 | 159.9 / 214.4 / 266.6 / 324.0 | Miss · opening_waves |

## First 64-byte echo after TLS dial

| ID | Model | Returned / sent | RTT |
|---|---|---:|---|
| next-s4 | 32 opens | 32 / 32 | 172.7 / 261.3 / 415.1 / 560.4 |
| next-s5 | 32 opens | 32 / 32 | 191.0 / 264.8 / 521.5 / 562.0 |
| next-s6 | Packet train | 32 / 32 | 163.8 / 257.2 / 450.1 / 477.0 |
| next-s7 | Packet train | 32 / 32 | 175.8 / 279.3 / 429.0 / 459.5 |
| next-s8 | RC4 archive | 32 / 32 | 174.3 / 333.8 / 459.8 / 470.8 |
| next-s9 | RC4 archive | 32 / 32 | 213.0 / 315.7 / 447.7 / 462.5 |
| next-s10 | Mixed direct | 32 / 32 | 181.6 / 209.2 / 337.9 / 381.8 |
| next-s11 | Mixed exit | 32 / 32 | 181.0 / 249.2 / 367.5 / 374.8 |
| next-s12 | RC5 archive | 32 / 32 | 361.0 / 997.8 / 1825.2 / 2219.7 |
| next-s13 | RC5 archive | 26 / 32 | 335.5 / 639.4 / 1357.8 / 1530.2 |
| next-s14 | Direct tail | 32 / 32 | 306.3 / 495.4 / 757.3 / 757.3 |
| next-s15 | Exit tail | 32 / 32 | 165.4 / 225.0 / 310.9 / 311.9 |
| next-s16 | Direct early | 32 / 32 | 169.1 / 193.2 / 913.6 / 913.7 |
| next-s17 | Exit early | 32 / 32 | 92.3 / 118.6 / 218.2 / 413.5 |
| next-s18 | Direct on exit timing | 32 / 32 | 168.2 / 189.3 / 291.4 / 300.5 |
| next-s19 | Exit on direct timing | 32 / 32 | 281.1 / 418.0 / 644.8 / 645.2 |
| audit-s4 | 32 opens | 32 / 32 | 169.9 / 250.0 / 367.0 / 431.7 |
| audit-s5 | 32 opens | 32 / 32 | 153.0 / 271.9 / 458.7 / 502.4 |
| audit-s6 | Packet train | 32 / 32 | 169.7 / 260.1 / 440.9 / 466.1 |
| audit-s7 | Packet train | 32 / 32 | 185.7 / 240.5 / 434.4 / 481.0 |
| audit-s8 | RC4 archive | 32 / 32 | 184.3 / 344.7 / 451.7 / 484.3 |
| audit-s9 | RC4 archive | 32 / 32 | 212.2 / 310.5 / 456.7 / 522.1 |
| audit-s10 | Mixed direct | 32 / 32 | 193.5 / 229.7 / 323.6 / 377.9 |
| audit-s11 | Mixed exit | 32 / 32 | 187.4 / 230.6 / 446.0 / 446.0 |
| audit-s12 | RC5 archive | 31 / 32 | 353.3 / 914.3 / 1805.3 / 1888.5 |
| audit-s13 | RC5 archive | 32 / 32 | 255.7 / 832.3 / 2056.3 / 2259.1 |
| audit-s14 | Direct tail | 32 / 32 | 329.8 / 474.2 / 685.2 / 727.6 |
| audit-s15 | Exit tail | 32 / 32 | 170.4 / 206.6 / 393.3 / 393.7 |
| audit-s16 | Direct early | 32 / 32 | 157.9 / 232.3 / 373.1 / 387.4 |
| audit-s17 | Exit early | 32 / 32 | 102.3 / 113.7 / 302.3 / 302.3 |
| audit-s18 | Direct on exit timing | 32 / 32 | 179.9 / 226.5 / 337.6 / 355.9 |
| audit-s19 | Exit on direct timing | 32 / 32 | 311.3 / 414.5 / 528.8 / 529.5 |
| rc-s4 | 32 opens | 32 / 32 | 153.9 / 246.0 / 484.5 / 493.1 |
| rc-s5 | 32 opens | 32 / 32 | 158.3 / 226.0 / 431.0 / 432.5 |
| rc-s6 | Packet train | 32 / 32 | 160.5 / 257.1 / 468.1 / 482.2 |
| rc-s7 | Packet train | 32 / 32 | 157.4 / 256.0 / 497.4 / 516.4 |
| rc-s8 | RC4 archive | 32 / 32 | 222.4 / 344.9 / 522.1 / 545.8 |
| rc-s9 | RC4 archive | 32 / 32 | 188.2 / 330.6 / 499.2 / 560.6 |
| rc-s10 | Mixed direct | 32 / 32 | 196.5 / 243.8 / 391.0 / 414.2 |
| rc-s11 | Mixed exit | 32 / 32 | 237.2 / 249.8 / 379.9 / 491.2 |
| rc-s12 | RC5 archive | 32 / 32 | 428.7 / 893.8 / 1833.2 / 1843.7 |
| rc-s13 | RC5 archive | 32 / 32 | 383.8 / 823.6 / 2528.2 / 2610.4 |
| rc-s14 | Direct tail | 32 / 32 | 387.4 / 573.0 / 790.3 / 790.5 |
| rc-s15 | Exit tail | 32 / 32 | 167.1 / 230.1 / 292.5 / 325.4 |
| rc-s16 | Direct early | 32 / 32 | 156.4 / 178.0 / 418.1 / 550.0 |
| rc-s17 | Exit early | 32 / 32 | 96.1 / 109.2 / 235.2 / 288.7 |
| rc-s18 | Direct on exit timing | 32 / 32 | 165.2 / 208.0 / 336.9 / 337.0 |
| rc-s19 | Exit on direct timing | 32 / 32 | 355.0 / 473.7 / 779.4 / 779.5 |
| c1-s4 | 32 opens | 32 / 32 | 172.9 / 253.5 / 456.8 / 466.7 |
| c1-s5 | 32 opens | 32 / 32 | 174.7 / 288.2 / 482.2 / 566.6 |
| c1-s6 | Packet train | 32 / 32 | 173.9 / 301.8 / 478.8 / 496.6 |
| c1-s7 | Packet train | 32 / 32 | 156.6 / 243.0 / 378.9 / 503.6 |
| c1-s8 | RC4 archive | 32 / 32 | 186.4 / 308.7 / 424.6 / 431.7 |
| c1-s9 | RC4 archive | 32 / 32 | 210.4 / 378.6 / 507.1 / 552.6 |
| c1-s10 | Mixed direct | 32 / 32 | 171.0 / 248.4 / 431.5 / 551.9 |
| c1-s11 | Mixed exit | 32 / 32 | 177.8 / 233.1 / 405.2 / 501.0 |
| c1-s12 | RC5 archive | 2 / 32 | 565.4 / 1659.1 / 2752.7 / 2752.7 |
| c1-s13 | RC5 archive | 32 / 32 | 330.3 / 778.2 / 1216.1 / 1297.1 |
| c1-s14 | Direct tail | 32 / 32 | 397.4 / 611.9 / 1092.0 / 1220.1 |
| c1-s15 | Exit tail | 32 / 32 | 170.3 / 222.8 / 316.4 / 357.7 |
| c1-s16 | Direct early | 32 / 32 | 193.9 / 270.9 / 400.9 / 401.0 |
| c1-s17 | Exit early | 32 / 32 | 95.6 / 128.5 / 222.5 / 296.3 |
| c1-s18 | Direct on exit timing | 32 / 32 | 178.2 / 213.4 / 397.9 / 411.4 |
| c1-s19 | Exit on direct timing | 32 / 32 | 354.5 / 620.2 / 1189.0 / 1221.6 |

## UDP over IMAP · individual echo timing

| ID | Scenario | Returned / sent ↓ | Download RTT | Returned / sent ↑ | Upload RTT |
|---|---|---:|---|---:|---|
| next-s6 | Packet train | 600 / 600 | 178.3 / 382.8 / 489.9 / 690.3 | 300 / 300 | 170.9 / 232.3 / 293.0 / 499.4 |
| next-s7 | Packet train | 600 / 600 | 195.8 / 381.5 / 465.0 / 563.1 | 300 / 300 | 163.4 / 239.4 / 294.5 / 446.8 |
| next-s8 | RC4 archive | 600 / 600 | 322.2 / 472.7 / 568.5 / 651.8 | 300 / 300 | 172.6 / 312.7 / 611.8 / 1022.0 |
| next-s9 | RC4 archive | 600 / 600 | 332.8 / 473.6 / 609.8 / 701.3 | 299 / 300 | 174.3 / 322.0 / 971.6 / 1449.7 |
| next-s10 | Mixed direct | 1350 / 1350 | 159.2 / 236.6 / 304.8 / 791.3 | 720 / 720 | 162.0 / 229.0 / 286.5 / 485.9 |
| next-s11 | Mixed exit | 1350 / 1350 | 160.7 / 231.2 / 330.9 / 905.7 | 720 / 720 | 162.1 / 228.0 / 286.6 / 487.2 |
| next-s12 | RC5 archive | 206 / 1350 | 429.1 / 1977.3 / 2920.3 / 2995.5 | — / — | — |
| next-s13 | RC5 archive | 391 / 1350 | 229.3 / 1070.8 / 2757.0 / 2991.2 | — / — | — |
| next-s14 | Direct tail | 1350 / 1350 | 219.6 / 369.7 / 865.1 / 1328.6 | 720 / 720 | 150.7 / 217.0 / 281.0 / 438.9 |
| next-s15 | Exit tail | 1350 / 1350 | 165.6 / 254.7 / 381.2 / 833.0 | 720 / 720 | 147.1 / 220.0 / 268.1 / 511.0 |
| next-s16 | Direct early | 1350 / 1350 | 122.0 / 192.5 / 496.7 / 1006.9 | 720 / 720 | 79.6 / 123.4 / 153.9 / 297.8 |
| next-s17 | Exit early | 1350 / 1350 | 89.3 / 142.0 / 284.8 / 617.3 | 720 / 720 | 86.1 / 121.1 / 154.5 / 265.9 |
| next-s18 | Direct on exit timing | 1350 / 1350 | 163.9 / 263.1 / 377.5 / 663.6 | 720 / 720 | 147.1 / 216.2 / 271.5 / 442.1 |
| next-s19 | Exit on direct timing | 1350 / 1350 | 217.0 / 373.1 / 880.8 / 1288.1 | 720 / 720 | 148.9 / 218.1 / 282.6 / 419.6 |
| audit-s6 | Packet train | 600 / 600 | 198.5 / 380.2 / 468.0 / 683.8 | 300 / 300 | 160.4 / 241.4 / 293.8 / 508.4 |
| audit-s7 | Packet train | 600 / 600 | 181.8 / 382.7 / 482.6 / 659.7 | 300 / 300 | 163.5 / 237.4 / 302.8 / 529.6 |
| audit-s8 | RC4 archive | 600 / 600 | 320.8 / 466.2 / 599.6 / 703.9 | 300 / 300 | 191.1 / 320.8 / 891.6 / 1306.1 |
| audit-s9 | RC4 archive | 600 / 600 | 311.8 / 464.7 / 599.5 / 804.9 | 300 / 300 | 174.0 / 309.5 / 928.4 / 1405.6 |
| audit-s10 | Mixed direct | 1350 / 1350 | 160.8 / 230.6 / 290.9 / 731.3 | 720 / 720 | 161.6 / 228.3 / 293.3 / 509.2 |
| audit-s11 | Mixed exit | 1350 / 1350 | 158.8 / 235.0 / 379.0 / 865.3 | 720 / 720 | 157.9 / 230.6 / 291.8 / 467.3 |
| audit-s12 | RC5 archive | 113 / 1350 | 438.8 / 1183.4 / 2776.0 / 2917.4 | — / — | — |
| audit-s13 | RC5 archive | 601 / 1350 | 323.2 / 1770.1 / 2858.1 / 2985.6 | — / — | — |
| audit-s14 | Direct tail | 1350 / 1350 | 228.2 / 374.3 / 819.7 / 1436.4 | 720 / 720 | 144.7 / 220.7 / 268.4 / 393.5 |
| audit-s15 | Exit tail | 1350 / 1350 | 166.6 / 258.2 / 363.5 / 819.1 | 720 / 720 | 146.8 / 226.3 / 282.3 / 571.7 |
| audit-s16 | Direct early | 1350 / 1350 | 120.3 / 188.6 / 496.6 / 919.2 | 720 / 720 | 81.8 / 120.9 / 151.8 / 295.6 |
| audit-s17 | Exit early | 1350 / 1350 | 91.4 / 138.1 / 199.1 / 549.6 | 720 / 720 | 82.7 / 117.4 / 149.8 / 350.9 |
| audit-s18 | Direct on exit timing | 1350 / 1350 | 170.2 / 257.7 / 373.4 / 608.0 | 720 / 720 | 143.9 / 217.1 / 270.7 / 571.5 |
| audit-s19 | Exit on direct timing | 1350 / 1350 | 220.9 / 378.6 / 829.9 / 1480.0 | 720 / 720 | 145.2 / 219.2 / 280.6 / 530.8 |
| rc-s6 | Packet train | 600 / 600 | 182.5 / 385.8 / 467.3 / 513.1 | 300 / 300 | 164.3 / 233.9 / 285.6 / 438.0 |
| rc-s7 | Packet train | 600 / 600 | 187.1 / 376.7 / 463.5 / 562.3 | 300 / 300 | 162.5 / 239.3 / 286.3 / 463.1 |
| rc-s8 | RC4 archive | 600 / 600 | 299.7 / 474.7 / 581.0 / 737.6 | 300 / 300 | 192.4 / 327.3 / 571.9 / 1098.5 |
| rc-s9 | RC4 archive | 600 / 600 | 345.3 / 457.7 / 539.4 / 625.9 | 300 / 300 | 164.6 / 326.7 / 804.4 / 1183.5 |
| rc-s10 | Mixed direct | 1350 / 1350 | 167.9 / 241.8 / 354.9 / 715.8 | 720 / 720 | 158.7 / 231.3 / 293.7 / 554.6 |
| rc-s11 | Mixed exit | 1350 / 1350 | 165.9 / 244.6 / 431.6 / 739.2 | 720 / 720 | 159.3 / 235.4 / 297.0 / 476.1 |
| rc-s12 | RC5 archive | 218 / 1350 | 482.0 / 1968.9 / 2935.9 / 2986.8 | 720 / 720 | 238.6 / 674.7 / 1434.5 / 2085.0 |
| rc-s13 | RC5 archive | 478 / 1350 | 312.1 / 1645.8 / 2846.3 / 2996.7 | — / — | — |
| rc-s14 | Direct tail | 1350 / 1350 | 222.8 / 379.7 / 852.9 / 1234.6 | 720 / 720 | 147.5 / 218.6 / 275.7 / 401.1 |
| rc-s15 | Exit tail | 1350 / 1350 | 165.8 / 256.9 / 372.8 / 819.9 | 720 / 720 | 147.2 / 223.0 / 287.0 / 538.9 |
| rc-s16 | Direct early | 1350 / 1350 | 119.3 / 192.0 / 416.3 / 1059.5 | 720 / 720 | 87.4 / 124.2 / 153.8 / 325.8 |
| rc-s17 | Exit early | 1350 / 1350 | 95.0 / 139.7 / 195.2 / 613.4 | 720 / 720 | 82.6 / 122.2 / 147.0 / 216.8 |
| rc-s18 | Direct on exit timing | 1350 / 1350 | 171.1 / 264.5 / 371.1 / 694.9 | 720 / 720 | 147.2 / 214.7 / 278.0 / 512.4 |
| rc-s19 | Exit on direct timing | 1350 / 1350 | 226.9 / 370.6 / 874.5 / 1258.8 | 720 / 720 | 145.2 / 216.3 / 279.2 / 490.5 |
| c1-s6 | Packet train | 600 / 600 | 191.2 / 384.0 / 475.4 / 598.8 | 300 / 300 | 163.3 / 230.5 / 293.0 / 477.0 |
| c1-s7 | Packet train | 600 / 600 | 203.4 / 385.1 / 477.0 / 637.1 | 300 / 300 | 154.9 / 232.4 / 288.2 / 558.0 |
| c1-s8 | RC4 archive | 600 / 600 | 325.5 / 462.2 / 561.6 / 664.5 | 300 / 300 | 188.8 / 325.8 / 549.4 / 1052.5 |
| c1-s9 | RC4 archive | 600 / 600 | 338.1 / 475.8 / 638.6 / 781.2 | 300 / 300 | 172.5 / 309.5 / 829.1 / 1279.2 |
| c1-s10 | Mixed direct | 1350 / 1350 | 157.9 / 239.0 / 377.9 / 752.5 | 720 / 720 | 153.8 / 238.8 / 291.6 / 635.7 |
| c1-s11 | Mixed exit | 1350 / 1350 | 162.2 / 246.3 / 437.5 / 752.5 | 720 / 720 | 158.2 / 233.8 / 359.0 / 670.6 |
| c1-s12 | RC5 archive | 42 / 1350 | 394.2 / 729.1 / 1006.7 / 1066.0 | — / — | — |
| c1-s13 | RC5 archive | 283 / 1350 | 376.7 / 1843.6 / 2919.5 / 2986.3 | — / — | — |
| c1-s14 | Direct tail | 1350 / 1350 | 223.5 / 549.0 / 1817.4 / 2343.5 | 720 / 720 | 142.1 / 221.6 / 287.2 / 537.1 |
| c1-s15 | Exit tail | 1350 / 1350 | 165.5 / 262.6 / 386.6 / 761.9 | 720 / 720 | 142.2 / 227.6 / 278.6 / 413.4 |
| c1-s16 | Direct early | 1350 / 1350 | 119.1 / 231.6 / 519.0 / 887.3 | 720 / 720 | 77.8 / 127.2 / 159.2 / 446.2 |
| c1-s17 | Exit early | 1350 / 1350 | 92.8 / 154.2 / 323.3 / 594.6 | 720 / 720 | 85.3 / 126.4 / 219.7 / 593.2 |
| c1-s18 | Direct on exit timing | 1350 / 1350 | 167.2 / 266.6 / 428.6 / 758.0 | 720 / 720 | 145.1 / 225.9 / 285.0 / 521.2 |
| c1-s19 | Exit on direct timing | 1350 / 1350 | 228.1 / 410.9 / 1166.5 / 1806.1 | 720 / 720 | 145.6 / 220.4 / 270.0 / 421.5 |

## field · native home and cellular repeats

| ID | Model | Mbps ↓ / ↑ | Download RTT | Upload RTT | Verdict |
|---|---|---:|---|---|---|
| field-h1 | Direct · LITERAL− · 15s | 211.7 / 232.3 | 52.2 / 77.1 / 112.8 / 449.2 | 41.7 / 75.2 / 107.4 / 134.5 | Miss |
| field-h2 | Direct · LITERAL− · 15s | 217.7 / 234.0 | 48.3 / 75.4 / 106.8 / 120.8 | 50.8 / 70.9 / 107.7 / 114.2 | Miss |
| field-h3 | Exit · LITERAL− · 15s | 228.7 / 227.3 | 46.0 / 71.6 / 100.7 / 120.8 | 48.7 / 75.8 / 104.7 / 112.1 | strict |
| field-h4 | Exit · LITERAL− · 15s | 205.3 / 235.3 | 52.5 / 79.7 / 103.6 / 140.9 | 44.7 / 76.0 / 102.7 / 110.4 | Miss |
| field-h5 | Direct · LITERAL+ · 15s | 233.7 / 221.4 | 41.0 / 78.1 / 105.8 / 121.2 | 46.5 / 77.4 / 103.6 / 119.5 | Miss |
| field-h6 | Exit · LITERAL+ · 15s | 229.7 / 238.5 | 46.5 / 78.7 / 105.0 / 117.7 | 48.8 / 75.3 / 108.5 / 119.2 | strict |
| field-h7 | Direct · LITERAL− · 60s | 248.2 / 225.0 | 42.8 / 77.1 / 109.1 / 134.0 | 47.9 / 75.0 / 107.9 / 125.3 | Miss |
| field-h8 | Exit · LITERAL− · 60s | 244.6 / 246.8 | 43.4 / 78.9 / 107.4 / 136.1 | 41.8 / 78.6 / 106.7 / 287.9 | Miss |
| field-h9 | Direct · LITERAL+ · 60s | 241.7 / 244.2 | 43.3 / 74.7 / 108.1 / 131.8 | 45.0 / 74.5 / 109.2 / 135.8 | Miss |
| field-h10 | Exit · LITERAL+ · 60s | 244.8 / 242.5 | 45.5 / 78.2 / 110.4 / 128.7 | 45.2 / 77.2 / 107.6 / 128.1 | Miss |
| field-h11 | Direct · delayed LITERAL− · 15s | 206.1 / 212.5 | 71.4 / 106.7 / 138.5 / 159.3 | 72.6 / 98.2 / 135.6 / 162.1 | Miss |
| field-h12 | Exit · delayed LITERAL− · 15s | 211.9 / 213.6 | 66.5 / 99.1 / 136.5 / 158.1 | 54.1 / 102.1 / 137.4 / 143.0 | Miss |
| field-mobile-drain | drain 5/5 | 2.8 / — | 100.1 / 287.4 / 489.1 / 679.1 | — | Incomplete |
| field-mobile-fast-exit | fast-exit 170/88 | 50.6 / 51.0 | 72.6 / 151.1 / 277.4 / 359.8 | 86.3 / 194.5 / 302.3 / 475.4 | Complete |
| field-mobile-file | file 5/5 | 2.9 / 3.2 | 99.6 / 313.7 / 825.8 / 851.9 | 107.6 / 330.2 / 698.2 / 946.0 | Miss · paths |
| field-mobile-moderate | moderate 20/10 | 11.6 / 6.8 | 71.3 / 202.2 / 332.3 / 513.1 | 116.5 / 306.6 / 506.2 / 719.1 | Complete |
| field-mobile-moderate-exit | moderate-exit 20/10 | 11.3 / 6.8 | 92.9 / 245.6 / 377.8 / 410.0 | 100.3 / 306.9 / 518.1 / 735.3 | Complete |
| field-mobile-slow | slow 5/5 | 2.8 / 2.8 | 76.7 / 305.7 / 491.7 / 770.7 | 65.3 / 324.6 / 591.9 / 1531.8 | Miss · paths |


## rc · native home and cellular repeats

| ID | Model | Mbps ↓ / ↑ | Download RTT | Upload RTT | Verdict |
|---|---|---:|---|---|---|
| rc-h1 | Direct · LITERAL− · 15s | 215.6 / 237.1 | 51.3 / 80.5 / 106.5 / 125.5 | 45.4 / 76.8 / 113.4 / 115.3 | Miss |
| rc-h2 | Direct · LITERAL− · 15s | 216.0 / 232.7 | 40.7 / 74.8 / 102.4 / 129.7 | 46.7 / 79.6 / 108.8 / 124.8 | Miss |
| rc-h3 | Exit · LITERAL− · 15s | 219.1 / 228.9 | 49.4 / 74.6 / 102.6 / 107.7 | 51.3 / 79.4 / 106.1 / 122.2 | Miss |
| rc-h4 | Exit · LITERAL− · 15s | 226.5 / 229.5 | 44.4 / 77.4 / 115.5 / 146.2 | 41.6 / 79.1 / 118.3 / 127.9 | Miss |
| rc-h5 | Direct · LITERAL+ · 15s | 240.4 / 237.2 | 46.4 / 76.1 / 109.2 / 123.3 | 44.0 / 75.2 / 108.4 / 122.6 | strict, latency |
| rc-h6 | Exit · LITERAL+ · 15s | 229.0 / 220.2 | 47.5 / 78.0 / 107.9 / 121.4 | 45.8 / 76.9 / 109.6 / 138.1 | Miss |
| rc-h7 | Direct · LITERAL− · 60s | 244.0 / 239.9 | 48.3 / 77.7 / 104.9 / 140.8 | 43.0 / 77.0 / 105.0 / 120.1 | Miss |
| rc-h8 | Exit · LITERAL− · 60s | 247.8 / 240.4 | 45.6 / 76.5 / 104.2 / 136.1 | 45.6 / 77.5 / 110.9 / 126.7 | Miss |
| rc-h9 | Direct · LITERAL+ · 60s | 244.1 / 249.7 | 45.9 / 75.9 / 109.2 / 135.0 | 47.0 / 75.6 / 112.1 / 141.6 | Miss |
| rc-h10 | Exit · LITERAL+ · 60s | 248.3 / 245.9 | 42.9 / 76.8 / 107.5 / 135.4 | 44.1 / 77.6 / 109.7 / 131.2 | Miss |
| rc-h11 | Direct · delayed LITERAL− · 15s | 204.2 / 191.7 | 62.8 / 102.9 / 135.8 / 163.1 | 65.9 / 97.6 / 131.2 / 139.9 | Miss |
| rc-h12 | Exit · delayed LITERAL− · 15s | 192.6 / 106.3 | 56.2 / 96.4 / 134.1 / 139.8 | 59.1 / 97.0 / 149.2 / 318.2 | Miss |
| rc-mobile-drain | drain 5/5 | 2.8 / — | 64.2 / 288.7 / 512.7 / 980.5 | — | Incomplete |
| rc-mobile-fast-exit | fast-exit 170/88 | 50.8 / 52.5 | 66.3 / 156.2 / 282.9 / 322.2 | 93.4 / 207.9 / 313.8 / 341.8 | Complete |
| rc-mobile-file | file 5/5 | 3.0 / 3.1 | 96.5 / 271.1 / 773.9 / 923.8 | 142.8 / 363.5 / 681.5 / 955.3 | Miss · paths |
| rc-mobile-moderate | moderate 20/10 | 11.2 / 6.7 | 83.3 / 217.9 / 431.8 / 491.5 | 136.3 / 307.6 / 504.3 / 614.9 | Complete |
| rc-mobile-moderate-exit | moderate-exit 20/10 | 11.9 / 6.9 | 84.4 / 219.7 / 559.6 / 628.9 | 120.1 / 304.3 / 491.9 / 522.1 | Complete |
| rc-mobile-slow | slow 5/5 | 2.9 / 2.9 | 97.8 / 336.2 / 560.6 / 961.7 | 94.7 / 335.3 / 507.9 / 1351.9 | Miss · paths |


## c1 · native home and cellular repeats

| ID | Model | Mbps ↓ / ↑ | Download RTT | Upload RTT | Verdict |
|---|---|---:|---|---|---|
| c1-h1 | Direct · LITERAL− · 15s | 223.8 / 223.7 | 46.6 / 75.9 / 102.6 / 107.9 | 45.1 / 77.5 / 108.4 / 121.1 | Miss |
| c1-h2 | Direct · LITERAL− · 15s | 233.9 / 210.6 | 47.7 / 77.2 / 105.5 / 109.2 | 49.5 / 76.9 / 96.7 / 105.8 | Miss |
| c1-h3 | Exit · LITERAL− · 15s | 229.2 / 216.0 | 40.9 / 80.1 / 115.7 / 121.4 | 46.6 / 74.7 / 109.7 / 127.2 | Miss |
| c1-h4 | Exit · LITERAL− · 15s | 222.1 / 233.3 | 42.8 / 75.7 / 97.4 / 110.6 | 47.1 / 79.7 / 107.4 / 124.3 | Miss |
| c1-mobile-drain | drain 5/5 | 2.4 / — | 61.9 / 287.4 / 610.3 / 826.4 | — | Incomplete |
| c1-mobile-fast-exit | fast-exit 170/88 | 43.5 / 46.7 | 78.7 / 147.2 / 288.5 / 326.3 | 70.7 / 180.5 / 340.9 / 435.4 | Complete |
| c1-mobile-file | file 5/5 | 2.7 / 3.0 | 58.6 / 260.3 / 683.9 / 927.9 | 105.7 / 365.7 / 654.9 / 975.1 | Miss · paths |
| c1-mobile-moderate | moderate 20/10 | 10.6 / 5.0 | 82.8 / 228.5 / 465.3 / 596.3 | 62.1 / 296.7 / 526.9 / 693.0 | Complete |
| c1-mobile-moderate-exit | moderate-exit 20/10 | 10.8 / 5.3 | 78.8 / 239.9 / 481.1 / 697.1 | 92.8 / 288.3 / 533.9 / 679.4 | Complete |
| c1-mobile-slow | slow 5/5 | 2.5 / 2.5 | 78.2 / 338.9 / 676.9 / 942.8 | 61.9 / 321.1 / 674.5 / 1505.6 | Miss · paths |

## Intermediate replay and archive controls

| ID | Model | Mbps ↓ / ↑ | Download RTT | Upload RTT | Verdict |
|---|---|---:|---|---|---|
| rc-s1 | Home trace | 182.0 / 176.9 | 115.7 / 153.3 / 189.3 / 211.4 | 114.2 / 160.8 / 194.4 / 271.4 | Complete |
| rc-s2 | Home trace | 179.2 / 128.0 | 112.1 / 154.3 / 183.5 / 205.9 | 113.7 / 151.6 / 191.5 / 765.9 | Complete |
| rc-s3 | Dynamic | 204.2 / 233.9 | 113.7 / 151.5 / 187.5 / 214.2 | 127.3 / 164.7 / 216.4 / 239.4 | Complete |
| rc-s4 | 32 opens | 113.3 / 79.1 | 161.6 / 212.9 / 265.3 / 417.6 | 160.6 / 220.4 / 335.5 / 664.6 | Complete |
| rc-s5 | 32 opens | 123.9 / 125.0 | 157.4 / 206.5 / 260.6 / 279.7 | 159.6 / 199.5 / 256.6 / 268.8 | Complete |
| rc-s6 | Packet train | 114.7 / 132.1 | 157.2 / 234.2 / 288.3 / 327.0 | 164.4 / 230.3 / 283.7 / 384.4 | Complete |
| rc-s7 | Packet train | 128.0 / 117.8 | 168.0 / 219.0 / 263.6 / 344.7 | 162.2 / 234.4 / 282.4 / 298.4 | Complete |
| rc-s8 | RC4 archive | 65.1 / 57.1 | 187.5 / 266.7 / 417.4 / 547.0 | 170.1 / 288.3 / 466.3 / 740.5 | Miss · paths, udp |
| rc-s9 | RC4 archive | 67.8 / 54.5 | 171.7 / 261.9 / 413.6 / 473.5 | 171.1 / 299.3 / 477.5 / 722.3 | Miss · udp |
| rc-s10 | Mixed direct | 123.5 / 126.7 | 161.0 / 222.5 / 288.8 / 406.9 | 163.8 / 228.9 / 295.0 / 327.4 | Complete |
| rc-s11 | Mixed exit | 119.6 / 125.4 | 159.1 / 227.3 / 303.7 / 577.9 | 164.1 / 226.4 / 280.1 / 422.6 | Complete |
| rc-s12 | RC5 archive | 9.6 / 5.5 | 154.8 / 276.6 / 977.5 / 1660.9 | 156.9 / 244.0 / 881.7 / 1000.8 | Incomplete |
| rc-s13 | RC5 archive | — / — | — | — | Incomplete |
| rc-s14 | Direct tail | 81.2 / 129.7 | 173.6 / 301.6 / 569.0 / 874.7 | 151.6 / 217.1 / 280.5 / 286.3 | Miss · opening_waves, paths |
| rc-s15 | Exit tail | 69.4 / 130.8 | 161.5 / 243.6 / 346.9 / 438.4 | 161.1 / 215.5 / 269.4 / 335.9 | Complete |
| rc-s16 | Direct early | 99.8 / 132.0 | 83.0 / 182.0 / 338.1 / 459.0 | 90.2 / 119.9 / 147.4 / 154.1 | Complete |
| rc-s17 | Exit early | 112.3 / 126.6 | 84.4 / 125.5 / 192.1 / 248.7 | 85.7 / 119.9 / 144.1 / 150.3 | Complete |
| rc-s18 | Direct on exit timing | 113.2 / 131.1 | 149.4 / 240.6 / 356.0 / 454.7 | 166.3 / 217.6 / 265.5 / 278.1 | Complete |
| rc-s19 | Exit on direct timing | 45.8 / 131.4 | 175.8 / 299.9 / 471.8 / 525.8 | 153.1 / 212.6 / 254.7 / 280.3 | Miss · opening_waves, paths |
| c1-s1 | Home trace | 175.3 / 163.8 | 118.6 / 149.5 / 181.4 / 233.1 | 119.2 / 147.7 / 184.8 / 190.1 | Complete |
| c1-s2 | Home trace | 177.0 / 189.4 | 113.0 / 147.9 / 189.6 / 197.5 | 115.0 / 151.2 / 186.9 / 215.0 | Complete |
| c1-s3 | Dynamic | 220.5 / 200.3 | 113.3 / 154.7 / 196.3 / 208.1 | 116.3 / 153.1 / 195.3 / 196.8 | Complete |
| c1-s4 | 32 opens | 122.1 / 123.6 | 158.6 / 209.2 / 260.3 / 337.9 | 161.1 / 210.0 / 249.3 / 272.9 | Complete |
| c1-s5 | 32 opens | 126.8 / 123.4 | 155.3 / 199.8 / 253.7 / 297.8 | 158.9 / 213.3 / 262.5 / 265.6 | Complete |
| c1-s6 | Packet train | 112.9 / 126.0 | 159.5 / 219.2 / 290.6 / 359.2 | 158.3 / 226.7 / 280.7 / 297.6 | Miss · paths |
| c1-s7 | Packet train | 125.8 / 127.9 | 154.7 / 217.7 / 286.1 / 588.4 | 151.9 / 227.6 / 276.4 / 287.6 | Complete |
| c1-s8 | RC4 archive | 62.3 / 44.4 | 157.8 / 255.3 / 392.6 / 500.3 | 156.9 / 268.7 / 399.0 / 593.6 | Miss · udp |
| c1-s9 | RC4 archive | 67.8 / 58.2 | 185.2 / 275.4 / 430.8 / 530.4 | 154.0 / 293.6 / 521.9 / 737.5 | Miss · paths, udp |
| c1-s10 | Mixed direct | 119.7 / 121.6 | 156.2 / 240.6 / 327.1 / 435.4 | 162.1 / 222.7 / 289.2 / 302.2 | Complete |
| c1-s11 | Mixed exit | 107.6 / 123.2 | 158.5 / 228.6 / 313.9 / 535.6 | 163.4 / 227.6 / 291.0 / 384.1 | Complete |
| c1-s12 | RC5 archive | — / — | — | — | Incomplete |
| c1-s13 | RC5 archive | — / — | — | — | Incomplete |
| c1-s14 | Direct tail | 42.4 / 130.9 | 148.6 / 289.1 / 1097.1 / 1736.2 | 158.7 / 214.5 / 283.7 / 515.6 | Miss · opening_waves, udp |
| c1-s15 | Exit tail | 66.1 / 128.6 | 142.5 / 240.3 / 391.1 / 470.1 | 159.9 / 219.3 / 273.0 / 292.2 | Complete |
| c1-s16 | Direct early | 87.3 / 131.9 | 83.3 / 191.4 / 394.0 / 1008.6 | 85.1 / 124.7 / 153.4 / 332.2 | Complete |
| c1-s17 | Exit early | 120.2 / 121.9 | 91.6 / 145.4 / 289.4 / 728.0 | 79.1 / 121.3 / 150.2 / 593.3 | Complete |
| c1-s18 | Direct on exit timing | 95.8 / 125.9 | 148.9 / 246.5 / 367.8 / 521.4 | 153.1 / 215.2 / 277.2 / 298.5 | Complete |
| c1-s19 | Exit on direct timing | 30.0 / 124.0 | 155.9 / 292.0 / 673.8 / 710.4 | 152.0 / 217.8 / 275.8 / 281.2 | Miss · opening_waves, udp |
