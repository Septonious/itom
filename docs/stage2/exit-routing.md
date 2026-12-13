# RC5 · Server exit routing

**This changes the public source address of unmatched traffic.** With a verified exit and the selective preset, matching flows use the exit. Every other tunneled flow goes out from the primary server itself. To keep the RC4 all-exit behavior, set menu **19 → 7** before enabling traffic. Phone-side DIRECT and BLOCK decisions still happen first. An unmatched server-side flow continues through ITOM up to the primary.

## Upgrade both hosts

Use the matching RC5 Linux amd64 executable on both servers and the RC5 arm64-v8a app. The exit uses the previous authenticated TLS 1.3 over TCP protocol, with credit framing and the negotiated UDP extension for datagram destinations. The primary connects over **TCP** even for UDP applications. Remove any reliance on a UDP-only listener or port forward. TCP carriage can introduce head-of-line blocking on loss. RC4 QUIC peers cannot talk to this build.

Back up the two state directories privately and keep the old executables until verification succeeds. During the switch, stop traffic using the pairing. Place the verified binary in /tmp on each machine.

On the **exit host** run

```sh
cd /tmp
chmod 700 itom-2.0-rc5-linux-amd64.bin
sudo ./itom-2.0-rc5-linux-amd64.bin install-exit
sudo /usr/local/bin/itom-exit
```

1. Stop an existing exit with **3**. Choose **1** to set the externally reachable TCP endpoint and listen endpoint. For example, use the public hostname and port 5443 externally and `0.0.0.0:5443` on a host that should accept IPv4 traffic on its interfaces. A loopback listener accepts local connections only. Allow inbound TCP on that port from the primary.
2. Start the exit with **2**. Export a fresh pairing with **4**. Protect the JSON as a credential. The export excludes the exit's private seed.

On the **primary** run

```sh
cd /tmp
chmod 700 itom-2.0-rc5-linux-amd64.bin
sudo ./itom-2.0-rc5-linux-amd64.bin install
sudo /usr/local/bin/itom
```

1. In **19 → 1**, paste the pairing. Only a verified configuration replaces the last pairing. The manager tests the actual encrypted path independently of the selection rules. A failed check can refer to a different address than the configured one.
2. Choose **19 → 2** for status. A new server without a pairing stays direct. With a pairing but no verified GeoData the initial selective policy temporarily forwards all traffic to the exit. Wait for the database check before evaluating selective routes. **19 → 10** runs it immediately. With no valid cache, an unreachable update source can prevent selective mode from taking effect.
3. Choose **19 → 11**. Try `web.telegram.org`, `chatgpt.com` and `example.org`. Expected decisions are exit, exit and direct for the checked release. Give both the name and an IP separated by a space to include IP matches. This is a local policy preview. It does not resolve names or contact destinations.
4. Use **19 → 7** for a forced-exit comparison and **19 → 9** to return to the saved selective rules. **19 → 8** disables forwarding without deleting the pairing. Direct mode deliberately exposes the primary server's public IP. A failure of a selected exit never silently changes an exit flow to direct.
5. The APK uses `org.itom.client.rc5`, version code 20025. It installs alongside RC4. Import the profile privately, check Android VPN permissions, split rules and lockdown. The controls in this guide are on the server. No client rule export is required.

## Rules and changes

| Menu under 19 | Action |
|---|---|
| 3 | Display the two saved rule sources |
| 4 | Replace the list of GeoIP and GeoSite selectors and enable selective mode |
| 5 | Replace the single manual list and enable selective mode |
| 6 | Restore the preset, clearing manual rules |
| 7 / 8 / 9 | Forward all, disable forwarding, or re-enable selective mode |
| 10 | Verify the current upstream release and update cached files |
| 11 | Preview a rule decision on the supplied inputs |

For lists, enter one rule per line and finish with an empty line. A single dash clears one list. Confirm the change with `y`. At least one real selector or manual entry is required in selective mode. Up to 128 geo selectors and 256 manual entries are accepted. Saving uses a private atomic replacement. The watcher checks changes once a second. Existing streams keep their original path until they close.

The policy is stored in `/var/lib/itom/exit-routing.json`. Its absence selects the [built-in preset](../../src/core/exitpolicy/policy.go). This example illustrates the file format and replaces the preset if installed.

```json
{
  "mode": "selective",
  "rulesets": ["geoip:telegram", "geosite:telegram", "geosite:meta", "geosite:category-ai-!cn", "geosite:ru-blocked"],
  "manual": ["192.0.2.4", "198.51.100.0/24", "example.net", "full:only.example.org"]
}
```

A match in **either** source selects the exit. Bare names and `domain:` include subdomains along label boundaries. `full:` is exact. IP literals and CIDRs are accepted with or without `ip:`. Use the manager to validate and install edits. A malformed file cannot activate unrestricted direct routing. The default has no manual entries.

The preset includes Telegram, Meta, Facebook, Instagram, WhatsApp, the published AI and AI chat categories including China and Russia, additional named AI services, and Russian blocked-domain and address sets. These lists approximate coverage. They cannot detect every regional restriction, new AI endpoint or shared CDN. An IP match can include unrelated sites on that IP. Use manual exceptions to add missing destinations. Review the current rules with option 3.

## Operational boundaries

- GeoIP and GeoSite use the [Russia V2Ray rules release](https://github.com/runetfreedom/russia-v2ray-rules-dat/tree/release). The paired primary with active geo rules checks every 24 hours, retries failures after 15 minutes and uses the last verified generation during updates. It downloads both files at a single commit, verifies each SHA-256 from the same upstream, validates requested categories, then atomically publishes the manifest in `exit-geo`. These checks detect corruption and version skew. They rely on the publisher for authenticity. The checked release totals about 111 MB. Allow space for multiple generations.
- The app still resolves through its direct DNS policy. For a known resolved domain, the client includes the normalized original name once in the authenticated stream OPEN. The server strips this metadata before dialing. The exit receives the original numerical target. There is no additional DNS lookup for classification and no per-data-packet hint. IP-only apps, external encrypted DNS and older clients may provide only an IP. In that case only address rules apply. Domain hints are for selection, not an access-control boundary. The 256-byte OPEN limit remains. An overlong annotated target fails rather than silently losing its policy information.
- In selective mode the dedicated exit probe still measures the paired exit. Ordinary direct flows can work even if that probe fails. The counters `policy_direct` and `policy_exit` report policy decisions for new flows. They are not byte or success counters. Close existing connections before comparing modes. Export phone and server diagnostics before disconnecting.
