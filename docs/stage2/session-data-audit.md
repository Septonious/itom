# Stage II local session data audit

Base: 4bc4a8f7a300c2e86a360716db2cb715b4950dfa. Scope: in-process send credit, receive byte reconstruction, resource accounting and terminal state. The estimator is unchanged. No wire, carrier, network routing, authentication, Android, DNS or production runtime changes.

Send status previously advertised application credit beyond the remaining absolute uint64 offset space. Clamp the advertised credit to the representable offset bound; reservation rejection behavior is unchanged. Test consistent frontiers near offset exhaustion, receiver overflow, final offset, EOF and exact budget release.

An independent byte-level oracle exercises random sequences of inserts, reads and final-offset requests with 1–8 segment slots. It validates unique data, conflict atomicity, moving windows, missing-prefix reservation, exact reconstructed bytes, caller input reuse, and per-operation logical budget accounting. 256 seeded traces of up to 512 operations, plus bounded fuzz inputs. Concurrent reset of independent buffers sharing a budget must release reservations and queued bytes exactly once. Existing overlap and lifecycle tests remain intact.

The receive budget accounts for logical payload rather than exact Go heap use; a sliced backing array can retain previously consumed storage. Production memory overhead, authenticated ownership, full process restart and runtime integration remain outside this local reference audit. Verify results at the exact revision.
