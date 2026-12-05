# ITOM 1.7.0 RC4 — diagnostic field candidate

Use the matching Linux x86-64 binary and Android ARM64 testing APK. The app requires Android 10 or later. This build is for measuring real networks. Its home targets are at least 150 Mbps of verified traffic in each direction with eight active accounts, ideally 200 Mbps, and at most 200 ms for every application and same-account echo.

RC4 retains RC3's authenticated startup, encrypted-exit recovery, combined CONTROL fast path, physical-account-isolated hedging, canonical ASCII85 decoding and backlog-aware durable ledger group commit. It isolates the suspected quiet read regression by disabling audited IDLE notifications for quiet CONTROL reads, returning to ordinary audited polling. The IDLE implementation and correctness tests remain in the tree. Notification entry, overlapping audit, inventory discovery, watchdog, interruption and DONE residual-wait diagnostics are recorded for any later notification experiment. RC4 also prevents sharing the final ordinary CONTROL reservation slot and retries only proven-unsent pinned probe capacity rejections, using the original token and deadline and a new authenticated record sequence. Ambiguous writes still fail closed. No weakening of physical limits, authenticated replay or commit-before-APPEND.

The RC3 home field test reported 207/208 Mbps, but paired quiet session median RTT regressed from 178.3 ms (RC2) to 233.3 ms (RC3); two-way tagged APPEND to observed inventory delay increased by 51 ms. The provider withholding EXISTS model reproduces a smaller discovery penalty; it does not prove that the real provider implements this behavior. The diagnostic RC4 isolates this variable without reverting the successful RC3 throughput and startup changes. Real provider behavior and strict 200 ms maximum latency are not established by the synthetic throughput runs. This is a diagnostic field candidate, not a production or performance-qualified release. Full local correctness receipt is mandatory before CI packaging. Match client, ingress and optional exit versions; do not compare a mixed pair. The explicit ceiling is per session, not a shared user-global cap. Import a complete invitation if an old profile is incomplete.

Final-source local sustained screen (60-second directions, native TUN, encrypted exit, eight active accounts): ordinary late duplex 204.87/192.74 and 204.05/191.74 Mbps, withheld-notification late duplex 204.69/192.96, early sequential 211.49/211.00, adverse withheld plus CONTROL-tail duplex 191.55/177.43. All five cleared the directional screen including rolling 10-second goodput, five-second ramp and <500 ms receiver gap; 5,035 successful echoes, no failures or invalid echoes. Normal-provider quiet pinned median was approximately 7–10 ms worse than RC3, withheld-only quiet pinned median was 12.4 ms better. Tail stress improved loaded throughput and RTT tails but produced rare >1-second quiet spikes, coincident with durable ledger reserve/confirm delays. Strict 200 ms RTT and >25 ms quiet reduction remain unmet. See [the full paired research record](research/2026-12-06-rc4-home-ablation.md).

## Ingress on Ubuntu

Download the binary, APK and SHA256SUMS from the same package into one directory. Verify them before copying the binary to the server.

```sh
sha256sum -c SHA256SUMS
```

On the ingress server, with the binary in /tmp, run

```sh
cd /tmp && chmod +x itom-1.7.0-rc4-linux-amd64.bin && ./itom-1.7.0-rc4-linux-amd64.bin version && sudo ./itom-1.7.0-rc4-linux-amd64.bin install
sudo itom version
sudo itom
```

Check for `itom-1-7-0-rc4`. Installation updates the manager and systemd service. An active installation may restart immediately, so schedule the upgrade around any active sessions. For an existing installation, retain the previous server binary and back up /var/lib/itom while the service is stopped if you need to roll back. The installer preserves this directory. Use your existing accounts and clients.

For a new installation, use the numbered manager options in this order.

1. Choose **2. Initialize server** and enter a provider name.
2. Choose **3. Mail accounts → 1 add** for each mailbox. For Rambler, use imap.rambler.ru, port 993 and TLS with each mailbox's own login. Account changes require a stopped service.
3. Choose **4. Clients** and add a client. Choose **6. Check IMAP accounts** before starting service.
4. Choose **5. Export Android profile**, select the enabled client and copy the complete invitation privately.
5. Choose **7. Start service** and check **1. Status**. With an existing running installation, use **9. Restart service** if required to apply changes.

