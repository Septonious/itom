# ITOM 2.0 Stage 2 — checkpoint 2

**Status: local foundation only; no release or integration authorization.**

Base: `cd7015c7a6d0de13726f09205265b07f6571fed3`. Revised estimator/classifier design: `c9892df1078d6161d7450ffcb0363d14713f85cd`. RC41 reference: `cc871c95b4157c7ad113532da1eb2c8fbb792a04`.

The RC17 archived source contains the exact RC41 go-imap dependency manifest (Git blob `672cf412756feb6b5a592869337f01f8b7c4d0d0`); all 117 listed files were verified by SHA-256. The local Go 1.27.1 checkpoint uses that fork.

Local results: 24 top-level tests passed, 20 repeated full race suites passed, go vet passed. Coverage: mailbox operations 83.7%, qualification metrics 87.7%. Four pinned fork regression tests passed five repeated race runs. Tests cover verified TLS, bounded cancellation, ambiguous APPEND outcomes, missing UID, independent reader ownership, complete scheduled probe evidence and worst sliding-window goodput calculations. All IMAP operations were on isolated loopback fixtures, not third-party mailboxes.

Checkpoint source and raw logs are provided as the chat attachment `itom-stage2-checkpoint-2.zip`, SHA-256 `b55a2d6d46a6fdaaddb3707eba9b142bbee56cabe9d9e0ac4cc0e60c1541a3fd`. This branch contains the handoff report only, not the local code. No historical full-engine throughput/RTT comparison or complete IMAP transport qualification was performed. No app, production server or MultiDNS integration was performed.

The integration gate remains closed: Stage 1 completion, matched synthetic comparisons, and field acceptance where applicable remain mandatory. No merge, pull request or release was made.
