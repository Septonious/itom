# ITOM

## ITOM 2.0 development

Continue on `work-2.0-stage2-development`. Stage I closed at UI9 on `work-2.0-ui-final`. Stage II is open and Stage III is deferred.

[Field 1 setup](docs/stage2/field-guide.md) · [IMAP trial boundaries](docs/stage2/field-evidence.md)

[Start here](continuation.md) · [Qualification workflow](docs/stage2/workflow.md) · [Results and regressions](docs/stage2/results/README.md) · [Architecture](docs/ITOM-2.0-PLAN.md) · [Checkpoint archive](docs/stage2/checkpoints.md)

## 1.x history

Development of 1.5.1 is on `main`. The transport checkpoint uses the 1.1.6 RC1 field-tested source as its reference. Test inputs, thresholds and reproduction commands are in the [1.5.1 qualification guide](src/qualification/README.md).

**ITOM 1.1.5 is stable and complete.** All main transport goals have been met and surpassed, with field acceptance confirmed on 8 November 2026.

[Stable release and downloads](https://github.com/Septonious/itom/releases/tag/v1.1.5) · [Release notes](releases/1.1.5/RELEASE_NOTES.md) · [Completion record](releases/1.1.5/RELEASE_STATUS.json) · [Exact released source](https://github.com/Septonious/itom/tree/v1.1.5/archives/1.1.5/source)

The user reports **290/340 Mbps peak download/upload at approximately 200 ms loaded RTT**, with no observed line disconnections and continued usability for Speedtest, Telegram and YouTube over time.

Stable 1.1.5 uses the exact field-tested APK and binaries from 1.1.5 testing. The five qualification jobs passed, including normal/race safety, video recovery under a provider fault, repeated native transfers, and Android build/tests/lint. Mailbox cleanup remains server-only with bounded storage; the qualified controller and four-folder layout are retained.

Users already running those 1.1.5 testing packages have the completed transport. No reinstall is needed for this promotion.

Historical archives and tags remain available, including [1.0.0](https://github.com/Septonious/itom/releases/tag/v1.0.0), [the transport rework plan](docs/1.1.0/TRANSPORT_REWORK_PLAN.md), and [protocol research](docs/1.1.0/RELATED_PROTOCOL_RESEARCH.md).