For comparison with the home fixture, configure fifteen usable mailboxes and connect one client. Its baseline grant is eight accounts. The production grant can change with demand and other users. Record the observed count during the field test.

## Optional encrypted exit

On the separate exit host, copy the same binary to /tmp and run

```sh
cd /tmp && chmod +x itom-1.7.0-rc4-linux-amd64.bin && sudo ./itom-1.7.0-rc4-linux-amd64.bin install-exit
sudo itom-exit
```

Select **1. Set up exit**. Enter the external host and TCP port reachable from the ingress, then the local listen address and port. Allow the ingress to reach the chosen port. Select **2. Start exit**, then **4. Export configuration**. In the ingress manager choose **19. Exit routing → 1. Import exit JSON and verify route**. Paste the exported JSON and check **2. Show routing status**. Use this topology to compare with the encrypted-exit home fixture. Keep the pairing JSON private.

## Android and measurement

Install the ARM64 testing APK, or run `adb install -r itom-1.7.0-rc4-arm64-testing.apk` on a connected device. The package is org.itom.client.testing. If Android rejects an upgrade because an older testing APK used a different signing key, preserve the old profiles and settings before removing that testing installation or use a separate device.

Open **ITOM Development → Profiles → Import from clipboard**, select the imported profile, then connect from **Home** and approve Android's VPN prompt. Use the same Speedtest endpoint for repeated comparisons and ensure the workload's routing rule sends it through ITOM. Record the network type, active grant, route and revision along with each result.

Test the default ceiling first; then compare identical workloads with ceilings of 8, 10, and 15, recording the actual grant. A ceiling is not a forced allocation. Do not compare monotonic timestamps across devices. The first inventory-visible timestamp is a receiver observation, not the exact publication instant.

For a repeatable field comparison, record one minute of idle, several cycles of short 100 kbps–2 Mbps bursts separated by quiet intervals, a speed test, and one minute of recovery. Capture the phone's **Settings → Export full diagnostics** and ingress manager **13. Export full diagnostics** before disconnecting or restarting. For each phase record sample count, failures and minimum / median / p95 / maximum RTT separately for application and pinned-account probes. Do not mix startup, background traffic, and strict quiet; record whether application opens and in-flight data were zero. Capture polling / empty-read counts and reservation failures on both endpoints. Keep the eight-account active grant comparable first; do not force account expansion to hide the latency regression. Share the diagnostic exports privately.

## Capturing an intermittent Wi-Fi or mobile failure

Leave Android **Settings → Diagnostics** enabled before connecting. The app records session echoes, one same-account echo per second across the ready grant, scoped Android network callbacks and writer recovery. If a failure occurs, export both traces before restarting. Include the approximate time of the speed-test launch and whether the app was idle, opening connections or transferring. The terminal client event includes a final-snapshot flag. The per-lane writer failure lists record the APPEND phase, socket generation, reservation and recovery result. The indexed probe events include reader FETCH boundaries for matched requests and replies. Record when the speed test starts, whether the transport survives both directions, and whether a fresh request succeeds afterward. Include active accounts and sockets. On slow Wi-Fi, include one reference run over your usual comparison route at the same location and Speedtest endpoint.

## RC4 comparison protocol

Keep the same home bearer, exit topology, provider accounts, client ceiling and Speedtest endpoint as RC3. Record source SHA from SOURCE.txt and exact versions at both endpoints. After connection, record startup time and wait 60 seconds at idle; record RTT median, p95, max, and every failed probe. Run at least two download/upload tests and one simultaneous transfer if available; record actual receiver-verified goodput where possible, not a displayed peak. Let the session recover for 60 seconds after each test. Export Android and ingress diagnostics before disconnecting. A second slower-Wi-Fi or mobile run is diagnostic only; compare like-for-like links. Never claim strict qualification from these measurements unless all unchanged gates pass. If a transfer fails, traffic stalls, or RTT deteriorates substantially, stop the test and retain diagnostics before returning to the verified matching previous RC3 pair.
