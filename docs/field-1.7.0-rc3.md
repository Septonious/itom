# ITOM 1.7.0 RC3 — diagnostic field candidate

Use the matching Linux x86-64 binary and Android ARM64 testing APK. The app requires Android 10 or later. This build is for measuring real networks. Its home targets are at least 150 Mbps of verified traffic in each direction with eight active accounts, ideally 200 Mbps, and at most 200 ms for every application and same-account echo.

RC3 retains RC2's authenticated per-profile account ceiling, recovery, diagnostics, and encrypted exit. The transport adds quiet-only combined CONTROL pipelining, audited notification reads, physical-account-isolated small-record hedging, canonical ASCII85 decoding and backlog-aware durable ledger group commit. Physical limits, authenticated replay rules, and commit-before-APPEND are unchanged. The final startup RTT sample is nonblocking after the authenticated bidirectional path check.

The exact enabled transport baseline c75b677261e9863697ad243228d7113d00f12ce2 produced 202.63/195.73 and 202.27/195.36 Mbps in two 60-second sequential late-visibility TLS IMAP runs; a fresh 60-second simultaneous run delivered 206.20/192.46 Mbps, without failed or invalid probes. Duplex application median/P95 was 204/292 ms; pinned P95 was 360 ms. This clears the interim throughput floor but not the strict 200 ms ceiling. The field candidate is diagnostic, not a production or performance-qualified release. Full local correctness receipt is mandatory before CI packaging. The new revision identity and audited retirement fixtures do not alter transport behavior. Match client, ingress and optional exit versions; do not compare a mixed pair. The explicit ceiling is per session, not a shared user-global cap. Import a complete invitation if an old profile is incomplete.

## Ingress on Ubuntu

Download the binary, APK and SHA256SUMS from the same package into one directory. Verify them before copying the binary to the server.

```sh
sha256sum -c SHA256SUMS
```

On the ingress server, with the binary in /tmp, run

```sh
cd /tmp && chmod +x itom-1.7.0-rc3-linux-amd64.bin && ./itom-1.7.0-rc3-linux-amd64.bin version && sudo ./itom-1.7.0-rc3-linux-amd64.bin install
sudo itom version
sudo itom
```

Check for `itom-1-7-0-rc3`. Installation updates the manager and systemd service. An active installation may restart immediately, so schedule the upgrade around any active sessions. For an existing installation, retain the previous server binary and back up /var/lib/itom while the service is stopped if you need to roll back. The installer preserves this directory. Use your existing accounts and clients.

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
cd /tmp && chmod +x itom-1.7.0-rc3-linux-amd64.bin && sudo ./itom-1.7.0-rc3-linux-amd64.bin install-exit
sudo itom-exit
```

Select **1. Set up exit**. Enter the external host and TCP port reachable from the ingress, then the local listen address and port. Allow the ingress to reach the chosen port. Select **2. Start exit**, then **4. Export configuration**. In the ingress manager choose **19. Exit routing → 1. Import exit JSON and verify route**. Paste the exported JSON and check **2. Show routing status**. Use this topology to compare with the encrypted-exit home fixture. Keep the pairing JSON private.

## Android and measurement

Install the ARM64 testing APK, or run `adb install -r itom-1.7.0-rc3-arm64-testing.apk` on a connected device. The package is org.itom.client.testing. If Android rejects an upgrade because an older testing APK used a different signing key, preserve the old profiles and settings before removing that testing installation or use a separate device.

Open **ITOM Development → Profiles → Import from clipboard**, select the imported profile, then connect from **Home** and approve Android's VPN prompt. Use the same Speedtest endpoint for repeated comparisons and ensure the workload's routing rule sends it through ITOM. Record the network type, active grant, route and revision along with each result.

Test the default ceiling first; then compare identical workloads with ceilings of 8, 10, and 15, recording the actual grant. A ceiling is not a forced allocation. Do not compare monotonic timestamps across devices. The first inventory-visible timestamp is a receiver observation, not the exact publication instant.

For a repeatable field comparison, record one minute of idle, several cycles of short 100 kbps–2 Mbps bursts separated by quiet intervals, a speed test, and one minute of recovery. Capture the phone's **Settings → Export full diagnostics** and ingress manager **13. Export full diagnostics** before disconnecting or restarting. For each phase record sample count, failures and minimum / median / p95 / maximum RTT separately for application and pinned-account probes. Share the diagnostic exports privately.

## Capturing an intermittent Wi-Fi or mobile failure

Leave Android **Settings → Diagnostics** enabled before connecting. The app records session echoes, one same-account echo per second across the ready grant, scoped Android network callbacks and writer recovery. If a failure occurs, export both traces before restarting. Include the approximate time of the speed-test launch and whether the app was idle, opening connections or transferring. The terminal client event includes a final-snapshot flag. The per-lane writer failure lists record the APPEND phase, socket generation, reservation and recovery result. The indexed probe events include reader FETCH boundaries for matched requests and replies. Record when the speed test starts, whether the transport survives both directions, and whether a fresh request succeeds afterward. Include active accounts and sockets. On slow Wi-Fi, include one reference run over your usual comparison route at the same location and Speedtest endpoint.

## RC3 comparison protocol

Keep the same home bearer, exit topology, provider accounts, client ceiling and Speedtest endpoint as RC2. Record source SHA from SOURCE.txt and exact versions at both endpoints. After connection, record startup time and wait 60 seconds at idle; record RTT median, p95, max, and every failed probe. Run at least two download/upload tests and one simultaneous transfer if available; record actual receiver-verified goodput where possible, not a displayed peak. Let the session recover for 60 seconds after each test. Export Android and ingress diagnostics before disconnecting. A second slower-Wi-Fi or mobile run is diagnostic only; compare like-for-like links. Never claim strict qualification from these measurements unless all unchanged gates pass. If a transfer fails, traffic stalls, or RTT deteriorates substantially, stop the test and retain diagnostics before returning to the verified matching previous RC2 pair.
