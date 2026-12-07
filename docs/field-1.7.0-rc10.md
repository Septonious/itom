# ITOM 1.7.0 RC10 — diagnostic field candidate

RC9 is rejected for synthetic latency regression. RC10 derives from RC8 (not RC9). The existing installer, Android testing identity, protected storage lifecycle, encrypted exit and authenticated account grant remain unchanged. No mailbox reset or purge is required. Install the matched APK and Linux ingress together using the existing manager/installer procedure. Verify SHA256SUMS and the exact revision `itom-1-7-0-rc10`.

Changes: prefer an entirely idle independent CONTROL publisher, retaining ordinary fallback; bound tiny-packet extra copies to a fresh fast distinct granted account and at most one optional attempt per 50 ms; suppress immediate duplicate DATA receipts for 250 ms, below the retry floor; bulk receipt batching 16 ms, bounded independent feedback coalescing up to 8 ms including queue age. Pinned-account probes are unchanged. No rate-cap increase, no new sockets, no change to negotiated wire format.

The first sustained matched synthetic run of the transport source passed the existing interim integrity, throughput, ramp and RTT gates, with 112.15/107.26 Mbps verified download/upload, 119.09/133.61/117.24 ms adaptive ingress median (idle/duplex/recovery), 213.58 ms loaded application P95 and 295.62 ms loaded pinned P95. The <125 ms loaded median target is not yet met; recovery pinned P95 can regress. Repeated tests and actual home/mobile field validation are required. No claim of production qualification. RC8 remains fallback.

Artifacts are diagnostic builds. Do not mix package revisions or infer field performance from a successful build.
