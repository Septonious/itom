# Stage II paired exit over UDP

Development branch only. The primary and exit must both run a QUIC-capable build. [Qualification record](native-home-progress.md) covers the evidence and remaining release gates. The 1.7 TCP relay and the intermediate compatibility implementation at [f4f84db6](https://github.com/Septonious/itom/commit/f4f84db6) are historical.

## What travels on each link

| Link | Transport |
|---|---|
| Phone to primary | Existing Stage II mail transport. App routing, DNS policy and the negotiated account grant stay in force. |
| Primary to configured exit | QUIC over UDP only, with TLS 1.3, role-specific Ed25519 pins and ALPN `itom-exit-quic/1`. No 0-RTT destinations, TCP retry or direct fallback. |
| Exit to public origin | A regular TCP socket for TCP services or a connected UDP socket for an authorized UDP flow. The installed exit uses the existing public-destination policy. |

The primary proxies the application byte stream over QUIC. TCP sequence numbers, ACKs and retransmission timers terminate on their respective TCP legs. No second TCP connection runs between servers. A site that expects TCP still receives TCP. Outbound UDP traffic from the VPN remains subject to the app's UDP switch. The phone needs no new exit address. The direct DNS policy and split routes remain separate.

## Protocol and limits

* The first concurrent group of opens shares a handshake. Each destination opens a separate client-initiated bidirectional stream. A two-byte big-endian length and the target precede the one-byte result. A zero result admits application traffic. A refusal affects that destination. A saturated exit resets the excess stream with code 2. A failed exit enters bounded recovery and new traffic stays blocked.
* TCP uses ordered, reliable streams with independent FINs. The receiver can answer a request after seeing EOF. Native QUIC flow control replaces the earlier credit protocol. A stream may have 512 KiB unread per direction. The initial connection window is 8 MiB and the ceiling is 16 MiB. Eight stalled downloads can consume 4 MiB. That leaves another 4 MiB of initial capacity shared by siblings. This protects the eight-flow case. Arbitrarily many stalled streams can still exhaust aggregate credit, and all streams share congestion control.
* A UDP association has one authorized destination and one stream ID. Ordinary packets carry a QUIC variable-length stream ID and one payload in a DATAGRAM frame. Late or excess packets are discarded, with a 16-packet receive queue per association. Packets too large for a negotiated DATAGRAM use a two-byte length and the same association's reliable QUIC stream, still over UDP. The application payload limit is 65,507 bytes. Large packets can wait for retransmission and can arrive out of order relative to smaller packets. No duplicate is sent over another carrier.
* The server defaults to 2,048 concurrent destination slots and accepts at most 64 authenticated peer connections, subject to the lower configured slot limit. The existing final-egress UDP limit is 256 associations, with a 45-second idle timer. The QUIC idle timeout is 90 seconds. Subsequent opens can redial. A lost session cannot resurrect already-broken origin sockets.
* The primary's `ExitNegotiation` counters include `quic_connections`, `quic_streams`, `quic_datagrams_sent`, `quic_oversize_packets_sent`, `quic_datagrams_discarded` and `exit_unavailable_transitions`. Sent datagrams count local submission. Discards count local flow dispatch misses or overflow. Neither measures Internet packet loss. A new route has new counters.

## Configuration for a future approved test

1. Use matching Linux amd64 binaries on the two servers. Keep both prior binaries and private state for a coordinated rollback. Allow inbound **UDP** on the chosen exit port from the primary. A TCP-only rule on that port will fail. No firewall changes are automatic.
2. On the separate exit host use the exit-only installer from a verified package. An older installation can run the new binary's `install-exit` command to replace the manager. This writes the exit program and service unit. It retains the private state in `/var/lib/itom-exit`. Restart an already running exit after replacement. Existing version 2 identities can be reused. A retained pairing file does not make an older wire protocol compatible.
3. In `sudo itom-exit` choose **1** to configure or edit the externally reachable UDP address and local UDP listen address. Example values are `exit.example.org:8443` and `0.0.0.0:8443`. Use **3** to stop and **2** to start after configuration changes. **4** exports a sensitive pairing. Never send the private seed or post the JSON in diagnostics.
4. On the updated primary use **19 → 1** to import the exported JSON privately. The manager verifies the route with an HTTPS HEAD request to `https://example.com/` through the candidate. A failed check keeps the existing route. **19 → 2** displays the configured address and last check. A previous transport's check cannot confirm QUIC. A fresh primary without a required pairing uses direct egress, so complete verification before attaching clients when the exit is mandatory.
5. The exit manager's **5** updates an existing exit from a verified upload. **6** or `sudo itom-exit uninstall` prompts before stopping and disabling only the exit service and removing the installed exit unit and binary. `REMOVE` retains pairing state. `PURGE` additionally deletes the exit identity file and removes the directory only if empty. Any other input cancels. Removing the exit leaves a configured primary blocked until its route is restored. The manager refuses a custom unit or redirected state directory.

## Offline verification

Run the following inside `src/core` on Linux with the pinned Go toolchain and dependencies. These tests use generated pairings, local sockets and private temporary state. No system service needs to be installed.

```sh
export GOWORK=off
go test -mod=readonly -race -count=3 -shuffle=on ./relay
go test -mod=readonly -count=1 ./manager -run Exit
go test -mod=readonly -race -count=2 -shuffle=on ./tunnel -run 'TestNativeVPN(PairedExit|ProcessUsesReplacement)'
```

See [relay tests](../../src/core/relay/quic_test.go) for the blocked-port, unread-window, simultaneous open, packet boundary, cancellation, loss and redial scenarios. The [native fixture](../../src/core/tunnel/field_exit_integration_test.go) uses the real pairing and authenticated application path. Physical firewall behavior, path MTU, server CPU, cellular variability and public destination latency require separate field evidence.
