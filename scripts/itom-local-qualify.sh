#!/usr/bin/env bash
# Full release qualification is local-only. Run from a committed candidate
# before pushing the generated receipt. CI checks the receipt's source tree.
set -euo pipefail
root=$(git rev-parse --show-toplevel)
cd "$root"
receipt="$root/.itom/local-qualification.txt"
tree=$(git rev-parse HEAD:src)
modules=(mailstream core native qualification)
if [[ "${1:-}" == "--verify" ]]; then
    test -f "$receipt" || { echo "Missing local qualification receipt" >&2; exit 1; }
    for line in "schema=itom-local-qualification-v1" "source_tree=$tree" "go_version=go1.27.1" "suite=go test -mod=readonly -race -count=1 -timeout 35m ./..." "python=pass" "result=pass"; do
        grep -Fxq -- "$line" "$receipt" || { echo "Missing or stale receipt field: $line" >&2; exit 1; }
    done
    for module in "${modules[@]}"; do
        grep -Fxq "$module=pass" "$receipt" || { echo "$module did not pass locally" >&2; exit 1; }
        grep -Eq "^log_sha256_$module=[0-9a-f]{64}$" "$receipt"
    done
    grep -Eq '^log_sha256_python=[0-9a-f]{64}$' "$receipt"
    echo "Local qualification receipt matches $tree"
    exit 0
fi
if [[ $# -gt 1 ]]; then echo "Usage: $0 [new-log-directory] | --verify" >&2; exit 2; fi
# A failed repeat must not leave a previous pass receipt in the checkout.
rm -f -- "$receipt"
if [[ -n "$(git status --porcelain --untracked-files=all -- src)" ]]; then
    echo "Commit or remove source-tree changes before full qualification." >&2
    exit 1
fi
commit=$(git rev-parse HEAD)
export GOTOOLCHAIN=local CGO_ENABLED=1 GOFLAGS=
export GOMAXPROCS="${ITOM_TEST_PROCS:-2}"
# The race runtime adds memory overhead outside the Go heap. Keep the
# heap bounded on local 4 GiB runners without changing any test or timeout.
export GOMEMLIMIT="${ITOM_TEST_GOMEMLIMIT:-768MiB}" GOGC="${ITOM_TEST_GOGC:-50}"
version=$(go env GOVERSION)
[[ "$version" == go1.27.1 ]] || { echo "Expected go1.27.1; got $version" >&2; exit 1; }
# Retain logs even on failure. Never test mutable checkout files.
logdir="${1:-$(git rev-parse --absolute-git-dir)/itom-local-qualification/$(date -u +%Y%m%dT%H%M%SZ)-${commit:0:12}}"
mkdir -p "$(dirname "$logdir")"
# Refuse to overwrite an earlier run, especially failed evidence.
mkdir -- "$logdir"
logdir=$(cd "$logdir" && pwd)
scratch=$(mktemp -d)
trap 'rm -rf -- "$scratch"' EXIT
git archive "$commit" src | tar -xf - -C "$scratch"
started=$(date -u +%FT%TZ)
printf '%s\n' "source_commit=$commit" "source_tree=$tree" "go_version=$version" "started_utc=$started" "gomaxprocs=$GOMAXPROCS" "gomemlimit=$GOMEMLIMIT" "gogc=$GOGC" > "$logdir/identity.txt"
failed=0
for module in "${modules[@]}"; do
    echo "Full local Go suite: $module"
    if (cd "$scratch/src/$module" && go test -mod=readonly -race -json -count=1 -timeout 35m ./...) 2>&1 | tee "$logdir/$module.jsonl"; then
        printf '%s\n' "$module=pass" >> "$logdir/results.txt"
    else
        printf '%s\n' "$module=fail" >> "$logdir/results.txt"
        failed=1
    fi
done
if (cd "$scratch/src/qualification" && python3 -m unittest discover -v) 2>&1 | tee "$logdir/python.log"; then
    printf '%s\n' 'python=pass' >> "$logdir/results.txt"
else
    printf '%s\n' 'python=fail' >> "$logdir/results.txt"
    failed=1
fi
if [[ "$failed" != 0 ]]; then
    echo "Full local qualification FAILED. Logs: $logdir. Fix and rerun before starting Actions." >&2
    exit 1
fi
if [[ "$(git rev-parse HEAD:src)" != "$tree" || -n "$(git status --porcelain --untracked-files=all -- src)" ]]; then
    echo "Source changed during qualification; do not generate a receipt." >&2
    exit 1
fi
mkdir -p "$(dirname "$receipt")"
{
    echo 'schema=itom-local-qualification-v1'
    cat "$logdir/identity.txt"
    echo 'suite=go test -mod=readonly -race -count=1 -timeout 35m ./...'
    cat "$logdir/results.txt"
    for module in "${modules[@]}"; do
        printf 'log_sha256_%s=%s\n' "$module" "$(sha256sum "$logdir/$module.jsonl" | cut -d' ' -f1)"
    done
    printf 'log_sha256_python=%s\n' "$(sha256sum "$logdir/python.log" | cut -d' ' -f1)"
    echo "completed_utc=$(date -u +%FT%TZ)"
    echo 'result=pass'
} > "$logdir/local-qualification.txt"
cp "$logdir/local-qualification.txt" "$receipt.tmp"
mv -- "$receipt.tmp" "$receipt"
bash "$root/scripts/itom-local-qualify.sh" --verify
echo "Full suites passed. Archive $logdir; commit the receipt and then push the qualified candidate."
