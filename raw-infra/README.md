# Raw Infrastructure Probe 1.0

Standalone diagnostic; no ITOM session, scheduler, allocation, VPN or data relay. Use authorized dedicated test mailboxes on operator-controlled infrastructure. Test traffic consumes real bandwidth and storage. TLS peer authentication is mandatory. Android ARM64 / Android 10+, Linux AMD64 and ARM64.

## Measurements

- DNS, TCP connection, TLS handshake, IMAP greeting, LOGIN, CAPABILITY (inventory), CREATE, EXAMINE, NOOP, STATUS, empty SEARCH and deletion of unique owned folders.
- APPEND confirmation versus independent SEARCH-observed visibility and IDLE EXISTS notification, followed by exact body verification. IDLE is skipped and reported if not advertised. Poll intervals and payload sizes are selectable. These are observed notification/search times, not storage commit timestamps.
- Independent upload-only APPEND, download-only FETCH, and simultaneous APPEND/FETCH phases at selectable concurrency levels. Workers cycle across supplied accounts; one account can be tested at many concurrency levels. Full payload verification. Per-operation elapsed time and measured TLS socket byte counts, group wall-clock rates, successes/failures and nearest-rank percentiles.
- Separate paired echo mode: run the Linux peer and Android echo on one dedicated shared test mailbox with the same payload sizes, sample count and encoding. The peer only accepts and returns generated test messages, never relays arbitrary traffic. Client time covers APPEND confirmation, remote poll/FETCH/APPEND, and local poll/FETCH. This is an end-to-end echo measurement, not an estimate of earliest achievable publication latency.
- Explicit payload budget, physical-connection budget and overall deadline. No ITOM-specific 8-account cap. Safety guardrails: up to 256 configured sockets, 32 MB per message and 16 GB planned logical payload; actual wire traffic can be larger than the planned payload. Raise settings deliberately for authorized load tests.

## Linux

    chmod +x itom-raw-infra-linux-amd64.bin
    ./itom-raw-infra-linux-amd64.bin -example > probe-private.json
    chmod 600 probe-private.json

Edit the host and dedicated test account(s), then:

    ./itom-raw-infra-linux-amd64.bin -config probe-private.json > server-report.json

To start a paired echo:

    ./itom-raw-infra-linux-amd64.bin -config probe-private.json -mode peer > peer-report.json

Use a one-account config for peer mode. Copy the token printed to stderr and wait for READY. Install the distinct Android APK, enter the same host/account(s), choose bench or echo, match sizes/sample count/encoding for echo, and export the complete JSON. Android uses system certificate trust; Linux additionally accepts CAPem in its private configuration. Never share the configuration JSON.

Run independent benches at both endpoints, separately and concurrently if authorized. For higher throughput use larger sizes, more messages and a deliberate higher budget. The default is a modest infrastructure screen; it is not a sustained 200 Mbps qualification. The program does not force a particular account count, line topology or protocol framing.

## Limits and evidence

The tool uses the upstream pinned go-imap library. Literal mode is server-negotiated; binary literal8, explicit LITERAL+/- A/B, custom storage-commit instrumentation, long-idle and automatic network-handover suites, and direct IP-layer capacity/loss testing are not yet included. Base64 or printable ASCII test messages are available; wire counters include TLS socket traffic but not TCP/IP overhead or link-layer retransmissions. APPEND goodput measures confirmed publication, not receiver delivery; the subsequent FETCH and audit establish integrity. Group wall time includes generated test data preparation. All timestamps are local durations, not cross-host synchronized one-way delays.

The probe creates unpredictable RAWINFRA test folders, never searches existing folders and never deletes folders it has not successfully created. On cancellation or connection failure cleanup may be incomplete; the report identifies owned folders needing manual inspection. No account credentials or raw IMAP commands are written into reports. Capability, mailbox name and measurements may still be private. Android is a foreground diagnostic; leaving the activity cancels the test. No physical phone or live infrastructure qualification is asserted by CI. CI checks the same engine through a real local TLS IMAP fixture, including paired echo, cancellation, payload integrity and explicit test budgets.
