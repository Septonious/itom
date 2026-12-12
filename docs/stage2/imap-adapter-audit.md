# Stage II local IMAP adapter lifecycle audit

Base: a193603c91a8830a41b456e24e5d3e20b57d3927. Scope: ordinary authorized mailbox connection lifecycle and local resource cleanup. Only isolated loopback and in-memory fixtures; no external accounts or provider commands beyond existing ordinary mailbox fixtures, no transport, throughput, routing, classifier, wire or runtime changes.

The configured timeout now bounds admission wait and the admitted operation together. A waiting operation that expires before admission returns its context error and does not close an unrelated owner. Once admitted, the existing conservative connection retirement contract remains. ConnectTLS preserves local cancellation/deadline errors during dial, handshake, greeting and login while keeping server authentication failure text redacted. TLS verification remains mandatory.

Tests exercise a held ownership token, queued callers woken by close, login cancellation/deadline at a local TLS server, pre-canceled connection and error identity. Existing adapter and engine suites are retained. The change to total timeout semantics is deliberate: caller budgets include waiting for serialization. No provider qualification, production runtime or transport performance claim. Verify exact-revision CI.
