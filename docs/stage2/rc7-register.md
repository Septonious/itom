# RC7 trial register

[Investigation, package and field instructions](rc7.md)

Each distribution is **minimum / median / p95 / maximum in milliseconds (replies/lost)**. A dash means unavailable. Rates are verified application Mbps over the measured interval. A partial interval does not establish completion. The last two columns separate the usability veto from the additional home policy checks. Zero home misses means that policy cleared the recorded checks in that trial. Use both columns. Counts refer to failed checks, so several can come from the same observation. CI retains the individual failure strings, raw samples and timing bins for a limited time.

- h1–2 and h3–4 use the ordinary direct and exit paths with synchronizing literals. h5–6 use non-synchronizing literals. h7–10 repeat the four configurations at 60 seconds. h11–12 are the delayed-service holdouts. The ordinary short runs use 15 seconds per direction.
- The mobile rows use 5/5 for file, slow and drain, 20/10 for moderate and 170/88 Mbps for fast. Timed runs cancel active downloads. The fixed file and unbounded origin test different obligations.
- s1–3 cover command delay and dynamic grants, s4–5 churn, s6–9 packet trains, s10–13 mixed direct and exit traffic, s14–17 observed service with late or early visibility and s18–19 exchanged routes. s20–21 rotate RC6 cost ranks. s22–23 fix service by line, s24 penalizes the two spare lines, s25–26 restore startup pressure with fixed service.
- s8–9, s12–13 and s23/26 are archived RC4, RC5 and RC6 products with qualification harness overlays. Their expected dirty checkouts are recorded separately. See the [replay matrix](https://github.com/Septonious/itom/blob/2fc9068ffbf837d871091ba593abcd3730d416c6/.github/workflows/itom-2-mail-replay.yml) for the frozen inputs.
- The second table in each section names failed 400 ms checks and missing data. For pinned observations the account is the same in both directions. An adaptive reply can use different lines. A lost sample counts even when the remaining median looks good.

## Packaged RC7

[Replay run](https://github.com/Septonious/itom/actions/runs/49193012278) · [Native run](https://github.com/Septonious/itom/actions/runs/49193012277) · 44 trials · 75,651 sample slots independently checked

| Trial | Source | Mbps ↓ / ↑ | Download RTT | Upload RTT | First TLS echo after dial | Issues + vetoes | Strict + latency misses |
|---|---|---|---|---|---|---|---|
| h1 | 2fc9068f | 224.2 / 211.8 | 49.4 / 75.2 / 102.1 / 107.8 (66/0) | 49.1 / 78.7 / 112.2 / 130.6 (64/0) | — | 0 | 3 + 7 |
| h2 | 2fc9068f | 232.0 / 238.7 | 49.3 / 78.0 / 104.4 / 110.5 (66/0) | 40.1 / 76.5 / 103.6 / 108.2 (64/0) | — | 0 | 0 + 1 |
| h3 | 2fc9068f | 232.4 / 212.5 | 50.5 / 75.2 / 111.3 / 124.1 (66/0) | 48.3 / 74.5 / 107.3 / 119.2 (63/0) | — | 0 | 1 + 4 |
| h4 | 2fc9068f | 218.0 / 220.2 | 47.3 / 78.1 / 98.6 / 114.4 (66/0) | 46.8 / 78.6 / 107.0 / 126.4 (64/0) | — | 0 | 2 + 1 |
| h5 | 2fc9068f | 228.3 / 233.7 | 51.3 / 77.3 / 102.1 / 108.4 (65/0) | 46.8 / 76.1 / 93.7 / 109.1 (63/0) | — | 0 | 0 + 4 |
| h6 | 2fc9068f | 212.2 / 228.6 | 48.4 / 79.1 / 106.7 / 131.9 (65/0) | 46.9 / 77.3 / 104.8 / 126.9 (63/0) | — | 0 | 2 + 3 |
| h7 | 2fc9068f | 246.5 / 225.6 | 43.1 / 77.2 / 101.8 / 120.9 (246/0) | 44.7 / 74.7 / 105.3 / 137.1 (244/0) | — | 0 | 2 + 3 |
| h8 | 2fc9068f | 243.8 / 244.8 | 43.9 / 76.2 / 107.2 / 123.5 (246/0) | 39.2 / 76.9 / 111.4 / 127.1 (243/0) | — | 0 | 1 + 1 |
| h9 | 2fc9068f | 244.9 / 246.5 | 44.8 / 75.4 / 107.5 / 125.7 (245/0) | 44.6 / 75.2 / 105.9 / 130.3 (243/0) | — | 0 | 2 + 3 |
| h10 | 2fc9068f | 240.5 / 246.9 | 44.6 / 75.5 / 101.9 / 122.5 (245/0) | 41.8 / 75.0 / 106.0 / 122.9 (243/0) | — | 0 | 1 + 6 |
| h11 | 2fc9068f | 193.0 / 215.8 | 60.2 / 105.6 / 139.7 / 152.4 (66/0) | 59.2 / 96.5 / 135.8 / 156.8 (64/0) | — | 0 | 55 + 140 |
| h12 | 2fc9068f | 178.4 / 155.0 | 63.1 / 99.3 / 135.4 / 167.4 (66/0) | 63.6 / 101.3 / 139.1 / 145.2 (65/0) | — | 0 | 37 + 125 |
| s1 | 2fc9068f | 169.6 / 181.7 | 120.6 / 145.9 / 193.7 / 237.3 (66/0) | 119.1 / 146.3 / 180.3 / 200.1 (63/0) | — | 0 | — |
| s2 | 2fc9068f | 176.8 / 192.7 | 118.6 / 151.1 / 189.7 / 201.7 (67/0) | 124.2 / 153.8 / 193.4 / 199.8 (64/0) | — | 0 | — |
| s3 | 2fc9068f | 209.0 / 223.2 | 124.3 / 155.2 / 181.1 / 195.7 (66/0) | 117.5 / 169.8 / 225.8 / 258.4 (63/0) | — | 0 | — |
| s4 | 2fc9068f | 124.6 / 131.5 | 159.1 / 204.2 / 254.9 / 268.5 (71/0) | 162.0 / 209.6 / 255.3 / 267.3 (66/0) | 174.1 / 249.1 / 407.4 / 424.0 (32/0) | 0 | — |
| s5 | 2fc9068f | 119.8 / 124.7 | 159.3 / 200.6 / 288.9 / 341.6 (70/0) | 156.2 / 210.6 / 256.6 / 282.9 (66/0) | 170.2 / 241.6 / 348.4 / 471.5 (32/0) | 0 | — |
| s6 | 2fc9068f | 125.1 / 124.0 | 161.1 / 221.9 / 282.7 / 415.3 (70/0) | 157.0 / 232.0 / 280.8 / 295.2 (65/0) | 154.1 / 239.9 / 362.1 / 395.4 (32/0) | 0 | — |
| s7 | 2fc9068f | 120.9 / 125.3 | 165.3 / 222.2 / 261.1 / 347.8 (71/0) | 158.1 / 226.0 / 294.1 / 315.4 (65/0) | 187.0 / 244.3 / 429.5 / 491.2 (32/0) | 0 | — |
| s8 | b0f82f39 overlay | 92.6 / 44.7 | 157.3 / 284.3 / 407.2 / 472.0 (62/0) | 172.2 / 287.2 / 406.6 / 704.0 (59/0) | 162.8 / 341.2 / 468.4 / 476.0 (32/0) | 0 | — |
| s9 | b0f82f39 overlay | 75.1 / 35.8 | 161.3 / 285.2 / 405.4 / 482.9 (63/0) | 155.2 / 280.3 / 461.1 / 673.3 (57/0) | 214.2 / 323.2 / 454.5 / 477.6 (32/0) | 0 | — |
| s10 | 2fc9068f | 118.9 / 125.2 | 166.8 / 230.3 / 275.9 / 341.6 (71/0) | 158.8 / 221.2 / 293.5 / 303.8 (65/0) | 188.9 / 225.5 / 411.2 / 425.7 (32/0) | 0 | — |
| s11 | 2fc9068f | 119.2 / 129.1 | 172.9 / 221.4 / 297.3 / 362.2 (71/0) | 164.4 / 227.3 / 279.2 / 294.6 (66/0) | 215.1 / 239.3 / 402.9 / 503.3 (32/0) | 0 | — |
| s12 | 0f4de5c5 overlay | — / — | — | — | 369.6 / 931.6 / 1978.8 / 2211.4 (32/0) | 14 | — |
| s13 | 0f4de5c5 overlay | — / — | — | — | 353.8 / 765.6 / 2549.5 / 2634.9 (32/0) | 14 | — |
| s14 | 2fc9068f | 39.0 / 128.5 | 162.2 / 285.3 / 581.9 / 905.1 (54/0) | 148.1 / 219.2 / 264.7 / 282.9 (66/0) | 300.2 / 389.0 / 670.4 / 840.1 (32/0) | 0 | — |
| s15 | 2fc9068f | 94.4 / 134.4 | 161.5 / 232.5 / 346.4 / 395.5 (68/0) | 153.3 / 217.0 / 266.4 / 286.1 (66/0) | 175.0 / 223.6 / 331.5 / 361.8 (32/0) | 0 | — |
| s16 | 2fc9068f | 83.9 / 135.6 | 89.4 / 176.9 / 347.5 / 486.7 (69/0) | 84.6 / 120.1 / 143.3 / 148.5 (65/0) | 186.7 / 229.8 / 425.0 / 675.7 (32/0) | 0 | — |
| s17 | 2fc9068f | 120.1 / 136.8 | 93.0 / 131.7 / 188.7 / 429.9 (70/0) | 90.4 / 115.9 / 150.2 / 157.7 (65/0) | 110.6 / 116.9 / 216.8 / 222.3 (32/0) | 0 | — |
| s18 | 2fc9068f | 106.4 / 122.4 | 163.5 / 246.5 / 351.3 / 379.3 (65/0) | 149.0 / 215.9 / 267.8 / 274.4 (66/0) | 165.4 / 208.7 / 342.8 / 342.9 (32/0) | 0 | — |
| s19 | 2fc9068f | 45.7 / 124.8 | 151.0 / 300.4 / 525.4 / 974.1 (53/0) | 147.0 / 216.1 / 266.9 / 284.4 (65/0) | 305.8 / 479.8 / 696.3 / 737.3 (32/0) | 1 | — |
| s20 | 2fc9068f | 128.7 / 118.1 | 141.2 / 241.1 / 288.5 / 356.7 (69/0) | 177.4 / 234.2 / 289.0 / 366.6 (65/0) | 191.2 / 274.9 / 434.2 / 434.2 (32/0) | 1 | — |
| s21 | 2fc9068f | 126.5 / 119.9 | 77.0 / 127.0 / 160.2 / 308.9 (69/0) | 91.4 / 133.0 / 164.3 / 273.4 (65/0) | 106.2 / 137.6 / 274.2 / 399.1 (32/0) | 0 | — |
| s22 | 2fc9068f | 124.2 / 126.4 | 122.4 / 187.8 / 261.1 / 319.5 (69/0) | 119.8 / 191.1 / 270.1 / 302.4 (66/0) | 144.8 / 211.0 / 324.8 / 324.8 (32/0) | 0 | — |
| s23 | fda57290 overlay | 126.8 / 123.1 | 166.6 / 230.4 / 307.9 / 379.6 (69/0) | 158.7 / 226.1 / 357.9 / 535.0 (62/0) | 213.1 / 244.1 / 394.2 / 496.3 (32/0) | 0 | — |
| s24 | 2fc9068f | 119.6 / 116.0 | 147.3 / 254.5 / 341.4 / 577.0 (66/0) | 168.2 / 254.6 / 311.3 / 425.9 (62/0) | 232.8 / 298.4 / 395.9 / 396.0 (32/0) | 0 | — |
| s25 | 2fc9068f | 112.5 / 118.2 | 123.3 / 205.6 / 292.2 / 345.9 (70/0) | 121.5 / 191.5 / 322.4 / 1303.5 (60/0) | 166.5 / 192.6 / 254.8 / 282.5 (32/0) | 1 | — |
| s26 | fda57290 overlay | 121.7 / 130.0 | 165.7 / 237.4 / 298.7 / 340.8 (70/0) | 180.2 / 234.2 / 319.7 / 336.0 (64/0) | 217.0 / 266.5 / 480.6 / 480.9 (32/0) | 0 | — |
| mobile-drain | 2fc9068f | 2.8 / — | 94.7 / 311.3 / 507.9 / 672.7 (141/0) | — | — | 5 | — |
| mobile-fast-exit | 2fc9068f | 47.9 / 51.9 | 72.6 / 158.5 / 275.4 / 302.9 (59/0) | 57.5 / 185.9 / 309.2 / 374.1 (67/0) | — | 0 | — |
| mobile-file | 2fc9068f | 3.0 / 2.2 | 85.5 / 321.5 / 688.0 / 817.7 (32/0) | 67.7 / 251.8 / 554.3 / 978.5 (49/0) | — | 3 | — |
| mobile-moderate | 2fc9068f | 12.2 / 6.8 | 79.0 / 245.4 / 369.8 / 565.0 (56/0) | 102.6 / 338.2 / 506.5 / 609.1 (79/0) | — | 2 | — |
| mobile-moderate-exit | 2fc9068f | 10.6 / 6.8 | 76.4 / 204.0 / 508.9 / 554.2 (54/0) | 142.4 / 314.9 / 550.5 / 680.2 (79/0) | — | 1 | — |
| mobile-slow | 2fc9068f | 2.7 / 2.6 | 101.2 / 260.1 / 587.8 / 1000.8 (47/0) | 65.7 / 314.4 / 586.2 / 1278.3 (111/0) | — | 1 | — |

| Trial | Issue or veto | Affected distribution |
|---|---|---|
| s12 | worker did not complete | — |
| s12 | worker exit 1 | — |
| s12 | incomplete UDP train upload | — |
| s12 | UDP echo deadline missed | — |
| s12 | missing application replies download | — |
| s12 | missing application replies upload | — |
| s12 | missing application replies post_load | — |
| s12 | application/download missing RTT | — |
| s12 | application/post_load missing RTT | — (0/0) |
| s12 | application/upload missing RTT | — |
| s12 | udp/download median above 400 ms | 404.0 / 1632.0 / 2940.7 / 2999.7 (125/1225) |
| s12 | udp/download incomplete | 404.0 / 1632.0 / 2940.7 / 2999.7 (125/1225) |
| s12 | udp/upload missing RTT | — |
| s12 | opening_waves median above 400 ms | 369.6 / 931.6 / 1978.8 / 2211.4 (32/0) |
| s13 | worker did not complete | — |
| s13 | worker exit 1 | — |
| s13 | incomplete UDP train upload | — |
| s13 | UDP echo deadline missed | — |
| s13 | missing application replies download | — |
| s13 | missing application replies upload | — |
| s13 | missing application replies post_load | — |
| s13 | application/download missing RTT | — |
| s13 | application/post_load missing RTT | — (0/0) |
| s13 | application/upload missing RTT | — |
| s13 | udp/download median above 400 ms | 269.1 / 1636.7 / 2839.7 / 2998.7 (370/980) |
| s13 | udp/download incomplete | 269.1 / 1636.7 / 2839.7 / 2998.7 (370/980) |
| s13 | udp/upload missing RTT | — |
| s13 | opening_waves median above 400 ms | 353.8 / 765.6 / 2549.5 / 2634.9 (32/0) |
| s19 | opening_waves median above 400 ms | 305.8 / 479.8 / 696.3 / 737.3 (32/0) |
| s20 | paths/upload/a01 incomplete | 215.6 / 301.8 / 329.8 / 329.8 (5/1) |
| s25 | paths/upload/a02 median above 400 ms | 291.0 / 472.4 / 521.0 / 521.0 (5/0) |
| mobile-drain | worker did not complete | — |
| mobile-drain | worker exit 1 | — |
| mobile-drain | unverified upload | — |
| mobile-drain | application/post_load missing RTT | — (0/0) |
| mobile-drain | application/upload missing RTT | — |
| mobile-file | paths/burst_5000k/a07 median above 400 ms | 192.6 / 428.9 / 686.0 / 686.0 (4/0) |
| mobile-file | paths/download/a05 median above 400 ms | 315.7 / 424.9 / 775.2 / 775.2 (4/0) |
| mobile-file | paths/upload/a06 median above 400 ms | 168.0 / 540.0 / 896.6 / 896.6 (7/0) |
| mobile-moderate | paths/upload/a03 median above 400 ms | 139.8 / 424.8 / 713.8 / 713.8 (13/0) |
| mobile-moderate | paths/upload/a14 median above 400 ms | 312.7 / 412.6 / 740.2 / 740.2 (12/0) |
| mobile-moderate-exit | paths/download/a08 median above 400 ms | 199.3 / 405.8 / 724.2 / 724.2 (7/0) |
| mobile-slow | paths/upload/a01 median above 400 ms | 157.8 / 504.3 / 949.6 / 949.6 (15/0) |

Build identities, in order of product source, harness overlay, provider SHA-256 and worker SHA-256.

- [0f4de5c5](https://github.com/Septonious/itom/commit/0f4de5c59bedcacafe55b4c805c21a45ff14e9bc) · overlay · `c0db8e1719210ddc2521eb8364d5334a40d8555a9225a4a26de7b360e10dba9e` · `49b1dd62c08bb3b80c049eb9792040b5ecfc1f5a9329aa87708b8372f1104623`
- [2fc9068f](https://github.com/Septonious/itom/commit/2fc9068ffbf837d871091ba593abcd3730d416c6) · clean · `2ae8a5d892bff367c1acd252d75bc7394a274793c75dbede15501a99b5b09ef2` · `2f40c2372fd567113c938cb846d8eea19b5271d73b9c8e463a06fbbb68a5b3cb`
- [b0f82f39](https://github.com/Septonious/itom/commit/b0f82f3935de785d56661790671a66c5b54dc7c4) · overlay · `2e1735b0c005da0654c559f2f0ad3678cbfc0fcebaa23f3612f433491e8bf41e` · `ed224f77a753dc5b3240f08728aa8177f8449b202fc5dd7a587eb90da545b60c`
- [fda57290](https://github.com/Septonious/itom/commit/fda57290cc5cc3b32ac2a79809324272614f5509) · overlay · `6b04e6630de6f418ecd4eaa8a5004f262c9cb3e2261390c6835370112d34aac4` · `5fd8e2776383fc994ca65d98270a7ecae9a5a81ed6576de179d89fc5e913ef36`

## First RC7 experiment

[Replay run](https://github.com/Septonious/itom/actions/runs/49192307701) · [Native run](https://github.com/Septonious/itom/actions/runs/49192307662) · 42 trials · 68,577 sample slots independently checked

| Trial | Source | Mbps ↓ / ↑ | Download RTT | Upload RTT | First TLS echo after dial | Issues + vetoes | Strict + latency misses |
|---|---|---|---|---|---|---|---|
| h1 | e7a3a23b | 230.2 / 231.9 | 43.0 / 77.7 / 103.9 / 116.0 (66/0) | 48.2 / 73.9 / 102.6 / 107.4 (63/0) | — | 0 | 3 + 7 |
| h2 | e7a3a23b | 224.6 / 237.9 | 47.9 / 75.1 / 114.5 / 126.7 (65/0) | 47.6 / 79.4 / 103.6 / 109.9 (63/0) | — | 0 | 2 + 6 |
| h3 | e7a3a23b | 230.9 / 221.3 | 50.0 / 78.8 / 100.2 / 125.6 (66/0) | 46.4 / 77.0 / 106.7 / 117.6 (63/0) | — | 0 | 3 + 6 |
| h4 | e7a3a23b | 226.5 / 229.9 | 52.4 / 79.9 / 106.3 / 118.2 (66/0) | 53.2 / 74.6 / 103.2 / 108.0 (63/0) | — | 0 | 2 + 5 |
| h5 | e7a3a23b | 213.8 / 236.8 | 46.2 / 77.2 / 111.3 / 118.0 (65/0) | 52.4 / 74.1 / 102.5 / 116.7 (63/0) | — | 0 | 1 + 4 |
| h6 | e7a3a23b | 220.4 / 230.0 | 51.5 / 78.3 / 109.8 / 132.1 (66/0) | 47.9 / 75.4 / 105.8 / 111.8 (64/0) | — | 0 | 1 + 5 |
| h7 | e7a3a23b | 247.6 / 246.5 | 41.4 / 78.1 / 108.2 / 130.7 (245/0) | 42.3 / 77.5 / 104.8 / 128.5 (243/0) | — | 0 | 1 + 3 |
| h8 | e7a3a23b | 245.5 / 246.9 | 45.8 / 76.7 / 108.0 / 140.2 (246/0) | 41.7 / 74.5 / 104.1 / 134.1 (243/0) | — | 0 | 2 + 3 |
| h9 | e7a3a23b | 249.3 / 239.3 | 39.9 / 78.2 / 105.2 / 132.6 (245/0) | 40.8 / 75.9 / 109.8 / 127.8 (243/0) | — | 0 | 0 + 1 |
| h10 | e7a3a23b | 244.5 / 248.8 | 46.7 / 75.7 / 106.3 / 125.3 (245/0) | 43.7 / 75.8 / 108.3 / 133.3 (243/0) | — | 0 | 3 + 6 |
| h11 | e7a3a23b | 208.0 / 199.0 | 66.1 / 100.7 / 139.0 / 157.2 (65/0) | 62.9 / 103.0 / 134.7 / 155.6 (63/0) | — | 0 | 41 + 131 |
| h12 | e7a3a23b | 153.6 / 149.4 | 60.1 / 100.9 / 138.8 / 157.3 (71/0) | 59.7 / 104.8 / 135.7 / 148.8 (64/0) | — | 0 | 33 + 131 |
| s1 | e7a3a23b | 181.1 / 193.8 | 116.6 / 156.9 / 183.8 / 203.9 (66/0) | 116.3 / 155.3 / 187.2 / 206.9 (64/0) | — | 0 | — |
| s2 | e7a3a23b | 173.4 / 185.1 | 117.0 / 151.4 / 195.0 / 212.8 (67/0) | 112.7 / 157.3 / 189.2 / 214.3 (65/0) | — | 0 | — |
| s3 | e7a3a23b | 202.7 / 225.7 | 115.7 / 153.6 / 185.5 / 205.7 (66/0) | 124.8 / 169.0 / 209.7 / 238.7 (63/0) | — | 0 | — |
| s4 | e7a3a23b | 122.5 / 133.4 | 163.6 / 207.3 / 244.3 / 259.0 (70/0) | 156.5 / 209.9 / 253.5 / 256.0 (65/0) | 188.3 / 244.8 / 393.0 / 412.2 (32/0) | 0 | — |
| s5 | e7a3a23b | 117.7 / 131.3 | 160.1 / 211.4 / 266.8 / 398.2 (69/0) | 160.1 / 209.4 / 248.4 / 391.3 (65/0) | 155.3 / 252.0 / 432.4 / 454.2 (32/0) | 0 | — |
| s6 | e7a3a23b | 123.7 / 123.4 | 162.0 / 213.5 / 277.4 / 375.9 (71/0) | 169.3 / 228.8 / 282.4 / 285.6 (65/0) | 158.2 / 226.8 / 376.2 / 382.5 (32/0) | 0 | — |
| s7 | e7a3a23b | 122.9 / 126.6 | 160.8 / 224.3 / 277.3 / 320.7 (74/0) | 157.1 / 228.4 / 289.5 / 349.9 (66/0) | 174.3 / 278.4 / 397.5 / 429.2 (32/0) | 0 | — |
| s8 | b0f82f39 overlay | 75.3 / 48.7 | 173.9 / 279.8 / 418.8 / 461.8 (63/0) | 162.3 / 289.5 / 398.5 / 672.8 (55/0) | 168.9 / 329.3 / 440.4 / 502.0 (32/0) | 0 | — |
| s9 | b0f82f39 overlay | 54.9 / 48.4 | 158.6 / 252.5 / 478.1 / 565.4 (64/0) | 165.4 / 296.2 / 410.4 / 482.9 (61/0) | 222.1 / 347.2 / 521.5 / 594.4 (32/0) | 0 | — |
| s10 | e7a3a23b | 114.7 / 126.6 | 162.0 / 231.4 / 281.5 / 427.2 (69/0) | 159.6 / 239.3 / 283.1 / 297.1 (65/0) | 199.1 / 231.8 / 393.2 / 417.3 (32/0) | 0 | — |
| s11 | e7a3a23b | 123.9 / 129.5 | 164.3 / 233.6 / 286.3 / 394.6 (70/0) | 161.1 / 229.0 / 283.6 / 304.6 (66/0) | 191.0 / 246.5 / 334.9 / 358.7 (32/0) | 0 | — |
| s12 | 0f4de5c5 overlay | — / — | — | — | 371.9 / 710.5 / 1536.2 / 1772.3 (32/0) | 15 | — |
| s13 | 0f4de5c5 overlay | — / — | — | — | 316.5 / 580.0 / 1911.0 / 1912.0 (32/0) | 14 | — |
| s14 | e7a3a23b | 45.4 / 125.5 | 164.6 / 308.8 / 546.3 / 950.5 (52/0) | 150.8 / 221.0 / 266.7 / 285.9 (66/0) | 321.0 / 377.6 / 698.1 / 805.8 (32/0) | 1 | — |
| s15 | e7a3a23b | 99.6 / 126.4 | 155.4 / 229.9 / 338.5 / 359.9 (66/0) | 148.5 / 221.8 / 269.5 / 294.9 (65/0) | 179.2 / 207.6 / 414.7 / 720.3 (32/0) | 0 | — |
| s16 | e7a3a23b | 70.2 / 129.6 | 77.4 / 183.3 / 335.7 / 1008.4 (66/0) | 85.3 / 120.7 / 150.5 / 205.5 (65/0) | 177.9 / 237.9 / 584.2 / 650.1 (32/0) | 0 | — |
| s17 | e7a3a23b | 124.0 / 129.7 | 85.3 / 135.3 / 197.2 / 268.9 (70/0) | 83.9 / 117.1 / 147.8 / 154.1 (65/0) | 96.8 / 110.3 / 204.2 / 217.9 (32/0) | 0 | — |
| s18 | e7a3a23b | 104.1 / 130.2 | 158.3 / 243.7 / 340.7 / 372.3 (65/0) | 151.5 / 223.6 / 268.2 / 297.3 (66/0) | 169.6 / 223.8 / 302.7 / 303.1 (32/0) | 0 | — |
| s19 | e7a3a23b | 55.4 / 128.1 | 147.4 / 279.5 / 573.1 / 702.7 (55/0) | 147.7 / 218.0 / 270.7 / 295.6 (66/0) | 271.6 / 445.9 / 636.7 / 781.5 (32/0) | 2 | — |
| s20 | e7a3a23b | 123.7 / 118.8 | 138.8 / 236.0 / 299.0 / 349.3 (68/0) | 158.6 / 235.4 / 320.1 / 500.7 (63/0) | 216.4 / 262.9 / 395.2 / 395.4 (32/0) | 0 | — |
| s21 | e7a3a23b | 130.4 / 136.0 | 88.8 / 126.1 / 162.0 / 312.9 (69/0) | 92.4 / 128.7 / 156.2 / 520.8 (64/0) | 120.2 / 148.7 / 225.5 / 299.2 (32/0) | 0 | — |
| s22 | e7a3a23b | 110.5 / 134.4 | 127.3 / 191.3 / 299.9 / 476.4 (70/0) | 121.0 / 189.2 / 270.8 / 473.2 (65/0) | 137.8 / 192.4 / 313.4 / 327.8 (32/0) | 0 | — |
| s23 | fda57290 overlay | 120.9 / 133.2 | 178.2 / 234.1 / 287.5 / 356.9 (69/0) | 188.1 / 214.9 / 268.2 / 532.1 (65/0) | 187.2 / 235.6 / 379.7 / 420.1 (32/0) | 0 | — |
| s24 | e7a3a23b | 115.7 / 114.0 | 163.8 / 247.7 / 374.3 / 441.8 (66/0) | 147.7 / 246.2 / 313.7 / 370.4 (65/0) | 243.0 / 266.5 / 367.2 / 412.8 (32/0) | 2 | — |
| mobile-drain | e7a3a23b | 2.9 / — | 90.9 / 287.1 / 487.4 / 938.1 (144/0) | — | — | 7 | — |
| mobile-fast-exit | e7a3a23b | 52.3 / 34.5 | 76.6 / 151.8 / 268.7 / 313.0 (60/0) | 77.3 / 171.0 / 303.0 / 382.9 (80/0) | — | 0 | — |
| mobile-file | e7a3a23b | 2.9 / 2.7 | 125.6 / 287.4 / 826.6 / 947.0 (33/0) | 70.9 / 257.4 / 787.6 / 861.8 (38/0) | — | 1 | — |
| mobile-moderate | e7a3a23b | 11.3 / 6.6 | 66.1 / 216.5 / 417.2 / 657.0 (56/0) | 111.4 / 282.3 / 464.7 / 633.1 (89/0) | — | 1 | — |
| mobile-moderate-exit | e7a3a23b | 12.1 / 6.6 | 121.0 / 272.8 / 499.3 / 871.9 (51/0) | 81.3 / 309.2 / 498.8 / 639.7 (86/0) | — | 1 | — |
| mobile-slow | e7a3a23b | 2.4 / 2.4 | 77.4 / 251.3 / 598.8 / 688.8 (51/0) | 63.4 / 267.1 / 587.9 / 1022.2 (122/0) | — | 3 | — |

| Trial | Issue or veto | Affected distribution |
|---|---|---|
| s12 | worker did not complete | — |
| s12 | worker exit 1 | — |
| s12 | incomplete UDP train upload | — |
| s12 | UDP echo deadline missed | — |
| s12 | missing application replies download | — |
| s12 | missing application replies upload | — |
| s12 | missing application replies post_load | — |
| s12 | application/download missing RTT | — |
| s12 | application/post_load missing RTT | — (0/0) |
| s12 | application/upload missing RTT | — |
| s12 | udp/download median above 400 ms | 447.1 / 1949.7 / 2746.1 / 2881.2 (133/1217) |
| s12 | udp/download incomplete | 447.1 / 1949.7 / 2746.1 / 2881.2 (133/1217) |
| s12 | udp/upload missing RTT | — |
| s12 | paths/download/a07 median above 400 ms | 490.0 / 490.0 / 490.0 / 490.0 (1/0) |
| s12 | opening_waves median above 400 ms | 371.9 / 710.5 / 1536.2 / 1772.3 (32/0) |
| s13 | worker did not complete | — |
| s13 | worker exit 1 | — |
| s13 | incomplete UDP train upload | — |
| s13 | UDP echo deadline missed | — |
| s13 | missing application replies download | — |
| s13 | missing application replies upload | — |
| s13 | missing application replies post_load | — |
| s13 | application/download missing RTT | — |
| s13 | application/post_load missing RTT | — (0/0) |
| s13 | application/upload missing RTT | — |
| s13 | udp/download median above 400 ms | 312.1 / 1353.7 / 2738.6 / 2996.1 (254/1096) |
| s13 | udp/download incomplete | 312.1 / 1353.7 / 2738.6 / 2996.1 (254/1096) |
| s13 | udp/upload missing RTT | — |
| s13 | opening_waves median above 400 ms | 316.5 / 580.0 / 1911.0 / 1912.0 (32/0) |
| s14 | paths/download/a05 median above 400 ms | 429.8 / 429.8 / 429.8 / 429.8 (1/0) |
| s19 | paths/download/a04 median above 400 ms | 144.0 / 410.9 / 612.6 / 612.6 (3/0) |
| s19 | opening_waves median above 400 ms | 271.6 / 445.9 / 636.7 / 781.5 (32/0) |
| s24 | paths/download/a09 median above 400 ms | 240.0 / 400.3 / 417.7 / 417.7 (3/0) |
| s24 | paths/upload/a09 median above 400 ms | 337.0 / 412.3 / 422.3 / 422.3 (3/0) |
| mobile-drain | worker did not complete | — |
| mobile-drain | worker exit 1 | — |
| mobile-drain | unverified upload | — |
| mobile-drain | application/post_load missing RTT | — (0/0) |
| mobile-drain | application/upload missing RTT | — |
| mobile-drain | paths/burst_5000k/a06 median above 400 ms | 284.8 / 407.9 / 487.6 / 487.6 (4/0) |
| mobile-drain | paths/download/a03 median above 400 ms | 200.6 / 404.0 / 542.9 / 542.9 (15/0) |
| mobile-file | paths/download/a05 median above 400 ms | 521.0 / 521.0 / 521.0 / 521.0 (1/0) |
| mobile-moderate | paths/burst_5000k/a06 median above 400 ms | 506.9 / 506.9 / 506.9 / 506.9 (1/0) |
| mobile-moderate-exit | paths/upload/a01 median above 400 ms | 316.5 / 400.4 / 446.6 / 446.6 (8/0) |
| mobile-slow | paths/download/a06 median above 400 ms | 290.6 / 484.8 / 559.8 / 559.8 (5/0) |
| mobile-slow | paths/download/adaptive incomplete | 94.2 / 299.4 / 958.2 / 1026.5 (59/1) |
| mobile-slow | paths/upload/a08 median above 400 ms | 215.8 / 414.6 / 558.9 / 558.9 (13/0) |

Build identities, in order of product source, harness overlay, provider SHA-256 and worker SHA-256.

- [0f4de5c5](https://github.com/Septonious/itom/commit/0f4de5c59bedcacafe55b4c805c21a45ff14e9bc) · overlay · `c0db8e1719210ddc2521eb8364d5334a40d8555a9225a4a26de7b360e10dba9e` · `25fb21ad9d6d6e82b87b97ea5f78727c6069c01c2a750368274add848d201687`
- [b0f82f39](https://github.com/Septonious/itom/commit/b0f82f3935de785d56661790671a66c5b54dc7c4) · overlay · `2e1735b0c005da0654c559f2f0ad3678cbfc0fcebaa23f3612f433491e8bf41e` · `ed224f77a753dc5b3240f08728aa8177f8449b202fc5dd7a587eb90da545b60c`
- [e7a3a23b](https://github.com/Septonious/itom/commit/e7a3a23bac18677cb058e089794e1739f45131a5) · clean · `872ad4a3d23e0f1a17e7a07205387947edcfa46dfa3e33a4222993d07e75b3fc` · `24b4768f7d690c0b5ef5d2d2147c29ec41f64b90ca816455df20b4fb94899937`
- [fda57290](https://github.com/Septonious/itom/commit/fda57290cc5cc3b32ac2a79809324272614f5509) · overlay · `6b04e6630de6f418ecd4eaa8a5004f262c9cb3e2261390c6835370112d34aac4` · `d9bbbdc9aca508a0fc95425a32025ca033b7b8921a1f5bf7fce454d4e1ad8a76`

## RC6 product with new reproduction harness

[Replay run](https://github.com/Septonious/itom/actions/runs/49191440200) · [Native run](https://github.com/Septonious/itom/actions/runs/49191440122) · 31 trials · 52,781 sample slots independently checked

| Trial | Source | Mbps ↓ / ↑ | Download RTT | Upload RTT | First TLS echo after dial | Issues + vetoes | Strict + latency misses |
|---|---|---|---|---|---|---|---|
| h1 | 3d285ae6 | 226.7 / 230.2 | 53.2 / 78.4 / 103.9 / 109.1 (65/0) | 46.2 / 81.4 / 107.7 / 130.2 (64/0) | — | 0 | 0 + 0 |
| h2 | 3d285ae6 | 227.1 / 234.0 | 48.5 / 77.4 / 103.2 / 113.3 (65/0) | 43.0 / 75.5 / 108.4 / 124.2 (64/0) | — | 0 | 5 + 4 |
| h3 | 3d285ae6 | 228.0 / 224.6 | 47.3 / 76.2 / 107.1 / 118.3 (66/0) | 48.3 / 76.2 / 102.0 / 110.3 (63/0) | — | 0 | 1 + 3 |
| h4 | 3d285ae6 | 220.8 / 234.8 | 51.4 / 77.3 / 102.2 / 109.4 (66/0) | 48.6 / 80.9 / 107.9 / 118.8 (64/0) | — | 0 | 1 + 1 |
| s1 | 3d285ae6 | 183.3 / 177.8 | 111.3 / 150.7 / 186.3 / 204.0 (67/0) | 115.3 / 151.7 / 191.3 / 201.3 (64/0) | — | 0 | — |
| s2 | 3d285ae6 | 192.0 / 182.6 | 115.7 / 155.0 / 186.1 / 209.4 (67/0) | 123.8 / 151.6 / 177.9 / 385.3 (64/0) | — | 0 | — |
| s3 | 3d285ae6 | 189.6 / 166.0 | 122.2 / 150.1 / 190.7 / 271.5 (67/0) | 116.1 / 152.5 / 192.2 / 222.8 (64/0) | — | 0 | — |
| s4 | 3d285ae6 | 129.5 / 129.5 | 158.4 / 219.4 / 266.6 / 278.9 (70/0) | 156.9 / 210.5 / 271.1 / 292.1 (67/0) | 162.0 / 257.0 / 475.2 / 485.4 (32/0) | 0 | — |
| s5 | 3d285ae6 | 127.8 / 125.1 | 158.2 / 211.9 / 260.7 / 278.7 (70/0) | 158.8 / 207.0 / 264.3 / 295.2 (65/0) | 160.1 / 276.9 / 451.6 / 498.1 (32/0) | 0 | — |
| s6 | 3d285ae6 | 125.7 / 125.8 | 157.8 / 225.2 / 290.0 / 317.7 (70/0) | 161.7 / 230.1 / 287.6 / 326.3 (65/0) | 155.1 / 252.7 / 457.9 / 486.3 (32/0) | 0 | — |
| s7 | 3d285ae6 | 115.5 / 125.3 | 156.3 / 210.2 / 279.0 / 292.9 (72/0) | 164.4 / 219.5 / 281.4 / 288.5 (65/0) | 175.3 / 271.0 / 389.0 / 391.8 (32/0) | 0 | — |
| s8 | b0f82f39 overlay | 86.0 / 49.6 | 175.2 / 278.8 / 483.0 / 560.4 (59/0) | 158.9 / 288.1 / 454.9 / 789.9 (55/0) | 157.6 / 312.5 / 442.0 / 498.0 (32/0) | 0 | — |
| s9 | b0f82f39 overlay | 61.0 / 42.7 | 161.1 / 255.6 / 407.6 / 739.2 (65/0) | 153.1 / 258.0 / 419.8 / 705.1 (59/0) | 170.5 / 333.2 / 478.1 / 479.5 (32/0) | 0 | — |
| s10 | 3d285ae6 | 120.5 / 129.2 | 169.2 / 221.6 / 288.1 / 369.5 (68/0) | 155.5 / 227.7 / 291.5 / 366.4 (67/0) | 185.4 / 261.5 / 374.0 / 400.9 (32/0) | 0 | — |
| s11 | 3d285ae6 | 122.9 / 128.3 | 159.0 / 227.4 / 310.1 / 344.6 (70/0) | 167.3 / 229.7 / 296.8 / 334.9 (64/0) | 190.6 / 273.8 / 432.8 / 477.9 (32/0) | 0 | — |
| s12 | 0f4de5c5 overlay | — / — | — | — | 280.3 / 1016.9 / 2542.1 / 2724.0 (32/0) | 18 | — |
| s13 | 0f4de5c5 overlay | — / — | — | — | 314.8 / 1112.3 / 2314.6 / 2738.5 (28/4) | 16 | — |
| s14 | 3d285ae6 | 37.0 / 126.9 | 171.6 / 300.5 / 488.7 / 656.1 (58/0) | 150.7 / 211.8 / 267.0 / 280.6 (66/0) | 363.8 / 536.9 / 923.8 / 924.3 (32/0) | 1 | — |
| s15 | 3d285ae6 | 69.7 / 127.7 | 162.4 / 236.0 / 350.9 / 368.7 (74/0) | 147.6 / 221.4 / 267.5 / 271.5 (65/0) | 165.6 / 186.8 / 376.6 / 443.6 (32/0) | 0 | — |
| s16 | 3d285ae6 | 86.6 / 133.7 | 102.7 / 169.3 / 345.2 / 358.2 (69/0) | 82.4 / 116.7 / 153.3 / 163.1 (65/0) | 196.4 / 200.3 / 357.3 / 484.7 (32/0) | 0 | — |
| s17 | 3d285ae6 | 118.8 / 134.9 | 82.1 / 135.2 / 194.8 / 244.6 (69/0) | 88.9 / 120.4 / 149.7 / 160.7 (64/0) | 94.3 / 121.0 / 222.2 / 250.2 (32/0) | 0 | — |
| s18 | 3d285ae6 | 88.0 / 129.1 | 151.4 / 233.4 / 358.4 / 397.7 (67/0) | 151.8 / 214.9 / 269.3 / 282.8 (66/0) | 181.9 / 209.1 / 312.9 / 532.7 (32/0) | 0 | — |
| s19 | 3d285ae6 | 37.2 / 129.4 | 145.3 / 303.1 / 594.1 / 865.5 (57/0) | 151.9 / 216.7 / 267.0 / 285.5 (65/0) | 294.8 / 449.7 / 645.4 / 684.8 (32/0) | 1 | — |
| s20 | 3d285ae6 | 124.9 / 124.3 | 127.4 / 226.7 / 270.2 / 405.1 (70/0) | 177.5 / 234.0 / 282.9 / 333.1 (66/0) | 204.6 / 245.9 / 395.4 / 450.6 (32/0) | 0 | — |
| s21 | 3d285ae6 | 125.3 / 119.5 | 77.8 / 128.0 / 167.7 / 261.0 (70/0) | 94.6 / 128.3 / 154.8 / 162.6 (65/0) | 108.6 / 162.0 / 256.5 / 267.5 (32/0) | 0 | — |
| mobile-drain | 3d285ae6 | 2.8 / — | 62.5 / 304.8 / 497.3 / 638.9 (142/0) | — | — | 5 | — |
| mobile-fast-exit | 3d285ae6 | 56.7 / 53.6 | 61.8 / 155.6 / 245.8 / 287.3 (60/0) | 64.8 / 206.6 / 336.9 / 451.1 (67/0) | — | 0 | — |
| mobile-file | 3d285ae6 | 2.9 / 2.7 | 90.1 / 305.7 / 606.9 / 982.9 (34/0) | 73.1 / 258.2 / 711.6 / 943.1 (37/0) | — | 1 | — |
| mobile-moderate | 3d285ae6 | 11.3 / 6.1 | 63.0 / 232.0 / 434.8 / 558.1 (55/0) | 102.7 / 290.8 / 488.0 / 567.5 (89/0) | — | 0 | — |
| mobile-moderate-exit | 3d285ae6 | 11.4 / 6.2 | 102.4 / 214.7 / 542.4 / 617.4 (52/0) | 126.0 / 286.2 / 529.1 / 657.0 (81/0) | — | 1 | — |
| mobile-slow | 3d285ae6 | 2.8 / 2.5 | 95.3 / 307.3 / 605.3 / 977.9 (46/0) | 64.5 / 288.9 / 644.1 / 1209.3 (112/0) | — | 0 | — |

| Trial | Issue or veto | Affected distribution |
|---|---|---|
| s12 | worker did not complete | — |
| s12 | worker exit 1 | — |
| s12 | incomplete UDP train upload | — |
| s12 | UDP echo deadline missed | — |
| s12 | missing application replies download | — |
| s12 | missing application replies upload | — |
| s12 | missing application replies post_load | — |
| s12 | application/download missing RTT | — |
| s12 | application/post_load missing RTT | — (0/0) |
| s12 | application/upload missing RTT | — |
| s12 | udp/download median above 400 ms | 389.8 / 810.9 / 2888.2 / 2958.6 (67/1283) |
| s12 | udp/download incomplete | 389.8 / 810.9 / 2888.2 / 2958.6 (67/1283) |
| s12 | udp/upload missing RTT | — |
| s12 | paths/download/a01 median above 400 ms | 408.3 / 420.7 / 433.1 / 433.1 (2/0) |
| s12 | paths/download/a04 median above 400 ms | 404.3 / 486.9 / 569.6 / 569.6 (2/0) |
| s12 | paths/download/a05 median above 400 ms | 454.7 / 454.7 / 454.7 / 454.7 (1/0) |
| s12 | paths/download/adaptive median above 400 ms | 230.2 / 403.4 / 557.4 / 703.6 (65/0) |
| s12 | opening_waves median above 400 ms | 280.3 / 1016.9 / 2542.1 / 2724.0 (32/0) |
| s13 | worker did not complete | — |
| s13 | worker exit 1 | — |
| s13 | incomplete TLS opening waves | — |
| s13 | incomplete UDP train upload | — |
| s13 | UDP echo deadline missed | — |
| s13 | missing application replies download | — |
| s13 | missing application replies upload | — |
| s13 | missing application replies post_load | — |
| s13 | application/download missing RTT | — |
| s13 | application/post_load missing RTT | — (0/0) |
| s13 | application/upload missing RTT | — |
| s13 | udp/download median above 400 ms | 355.1 / 1717.5 / 2866.2 / 2991.2 (171/1179) |
| s13 | udp/download incomplete | 355.1 / 1717.5 / 2866.2 / 2991.2 (171/1179) |
| s13 | udp/upload missing RTT | — |
| s13 | opening_waves median above 400 ms | 314.8 / 1112.3 / 2314.6 / 2738.5 (28/4) |
| s13 | opening_waves incomplete | 314.8 / 1112.3 / 2314.6 / 2738.5 (28/4) |
| s14 | opening_waves median above 400 ms | 363.8 / 536.9 / 923.8 / 924.3 (32/0) |
| s19 | opening_waves median above 400 ms | 294.8 / 449.7 / 645.4 / 684.8 (32/0) |
| mobile-drain | worker did not complete | — |
| mobile-drain | worker exit 1 | — |
| mobile-drain | unverified upload | — |
| mobile-drain | application/post_load missing RTT | — (0/0) |
| mobile-drain | application/upload missing RTT | — |
| mobile-file | paths/download/a04 median above 400 ms | 278.0 / 607.9 / 1057.5 / 1057.5 (7/0) |
| mobile-moderate-exit | paths/download/a01 median above 400 ms | 141.2 / 419.6 / 874.4 / 874.4 (9/0) |

Build identities, in order of product source, harness overlay, provider SHA-256 and worker SHA-256.

- [0f4de5c5](https://github.com/Septonious/itom/commit/0f4de5c59bedcacafe55b4c805c21a45ff14e9bc) · overlay · `f0eafa2d8610ae4a7abc23c0e66cae67e850e182c340d68e03d0560d5b6bc2a6` · `25fb21ad9d6d6e82b87b97ea5f78727c6069c01c2a750368274add848d201687`
- [3d285ae6](https://github.com/Septonious/itom/commit/3d285ae6674fb591f2e73c9b1fb257f783435169) · clean · `c2118cb45a79e9147c275a033dc867a11e7741fd7d32ba2080795f095a6349c9` · `b18b28ec1745ce26255692b5fc0c367e064cd08a907cc1257592aba8fae0371a`
- [b0f82f39](https://github.com/Septonious/itom/commit/b0f82f3935de785d56661790671a66c5b54dc7c4) · overlay · `2e1735b0c005da0654c559f2f0ad3678cbfc0fcebaa23f3612f433491e8bf41e` · `ed224f77a753dc5b3240f08728aa8177f8449b202fc5dd7a587eb90da545b60c`

## Short common workload

This additional Linux workload uses the [historical comparison driver](../../scripts/stage2/compare_rc22.py). These are independent diagnostic trials with different phase scheduling. [Earlier RC22 results](rc6-results.md) include a direct-tail download at 14.9 Mbps with no completed upload. All rates below use verified bytes divided by elapsed time. The ordinary home checks above remain decisive.


| Source | Case | Mbps ↓ / ↑ | Idle RTT | Download RTT | Upload RTT | Complete |
|---|---|---|---|---|---|---|
| 2fc9068f | home | 199.4 / 193.5 | 45.5 / 75.2 / 98.1 / 106.7 (24/0) | 42.4 / 74.0 / 102.6 / 118.6 (66/0) | 43.1 / 80.2 / 106.1 / 113.6 (64/0) | yes |
| 2fc9068f | pressure | 88.8 / 105.2 | 157.2 / 203.1 / 241.9 / 246.3 (24/0) | 155.2 / 213.3 / 281.9 / 405.2 (71/0) | 160.5 / 207.9 / 275.1 / 328.3 (65/0) | yes |
| 2fc9068f | tail-direct | 19.1 / 120.3 | 150.0 / 193.6 / 241.6 / 335.4 (24/0) | 139.6 / 271.2 / 545.6 / 700.4 (64/0) | 147.1 / 203.7 / 249.8 / 262.7 (65/0) | yes |
| 2fc9068f | tail-exit | 59.8 / 74.1 | 141.9 / 176.9 / 268.9 / 362.3 (24/0) | 170.6 / 217.5 / 339.0 / 479.6 (76/0) | 142.0 / 198.3 / 296.3 / 338.5 (66/0) | yes |
| e7a3a23b | home | 211.4 / 227.5 | 49.2 / 68.1 / 89.2 / 99.9 (24/0) | 46.5 / 77.7 / 105.6 / 108.1 (65/0) | 44.0 / 75.7 / 104.0 / 115.3 (63/0) | yes |
| e7a3a23b | pressure | 90.4 / 99.9 | 158.3 / 192.7 / 268.0 / 334.3 (24/0) | 158.9 / 215.7 / 310.5 / 347.4 (70/0) | 160.4 / 209.4 / 272.5 / 354.4 (66/0) | yes |
| e7a3a23b | tail-direct | 45.6 / 75.3 | 145.4 / 192.5 / 242.2 / 259.2 (24/0) | 145.2 / 281.0 / 609.9 / 904.4 (55/0) | 142.0 / 206.7 / 305.0 / 325.0 (69/0) | yes |
| e7a3a23b | tail-exit | 67.5 / 81.2 | 147.4 / 175.0 / 234.4 / 324.3 (24/0) | 146.4 / 219.4 / 343.5 / 400.1 (77/0) | 158.6 / 196.2 / 264.2 / 318.7 (66/0) | yes |
| 3d285ae6 | home | 216.9 / 220.8 | 48.8 / 72.0 / 94.8 / 98.3 (24/0) | 49.3 / 79.2 / 104.7 / 114.2 (65/0) | 45.1 / 73.8 / 111.8 / 195.4 (64/0) | yes |
| 3d285ae6 | pressure | 95.0 / 98.5 | 154.9 / 205.5 / 243.8 / 373.9 (24/0) | 160.6 / 221.1 / 276.2 / 427.9 (68/0) | 155.4 / 208.1 / 293.8 / 379.0 (67/0) | yes |
| 3d285ae6 | tail-direct | 43.3 / 85.0 | 144.1 / 189.4 / 239.6 / 242.1 (24/0) | 145.5 / 294.3 / 549.6 / 704.1 (59/0) | 144.3 / 205.6 / 271.3 / 343.6 (67/0) | yes |
| 3d285ae6 | tail-exit | 76.6 / 77.4 | 140.3 / 191.3 / 226.3 / 267.5 (24/0) | 162.9 / 218.5 / 346.7 / 428.6 (72/0) | 150.3 / 198.7 / 274.4 / 310.5 (68/0) | yes |
