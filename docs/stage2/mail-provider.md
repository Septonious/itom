# Mail provider diagnostics

Use **Settings → Diagnostics → Test mail provider** with ITOM disconnected and a complete mail profile selected. The test uses that profile's accounts and the paired ITOM ingress. Use accounts you control and check the data allowance first. A full run sends and receives about 29.5 MiB of synthetic payload each way. Mail framing, TLS, authentication and repeated transmissions consume additional data.

The diagnostic opens one authenticated mail session. It creates no VPN interface, proxy, app listener or exit connection. It uses only an ingress-local echo for its test streams. The phone still needs connectivity to resolve the provider and reach the mail service. Ordinary app traffic stays on its existing network. Normal connection startup and the test cannot hold the same transport at once.

**Cancel test** stops work and closes the session. The run has a seven-minute budget, an eight-second deadline per attempt, and a 32 MiB application payload budget in each direction. The test keeps existing diagnostics intact. It does not apply settings or start Stage III.

## What changes during the test

Each case runs three exchanges per worker. The test interleaves sizes to spread them across changes in radio conditions. The 72 cases cover every combination of these values.

| Setting | Values |
| --- | --- |
| Echo payload in bytes | 64, 4,096, 4,097, 32,688, 65,536, 262,144 |
| Pause after an exchange | 0 or 100 ms |
| Concurrent workers | 1, 2 or 4 |
| Logical echo stream | Open a fresh stream for each exchange or reuse one per worker |

A complete run checks 504 byte-for-byte echoes. The 4,096 and 4,097 byte cases straddle the interactive boundary. The 32,688 byte case exercises the native copy size. Fresh and reused refer to the echo stream inside the session. Provider login settings, IMAP socket budgets, account selection and protocol polling remain under the normal mail controller.

## Reading the result

**Show settings by payload** compares settings for the same size. Transaction timing includes a new stream open when needed. Echo timing starts after the stream opens. The report lists the minimum, median, nearest-rank p95 and maximum for both timings and stream opening. With 3, 6 or 12 exchanges, the per-case p95 equals the largest observed sample. A short run cannot establish a stable population p95.

Goodput counts one verified payload per round trip, in bits per second over elapsed case time. This includes stream setup and intentional pauses. It measures the complete echo path. Use the independent one-way receiver measurements for throughput qualification.

A size needs all twelve distinct settings verified to earn a comparison. The overall ranking needs all 72 cases. Cancelled or corrupt runs receive no recommendations. The best observed settings can change as the route or radio changes. Repeat on the same profile before drawing a conclusion.

Use **Save provider report** to keep a JSON copy. Reports include counters and timing summaries, with profile names, credentials, destinations and payloads excluded. Partial reports preserve completed measurements and failure counts.

## Offline verification

Run the following command in `src/core` on Linux. It uses an in-memory IMAP server over loopback TLS, checks the destination of every stream, verifies all 504 exchanges and checks that an immediately following session can use the same local ledger.

```sh
ITOM_TEST_PROVIDER_GRID=1 go test -mod=readonly -count=1 -v -run '^TestMailProviderDiagnosticFullGridTLS$' ./tunnel
```
