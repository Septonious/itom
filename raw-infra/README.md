# Raw Infrastructure Probe 1.3

Measure a TLS IMAP service from an Android phone or Linux host. The probe uses standard IMAP sessions and temporary mailboxes containing generated data. It runs independently of the ITOM VPN, account controller, routing rules and wire protocol.

## Five-account field capacity test

Use the matched 1.3 Linux peer and Android APK. Supply the same five dedicated test mailboxes in the same order on both devices. The Linux configuration uses the existing JSON Accounts array with five User/Password objects. Start the server with `./itom-raw-infra-linux-amd64.bin -config capacity-private.json -mode capacity-peer > capacity-peer-report.json`. Wait for READY. On the phone enter the five username:password lines and token, then select **Run five-account capacity test**. Copy the full report or export JSON. Use a fresh token for another run.

This dedicated mode measures five and eight bulk workers across the same five accounts, with a concurrent independent 64-byte phone-to-server mailbox echo per account. After an idle baseline it runs two 12-second unpaced upload, download and duplex trials per layout. Eight workers also run paced duplex trials at 10, 25, 50 and 100 decimal Mbps **per direction**. An idle recovery window follows. Individual accounts may process more than one bulk worker. Counts are separate from physical sockets. The Android limit is 6 decimal GB of planned logical bulk traffic (includes write auditing), plus control traffic, message encoding, TLS and other overhead. A budget-limited or failed window cannot pass. Runtime includes setup and verification outside the measurement windows.

APPEND and FETCH measure mailbox goodput from the phone; the Linux peer independently measures the loaded return path by echoing. FETCH cycles through previously written records and can benefit from caching. Full generated bodies have per-worker and per-sequence identities; each measured upload is fetched and verified after the window. Rates include operation drain. The report includes repeat minima, per-second completion bytes, per-account bytes, phase timestamps and raw RTT and bulk operation samples. Echoes belong to the window in which they start, including replies that cross its end. At five samples the nearest-rank p95 equals the maximum.

The exploratory gate for each worker layout requires both unpaced duplex repeats to deliver at least 50 Mbps in each direction and every account to contribute data in both directions. Each account needs at least five successful remote echoes, p95 at most 650 ms, and zero failed echoes in each qualifying window. Timing, integrity and coverage failures are reported. This threshold applies only to the five-account experiment. The repeat minimum and the paced measurements show attained capacity even on a gate miss. These are short repeated trials on the test path; they cannot establish long-term provider capacity.

## Android

Install the standalone ARM64 APK on Android 10 or newer. The default endpoint is `imap.rambler.ru:993`. Tap **Run diagnostics** for DNS, TLS, pre-login IMAP capabilities and a reconnect check. To include mailbox measurements, enter dedicated test accounts, one `username:password` per line, before running. Use **Copy full report** for the complete selectable text, including raw observations and failures. **Export JSON** retains machine-readable values. Large clips use a read-granted text file. The run survives leaving or reopening the screen while Android keeps the app process alive. The app keeps passwords in memory for the run.

Remote two-leg RTT needs an independent Linux peer on the first test mailbox. Start the matching peer once and enter its token on the phone. The phone reads its sizes, encoding and sample count from the token-scoped mailbox. All other measurements run without a peer. Version 1.2 also accepts an existing 1.1 peer.

## Linux

The ZIP contains the Android APK, Linux AMD64 and ARM64 binaries, source commit, and SHA-256 checksums. Use the binary for the machine's architecture.

    sha256sum -c SHA256SUMS
    chmod 700 itom-raw-infra-linux-amd64.bin
    ./itom-raw-infra-linux-amd64.bin -format text

For authenticated measurements, create a private configuration, then edit its example account. Progress goes to stderr.

    (umask 077 && ./itom-raw-infra-linux-amd64.bin -example > probe-private.json)
    ./itom-raw-infra-linux-amd64.bin -config probe-private.json -format text > report.txt

Start a real remote echo with a one-account configuration. Wait for READY and use the token printed to stderr. The matching Android app negotiates the workload automatically.

    ./itom-raw-infra-linux-amd64.bin -config probe-private.json -mode peer > peer-report.json

