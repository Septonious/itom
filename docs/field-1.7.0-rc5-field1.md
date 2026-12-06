# ITOM 1.7.0 RC5 Field 1 — isolated diagnostic only

Base: urgent CONTROL coalescing `fa426cf9d6712ad83896f1788927d7269a6b86d5`, source tree `93d2ce9c0e0db566be3ce3b8370245d5f4c07f94`. The previous single sustained screen measured 112.5/106.3 Mbps, loaded application P95 226.9 ms, pinned P95 326.2 ms, and failed the ramp guard. The user authorized an intermediary field build regardless of RTT; this is **not a passing home gate, mobile qualification, full safety-migration claim, or production update**. Measured numbers refer to the unmodified performance base, not these field-only identity/CLI changes.

This APK uses the recovered RC7 UI with an independent Android package (`org.itom.client.rc5testing`). Modern UI, profile-cap negotiation, full generation ownership and migration remain incomplete. The recovered retention implementation is tested but is not the new RC5 storage ownership model. Close records `UNVERIFIED_RETENTION_PRESERVED` instead of claiming provider cleanup; do not delete the state directory or purge provider mail. Old client profiles and RC4 server are not wire-compatible. Do not copy the existing Android vault or run two devices using the field invitation. The field ingress does not serve remote administration, automatic production updates or destructive purge. A dedicated, exclusive 15-account test pool and one client are required. No use of accounts with active other ITOM instances, existing ITOM namespaces or unresolved ownership/debt. A successful LIST is an initial safety screen, not proof of provider-wide consistency or authority to reclaim unrelated folders.

## Setup

1. Verify `SHA256SUMS` for the APK and server binary. Copy the executable to `/tmp` on the test ingress, and make it executable. Confirm `./itom-1.7.0-rc5-field1-linux-amd64.bin version` says `itom-1-7-0-rc5-field1`. Do not run `install` or replace `/usr/local/bin/itom`.
2. Reserve an exclusive clean provider test pool. The input may be a private JSON containing `provider` and `accounts` in the canonical server config shape, or the stopped source service's private `server.db` **only if the pool is explicitly available for isolated testing and free of prior ITOM namespaces/debt**. The importer opens a DB read-only and imports only account settings; it creates a fresh identity and key, never copies a registry or resets debt. Stop all previous clients and service using these accounts first. If old folders are reported, stop and retain the evidence; do not purge them just to pass the screen. Do not run the test concurrently with production on the same pool.
3. For an existing authenticated exit, supply its private ingress egress configuration (not the exit seed); the RC4 relay implementation was ported and the credit protocol is unchanged. For example (only after the above isolation checks):

```sh
sudo chmod +x /tmp/itom-1.7.0-rc5-field1-linux-amd64.bin
sudo /tmp/itom-1.7.0-rc5-field1-linux-amd64.bin field-init \
  --profile /var/lib/itom/server.db \
  --config /var/lib/itom/egress.json \
  --confirm-isolated-pool
```

For an intentional direct test, replace `--config ...` with `--direct`; never use direct to work around an exit problem. Initialization performs read-only TLS IMAP LIST on each account, refuses existing ITOM folder names or incomplete inventory, and refuses an existing field state. It creates `/var/lib/itom-rc5-field1` with a bound config and Android invitation. If initialization partially fails, preserve that directory and report the error; don't reset it.

4. Transfer `/var/lib/itom-rc5-field1/field-invitation.json` privately to the device (contains credentials). Import its JSON text into the separate RC5 Field app. Do not share that invitation or the source DB with chat or diagnostics. Enable diagnostic collection in the app. Disable the old VPN before connecting.
5. Run the ingress in a dedicated foreground terminal:

```sh
sudo /tmp/itom-1.7.0-rc5-field1-linux-amd64.bin serve
```

If using an encrypted exit, first check `sudo /tmp/itom-1.7.0-rc5-field1-linux-amd64.bin egress-test`. Do not alter production services or copy the existing state. An encrypted field route cannot silently become direct after configuration loss.

6. Test 60s idle, repeated same-endpoint Speedtests, at least 60s bidirectional offered load where available, then 60s recovery. Record actual allocated accounts (expected 8), startup, throughput, RTT and observed issues. Export Android diagnostics and run:

```sh
sudo /tmp/itom-1.7.0-rc5-field1-linux-amd64.bin export-diagnostics
```

Save the resulting server trace ZIP and app diagnostics. Export again after a normal disconnect, then reconnect without deleting mail. Stop the foreground ingress with Ctrl+C. Export final close trace. Report blocked startup and cleanup rather than retrying endlessly or deleting folders. Keep all test state and mail debt; no production promotion without migration and qualification. If the pool must be returned to RC4, first assess the retained field namespaces and debt with read-only evidence.

## Qualification

The field-only CI job builds matched binaries and runs specified safety and correctness tests. The full legacy/modern migration suites, 20-cycle reconnect regression, calibrated/holdout benchmarks and mobile tests remain outstanding. Prior synthetic performance gate failed. The packaging job is diagnostic-only; a successful artifact does not imply field readiness or production qualification.
