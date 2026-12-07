# ITOM 1.7.0 RC9 — regular diagnostic field candidate

RC9 builds from the verified RC8 field source tree, with bounded pacing across transient rate estimates, load-aware interactive routing and isolated DATA writer recovery. It preserves the standard testing APK identity, server manager, installer, ingress state and recovered-carrier mailbox namespace. RC6/RC7 field references are frozen. The encrypted exit protocol, maximum pacing ceiling and endpoint-selection policy are unchanged. The updated per-profile maximum account setting is an authenticated ceiling enforced for initial and subsequent grants; default zero preserves the old default grant exchange. Explicit nonzero ceilings require matching updated client/server. Old compact RC4 invitations still require a matching recovered-carrier profile.

## Install/update

Upload the matched binary and APK, verify SHA256SUMS, and use the usual installation:

```sh
cd /tmp
chmod +x itom-1.7.0-rc9-linux-amd64.bin
sudo ./itom-1.7.0-rc9-linux-amd64.bin install
sudo itom version
sudo itom
```

Expected revision: `itom-1-7-0-rc9`. Preserve the existing private state; no server reset, mailbox purge, special field initializer or additional package is required for an RC8 update. Install the matched Android testing APK. If the device's old APK signer differs, Android requires reinstall; preserve necessary configuration privately. No exit update is needed for an existing compatible itom-exit/1 peer; verify the configured encrypted route with menu 19 / egress-test.

## Trace retention

Both endpoints now retain six completed two-minute trace generations plus the current one. Normal cadence provides ten minutes plus margin, across service/writer restarts. Each generation is capped at 16 MiB, total 112 MiB per transport trace. Exceptional log volume can cause size-triggered rotation sooner; the time target is not an unlimited guarantee. Android and server exports enumerate all seven generations, oldest first, and include the retention target/cap in capture.json. The snapshot is best effort during concurrent rotation. Raw application probes have start/end timing, elapsed/RTT and failure; same-account probes retain their explicit scope. Bulk admitted, paced and home-capped wire-byte counters identify the actual controller decision per direction; they include retransmissions and are not receiver goodput. The conditional 16 MB/s ceiling is unchanged.

Capture paired diagnostics after a sustained test and ordinary usage. Preserve failed samples. Android synthetic peer addresses are not evidence of the upstream public IMAP endpoint. For endpoint comparison use the existing read-only RC7 imap-check survey with actual peer, preserved TLS hostname verification, sequential bounded samples and no configuration changes.

## Lifecycle

Known-broken legacy names and protected ancestors/descendants are skipped during explicit offline purge; eligible independent folders continue with bounded fresh-connection inventory after ambiguous deletion. This does not block installation and never grants deletion authority over unowned folders. Idle historical cleanup now clears the expired sweep marker once so each page resumes at its existing cursor. Regression tests exercise actual TLS IMAP multi-page collection and preservation of foreign mail. This repair is not a full generation-ownership migration or a guarantee of empty-folder deletion and ledger convergence. Do not manually clear storage ledgers to mask failures.

## Testing

Use 8 negotiated accounts; verify reconnection and modern app/profile behavior, then 60 seconds idle, 60 seconds sustained bidirectional transfer, and 60 seconds recovery, with separate application/pinned probes. Home targets: >=100 Mbps each direction, application median idle/loaded <125 ms, minimize application and pinned P95 without reducing achieved throughput. These are targets, not verified RC9 performance. Earlier field acceptance was not a complete synthetic/production gate. This diagnostic build changes fast-flight pacing continuity and interactive routing, not endpoint selection; full mobile, lifecycle, repeated calibrated holdout, and field qualification remain separate.
