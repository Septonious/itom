## Publication under writer contention

A queued bulk batch used to copy its encrypted records into a contiguous IMAP body before checking whether a writer could accept it. When every eligible writer was busy, the scheduler discarded that body and repeated the copy on retry. The admission change checks the writer first. It also avoids packing an ordinary CONTROL container twice when it can carry a receipt. A retry filters out any sequence the peer acknowledged in the interim. The regression test exercises that case with an authenticated peer receipt.

With eight occupied DATA writers and eleven pending 32 KiB records, five Go benchmark repetitions measured a median of **91.6 µs and 373,106 bytes allocated per rejected attempt** on the reference. The admission change measured **2.09 µs and 4,464 bytes**. These measurements isolate work done by the Go process. They do not measure how often this condition occurs during a transfer.

### Native home comparisons

All builds used the same bounded desktop pacing reference, native TUN frontend, encrypted exit with 20 ms modeled RTT, and eight granted mailboxes out of fifteen. The client fixture allowed 500 Mbps independently in each direction. Each run exercised two cycles of short traffic bursts and quiet intervals, then eight simultaneous verified streams in each direction for 60 seconds. Runs used LITERAL+ and executed serially on one host. The fixture and granted accounts were identical across builds. The first six runs alternated order within pairs (reference then admission, admission then reference, reference then admission). The subsequent receipt trials used the admission build as their parent.

Each RTT cell below reports **minimum / median / nearest-rank p95 / maximum**. Application samples time an ordinary TLS echo. The same-account series pools authenticated echoes pinned to individual mailboxes, on a fixed schedule of one offer every 250 ms across the grant. Breach counts include every successful observation above 200 ms. Each mailbox is also checked independently by the gate. Ramp is the end of the first four consecutive half-second bins above 200 Mbps.

Two more runs used the admission build with a new trace field identifying which application class occupied the writer. Three runs used the same instrumented source while changing the bounded desktop pacer from 34 to 27 million authenticated wire bytes per second. Their order was 34, 27, 27, 34, 27. The 8 MiB flight allowance and all other transport settings matched. The updated acceptance ramp uses four consecutive half-second bins at or above 150 Mbps. The separate 200 Mbps column retains the historical above-target measure.

| Build and run | Download / upload (Mbps) | Ramp to 150 down / up (s) | Ramp above 200 down / up (s) | Ordinary application RTT (ms) | Same-account RTT (ms) | Over 200 ms, app and account |
|---|---:|---:|---:|---:|---:|---:|
| Reference 1 | 212.11 / 186.41 | 3.0 / 3.0 | 7.0 / 8.5 | 159.9 / 245.4 / 320.3 / 372.5 | 86.4 / 222.5 / 340.3 / 537.1 | 112/122, 167/246 |
| Reference 2 | 210.39 / 185.63 | 8.5 / 5.5 | 30.5 / 28.0 | 149.9 / 235.2 / 326.3 / 425.2 | 101.2 / 215.3 / 340.6 / 530.2 | 107/122, 143/245 |
| Reference 3 | 200.86 / 178.49 | 9.5 / 9.0 | 29.5 / 51.5 | 174.3 / 247.9 / 337.0 / 504.9 | 113.0 / 221.8 / 390.8 / 599.2 | 114/122, 162/246 |
| Admit first 1 | 202.39 / 182.98 | 6.0 / 5.5 | 11.0 / 46.0 | 136.4 / 242.3 / 313.7 / 413.6 | 107.0 / 228.3 / 358.8 / 450.2 | 118/122, 173/245 |
| Admit first 2 | 212.31 / 189.00 | 8.0 / 7.0 | 9.0 / 9.5 | 149.9 / 228.3 / 323.5 / 410.5 | 88.1 / 226.5 / 348.6 / 532.3 | 99/122, 165/246 |
| Admit first 3 | 193.93 / 173.58 | 10.0 / 10.5 | 30.0 / 25.0 | 160.2 / 250.9 / 347.0 / 437.6 | 93.6 / 228.4 / 355.7 / 534.0 | 116/122, 154/246 |
| Receipts on DATA 1 | 211.76 / 191.99 | 4.5 / 4.0 | 10.0 / unreached | 159.0 / 221.1 / 296.6 / 395.1 | 102.7 / 215.6 / 343.0 / 540.7 | 85/122, 147/244 |
| Receipts on DATA 2 | 201.39 / 177.70 | 12.5 / 8.5 | 17.0 / 19.0 | 161.2 / 252.9 / 333.9 / 441.2 | 88.7 / 224.8 / 385.5 / 506.8 | 114/122, 162/245 |
| Class tracing 1 | 187.59 / 175.68 | 7.5 / 6.5 | 17.0 / unreached | 168.3 / 236.8 / 331.9 / 400.1 | 101.9 / 219.8 / 346.4 / 592.9 | 109/122, 148/246 |
| Class tracing 2 | 211.55 / 184.50 | 7.0 / 4.5 | 7.0 / 18.0 | 122.1 / 246.2 / 308.1 / 374.1 | 104.0 / 221.7 / 337.2 / 471.4 | 109/122, 154/245 |
| 27 MB/s pacing 1 | 190.38 / 183.55 | 3.5 / 4.0 | 43.5 / unreached | 131.1 / 212.9 / 285.4 / 361.7 | 89.9 / 186.7 / 339.9 / 526.3 | 86/122, 100/246 |
| 27 MB/s pacing 2 | 185.04 / 179.36 | 7.5 / 3.0 | 17.0 / unreached | 100.8 / 221.8 / 298.3 / 327.6 | 83.3 / 201.5 / 355.3 / 502.1 | 95/123, 124/247 |
| 27 MB/s pacing 3 | 187.68 / 181.95 | 4.5 / 4.0 | unreached / unreached | 117.9 / 216.9 / 324.0 / 532.4 | 67.3 / 191.7 / 319.3 / 415.0 | 76/123, 106/246 |

