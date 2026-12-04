# RC1 home pacing after the rotation fix

Field 1 terminated while retiring an old DATA slot on Rambler. Before closure the client reported 19 successful session pings at **133.47 / 148.73 / 189.16 / 189.16 ms** (min / median / nearest-rank p95 / max). The terminal app counter was 99.93 MB of delivered payload. The last two receiver intervals carried approximately 200.6 and 198.4 Mbps before the disconnect. These counters cover the download ramp. The field exports contain one failed session and no fresh per-account RTT observations.

Field 2 added an independent scoped mailbox audit when Rambler returns a named plain NO after confirmed DELETE. The home runner can now inject the same reply on missing DATA slots. It checks for a successful scoped inventory while the worker is live, and the final provider-delay holdout enables this behavior as well. The lower-level race tests exercised rotation through a successor in each direction and rejected inconsistent or incomplete inventories.

Android diagnostics now sample one ready, allocated account per second in cyclic order. Each offer has a one-second deadline and records the scheduled and actual start, echo time and outcome. This adds coverage for real app use and logs timeouts separately. The fixed-rate qualification worker schedules its own account probes without the extra Android sweep. An existing native TUN/SOCKS integration test verifies successful diagnostic records for two different accounts.

## Matched measurement

All primary rows used the same home service profile and eight of fifteen mailboxes, a 500 Mbps independently shaped link in each direction, LITERAL+, native TUN, a 20 ms modeled encrypted exit, two light burst/quiet cycles, then simultaneous 60-second upload and download with eight verified streams in each direction. The Rambler-response row uses the same workload with the DATA absence response enabled. The Field 2 control uses the published transport, an 8 MiB flight limit and 27 MB/s bulk wire pacing. Each pacing trial changes only the wire pacing rate. The WINDOW trial retains 27 MB/s and changes the desktop cumulative credit threshold from 512 KiB to 1 MiB. The hosted runs were serial. Some short build and unit test work overlapped the first two screens.

Rates are receiver-verified decimal Mbps. Ramp is the end of the first four consecutive half-second windows at or above 150 Mbps. The weakest sliding ten seconds starts after the five-second ramp allowance. RTT cells give **min / median / nearest-rank p95 / max** in ms. The bracketed count gives **over 200 ms / successful replies**. Failed attempts, where present, are listed alongside. Pooled RTT observations summarize a phase. The acceptance gate checks each run and mailbox separately.

| Build and run | Whole down / up Mbps | Weakest 10 s down / up Mbps | Ramp down / up (s) | Loaded ordinary RTT | Loaded same-account RTT |
|---|---:|---:|---:|---:|---:|
| 27 MB/s Field 2, run 1 | 182.89 / 173.62 | 165.05 / 170.18 | 6.0 / 3.5 | 100.2 / 221.8 / 302.8 / 409.9 [90/123] | 98.6 / 199.1 / 332.3 / 611.3 [120/246] |
| 27 MB/s Field 2, run 2 | 183.06 / 176.79 | 179.25 / 174.56 | 5.0 / 3.5 | 126.1 / 230.2 / 308.9 / 329.3 [94/123] | 95.9 / 202.3 / 314.9 / 426.6 [129/246] |
| 24 MB/s, run 1 | 179.63 / 175.93 | 179.88 / 178.28 | 3.0 / 3.0 | 119.4 / 167.4 / 242.0 / 328.1 [28/123] | 84.6 / 169.9 / 274.5 / 344.7 [68/247] |
| 24 MB/s, run 2 | 167.18 / 162.41 | 163.53 / 156.76 | 10.0 / 9.0 | 119.5 / 201.4 / 303.6 / 448.2 [64/123] | 84.8 / 184.1 / 308.4 / 521.3 [103/247] |
| 22 MB/s, run 1 | 165.20 / 162.15 | 166.62 / 163.79 | 4.0 / 4.0 | 108.3 / 158.2 / 252.5 / 335.0 [26/123] | 90.1 / 157.5 / 288.0 / 483.9 [58/247] |
| 22 MB/s, run 2 | 158.99 / 155.90 | 157.34 / 155.61 | 15.0 / 11.0 | 127.2 / 182.5 / 288.3 / 351.0 [43/123] | 104.6 / 169.7 / 279.6 / 401.3 [71/248] |
| 1 MiB WINDOW, run 1 | 175.87 / 163.01 | 157.02 / 138.49 | 9.5 / 7.5 | 131.7 / 225.5 / 356.3 / 605.6 [92/122] | 80.6 / 213.0 / 388.0 / 584.5 [137/246] |
| 24 MB/s, Rambler response, run 1 | 173.86 / 170.22 | 163.68 / 165.41 | 4.0 / 8.0 | 122.0 / 179.3 / 266.9 / 365.1 [49/123] | 81.3 / 180.9 / 310.2 / 502.7 [87/247] |

