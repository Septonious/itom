# RC3 backlog-aware publication queue checkpoint — 2026-12-05

Experimental continuation from c055f4cfc6ae282d7dbd31c35c697376a373c9bc. Main f4e5c7108b904414e914ccdcd19f42d1d58c2de0 unchanged. Default-disabled branch source checkpoint 69c61d2d98cdb2cd92c84f90a0ebc79dd8c82e49; exact active qualification overlay c75b677261e9863697ad243228d7113d00f12ce2 on experiment/itom-v170-rc3-fast-queue-enabled. Neither is production or a field release. Source trees locally reconstructed from verified archived base: default-disabled 53c890c22dfed18d8ccfc12803f9aef7a21fc68c, enabled bff0bf3fec2a8f631952e8d017eb120c64e47f81. No CI dispatch.

## Mechanism

Canonical bounded ASCII85 fast decode (standard fallback for arbitrary whitespace, malformed input, partial words and capacity). Differential tests and microbench 573–585 -> 982–993 MB/s. Sustained codec-only upload still failed (128.42 Mbps); endpoint DATA reserve/confirm 23.90/25.29 ms versus historical healthy 5.30/5.37. Timer-batch candidate cleared 150 Mbps twice but repeat download P95 rose to 346.95 ms. Backlog-aware group commit uses a single drain, up to 32 ordered callbacks, no idle coalescing timer, rollback isolation of failed callbacks; never retry commit-level errors. No NoSync or relaxed quotas, no precommit reservation success. Preserve physical charges across reopen.

## Exact synthetic results

Real TLS IMAP, native-TUN, encrypted 20ms exit, same fixed 500/500 model, production 8 of 15 accounts, late visibility, 8 streams, 60s offered per direction, 30s idle, 250ms pinned schedule, Go1.27.1. Receiver-verified complete-phase goodput including ramp and drain. Historical isolation is contextual, not a contemporaneous matched repeated control.

| Variant | Down Mbps | Up Mbps | Idle median | DL/UL median | DL/UL app P95 | DL/UL pinned P95 |
|---|---:|---:|---:|---:|---:|---:|
| Historical isolation (60s) |201.29|193.55|170.905|200.700/202.818|281.943/301.708|353.744/348.242|
| New codec only (60s) |199.77|128.42|169.092|203.272/264.118|306.165/388.217|342.903/444.351|
| Timer batch 1 (60s) |200.67|195.39|177.056|199.953/206.581|289.226/288.767|315.864/290.696|
| Timer batch 2 (60s) |180.98|176.69|169.488|232.271/219.926|346.947/310.167|338.686/355.108|
| Queue 1 (60s) |202.63|195.73|166.974|197.267/204.838|281.771/287.624|299.284/321.542|
| Queue 2 (60s) |202.27|195.36|167.640|202.228/198.379|296.157/284.001|317.666/316.408|

Two queue repeats (2047 successful probes; zero invalid/failed) clear 150 Mbps both directions. Client reserve/confirm 4.193/4.332 and 4.344/4.409 ms. Receiver gaps 113.532/120.506 and 108.304/125.468 ms. Idle medians ~167ms, postload pinned P95 above 200; no strict full promotion claim. Grouping intervention supports the ledger-contention diagnosis; host variability precludes attribution of every difference. Full release gate remains unchanged (both visibility models, repeated sequential and duplex, slow-link, mobile, rotation and ambiguous recovery). Full v160 race passed. Broad active-overlay suite encountered MAILSTREAM_CLOSED during rotation retirement. Three isolated race-enabled repeats passed on original and queue enabled overlays; three default-disabled repeats covering rotation and receipt sharing passed. Remaining targeted active race tests passed; decoder differential fuzzing passed 135516 generated cases. The earlier receipt fixture failure reproduced on the original enabled overlay and was corrected by establishing the real quiet epoch. One queue run failed the built-in idle/light RTT subgate, the other passed all six existing targets. Preserve the intermittent rotation failure; no full release qualification or field promotion. Raw traces, exact source snapshots, full logs and results are saved in /ITOM/development/2026-12-05-RC3/ITOM-RC3-backlog-aware-ledger-checkpoint.zip (SHA256 db7a3b2a4348e07de720f81236e034eeba741675406ad418eab419e04f9ebdb2).