| Build | Phase | Ordinary application RTT (ms) | Same-account RTT (ms) | Over 200 ms, app and account |
|---|---|---:|---:|---:|
| Reference | idle | 119.9 / 138.8 / 169.1 / 174.3 | 77.1 / 95.1 / 148.8 / 162.4 | 0/72, 0/57 |
| Reference | bursts | 94.3 / 116.7 / 162.2 / 209.9 | 75.9 / 104.5 / 198.2 / 285.4 | 1/327, 11/256 |
| Reference | quiet | 95.2 / 118.3 / 158.7 / 181.0 | 74.1 / 99.7 / 184.1 / 249.4 | 0/285, 8/219 |
| Reference | post | 96.7 / 117.1 / 161.0 / 178.2 | 79.7 / 110.1 / 212.2 / 302.6 | 0/72, 3/40 |
| Admit first | idle | 120.2 / 141.3 / 156.7 / 177.8 | 78.6 / 93.3 / 153.6 / 166.4 | 0/72, 0/58 |
| Admit first | bursts | 92.8 / 117.3 / 163.9 / 223.9 | 72.9 / 102.9 / 188.9 / 281.0 | 2/327, 7/253 |
| Admit first | quiet | 93.6 / 118.2 / 161.5 / 217.7 | 73.3 / 103.0 / 164.7 / 259.4 | 1/283, 4/222 |
| Admit first | post | 96.0 / 117.3 / 159.1 / 184.9 | 76.8 / 105.0 / 211.2 / 253.0 | 0/72, 3/40 |
| Receipts on DATA | idle | 116.7 / 140.4 / 158.4 / 182.8 | 79.1 / 94.6 / 151.3 / 193.1 | 0/48, 0/38 |
| Receipts on DATA | bursts | 91.4 / 116.5 / 166.5 / 216.4 | 75.4 / 102.1 / 193.0 / 270.1 | 4/219, 6/172 |
| Receipts on DATA | quiet | 94.0 / 116.0 / 162.6 / 227.7 | 71.1 / 100.3 / 166.9 / 212.9 | 2/190, 2/145 |
| Receipts on DATA | post | 94.8 / 115.6 / 161.7 / 178.6 | 78.4 / 104.9 / 173.0 / 272.4 | 0/48, 1/27 |
| Class tracing | idle | 118.1 / 143.3 / 182.4 / 208.7 | 71.1 / 96.6 / 148.1 / 156.3 | 1/48, 0/39 |
| Class tracing | bursts | 88.7 / 119.2 / 162.6 / 201.6 | 67.7 / 99.0 / 200.3 / 263.0 | 1/221, 9/172 |
| Class tracing | quiet | 94.2 / 118.0 / 161.5 / 177.8 | 75.9 / 99.2 / 158.7 / 247.7 | 0/188, 1/147 |
| Class tracing | post | 95.1 / 114.5 / 183.8 / 218.5 | 74.5 / 100.9 / 209.9 / 246.3 | 2/48, 2/27 |
| 27 MB/s pacing | idle | 122.9 / 144.2 / 184.8 / 195.0 | 72.8 / 96.1 / 155.0 / 200.8 | 0/72, 1/59 |
| 27 MB/s pacing | bursts | 97.0 / 117.6 / 161.9 / 216.3 | 70.6 / 101.9 / 176.3 / 313.5 | 2/326, 8/253 |
| 27 MB/s pacing | quiet | 98.1 / 117.4 / 167.0 / 200.3 | 74.4 / 99.3 / 158.2 / 254.1 | 1/282, 4/221 |
| 27 MB/s pacing | post | 92.3 / 118.5 / 169.2 / 185.1 | 79.8 / 99.2 / 189.6 / 254.3 | 0/72, 2/41 |