| Build | Phase | Ordinary RTT | Same-account RTT |
|---|---|---:|---:|
| 27 MB/s Field 2 | Idle | 119.5 / 141.3 / 175.8 / 189.8 [0/48] | 74.1 / 98.5 / 197.6 / 205.5 [1/38] |
| 27 MB/s Field 2 | 100 kbps–2 Mbps bursts | 92.2 / 117.5 / 163.0 / 174.6 [0/221] | 76.4 / 106.5 / 208.8 / 320.5 [10/171] |
| 27 MB/s Field 2 | Duplex | 100.2 / 225.1 / 303.1 / 409.9 [184/246] | 95.9 / 200.6 / 327.1 / 611.3 [249/492] |
| 27 MB/s Field 2 | Recovery | 99.0 / 119.2 / 163.8 / 178.6 [0/48] | 78.1 / 101.1 / 187.2 / 200.5 [1/28] |
| 24 MB/s | Idle | 114.3 / 142.8 / 167.4 / 177.4 [0/48] | 75.9 / 97.1 / 151.6 / 152.0 [0/38] |
| 24 MB/s | 100 kbps–2 Mbps bursts | 91.6 / 118.0 / 174.0 / 218.0 [1/218] | 68.6 / 102.1 / 178.2 / 258.0 [6/172] |
| 24 MB/s | Duplex | 119.4 / 186.5 / 286.8 / 448.2 [92/246] | 84.6 / 178.1 / 300.6 / 521.3 [171/494] |
| 24 MB/s | Recovery | 95.5 / 116.4 / 151.0 / 183.4 [0/48] | 71.6 / 98.9 / 165.3 / 194.3 [0/26] |
| 22 MB/s | Idle | 124.9 / 140.3 / 184.6 / 194.7 [0/48] | 80.1 / 100.7 / 149.3 / 169.3 [0/39] |
| 22 MB/s | 100 kbps–2 Mbps bursts | 95.8 / 119.6 / 167.8 / 218.5 [2/218] | 79.0 / 101.5 / 185.5 / 271.9 [5/170] |
| 22 MB/s | Duplex | 108.3 / 164.4 / 266.5 / 351.0 [69/246] | 90.1 / 163.1 / 280.5 / 483.9 [129/495] |
| 22 MB/s | Recovery | 96.8 / 119.6 / 156.0 / 171.1 [0/48] | 79.5 / 104.4 / 170.4 / 187.7 [0/27] |
| 1 MiB WINDOW | Idle | 123.4 / 139.5 / 167.9 / 184.6 [0/24] | 80.3 / 101.2 / 159.6 / 159.6 [0/19] |
| 1 MiB WINDOW | 100 kbps–2 Mbps bursts | 98.5 / 122.0 / 172.1 / 189.6 [0/108] | 82.5 / 107.3 / 200.4 / 284.6 [5/86] |
| 1 MiB WINDOW | Duplex | 131.7 / 225.5 / 356.3 / 605.6 [92/122] | 80.6 / 213.0 / 388.0 / 584.5 [137/246] |
| 1 MiB WINDOW | Recovery | 96.6 / 119.1 / 175.6 / 189.7 [0/24] | 79.5 / 95.6 / 170.4 / 170.4 [0/14] |
| 24 MB/s, Rambler response | Idle | 117.0 / 138.9 / 191.3 / 194.4 [0/24] | 77.6 / 100.6 / 159.3 / 201.3 [1/20] |
| 24 MB/s, Rambler response | 100 kbps–2 Mbps bursts | 97.2 / 118.5 / 167.8 / 194.3 [0/109] | 80.1 / 101.1 / 191.1 / 316.9 [4/85] |
| 24 MB/s, Rambler response | Duplex | 122.0 / 179.3 / 266.9 / 365.1 [49/123] | 81.3 / 180.9 / 310.2 / 502.7 [87/247] |
| 24 MB/s, Rambler response | Recovery | 103.9 / 115.8 / 157.4 / 166.6 [0/24] | 80.6 / 94.9 / 110.1 / 110.1 [0/13] |

## Decision and follow-up

Every pacing run completed receiving all eight streams in both directions. The 22 and 24 MB/s trials cleared the 150 Mbps sustained floor in both repeats. The lower rates reduced loaded median RTT and the number of replies above 200 ms. The 22 MB/s repeat took 15 seconds down and 11 seconds up to ramp and left only 5.61 Mbps of upload headroom in its weakest window. The 24 MB/s repeat also missed the ramp requirement and raised the worst application sample in the primary runs to 448.2 ms. The 1 MiB WINDOW trial's weakest upload window reached 138.49 Mbps and its application tail worsened. Retain the current production pacing and the 512 KiB update threshold. Keep 22 and 24 MB/s as controlled comparison points for the next latency experiment.

The native Rambler audit screen completed 204 scoped DATA inventories before shutdown and delivered all sixteen streams. The run sustained both directions above the throughput floor. Its upload ramp and RTT exceeded their limits. The physical Wi-Fi and cellular paths still require confirmation. [Field 2 cellular trace](field2-cellular-disconnect.md)

In Field 2's first home control, pinned requests and replies accumulated 4.23 seconds behind stream-credit writes and 2.96 seconds behind standalone feedback, summed across endpoints. The 611.3 ms response included two separate waits behind feedback on the same account. At the lower rate, traces still show blocked CONTROL writers and provider mailbox maintenance. An adaptive pacing comparison should keep the exact traffic profile and compare queue waiting and ramp in each direction. The mobile regression takes priority over pacing changes because a single failed CONTROL write still tears down the entire session.

Reproduce the 27 MB/s control from the Field 2 tag. For 22 or 24, change the non-mobile return in `deliveryWindow.pacingRate` to 22,000,000 or 24,000,000 bytes/second. For the WINDOW comparison, change the desktop threshold in `Stream.Read` from two to four times the initial stream window. Use the same qualification provider binary across a pair. With Go 1.27.1, run

```sh
python3 src/qualification/run_home.py /tmp/itom-home-field2 \
  --screen --screen-seconds 60 --screen-duplex --screen-literal plus --encrypted-exit
```

With the updated provider fixture, add `--rambler-delete-audit` for the named missing response replay and choose a new output directory.
