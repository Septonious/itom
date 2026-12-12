# ITOM 2.0 — CP14 preserved baseline

Checkpoint 14 has been restored to this branch at [8733238](https://github.com/Septonious/itom/commit/8733238fd0832e20e5ace8deaf03fb9399268ba6). The complete 66-file engine and pinned 117-file IMAP fork match the recovered archive. This is a source-only checkpoint; the historical full archive logs are not committed.

**For new development start with the [integration branch continuation](https://github.com/Septonious/itom/blob/fca88b5ebd40cbf664a4ccfbe6dd23204a91a3bc/continuation.md).** The `2.0-rework` branch now contains both accepted UI8 and restored CP14, still separate modules. The divergent Codex recheck remains intact. Do not treat either engine history as a production-qualified transport.

- [CP14 cumulative handoff](docs/stage2/cp14-handoff.md)
- [Independent requalification and known failing audit checks](docs/stage2/independent-requalification.md)
- [Historical archive checksum manifest](docs/stage2/cp14-source-SHA256SUMS)
- [Previous continuation record (before recovery)](https://github.com/Septonious/itom/blob/0a5e2806abe10874f65269e88a36f61c2d391a13/continuation.md)

Keep this branch as a recoverable baseline. Stage 1 accepted, Stage 2 in progress, Stage 3 deferred.
