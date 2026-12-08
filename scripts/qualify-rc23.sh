#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")/.."
[[ "$(go env GOVERSION)" == go1.27.1 ]]
export GOMAXPROCS="${GOMAXPROCS:-2}"
for mod in mailstream core native multidns qualification; do
  (cd "src/$mod"; go test -mod=readonly -race -p=1 -count=1 -timeout=12m ./...; go vet -mod=readonly ./...)
done
(cd src/mailstream; go test -mod=readonly -race -count=3 -timeout=3m . -run '^(TestAuxBudget|TestDNS|TestHybrid|TestAuthenticatedDNSGrant|TestCompact)')
