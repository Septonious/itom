# Stage II home latency under changing load

Retain [2b62a35a](https://github.com/Septonious/itom/commit/2b62a35aa8b6060cca7685361d934c372d5aae03) for standalone development. All 19 offline checks passed on a clean checkout with Go 1.27.1, including 257 top-level tests, eight fuzz seed suites, 20 short race repetitions and seven timed fuzz targets. [Actions](https://github.com/Septonious/itom/actions/runs/49042958287) also passed. [Local report](results/2b62a35aa8b6.md) · [Manifest](results/2b62a35aa8b6.json) · [Previous review](home-pacing.md).

## What changed

The [previous engine](https://github.com/Septonious/itom/commit/abcff57dadbfb2fe64d243103fc66838621419b8) passed all 11 fixed-delay cases. Under varying publication times it could issue new work just before older work slowed down. Byte credit then ran out and the ready units waited. The excess latency occurred in duplex bulk phases.

[Admission](../../engine/conductor/response.go) still starts a wide flight with 32 batches spread over 80% of target. For faster verified service, leave 5% of the latest turnaround for overlap, increasing to 8% when credit has bound demand in the current tick. Two successive verified durations above 80% of target minus one minimum batch interval eliminate that overlap for four seconds of decision spans. At a 200 ms target the threshold is 156.0625 ms. Further pairs can renew the hold. A drain or missed tick clears the history. The minimum interval remains 3.9375 ms.

One extra duration per direction. No new timers, probes, threads or application credit. Small windows below 32 whole units, elevated floors and immediate admission keep their previous cadence. The existing byte limit, 16 slots per path, ownership, verification and epoch fences remain in force. [Unit tests](../../engine/conductor/pacing_test.go) exercise the hold, expiry and credit pressure. The controller remains opt-in.

## Matched trials

Run `go -C engine test -count=1 -v -run '^TestHomeTransitions$' ./conductor` on the tested commit. Use [the shared workflow](workflow.md) for all checks. The [new test](../../engine/conductor/home_transition_test.go) is part of full regression. The original boundary study and comparison gates remain unchanged.

Compare engine trees `b7bdf41d63029f729a9250f3c5d779102482f32f` and `e04b52184a0166eb0d3b70ce09ff18afcc1625c8`. Both retain fixture tree `b96a053fa49b702c4e056274065b40e8e7b5628b` and IMAP fork `298b5a705cedb62ac6c6636608d72dcaaee6c286`. The previous measurements use the same new test with flight.go, response.go and pacing_test.go overlaid from abcff57d. Campaign hashes matched in all 42 pairs.

Eight fixed accounts of 15, seed 1, 500/500 Mbps access, 1 Gbps peer. Two cycles of seven consecutive three-second offers use 0.1, 2, 5, 0.5, 2, 0.5 and 0.1 Mbps on 1, 4, 8, 1, 8, 4 and 1 logical streams. The opposite direction reverses the order. The model drains after each cycle and retains the original download, upload and duplex phases. Publication delay cycles each second through 40, 45, 41, 44, 42, 45 and 43 ms against the four-second path schedule. Seven offsets × three clock grids × two bulk durations. The model does not exercise live TCP, mailbox providers or dynamic account reassignment.

| Metric | abcff57d | 2b62a35a |
|---|---:|---:|
| Late / verified ready-to-receipt samples | 27 / 3,494,288 | 0 / 3,482,801 |
| Cases exceeding 200 ms, 15 s / 60 s | 5 / 12 | 0 / 0 |
| Maximum ms | 202 | 200 |
| Slowest 10 s windows up / down Mbps | 233.203 / 233.308 | 232.260 / 232.102 |
| Standard 60 s, 1 ms RTT min / median / p95 / p99 / max in ms | 118 / 151 / 176 / 180 / 187 | 118 / 151 / 175 / 180 / 186 |
| Standard slowest window Mbps | 242.483 | 242.378 |

No missing receipts. Closed-loop saturated sources admit fewer units with slower pacing. Service windows count receiver bytes at one-second steps after five seconds of ramp. The largest matched directional decline was 0.81% rounded up. Standard light traffic retained all 11,144 units with 118 / 132 / 154 / 154 / 154 ms. The 11 original sensitivity cases peaked at 195.75 ms. The 28 supplemental runs peaked at 199 ms.

**Remaining margin.** Of 3,482,801 samples, 334 reached 195 ms and 15 equalled 200 ms. All exact hits occurred on the 1 ms grid. Four, two and five occurred at 15 s offsets 3, 4 and 5 respectively, plus four at 60 s offset 3. Peaks declined in 39 pairs, held in one and increased from 199 to 200 ms and from 199 to 199.25 ms in two. Median rose by up to 1 ms in 30 cases. P95 declined in 19 and never increased. The 42 cases informed tuning.

After freezing the code, a separate check reordered the same delays to 45, 45, 44, 43, 42, 41, 40 ms with all seven offsets over 60 s and 1 ms and 200 µs clocks. All 1,735,763 receipts arrived within 200 ms. One case reached the limit, with 118 / 156 / 184 / 187 / 200 ms and 123,157 replies. Slowest window 230.896 Mbps. These observations reuse the simulator. Independent application campaigns, production integration and field acceptance remain open.

## Rejected alternatives and recovery

- A fixed 95% factor still reached 201 ms and broke the existing standard throughput comparison. Removing overlap above seven-eighths occupancy reached 197 ms but failed three throughput comparisons at a 240.753 Mbps minimum.
- Splitting scheduled batches in two cut the minimum to 228.852 Mbps and still reached 202 ms. A credit-sensitive 92/95% policy cleared the shorter cases and failed longer trials.
- A one-second hold after a single near-threshold receipt failed four long cases. A four-second hold after one receipt passed with a 241.382 Mbps standard minimum. Waiting for two improved that minimum to 242.378 Mbps.
- The first cellular comparison ran before the manifest contained cellular results. Rerunning after extraction matched all 12 aggregate series and all 9,874 normalized records across 448 original, 64 asymmetric and 64 delayed seeds. SHA-256 `6d243b953e31de4b90fa573a84a5fac9dc46891effdf94d10ffc8830732d07b9`. Original up/down averages remained 4.28808/4.32352 Mbps under load and 9.85679/9.86574 Mbps in the final five seconds. Worst relative delivery across schedules remained 71.0836% under load and 85.8612% during recovery. [Cellular tails and losses](results/2b62a35aa8b6.md#cellular) remain substantial.

## Paired observations

Times in ms include sender wait. Previous and current denote abcff57d and 2b62a35a. Rates are minimum complete receiver windows. Attempts equal replies in every row.

| Phase / offset / grid | Version | Replies | Late | Min | Median | p95 | p99 | Max | Up Mbps | Down Mbps |
|---|---|---:|---:|---:|---:|---:|---:|---:|---:|---:|
| 15s/offset0/1ms | Previous | 41924 | 0 | 120 | 153 | 183 | 187 | 198 | 233.99 | 235.405 |
| 15s/offset0/1ms | Current | 41786 | 0 | 120 | 154 | 183 | 187 | 197 | 232.784 | 234.147 |
| 15s/offset0/500µs | Previous | 42102 | 1 | 119 | 152 | 181.5 | 185 | 200.5 | 235.51 | 236.873 |
| 15s/offset0/500µs | Current | 41992 | 0 | 119 | 152 | 181.5 | 185 | 196.5 | 234.514 | 235.93 |
| 15s/offset0/250µs | Previous | 42257 | 0 | 118 | 150.75 | 180.75 | 183.5 | 199 | 236.768 | 238.079 |
| 15s/offset0/250µs | Current | 42169 | 0 | 118 | 151 | 180.5 | 183.75 | 195.5 | 236.087 | 237.398 |
| 15s/offset1/1ms | Previous | 41876 | 0 | 118 | 154 | 183 | 187 | 198 | 233.885 | 233.885 |
| 15s/offset1/1ms | Current | 41751 | 0 | 118 | 154 | 183 | 187 | 196 | 232.784 | 232.679 |
| 15s/offset1/500µs | Previous | 42056 | 3 | 117 | 152 | 181.5 | 184.5 | 202 | 235.3 | 235.405 |
| 15s/offset1/500µs | Current | 41944 | 0 | 117 | 152.5 | 181.5 | 184.5 | 196 | 234.147 | 234.199 |
| 15s/offset1/250µs | Previous | 42222 | 0 | 116 | 151 | 180.5 | 183.75 | 199.25 | 236.768 | 236.768 |
| 15s/offset1/250µs | Current | 42118 | 0 | 116 | 151.5 | 180.5 | 183.5 | 195.5 | 235.667 | 235.51 |
| 15s/offset2/1ms | Previous | 41893 | 2 | 118 | 154 | 183 | 186 | 202 | 233.623 | 235.038 |
| 15s/offset2/1ms | Current | 41774 | 0 | 118 | 154 | 183 | 186 | 197 | 232.574 | 233.57 |
| 15s/offset2/500µs | Previous | 42074 | 0 | 117 | 152.5 | 181.5 | 185 | 199.5 | 235.248 | 236.716 |
| 15s/offset2/500µs | Current | 41972 | 0 | 117 | 152.5 | 181.5 | 184.5 | 197 | 234.462 | 235.615 |
| 15s/offset2/250µs | Previous | 42240 | 0 | 116 | 151.5 | 180.5 | 183.75 | 197.5 | 236.664 | 238.079 |
| 15s/offset2/250µs | Current | 42141 | 0 | 116 | 151.5 | 180.5 | 183.5 | 196.25 | 236.034 | 237.083 |
| 15s/offset3/1ms | Previous | 41902 | 0 | 118 | 153 | 182 | 186 | 200 | 233.518 | 233.78 |
| 15s/offset3/1ms | Current | 41771 | 0 | 118 | 154 | 182 | 186 | 200 | 232.627 | 232.207 |
| 15s/offset3/500µs | Previous | 42091 | 0 | 117 | 152 | 181.5 | 184.5 | 197 | 235.248 | 235.3 |
| 15s/offset3/500µs | Current | 41983 | 0 | 117 | 152 | 180.5 | 184.5 | 196.5 | 234.252 | 234.199 |
| 15s/offset3/250µs | Previous | 42259 | 0 | 116 | 151 | 180.25 | 183.5 | 195 | 236.611 | 236.664 |
| 15s/offset3/250µs | Current | 42156 | 0 | 116 | 151 | 179.75 | 183 | 193.5 | 235.772 | 235.825 |
| 15s/offset4/1ms | Previous | 41920 | 0 | 118 | 153 | 183 | 187 | 199 | 234.042 | 235.091 |
| 15s/offset4/1ms | Current | 41786 | 0 | 118 | 154 | 183 | 187 | 200 | 233.151 | 233.203 |
| 15s/offset4/500µs | Previous | 42096 | 1 | 117 | 152 | 182.5 | 185.5 | 200.5 | 235.51 | 236.559 |
| 15s/offset4/500µs | Current | 41999 | 0 | 117 | 152.5 | 181.5 | 185.5 | 195.5 | 234.776 | 234.986 |
| 15s/offset4/250µs | Previous | 42264 | 0 | 116 | 151 | 181 | 184.25 | 196.5 | 236.926 | 238.132 |
| 15s/offset4/250µs | Current | 42171 | 0 | 116 | 151.25 | 180.5 | 184 | 193.25 | 236.087 | 236.664 |
| 15s/offset5/1ms | Previous | 41939 | 1 | 118 | 153 | 183 | 187 | 201 | 233.99 | 234.095 |
| 15s/offset5/1ms | Current | 41808 | 0 | 118 | 153 | 183 | 186 | 200 | 232.731 | 232.889 |
| 15s/offset5/500µs | Previous | 42116 | 0 | 117 | 151.5 | 181.5 | 185 | 199.5 | 235.405 | 235.615 |
| 15s/offset5/500µs | Current | 42004 | 0 | 117 | 152.5 | 181.5 | 185 | 198 | 234.042 | 234.409 |
| 15s/offset5/250µs | Previous | 42278 | 0 | 116 | 150.5 | 180.5 | 184.25 | 197.5 | 236.768 | 236.716 |
| 15s/offset5/250µs | Current | 42177 | 0 | 116 | 151.25 | 180.5 | 183.5 | 196 | 235.667 | 235.458 |
| 15s/offset6/1ms | Previous | 41901 | 0 | 118 | 153 | 182 | 186 | 200 | 235.248 | 234.147 |
| 15s/offset6/1ms | Current | 41771 | 0 | 118 | 154 | 182 | 186 | 197 | 234.199 | 232.836 |
| 15s/offset6/500µs | Previous | 42085 | 0 | 117 | 152 | 181 | 184.5 | 199.5 | 236.716 | 235.72 |
| 15s/offset6/500µs | Current | 41967 | 0 | 117 | 152.5 | 180.5 | 184 | 196 | 235.72 | 234.829 |
| 15s/offset6/250µs | Previous | 42252 | 0 | 116 | 151 | 179.75 | 183.5 | 197.5 | 238.132 | 237.031 |
| 15s/offset6/250µs | Current | 42171 | 0 | 116 | 151.25 | 179.5 | 182.75 | 195 | 237.45 | 236.192 |
| 60s/offset0/1ms | Previous | 123616 | 2 | 120 | 155 | 184 | 187 | 202 | 233.203 | 233.308 |
| 60s/offset0/1ms | Current | 123103 | 0 | 120 | 156 | 184 | 187 | 197 | 232.26 | 232.102 |
| 60s/offset0/500µs | Previous | 124326 | 0 | 119 | 154.5 | 183 | 185.5 | 200 | 234.881 | 234.986 |
| 60s/offset0/500µs | Current | 123903 | 0 | 119 | 154.5 | 182.5 | 185 | 196.5 | 233.78 | 233.832 |
| 60s/offset0/250µs | Previous | 124971 | 0 | 118 | 153.25 | 181.5 | 184.25 | 199.5 | 236.087 | 236.192 |
| 60s/offset0/250µs | Current | 124606 | 0 | 118 | 153.5 | 181 | 184 | 195.5 | 235.51 | 235.51 |
| 60s/offset1/1ms | Previous | 123630 | 2 | 118 | 155 | 184 | 187 | 202 | 233.203 | 233.308 |
| 60s/offset1/1ms | Current | 123127 | 0 | 118 | 156 | 184 | 187 | 197 | 232.26 | 232.102 |
| 60s/offset1/500µs | Previous | 124340 | 1 | 117 | 154.5 | 183 | 185.5 | 200.5 | 234.881 | 234.986 |
| 60s/offset1/500µs | Current | 123898 | 0 | 117 | 154.5 | 182.5 | 185.5 | 194.5 | 233.832 | 233.78 |
| 60s/offset1/250µs | Previous | 124987 | 1 | 116 | 153 | 181.5 | 184.25 | 200.5 | 236.244 | 236.244 |
| 60s/offset1/250µs | Current | 124634 | 0 | 116 | 153.5 | 181.5 | 184 | 195 | 235.615 | 235.51 |
| 60s/offset2/1ms | Previous | 123595 | 2 | 118 | 156 | 184 | 187 | 202 | 233.203 | 233.308 |
| 60s/offset2/1ms | Current | 123091 | 0 | 118 | 156 | 184 | 187 | 197 | 232.26 | 232.102 |
| 60s/offset2/500µs | Previous | 124310 | 1 | 117 | 154.5 | 183 | 185.5 | 200.5 | 234.881 | 235.038 |
| 60s/offset2/500µs | Current | 123891 | 0 | 117 | 155 | 182.5 | 185.5 | 196 | 233.832 | 233.885 |
| 60s/offset2/250µs | Previous | 124951 | 0 | 116 | 153.25 | 181.5 | 184.5 | 198 | 236.192 | 236.244 |
| 60s/offset2/250µs | Current | 124548 | 0 | 116 | 153.75 | 181 | 184 | 195 | 235.248 | 235.248 |
| 60s/offset3/1ms | Previous | 123660 | 2 | 118 | 155 | 184 | 187 | 202 | 233.203 | 233.308 |
| 60s/offset3/1ms | Current | 123138 | 0 | 118 | 156 | 184 | 187 | 200 | 232.26 | 232.102 |
| 60s/offset3/500µs | Previous | 124364 | 0 | 117 | 154 | 183 | 185.5 | 200 | 234.881 | 234.986 |
| 60s/offset3/500µs | Current | 123972 | 0 | 117 | 154.5 | 182 | 185 | 196.5 | 233.937 | 233.937 |
| 60s/offset3/250µs | Previous | 125015 | 0 | 116 | 153 | 181.5 | 184.25 | 198.25 | 236.087 | 236.244 |
| 60s/offset3/250µs | Current | 124657 | 0 | 116 | 153.5 | 181 | 184 | 195 | 235.458 | 235.3 |
| 60s/offset4/1ms | Previous | 123611 | 2 | 118 | 155 | 184 | 187 | 202 | 233.256 | 233.361 |
| 60s/offset4/1ms | Current | 123094 | 0 | 118 | 156 | 184 | 187 | 197 | 232.26 | 232.102 |
| 60s/offset4/500µs | Previous | 124315 | 2 | 117 | 154.5 | 183 | 185.5 | 200.5 | 234.881 | 234.986 |
| 60s/offset4/500µs | Current | 123896 | 0 | 117 | 155 | 182.5 | 185.5 | 199 | 233.832 | 233.78 |
| 60s/offset4/250µs | Previous | 124946 | 0 | 116 | 153.25 | 181.75 | 184.5 | 199 | 235.982 | 236.139 |
| 60s/offset4/250µs | Current | 124583 | 0 | 116 | 153.75 | 181.5 | 184.25 | 199.25 | 235.3 | 235.458 |
| 60s/offset5/1ms | Previous | 123640 | 2 | 118 | 156 | 184 | 187 | 202 | 233.203 | 233.308 |
| 60s/offset5/1ms | Current | 123120 | 0 | 118 | 156 | 184 | 187 | 197 | 232.26 | 232.207 |
| 60s/offset5/500µs | Previous | 124343 | 1 | 117 | 154 | 182.5 | 185.5 | 200.5 | 234.881 | 235.038 |
| 60s/offset5/500µs | Current | 123895 | 0 | 117 | 155 | 182 | 185 | 195.5 | 233.78 | 233.832 |
| 60s/offset5/250µs | Previous | 124992 | 0 | 116 | 153.25 | 181.25 | 184.25 | 199.5 | 236.192 | 236.297 |
| 60s/offset5/250µs | Current | 124606 | 0 | 116 | 153.5 | 181 | 184 | 195 | 235.3 | 235.458 |
| 60s/offset6/1ms | Previous | 123625 | 0 | 118 | 155 | 184 | 187 | 200 | 233.203 | 233.308 |
| 60s/offset6/1ms | Current | 123118 | 0 | 118 | 156 | 184 | 187 | 197 | 232.26 | 232.102 |
| 60s/offset6/500µs | Previous | 124327 | 0 | 117 | 154 | 183 | 185.5 | 200 | 234.881 | 235.038 |
| 60s/offset6/500µs | Current | 123905 | 0 | 117 | 154.5 | 182.5 | 185.5 | 196 | 233.78 | 233.937 |
| 60s/offset6/250µs | Previous | 124977 | 1 | 116 | 153 | 181.5 | 184.25 | 200.5 | 236.087 | 236.244 |
| 60s/offset6/250µs | Current | 124605 | 0 | 116 | 153.5 | 181.5 | 184 | 195 | 235.51 | 235.458 |
