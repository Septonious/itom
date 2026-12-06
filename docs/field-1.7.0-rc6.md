# ITOM 1.7.0 RC6 — regular installation, intermediary field candidate

RC6 restores the normal server manager, `/usr/local/bin/itom`, systemd `itom.service`, `/var/lib/itom`, standard Android testing package `org.itom.client.testing`, and standard update/install/uninstall commands. It is not a new field-only package. The recovered RC7-based carrier and urgent CONTROL coalescing performance base are retained. The transport namespace is stable `recovery-v1` for future compatible builds, distinct from old RC7 and Field 1; no new state root. No install-time provider LIST or legacy-folder exclusion. The installer preserves local durable state and validates local ledgers; it does not purge mail or reset quotas. Ordinary runtime collection is still restricted to its own namespace. Do not copy or reset an existing retention ledger to repair a live session. RC4's compact wire and profile identities are not compatible; this intermediary is intended for a fresh server configuration and a newly exported matching Android profile. Old compact debt migration remains incomplete. The user authorized diagnostic packaging despite failed prior home P95/ramp gates. No production qualification claimed.

## Setup

1. Stop the old VPN and ingress. Verify the SHA256SUMS in the matched ZIP. Upload the Linux binary and install using the normal command:

```sh
cd /tmp
chmod +x itom-1.7.0-rc6-linux-amd64.bin
sudo ./itom-1.7.0-rc6-linux-amd64.bin install
sudo itom version
sudo itom
```

Expected transport: `itom-1-7-0-rc6`. The normal installer preserves configuration; standard uninstall also preserves `/var/lib/itom` and mailbox contents. For a clean reinstall, retain an offline private backup of old state and create a fresh configuration using the manager; do not silently erase the old ledger or reuse an incompatible profile. Never use the old manager's option 18 while an incompatible Field 1 `.bin` is the newest upload. For this RC use the explicit file. Use the usual server initialization, accounts, clients, export Android profile and start service menu actions. If using a paired exit, configure and verify the required encrypted route with menu 19. Do not switch to direct as a workaround; the RC4 relay protocol was ported. Use the matching APK (if the existing app has a different signature, Android requires uninstall/reinstall; preserve any necessary profiles privately). Fresh RC6 profiles only; do not import a compact client invitation. Do not share private invitation or database contents.

2. Check reconnect first: repeat ordinary disconnect/connect, then restart server, connect again without purging mail. Collect server diagnostics (manager option 13), client diagnostics and exact revision, including failures. Stale folder presence no longer blocks installation. Full owned-debt retirement remains a separate release blocker; don't manually delete unrelated folders or reset ledgers to mask it.

3. Then 60s idle, repeated same-endpoint Speedtest, 60s duplex, 60s recovery. Record account grant and exact RTT/throughput. A clean successful run does not prove dirty-provider reconnect or mobile qualification.

## Changes responding to analysis

- RC4 trace addendum: NOISE_ACCEPT CAPACITY before grant, deferred recovery, retained fenced leases count toward live limit reproduced; actual registry count unknown. RC6 does not import compact registry. Live admission is separate from durable account bytes. Server attach now has a 15s candidate budget; failure detaches and releases admission. This is a bounded attempt, not a guarantee of reconnect if provider roles cannot close. New stage diagnostics and retired-session event clear stale live state; close propagates durable errors rather than silently treating joined errors as cancellation. Normal retention accounting remains intact.
- Targeted regressions for timeout/re-admission, durable repeated reconnect with retained state and foreign folder, namespace separation, graceful shutdown, regular installer and relay. Fault and mobile matrices, full modern UI/cap migration, persistent generation-aware storage, calibrated provider benchmarks, all-account cleanup convergence remain outstanding.
