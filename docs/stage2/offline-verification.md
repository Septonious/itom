# Stage II offline verification checkpoint

Base: cellular checkpoint 856719edbe4de08b2a1f7501e477a756fc545905. Scope: deterministic offline qualification manifest CLI and report-output error regressions only. No provider, network, transport runtime, wire, Android or DNS changes. The manifest tool now rejects unexpected positional arguments, handles help and parse errors independently, emits only a validated manifest, and rejects failed or short output writes. Manifest schema and profile builders are unchanged. Existing verifier output-failure behavior is covered by targeted regressions. The isolated CI workflow runs the targeted cases first, then the offline verification packages, short race checks and vet. Results must be read from the exact commit's CI; no field or performance claim. Stage I is frozen; Stage III remains deferred.

## Report output integrity

The earlier CLI tests checked explicit I/O errors, but the JSON encoder could return success for a writer that accepted only part of a report. A shared offline report writer now rejects incomplete writes, preserves underlying I/O errors and preserves the existing JSON schema and exit codes. Targeted tests cover short writes in both audit commands, correct serialization, original error propagation and unsupported values. The previous checkpoint's targeted, broad offline, repeated race and vet steps passed in run 49022465492. New changes require their own exact-revision CI result.

## Completion boundaries

Offline components: deterministic manifests, strict decoding, typed report output, bounded evidence validation, matched cohort inspection and local mailbox audit. These tools inspect supplied observations; they do not prove their origin or collect live evidence. Actual independent endpoint observations, provider and device testing, practical/strict performance verdicts and field acceptance remain open. No runtime or performance policy changes are included here.
