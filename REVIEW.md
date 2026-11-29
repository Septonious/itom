# Review scope

Review the historical code and research evidence before proposing a new transport. No architecture decision is made here.

- Treat source identity, build identity, reported transport revision and field capture identity as separate evidence.
- Keep synthetic and field results separate; retain failures, uncertainty, and provider-specific conditions.
- Review the earlier multiplexing, reassembly, account ownership, namespace, scheduling, storage accounting and lifecycle proposals as hypotheses rather than approved specifications.
- Pay particular attention to the difference between successful local qualification and real startup, low-load, sustained-transfer and recovery behavior.
- Do not use old field throughput as a guarantee for future deployments.
- Keep operational credentials, signing keys, private captures and account configuration out of the source review workspace.

Future transport requirements remain to be reviewed and frozen. This branch contains no new implementation and no release automation. Historical CI may depend on archived resources not present in this checkout; see HISTORY.md for the original tree.