The default CLI output is JSON. The explicit bench and echo modes remain available for fixed workloads. The Linux configuration accepts a private CA PEM for a dedicated test service. The certificate and hostname are always validated.

A successful login enables NAMESPACE, INBOX quota, NOOP and a quiet-connection test even if scratch folders cannot be created. Initial scratch setup retries once on a dropped connection with a fresh name. The report identifies any folder whose CREATE reply was lost, skips dependent measurements on persistent failure and keeps the measurements already collected.

## Automatic measurements

| Measurement | Evidence recorded |
|---|---|
| Connection and service | DNS addresses and lookup duration, TCP connect, selected address, TLS version, cipher, certificate expiry, cold/resumed handshake, IMAP greeting, LOGIN, pre/post-login CAPABILITY, authenticated NOOP and first response after a quiet connection (60 seconds by default). |
| Socket behavior | Linux/Android TCP_INFO at connection and close, including kernel RTT, RTT variation, retransmission timeout, retransmissions, path MTU, MSS, unacknowledged segments and congestion window. The report includes TLS socket bytes and Android's default network type at start and end. |
| Mailbox and limits | Isolated CREATE/EXAMINE, STATUS, NAMESPACE, advertised or mailbox-specific APPENDLIMIT, quota usage/limit, UID/UIDVALIDITY, actual APPENDUID versus an independent reader, verified UID FETCH and scoped STORE/UID EXPUNGE when supported. |
| Publication | Generated sizes from 64 bytes through 256 KiB. Two independent authenticated connections measure APPEND tag, SEARCH discovery or IDLE EXISTS, IDLE completion and byte-verified FETCH. A row preserves their common submit time, last negative SEARCH request, poll count and signed observation-minus-tag delay. The first usable account gets the full size sweep. Every other usable account gets both methods at the first size. |
| Literal behavior | Actual synchronizing and legal non-synchronizing APPEND below and above the 4096-byte LITERAL- threshold. Continuation wait, total timing and transmitted bytes. Where BINARY is advertised, a binary literal8 containing NUL and all byte values is checked with BINARY.PEEK. Unsupported modes are recorded. |
| RTT and light load | A same-device echo performs two real mailbox legs. Optional Linux peer mode measures the true phone–mailbox–peer–mailbox–phone round trip. Repeated 100 kbps, 500 kbps, 2 Mbps and 5 Mbps background bursts alternate with zero background traffic. Foreground publication samples continue. Each window records actual verified background bytes, offered rate and elapsed time including drain. |
| Capacity | Confirmed APPEND, verified FETCH and simultaneous independent APPEND/FETCH. Compare one login against distributed logins, sweeping worker counts and the feasible account count. Prepared synthetic records have per-worker and per-sequence identity. A separate small publication samples latency during larger transfers when two additional sockets fit. All transfer rows report actual worker placement, payload, messages, start time, duration and achieved directional goodput. |
| Failures | Failed logins, unsupported extensions, unavailable peers, timed-out observations, exhausted budgets and cleanup failures are visible. One failed account or optional stage leaves other independent tests available. All raw samples are included. |

Publication visibility, notification arrival, tagged confirmation and verified body availability have different timestamps. Negative observation-minus-tag values are valid. A client cannot observe Rambler's internal durable commit, other customers' service load, Internet-wide loss, or exact cross-host one-way delays. TCP_INFO refers to the local TCP leg. Probe commands and the TLS connection consume bandwidth even in a zero-background window. In transfer tests the wall clock for FETCH starts after the independent reader has seen the prepared messages. A short commanded concurrency sweep establishes observed capacity within its limits, not the provider's maximum or guaranteed sustained bandwidth.

Defaults bound the run to 15 minutes, 32 sockets and 256 decimal MB of planned logical payload. Wire bytes include framing, TLS, queries and retries and can exceed logical payload. The automatic suite adjusts messages per worker to fit the selected budget and lists skipped cases. It uses only confirmed newly created RAWINFRA folders for deletion. If the connection is lost, the report identifies outstanding owned folders. Credentials, mailbox contents and IMAP command transcripts are excluded from reports.
