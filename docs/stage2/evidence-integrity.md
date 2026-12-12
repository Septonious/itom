# Stage II evidence-integrity checkpoint

Parent: b8cc316a3c4717dce0818e14e377e86ff7cc03b1 (passing local mailbox fixture checkpoint).

Scope: offline validation only. Unify rejection of all-zero placeholder source and fixture hashes; reject malformed UTF-8, control characters, surrounding whitespace and oversized labels in scenario/probe/run identities; apply the existing scenario duration and grid bounds to standalone evidence inspection. No runtime, application, provider or wire changes. Existing architectural targets are unmodified. Regression tests cover the previously inconsistent lower-level entry points. CI includes full reference suite, vet, repeated local TLS fixture and repeated short race checks of the offline validation packages.

These checks do not establish independently collected home/cellular end-to-end performance. No field or production-readiness claim.
