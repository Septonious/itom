# RC5 field diagnostics

This diagnostic field build uses the existing RC5 aggressive-fill transport. Synthetic
performance is not a release gate for this explicitly requested field experiment.
The production performance goals remain unchanged. Live grant expansion remains
unfinished. Do not mix the compact protocol with RC1–RC4 on the same accounts;
back up config and durable storage, stop old endpoints, use a matched client/server,
provision four-character Base62 user IDs and dedicated test accounts. No destructive
purge is required or recommended.

Enable Diagnostics in Android settings before connecting (new-install default on,
existing settings respected) and server diagnostics on. Capture both exported ZIPs
immediately after testing; include UTC test start/end times, access type, exit mode,
account count, and the speed-test results. Record 60–120 seconds idle, light bursts,
separate sustained download and upload, then mobile/Wi-Fi handover if possible.

`compact_metrics` records in transport-trace.jsonl are emitted separately from the
UI snapshot. Three rolling files retain up to 36 MiB per endpoint. Each metric is
cumulative: take differences across samples in the same session/socket; a borrowed
server reader may include pre-session discovery. Snapshot times and outer capture
times reveal stale samples. The queue-depth gauge measures channel backlog only;
held/retry and in-progress work are not all included. Session snapshots include
application pacing, reassembly, outstanding credit, native TCP and DNS counters.

Each role has command counts, errors, byte/item totals, summed and maximum duration
in microseconds and 12 histogram buckets (inclusive bounds in `hist_upper_us`, final
bucket overflow). Worker updates are atomic; concurrent snapshots are best effort,
not exact ledger snapshots. `append_literal` includes APPEND setup/continuation and
literal submission, not only wire transmission; `append_tag` is subsequent Wait.
FETCH includes literal transfer and decoding, with separate decode timing. NOOP is
actual commands, not provider-side POLL callbacks. `receipt` uses unambiguous
first-copy receipt timing, not application RTT. `publication` bytes are compact
container bytes; mailbox bytes are MIME bytes, received payload bytes are separate.
Probe timings and record events are local-clock evidence, not provider-internal
visibility timestamps. Match client/server by user, session, direction, sampled
record ID (1/128) or pinned probe token, and stage; deduplicate event indices. The
bounded 256-event ring can overwrite records; gaps in indices disclose that loss.
Cross-host one-way timing is only valid with independently established clock offset.
No content, credentials, email addresses, destinations, IPs or encryption keys are
included in the new metrics. Account and user IDs remain pseudonymous identifiers.

Known limitations: no per-command wire trace, no direct provider commit timestamp,
no application scheduler per-record enqueue before compact admission, no exact CPU
or OS socket timing. Fresh endpoint measurements are needed before tuning.