The phase table pools initial idle, the 100 kbps–2 Mbps burst cycles, quiet intervals following those bursts and recovery after duplex. Repeated observations from one session are correlated. The unit of repetition for performance comparisons is a run.

### Checkpoint decision

Keep deferred container assembly on main for its measured reduction in CPU time and allocation on a blocked writer. Across three pairs, the reference and the admission build each recorded **333 of 366 ordinary loaded replies above 200 ms**. Pooled same-account breaches rose from **472/737 to 492/737**. The ordinary loaded maximum fell from 504.9 to 437.6 ms and the pinned maximum fell from 599.2 to 534.0 ms. Median whole-phase down/up rates across the three runs were 210.39/185.63 Mbps for the reference and 202.39/182.98 Mbps for the admission build. These samples support the local allocation fix and leave the release gates open.

The earlier, separate trial that combined ready slot acknowledgements with custody receipts reached 199.21/179.23 Mbps versus 197.22/168.72 for its control. Loaded ordinary application RTT was 161.7 / 241.5 / 341.7 / 450.6 ms versus 146.6 / 254.9 / 333.0 / 418.8 ms. Loaded pinned RTT was 88.2 / 218.0 / 357.4 / 663.9 ms versus 96.8 / 228.6 / 345.9 / 450.8 ms. This was a single comparison. The production writer continues to handle slot acknowledgements separately.

The DATA receipt trial retained the receipt-only CONTROL fallback. It allowed an already-admitted bulk container to return authenticated custody for reverse traffic when both the record count and the byte budget permitted. Grouped receipts preceded the bulk records so a backpressured receiver could acknowledge reverse traffic and retry the application payload independently. Regression cases cover a retry before publication, a DATA refusal at the receiver, idempotent reprocessing, and a container at the record limit.

Across its two runs, 199/244 ordinary loaded replies exceeded 200 ms, compared with 333/366 for its parent across three runs. Its loaded ordinary RTT was 159.0 / 244.4 / 325.9 / 441.2 ms and its pinned RTT was 88.7 / 219.0 / 359.3 / 540.7 ms. The second run lost the first run's application median and p95 improvement and reached only 177.70 Mbps upload. Keep this policy experimental. Both runs followed the paired series, so their order gives weaker evidence for a causal effect.

### RTT-first pacing result

All three 27 MB/s runs sustained at least 150 Mbps of verified application payload in each direction across the whole phase and the weakest post-ramp ten-second window. Two met the five-second ramp gate in both directions. The remaining download took 7.5 seconds. The median whole-phase result was **187.68 / 181.95 Mbps**. All three still failed the 200 ms RTT ceiling.

Across the two 34 MB/s instrumented controls, 218/244 ordinary loaded replies exceeded 200 ms (89.3%). At 27 MB/s, 257/368 exceeded it (69.8%). Pinned breaches went from 302/491 (61.5%) to 330/739 (44.7%). Ordinary loaded RTT was **122.1 / 241.7 / 315.3 / 400.1 ms** on the controls and **100.8 / 217.2 / 309.0 / 532.4 ms** on the lower rate. The lower rate merits keeping as the next latency reference. The worst ordinary spike grew in the third repeat, and one idle pinned sample reached 200.8 ms. Field and mobile performance remain unverified.

New wait events retain the existing `wait_application_append` stage and include `writer_class`. The two control runs captured **10.781 seconds** waiting behind stream-credit updates (WINDOW or GAP), versus **0.320 seconds** behind established DATA, summed across both endpoints. In the 27 MB/s runs these totals were **15.553 and 0.119 seconds**. The totals cover different numbers of runs. They measure time between observed blocker changes and submission, and only on pinned requests or replies with trace markers. They cannot be used to assign a percentage of application RTT or provider delay. The next comparison should isolate redundant queued WINDOW updates on the same stream, preserve urgent GAP and initial credit, and measure receiver stalls, starvation and worst ordinary RTT.

To reproduce the lower-rate transport in a fresh checkout of `2383d94`, apply the existing `bounded-pacing-reference.patch` with `git apply --unidiff-zero`, then apply `latency-pacing-27.patch` with the same option. From the repository root run `python3 src/qualification/run_home.py /tmp/itom-home-27 --screen --screen-seconds 60 --screen-duplex --screen-literal plus --encrypted-exit` with the updated qualification harness. Each invocation requires a new output directory. Both pacing patches are research configurations. The production checkpoint contains the writer-admission fix and the wait classification.
