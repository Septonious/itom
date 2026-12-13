#!/usr/bin/env bash
# Compile the actual mobile bridge in a disposable module. Keep local replaces
# relative to src/ and never change the checkout's manifests or Go module cache.
set -euo pipefail
cd "$(dirname "$0")/../../src/native"
export GOWORK=off
go mod download golang.org/x/sys
test "$(go list -m -f '{{.Version}}' golang.org/x/sys)" = v0.48.0
sys=$(go list -m -f '{{.Dir}}' golang.org/x/sys)
work=$(mktemp -d ../.itom-android.XXXXXXXX)
work=$(realpath "$work")
trap 'chmod -R u+w "$work"; rm -rf "$work"' EXIT
cp -R . "$work/"
cp -R "$sys" "$work/sys"
cpu="$work/sys/cpu/cpu_linux_arm64.go"
echo "1f0f5c5f113cf222529b724855e636312388dc5f2bac1d4b71620422ea9baf4a  $cpu" | sha256sum -c -
chmod u+w "$cpu" "$(dirname "$cpu")"
# Android app sandboxes can deny auxv. Kernel version alone does not mean
# that an Android ARM translator implements ID_AA64ISAR0_EL1. Keep normal
# HWCAP detection, fall back to the mandatory ARMv8 features on read error.
python3 - "$cpu" <<'PY'
from pathlib import Path
import sys
p = Path(sys.argv[1])
s = p.read_text()
a = s.index("if err := readHWCAP(); err != nil {")
b = s.index("// HWCAP feature bits", a)
p.write_text(s[:a] + """if err := readHWCAP(); err != nil {
        setMinimalFeatures()
        return
    }

    """ + s[b:])
PY
gofmt -w "$cpu"
out="$(pwd)/../android/app/libs/itom.aar"
cd "$work"
go mod edit -replace="golang.org/x/sys=$work/sys"
export GOARM64=v8.0
if [[ ${1:-} == --check ]]; then
    GOOS=android GOARCH=arm64 CGO_ENABLED=0 go build -mod=readonly -o cpu.a golang.org/x/sys/cpu
    exit 0
fi
mkdir -p "$(dirname "$out")"
gomobile bind -trimpath -target=android/arm64 -androidapi=29 -javapkg=org.itom.nativecore -o "$out" .
