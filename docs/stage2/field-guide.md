# ITOM 2.0 Field 1 • paired IMAP measurements

Use the **field** APK and Linux amd64 executable from the **same build**. Each end needs access to one dedicated, authorized Rambler test account. The Linux executable can run as an ordinary user. It opens outbound IMAP/TLS connections only. No listener, public IP configuration, root privileges or legacy server update is required.

This is the first UI9 integration of the Stage II measurement path. It times a fixed workload on a real link. Other phone apps keep their current routes. There is no VPN service, DNS transport, exit, background forwarding or speed test in this build. The clean and simulation flavors stay offline.

## Before the first run

1. Use a disposable test mailbox with IMAP enabled. Create two **empty top-level folders** named exactly `ITOM-Field-Up` and `ITOM-Field-Down` in webmail. Use only these folders for this pair. No other client should add, move or remove messages there during the test.
2. Use the same full address at both ends. Set up an app password for each endpoint if the provider supports it. Keep the password and one-time code out of screenshots, logs and support reports. Only use a trusted phone and peer.
3. Plan for 22 test messages in each folder, about 347 kB of message literals per folder. TLS and IMAP add more traffic. Neither endpoint deletes anything. A failed trial can leave fewer messages. A published invitation counts as one.
4. Install `itom-2.0.0-field1-arm64-v8a.apk` on an ARMv8 Android 10 or later phone running a 64-bit OS with `arm64-v8a` support. The separate package is `org.itom.client.field`, labeled **ITOM Field**. It uses a test certificate. Compare the SHA-256 and signing information with the download. Leave the existing ITOM installation untouched. Disable other VPNs if measuring the direct path.

## Linux peer

Extract the bundle into a private directory. In that directory run the following commands. Use a separate state directory for this test account and keep it across runs.

```bash
sha256sum -c SHA256SUMS
chmod 700 itom-field-linux-amd64
./itom-field-linux-amd64 -version
cat SOURCE.txt
umask 077
mkdir -m 700 imap-state
python3 - <<'PY'
import getpass, json, os
user = getpass.getpass("Test account address (hidden) ")
password = getpass.getpass("IMAP app password (hidden) ")
with os.fdopen(os.open("imap-state/account.json", os.O_WRONLY | os.O_CREAT | os.O_EXCL, 0o600), "w") as f:
    json.dump({"user": user, "password": password}, f)
PY
```

The two revisions printed above must agree. The JSON file contains a plaintext credential protected by filesystem permissions. Use a private local filesystem. Do not copy this directory into reports. To supply an existing file instead, use exactly `{"user":"your address","password":"your app password"}` in a private regular file, mode 0600. The destination is fixed to `imap.rambler.ru:993` with verified TLS.

Start the first run in terminal A.

```bash
umask 077
./itom-field-linux-amd64 -state imap-state -config imap-state/account.json -provision > peer-first.txt
```

Wait for **Ready**. In a second private terminal in the same directory read the one-time pairing code.

```bash
cat imap-state/pairing-code
```

The code is valid for this invitation only. Do not redirect it to a shared log. The peer removes its own code file on normal shutdown. If the peer was abruptly killed, confirm that no instance is running before retiring a stale pairing-code file. Preserve the ledger and used-code markers.

## Phone

Open **ITOM Field** and tap the planet or open **Settings → Diagnostics**. Match the **Engine** prefix to the first 12 characters of the Linux revision before entering credentials. Enter the test account, its IMAP app password and the 32-character pairing code. Check **Create the phone ledger** for initial provisioning only. Tap **Run paired test** within two minutes of the peer becoming ready. Stay on this screen. Leaving the page, backgrounding the activity or pressing Cancel stops the trial. A new APK or activity restart cannot resume an in-flight trial.

The UI does not write the credentials to profiles or include them in reports. Input runs through the Android keyboard and ordinary managed memory. Use a trusted keyboard. The report stays in memory. Use **Copy report** before closing the process. A cancelled operation can leave uncertain mail.

Read `peer-first.txt` after the peer stops. Both reports should show the same build and trial ID, one up-first and one down-first, **complete**, 20 replies out of 20, and 335,000 verified payload bytes at each receiver. The phone's last control message has a tag but no return receipt. The ledger totals accumulate across trials. One side completing alone is insufficient.

## Check the two reports offline

Save the phone's copied report as UTF-8 text in `phone-first.txt`. From the extracted field bundle run the following optional local check with Python 3.

```bash
python3 verify_pair.py phone-first.txt peer-first.txt
```

The checker reads `SOURCE.txt` from its own directory. It verifies both roles, build and trial identity, completion, receiver counts, sequence, payload mix and percentiles. It preserves the effect of rounding at 200 ms. Matching text alone cannot authenticate a report. A mismatch or partial run is useful evidence. Keep both original reports and avoid pasting passwords or pairing codes.

## Repeat or stop

After a successful run, save the reports. Before another run on the same pair, manually review the test messages and empty **only** these dedicated test folders. Keep the folders and their UIDVALIDITY. Leave the existing state files in place. Omit `-provision` on the peer and uncheck first-run provisioning on the phone. For example, for a second network run use the following command and obtain a fresh code.

```bash
./itom-field-linux-amd64 -state imap-state -config imap-state/account.json > peer-second.txt
```

The sender keeps all prior charges. Five complete runs fit the 128-record generation cap at each endpoint. Stop on any missing tag, changed mailbox generation, unexpected contents, unresolved publication, missing state or failed provisioning. Preserve evidence and investigate before further writes. Do not reset the ledger to get around a refusal. A test certificate can change between builds. Do not uninstall a pending trial to force an upgrade. To roll back, stop the test and return to your prior app. Revoke dedicated app passwords after testing.

## Interpreting the reports

- Pair setup, including login and the invitation, precedes the ready exchange. Armed time includes waiting for the other endpoint. The payload measurement begins after readiness.
- Each endpoint sends 64, 1,400, 16,384 and 49,152 bytes five times. Each verified response acknowledges one exact preceding UID. Up-first probes have an equal-size response. Down-first probes receive the next up size, ending with a control. Compare the actual sent and reply sizes per row. The same exchange contributes to both endpoints, so do not sum them as independent trials.
- Ready-to-receipt RTT includes admission, durable reservation, tagged APPEND, peer processing, mailbox discovery and local byte verification. The local receipt commit follows the timer. APPEND elapsed is only one part of that RTT. These are endpoint clocks, never one-way timings. The 200 ms counter is strict greater-than. A missed measurement and an unattempted sample are different. The per-round deadline is 10 seconds, with a four-minute outer cap.
- Share only the two reports, access type, approximate signal conditions, Android version and whether other traffic was active. Start with home Wi-Fi and then cellular. Do not infer eight-account speed from serial samples.

See [implementation and trial evidence](https://github.com/Septonious/itom/blob/work-2.0-stage2-development/docs/stage2/field-evidence.md) for reproduction and outstanding work.
