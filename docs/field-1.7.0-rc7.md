# ITOM 1.7.0 RC7 — endpoint/path diagnostic candidate

Base: field-accepted RC6 `a0c09b9b84da71e36a0de2b540be98169c031823`, source tree `a67f7609c442f1786a1515db0ea50cb3667d0434`. User accepted the eight-account field result (121/128 Mbps directional Speedtest, idle/DL/UL latency 139/154/156 ms); neither that nor the single synthetic screen establishes complete performance or lifecycle qualification. RC7 keeps the recovered carrier, 16 MB/s conditional pacing cap, `recovery-v1` identity, account allocation policy, TLS authentication, relay wire and standard manager/state layout. It does not choose faster IPs automatically. RC6 exit remains protocol-compatible; existing RC4 exit was used successfully in the RC6 field run. No ingress reinstall, separate app package, profile recreation or provider purge is required for this matched RC6→RC7 update. Back up private state before any update. Existing testing package signature must match to update in place. If Android rejects a signature mismatch, preserve the invitation privately before uninstalling/reinstalling the app. No state wipe is part of this candidate.

## Update

Upload `itom-1.7.0-rc7-linux-amd64.bin`, verify SHA256SUMS, stop the Android VPN, and run the regular explicit install command or the normal manager update (option 18 if this file is the newest valid upload).

```sh
cd /tmp
chmod +x itom-1.7.0-rc7-linux-amd64.bin
sudo ./itom-1.7.0-rc7-linux-amd64.bin install
itom version
```

Expected `itom-1-7-0-rc7`. Install matched `org.itom.client.testing` APK, versionCode 10715. No exit upgrade is needed for this diagnostic. Use `itom egress-test` to confirm required encrypted routing; do not switch to direct as a workaround.

## Endpoint experiment

RC6 report recorded 13 NOOP samples at 1–5 ms and 25 at 42–48 ms; the same account changed bands. Actual peers were not recorded. Earlier ingress TCP MTR reports show all four Rambler addresses at ~1.2–1.3 ms. No evidence yet maps NOOP bands to particular IPs. The 40 ms band is not automatically a delayed ACK; a server-side application wait can also affect TCP_INFO's smoothed RTT.

Stop ingress service and all test clients before explicit provider checks to respect connection limits. Menu 6 now prints one structured `imap_path` row per account with its normal text result. The ordinary `imap-check` command permits a temporary TCP endpoint override; no config update, mailbox selection, APPEND, DELETE or storage refund. TLS SNI and certificate validation continue to use configured host. `--samples` 1–10 on one authenticated connection; `--interval-ms` 0–2000 (default 250). Each process/connection has a distinct PID, process start time and connection ID. Read actual peer IP from the `connection.peer` socket tuple; `requested_pin` is not actual peer. `configured_host` respects any existing saved pin. When using DNS rather than a saved pin, explicitly record the original configuration separately without credentials.

First sample and later samples on the same connection can be compared. A modest randomized survey of two accounts against the four earlier MTR destinations (two rounds, three NOOPs per connection) is enough to start; do not launch parallel probes or continuously retry. Use provider-permitted endpoints only. Check currently configured DNS answers before the survey; skip addresses no longer published or otherwise authorized. Failures are retained and are not retried automatically.

```sh
umask 077
systemctl stop itom.service
{
  date -u --iso-8601=ns
  getent ahostsv4 imap.rambler.ru | sort -u
  for round in 1 2; do
    for a in a03 a05; do
      for ip in $(printf '%s\n' 81.19.77.168 81.19.77.169 81.19.77.170 81.19.77.171 | shuf); do
        echo "round=$round account=$a requested_ip=$ip"
        ip route get "$ip"
        itom imap-check --account "$a" --dial-ip "$ip" --samples 3 --interval-ms 250
        sleep 2
      done
    done
  done
} > /root/itom-rc7-path-study.log 2>&1
```

To compare rapid consecutive NOOPs after login, repeat only selected endpoints with `--interval-ms 0` rather than expanding the whole matrix. The route query above records current local forwarding information, not a traceroute or proof of the complete actual network path. For a flow-specific route lookup, take actual source/destination IPs and ports from `connection.local`/`connection.peer` and run `ip route get PEER_IP from LOCAL_IP ipproto tcp sport LOCAL_PORT dport PEER_PORT`. This remains a routing-table observation, not historical path proof. If tcpdump is already installed, optional header-only text capture in a separate terminal (no `-A` or `-X`) can correlate the exact socket tuple and nanosecond wall timestamps with TCP segments/ACKs. Do not share packet payloads or credentials. Capture only the test endpoints. No extra software is required for the built-in diagnostics.

```sh
sudo tcpdump -i any -nn -tttt -s 96 'tcp port 993 and (host 81.19.77.168 or host 81.19.77.169 or host 81.19.77.170 or host 81.19.77.171)'
```

The `wire` events give up to 32 successful underlying encrypted TCP read/write completions per NOOP, direction, byte count and start when available. They are userspace I/O calls (not individual packets, and not necessarily one TLS record). A read already blocked before probe start lacks a begin timestamp. No data bytes are retained. The local kernel ACK timeout estimator is not the remote peer's ACK timer. `dial_us` includes DNS/fallback on default host, is TCP dial duration when pinned; for IMAPS `tls_us`, greeting, LOGIN and capability phases are measured separately; STARTTLS can combine greeting/upgrade in TLS time. `TCP_INFO` is optional (unsupported wrappers/platforms omit it). `rtt_us` is kernel smoothed RTT, `min_rtt_us` is observed minimum; neither proves physical route. Both before/after observations retained. TLS/authentication failures after TCP connection retain actual tuple and typed stage without provider error text. TCP failure before a socket exists retains only requested pin and stage.

After the offline survey, restart the normal server and test field performance with matched APK. Server and Android `Mail.lines[].paths[]` snapshots identify actual CONTROL read/write and DATA read/write sockets independently, connection lifetime, login/dial/TLS timings, initial TCP_INFO and last observed native NOOP. Live carrier LOGIN measurement includes greeting if not separately timed. Runtime snapshot is sampled and may omit earlier NOOPs between exports; use explicit probe rows for complete requested NOOP series. Android physical bearer events remain in its diagnostic archive. Record timestamps and export both sides after idle, speed test, and reconnect; private diagnostic export contains network tuples but never TLS content or credentials. Use the same profile/exit, no new cap or IP pin in production. Do not claim path identity if role was already replaced between sampled snapshots.

## Offline purge fix and remaining work

Explicit manager purge continues independent folders after one ambiguous DELETE: close old socket, fresh LIST, skip unresolved folder for this pass; at most four fresh reconnections per pass. Final inventory must confirm absence or verified empty retained folder. Known system folders are emptied in place, not deleted. A legacy ITOM name is not special-cased during explicit purge or installation. Ambiguous remaining folder causes partial failure; no journal refunds or resets. The fix is NOT a complete automatic retirement/cleanup implementation. Preserve all durable debt. Modern Android UI, negotiated cap, identity adapters and automatic storage lifecycle are still outstanding; no feature-parity claim. This narrowly scoped diagnostic iteration deliberately preserves accepted RC6 pacing and wire behavior for endpoint experiments. The previous synthetic home gate was not fully met; do not claim new field acceptance until actually measured.
