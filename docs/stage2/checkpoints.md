# Stage II checkpoint archive

Continue development on `work-2.0-stage2-development`. See the [current workflow](workflow.md).

Each row pins a full commit ID. The archive tags are additional handles. The SHA is authoritative even if a branch moves. The first 17 rows are snapshots of `work-2.0-stage2-<name>` at consolidation. CP14 pins the original restoration. No old branch or report was removed.

| Name | Pinned commit | Archive tag |
|---|---|---|
| admission | [`4b79575c085f7bbe095db8ed4fe4b16608401406`](https://github.com/Septonious/itom/commit/4b79575c085f7bbe095db8ed4fe4b16608401406) | `archive/stage2/admission-4b79575c` |
| baseline | [`17b4f726712ae7776833e6c2f03dcc50ae27e199`](https://github.com/Septonious/itom/commit/17b4f726712ae7776833e6c2f03dcc50ae27e199) | `archive/stage2/baseline-17b4f726` |
| cellular | [`856719edbe4de08b2a1f7501e477a756fc545905`](https://github.com/Septonious/itom/commit/856719edbe4de08b2a1f7501e477a756fc545905) | `archive/stage2/cellular-856719ed` |
| cellular-requalification | [`f18c9d22cdbae9db496a8c2415d1bb3ad87215fd`](https://github.com/Septonious/itom/commit/f18c9d22cdbae9db496a8c2415d1bb3ad87215fd) | `archive/stage2/cellular-requalification-f18c9d22` |
| estimator-audit | [`a8048ab861d654c90d16bc629f819f536274d62f`](https://github.com/Septonious/itom/commit/a8048ab861d654c90d16bc629f819f536274d62f) | `archive/stage2/estimator-audit-a8048ab8` |
| estimator-simulation | [`4bc4a8f7a300c2e86a360716db2cb715b4950dfa`](https://github.com/Septonious/itom/commit/4bc4a8f7a300c2e86a360716db2cb715b4950dfa) | `archive/stage2/estimator-simulation-4bc4a8f7` |
| evidence-integrity | [`82203a272f69199fefff5826d7e0e83dcf999b96`](https://github.com/Septonious/itom/commit/82203a272f69199fefff5826d7e0e83dcf999b96) | `archive/stage2/evidence-integrity-82203a27` |
| imap-adapter-audit | [`bf498c38472defba195409f1e11a8569ba8c2f91`](https://github.com/Septonious/itom/commit/bf498c38472defba195409f1e11a8569ba8c2f91) | `archive/stage2/imap-adapter-audit-bf498c38` |
| imap-qualification | [`0b34833d4799bce38a953d1fcd0aec67d41ac07d`](https://github.com/Septonious/itom/commit/0b34833d4799bce38a953d1fcd0aec67d41ac07d) | `archive/stage2/imap-qualification-0b34833d` |
| loopback-campaign | [`b8cc316a3c4717dce0818e14e377e86ff7cc03b1`](https://github.com/Septonious/itom/commit/b8cc316a3c4717dce0818e14e377e86ff7cc03b1) | `archive/stage2/loopback-campaign-b8cc316a` |
| offline-verification | [`48220c55cb7551050a0c2d7e542fdd14b9533cb5`](https://github.com/Septonious/itom/commit/48220c55cb7551050a0c2d7e542fdd14b9533cb5) | `archive/stage2/offline-verification-48220c55` |
| persistence-integrity | [`e0a5d748adba146206d65e7463190077e914a151`](https://github.com/Septonious/itom/commit/e0a5d748adba146206d65e7463190077e914a151) | `archive/stage2/persistence-integrity-e0a5d748` |
| plan | [`1e565cc4e5c66b1a30dac90df543e8adf40114fa`](https://github.com/Septonious/itom/commit/1e565cc4e5c66b1a30dac90df543e8adf40114fa) | `archive/stage2/plan-1e565cc4` |
| recheck | [`e87a5e7cf980b5db3d932c380eeb246a5fa6fe3d`](https://github.com/Septonious/itom/commit/e87a5e7cf980b5db3d932c380eeb246a5fa6fe3d) | `archive/stage2/recheck-e87a5e7c` |
| retention-audit | [`a193603c91a8830a41b456e24e5d3e20b57d3927`](https://github.com/Septonious/itom/commit/a193603c91a8830a41b456e24e5d3e20b57d3927) | `archive/stage2/retention-audit-a193603c` |
| session-data-audit | [`3a12c98a3530fe357a76c8b7c27ddac831ce9cfa`](https://github.com/Septonious/itom/commit/3a12c98a3530fe357a76c8b7c27ddac831ce9cfa) | `archive/stage2/session-data-audit-3a12c98a` |
| session-lifecycle | [`4c3fdfa4a9185b5d9083fcca38ad137a16c52f10`](https://github.com/Septonious/itom/commit/4c3fdfa4a9185b5d9083fcca38ad137a16c52f10) | `archive/stage2/session-lifecycle-4c3fdfa4` |
| cp14 | [`8733238fd0832e20e5ace8deaf03fb9399268ba6`](https://github.com/Septonious/itom/commit/8733238fd0832e20e5ace8deaf03fb9399268ba6) | `archive/stage2/cp14-8733238f` |

The standalone cellular experiment remains preserved locally at `0c25cf8632843d616f15d4ce5c43e8db6d1688e9` and `f14161f5ce6ab4454fe563430905a3539d43a350`. Its replay on the handoff is available at [d52b945b](https://github.com/Septonious/itom/commit/d52b945bce033c39ee464e62fc9ecc6983e3d8ba) and [fc81c065](https://github.com/Septonious/itom/commit/fc81c065757cfa2b3edb6b1ddad88d4191bb6eed). The [requalification report](cellular-requalification.md) records the comparison.

The [nine prior workflows](https://github.com/Septonious/itom/tree/f18c9d22cdbae9db496a8c2415d1bb3ad87215fd/.github/workflows) and [historical run IDs](codex-handoff.md) remain available for reproducing earlier decisions. The new workflow supersedes them on the development branch only.
