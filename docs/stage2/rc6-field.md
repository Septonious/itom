# ITOM 2.0 RC6 field test

**Limited engineering trial.** Test IMAP delivery, recovery and latency with an independent way back into the servers. This build has no DNS data carrier. The phone uses direct name resolution by default. Some slow links still miss the 400 ms limit. No RC6 phone measurement is available yet.

## Verify the pair

The [source](https://github.com/Septonious/itom/commit/fda57290cc5cc3b32ac2a79809324272614f5509) and the [build](https://github.com/Septonious/itom/actions/runs/49187085084) are pinned. The downloaded ZIP should have SHA-256 `17d7d2ea0503d329a13d3cab6d34a8d9d271fafaf097c8e8cde7c7cf86cdb54f`. Extract into a fresh private directory and run `sha256sum -c SHA256SUMS` from there on Linux. Keep the files together.

- Android requires arm64-v8a. Install `itom-2.0-rc6-arm64.apk`, package `org.itom.client.rc6`, version 2.0.0-rc6 (20026). It installs beside RC5. Use only this test build for this trial.
- Ubuntu requires amd64 and systemd. The single Linux executable serves both roles. Copy the verified file to /tmp on the primary and, if used, the exit host.
- Keep a private backup of the current executable, unit and stopped service state on each host. The state locations are `/var/lib/itom` and `/var/lib/itom-exit`. Keep console or independent SSH access. Do not initialize an existing profile again. Avoid running two primaries against the same mailboxes.

## Optional exit host

Use this block only on a separate exit host. Stop its old service with exit manager option 3 before upgrading.

```sh
cd /tmp &&
echo '957c39572a712d7e8f68815b103222ecb114122aafe243b10d957fc2cb215be4  itom-2.0-rc6-linux-amd64.bin' | sha256sum -c - &&
chmod 700 itom-2.0-rc6-linux-amd64.bin &&
sudo ./itom-2.0-rc6-linux-amd64.bin install-exit &&
sudo /usr/local/bin/itom-exit
```

Retain a working pairing if the endpoint is unchanged. For new setup choose 1 and set the externally reachable address and TCP listener. For example, a host listening on all IPv4 interfaces might use `0.0.0.0:5443`. A loopback listener cannot accept a connection from another host. Restrict inbound TCP access to the primary. Option 2 starts the service. Option 4 exports the private pairing JSON. RC6 uses authenticated TLS over TCP, including for relayed UDP traffic. RC4 QUIC listeners are incompatible.

## Primary server

Disconnect old clients. Collect any traces before stopping. Stop the old primary with manager option 8 before backing up.

```sh
cd /tmp &&
echo '957c39572a712d7e8f68815b103222ecb114122aafe243b10d957fc2cb215be4  itom-2.0-rc6-linux-amd64.bin' | sha256sum -c - &&
chmod 700 itom-2.0-rc6-linux-amd64.bin &&
sudo ./itom-2.0-rc6-linux-amd64.bin install &&
sudo /usr/local/bin/itom
```

1. Check status with 1. On a new installation only, initialize with 2, add accounts with 3 and configure the client with 4. Use at least two accounts. The reference home test grants eight from fifteen configured accounts.
2. With the primary stopped, check the accounts with 6, enable logging with 14 and export the private Android profile with 5. Keep the profile link and exit JSON out of reports.
3. For an exit, use 19 → 1 to import and verify the pairing if needed. Confirm the configured address and the most recent check with 19 → 2. An unsuccessful replacement leaves the prior pairing in place.
4. Choose a route before starting. **19 → 8** disables forwarding and exposes the primary IP to destinations. Use it only when that is acceptable. **19 → 7** forces forwarding to the exit. **19 → 9** restores the saved selective policy. Selective mode may temporarily send everything to the exit while waiting for valid GeoData. Use 19 → 10 to refresh and 19 → 11 to preview a rule. A selected exit failure does not silently switch to direct.
5. Start with 7 and check 1. On Android disconnect RC5, import the profile into RC6 and verify the selected apps, VPN permission, DNS and Android always-on or lockdown assignment. Keep the same device, network, account set and Speedtest destination for comparisons.

## Short test protocol

1. Enable tracing on both ends before connecting. Start on home Wi-Fi. Test the direct server route first only if disclosing the primary IP is acceptable. Keep the same phone split rules throughout. Confirm the app being measured really uses ITOM.
2. Wait for 30 seconds idle. Record the grant count and ingress and delivery RTT. Open a few pages, pause, then play video for 30 seconds. Run one download and upload test. Cancel a second download mid-transfer and immediately open a fresh page. Allow 30 seconds for recovery.
3. Record throughput, idle and loaded RTT, timeouts and any stalls. In each phase report minimum, median, p95 and maximum for the application and for individual accounts where available. A phase with median over 400 ms fails even if the transfer completed. A missing reply or absent phase cannot count as a pass. Keep Speedtest pings separate from the ITOM echo distribution.
4. **Before disconnecting**, export the phone diagnostics and the primary server diagnostics with 13. Only the last five minutes are retained. Stopping or restarting clears the session. Label each pair by build, time, network and route. If a failure occurs, save both immediately. Review for personal data before sharing.
5. If the first run works, repeat in a fresh session with forced exit and a fresh pair of traces, then restore the intended route. A selective route is a separate test. Try mobile after Wi-Fi. Stop on repeated stalls, missing recovery or sustained unusable latency.

For rollback, stop the test services, restore the previous matching executables, units and corresponding private state backups on their original hosts, reload systemd, then bring up the exit and primary in that order. Reassign Android VPN controls to the prior app. Do not delete mailbox contents for an upgrade or rollback.
