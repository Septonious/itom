# Review scope

This file records the scope of the historical source review. The subsequent [architecture outlook](docs/research-1.7.0/transport-outlook/architecture.md) sets the direction for 1.7.

- Treat source identity, build identity, reported transport revision and field capture identity as separate evidence.
- Keep synthetic and field results separate; retain failures, uncertainty, and provider-specific conditions.
- Review the earlier multiplexing, reassembly, account ownership, namespace, scheduling, storage accounting and lifecycle proposals as hypotheses rather than approved specifications.
- Pay particular attention to the difference between successful local qualification and real startup, low-load, sustained-transfer and recovery behavior.
- Do not use old field throughput as a guarantee for future deployments.
- Keep operational credentials, signing keys, private captures and account configuration out of the source review workspace.

See [the project status](README.md) for the current implementation and [the source history](HISTORY.md) for the original tree and archived resources.
