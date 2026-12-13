# ITOM 2.0 RC2 configuration

**Field test build.** Review the [qualification limits](rc2-evidence.md) and save a rollback copy before installation. Keep RC2 separate from earlier installations. Use only dedicated servers and authorized mailboxes. Keep existing private state, installation packages and measurement runs available for rollback. Never include invitations, unlock keys, pairing exports or private state in bug reports.

## What changes during migration

* The Android package is `org.itom.client.rc2`. Import the encrypted profile into that app and review the local rules and Android lockdown settings. Android can run only one VPN at a time. Stop an earlier ITOM session before connecting RC2.
* The same Linux amd64 executable supplies both server roles. Use it at both ends of a paired setup. TCP application streams run over reliable QUIC streams. UDP application traffic uses the same UDP-only link. Open the chosen **UDP** port at the exit for the primary server. The 1.7 TCP exit cannot pair with RC2.
* This build retains the IMAP transport and direct application DNS. No auxiliary DNS carrier is enabled.

## Check the package

Download the [selected ZIP](https://github.com/Septonious/itom/actions/runs/49139984303/artifacts/16687442023) while retained. Check its SHA-256 against the [build record](rc2-evidence.md#build-and-verification). Extract the ZIP into a new directory. On Linux, run these commands from that directory.

```sh
sha256sum -c SHA256SUMS
cat SOURCE.txt
chmod 0755 ./itom-2.0-rc2-linux-amd64.bin
./itom-2.0-rc2-linux-amd64.bin version
```

All files listed in the manifest must pass. The expected source in `SOURCE.txt` is `445fe5ccaaf4e0d96d1425fe4ec9c214c38516fd`. The engine label is `itom-2-0-rc2`. A CI test signature may change between builds. Keep your original encrypted invitation and unlock key in separate secure locations before uninstalling any test build. Uninstalling clears private app state.

## Primary server

Use a fresh Ubuntu amd64 host with systemd. The installer writes `/usr/local/bin/itom` and `itom.service` and enables the unit. It can replace an existing installation. The private state directory is `/var/lib/itom`.

```sh
sudo ./itom-2.0-rc2-linux-amd64.bin install
sudo /usr/local/bin/itom
```

| Menu | Action |
| --- | --- |
| 2 · Initialize server | Give the provider a label such as `Rambler`. |
| 3 · Mail accounts → 1 | Add at least two separate test mailboxes. For Rambler use `imap.rambler.ru`, option 1 for TLS, port 993. Repeat for the remaining accounts. Subsequent accounts reuse the provider settings. Leave optional IP pinning unset unless you maintain it. |
| 4 · Clients → 1 | Register the test device. Only the exact name `admin` grants server administration. Use a different name for ordinary access. Keep one registration per identity. |
| 6 · Check IMAP accounts | Check that every account works before starting the service. |
| 5 · Export Android profile → select client | Generate the encrypted invitation. Transfer the unlock key separately. Export again after changing the mailbox set or other profile credentials. |
| 7 · Start service | Start after configuring the optional paired exit below if it is required. Check menu 1 for status and 15 for live client traffic. |

Use 8 to stop before offline edits and 7 to start again. Menu 9 restarts the server. Menu 17 publishes a client-specific notice. The manager also includes destructive maintenance actions. No account reset, folder deletion or purge is required for installation.

The integrated server retains its two-registration limit. Start with one enabled client. With two enabled registrations, the default ten provider sessions per account can admit only one active client at a time. A second client can see BUSY. The planner supports at most 20 accounts. With 15 eligible accounts and one enabled identity, the initial target is eight accounts, subject to the configured ceiling and available sockets. Keep the existing provider limits.

### Profiles, invitations and startup

* Use 2–20 distinct IMAP accounts on the same provider. A cold start needs a negotiated allocation with at least two usable accounts and eight live sockets. The controller cannot choose one. If failures leave only one working path, the app shows degradation while the service attempts repair. Neither a replacement nor continuous connectivity is guaranteed during a physical outage. Historical single-account entries remain readable for repair or removal.
* Menu 5 now emits one encrypted link beginning with `itom://import#e2.` and a separate unlock key. Use separate private channels. A complete copy of both grants access to the profile. Use the same RC2 client and server. Older clients cannot decode E2. Older formats remain readable in RC2 subject to validation. A saved link from the admin panel excludes its key. Record the key before dismissing the dialog. Invitations expire after 30 days.
* Use a different installation or back up private state before replacing a stored profile. The app rejects importing a second entry for the same server. Confirm you have a complete replacement and the correct unlock key before removing a stored profile.
* Two reserved server fields, `future_resolvers.primary` and `future_resolvers.backup`, default to empty strings. Each new authenticated mail session requests the running server's current values and its own notice. Values live only in that session. There is no setup step and no resolver carrier to enable. A missing reply leaves the settings inactive. These fields never replace the direct application DNS settings below.

## Optional encrypted exit

Read the [UDP exit configuration and migration notes](quic-exit.md). Both peers must support QUIC. Use a **different** Ubuntu amd64 host. On that host verify the package, then run only the exit installer.

```sh
sudo ./itom-2.0-rc2-linux-amd64.bin install-exit
sudo /usr/local/bin/itom-exit
```

1. **Set up exit** asks for its external address and then the listen address. Use the actual host and UDP port, for example `exit.example.org:8443` and `0.0.0.0:8443`. Restrict inbound access to the primary server. State lives under `/var/lib/itom-exit`.
2. **Start exit** starts `itom-exit.service`. For automatic start after reboot use `sudo systemctl enable itom-exit.service`.
3. **Stop exit** stops the unit. Stop and start after changing its configuration.
4. **Export configuration** produces sensitive pairing JSON. Copy only this export over a private channel. Keep the exit's private seed on the exit.
5. **Update exit** replaces the standalone exit binary from the trusted upload.
6. **Uninstall exit** requires confirmation. `REMOVE` retains pairing. `PURGE` deletes the private exit identity.

On the primary choose **19 → 1**, paste the complete JSON and press Enter. The manager checks a real HTTPS HEAD request to `https://example.com/` through the candidate exit. Verify the saved route and last check under **19 → 2**. A failed check leaves the previous route in place. A fresh primary without a saved pairing can use its own egress. Wait for successful pairing before connecting if the second host is mandatory.

Start or restart the primary and reconnect the app before checking the egress IP. The paired connection uses authenticated QUIC over UDP with TLS 1.3. If an established pairing becomes unavailable, new tunneled connections fail closed. Existing streams do not migrate. Only traffic selected for VPN goes to this exit. Review the direct exceptions below.

## Android

Install `itom-2.0-rc2-arm64.apk` on an ARM64 Android 10 or later device. This is the separate `org.itom.client.rc2` test package. For USB installation use `adb install itom-2.0-rc2-arm64.apk`. Copy the invitation, open **Profiles → Import from clipboard**, unlock, select the profile, then tap the Home planet. Grant Android VPN consent and allow the status notification.

* **Rules → Applications** controls automatic app routing, included apps and exceptions. Domain and IP rules apply globally. To test full VPN egress, include all apps, turn off automatic app bypass and the Russian site and IP direct options, remove explicit direct rules and keep the default action at VPN. Blocking rules still apply. The test build handles public IPv4 TCP and optional UDP and blocks IPv6 forwarding.
* **Settings → VPN networks** chooses Wi-Fi and mobile, enables UDP and displays passive whitelist evidence. A failed Android validation check alongside verified replies is a clue. Captive portals and blocked Android checks can look similar. No extra network test runs for that indicator.
* **Android kill switch → Open VPN settings** opens the OS controls. Select ITOM RC2, then enable **Always-on VPN** and **Block connections without VPN**. Return to the app and check the connected status. Android may also block excluded apps. Intentional direct rules and protected resolver sockets remain exceptions while the app runs.
* **Settings → SOCKS5** configures the loopback TCP proxy on `127.0.0.1:1080` by default. Enable authentication and set a unique username and password before use on a shared device. Saving restarts the active session. SOCKS5 CONNECT supports TCP. The VPN's UDP forwarding is separate.
* **Settings → Server admin** appears when the connected server grants management. Check the server status and trace export here. The server verifies permission independently. Downloads are scoped to the active session. A disconnect or revoked access invalidates an in-progress export.
* **Settings → Diagnostics** displays account status, confirmed IMAP echo timings over 30 seconds, timeouts, uncertain observations and live resolver counters. Save the full diagnostics archive while connected. The primary manager can export the corresponding server archive with item 13. Keep both private.

## Direct DNS

**Settings → DNS → Use defaults → Save** restores the two addresses below and turns IMAP fallback off. Saving reconnects an active VPN.

| Resolver | Address |
| --- | --- |
| Primary | `31.131.251.83` |
| Backup | `185.22.234.229` |

For a normal uncached lookup, ITOM sends both requests in parallel on the selected physical network, outside the IMAP transport and paired exit. Standard TCP and UDP port 53 from captured VPN apps and TCP port 53 from local SOCKS share this policy. The first valid positive reply wins. A negative answer waits for the other resolver within the same 250 ms budget. A truncated UDP reply can retry directly over TCP. If neither resolver returns a usable response, the app returns a lookup failure. **IMAP fallback is off by default.** Enabling it explicitly permits a failed direct race to switch the remainder of that VPN session to DNS over IMAP.

The live panel in **DNS** and **Diagnostics** shows the current mode, winning replies per resolver, rejections and failed lookups. Cache hits, blocked names and locally answered IPv6 queries need no network lookup. A synthetic IPv4 answer inside the VPN preserves the domain association for routing. The outbound connection uses the resolved address.

Direct DNS is plaintext. Matching the transaction, question, response code, type and answer owner cannot prove that a resolver returned truthful data. There is no independent DNSSEC verification. Android bootstrap resolution, apps outside the VPN and apps using their own encrypted DNS are separate. A DNS carrier for arbitrary application traffic is outside Stage II.

## First field run

1. Confirm the engine label and **Direct only** mode. Open a few fresh domains. At least one counter should increase. The faster resolver can win every query.
2. Check local SOCKS with correct and incorrect credentials. Compare an included app and an intentionally excluded app. Confirm that the public address for VPN traffic belongs to the expected egress. Restore full VPN routing before collecting comparable timings.
3. Observe 60 seconds idle, short 100 kbps–2 Mbps bursts separated by quiet periods, several concurrent TCP opens and closes, then sustained download and upload followed by idle. Repeat on mobile and across a network switch if available. Keep the unmodified network reference separate.
4. Save both archives and the clock interval. For each phase record minimum, median, p95 and maximum RTT, counts, timeouts, observed throughput and active accounts. Separate the app's IMAP echo from application or Speedtest ping. An empty sample window supplies no latency evidence.
5. Check the paired exit and Android lockdown with a controlled interruption on dedicated devices. Verify that VPN traffic does not move to unintended egress. Keep the primary and exit hosts accessible independently during this check.

This field candidate reuses the established authenticated mailstream session and integrates Stage II account planning and timing. Standalone simulations, local integration and real-world acceptance are separate. No real-network latency or speed guarantee follows from the package tests.
