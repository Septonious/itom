#!/usr/bin/env bash
# Build the matched pair from a clean checkout after installing the pinned SDK.
set -euo pipefail
out=${1:?pass an unused absolute directory outside the checkout}
root=$(git rev-parse --show-toplevel)
cd "$root"
[[ $out == /* && $out != "$root"* && ! -e $out ]]
[[ -z $(git status --porcelain) ]]
sha=$(git rev-parse HEAD)
: "${ANDROID_HOME:?}" "${JAVA_HOME:?}"
ndk="$ANDROID_HOME/ndk/28.2.13676358/toolchains/llvm/prebuilt/linux-x86_64/bin"
tools="$ANDROID_HOME/build-tools/36.0.0"
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
export GOTOOLCHAIN=local GOWORK=off GOPROXY=off
flags="-s -w -X itom.local/engine/field.Revision=$sha"
(
    cd engine
    [[ $(go env GOVERSION) == go1.27.1 ]]
    go mod verify
    go test -race -count=30 -run "TestInventoryCancelBeforeOwnerTeardown|TestWaitNextWakeAndRepair" ./carrier/imap
    go test -race -count=3 ./field ./internal/fieldhost ./cmd/itom-field
    CGO_CFLAGS="-I$JAVA_HOME/include -I$JAVA_HOME/include/linux" \
        go build -ldflags "$flags" -tags fieldjni -buildmode=c-shared -o "$work/libitomfield.so" ./cmd/fieldjni
    javac -d "$work" ../scripts/stage2/NativeTrial.java
    java -Xcheck:jni -Djava.library.path="$work" -cp "$work" org.itom.preview.NativeTrial "$sha"
    CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -trimpath -ldflags "$flags" -o "$work/itom-field-linux-amd64" ./cmd/itom-field
    [[ $("$work/itom-field-linux-amd64" -version) == "$sha" ]]
    dest="$root/app/client/build/field-jni/arm64-v8a"
    mkdir -p "$dest"
    GOOS=android GOARCH=arm64 CGO_ENABLED=1 CC="$ndk/aarch64-linux-android29-clang" \
        go build -trimpath -ldflags "$flags" -buildmode=c-shared -o "$work/libandroid-arm64.so" ./cmd/fieldjni
    cp "$work/libandroid-arm64.so" "$dest/libitomfield.so"
)
(
    cd app
    gradle --no-daemon :client:testCleanDebugUnitTest :client:testSimulationDebugUnitTest \
        :client:testFieldDebugUnitTest :client:lintFieldRelease :client:assembleFieldRelease
)
apk=app/client/build/outputs/apk/field/release/client-field-release.apk
unzip -tq "$apk"
"$tools/apksigner" verify --verbose --print-certs "$apk" > "$work/signature.txt"
"$tools/aapt" dump badging "$apk" > "$work/package.txt"
grep -F "name='org.itom.client.field'" "$work/package.txt" | grep -F "versionName='2.0.0-field1'"
"$tools/aapt" dump permissions "$apk" > "$work/permissions.txt"
grep -F android.permission.INTERNET "$work/permissions.txt"
! grep -E 'BIND_VPN_SERVICE|POST_NOTIFICATIONS|READ_EXTERNAL_STORAGE|QUERY_ALL_PACKAGES' "$work/permissions.txt" || exit 1
unzip -Z1 "$apk" > "$work/files"
if grep '^lib/' "$work/files" | grep -Ev '^lib/arm64-v8a/'; then
    echo "Expected only arm64-v8a libraries" >&2
    exit 1
fi
grep -Fx "lib/arm64-v8a/libitomfield.so" "$work/files"
unzip -p "$apk" lib/arm64-v8a/libitomfield.so > "$work/packaged.so"
"$ndk/llvm-readelf" --file-header "$work/packaged.so" | grep 'Machine:.*AArch64'
"$ndk/llvm-readelf" --dyn-syms --wide "$work/packaged.so" > "$work/symbols"
for method in revision begin cancel execute; do
    grep -E " Java_org_itom_preview_NativeTrial_$method$" "$work/symbols"
done
grep -aFq "$sha" "$work/packaged.so"
readelf -h "$work/itom-field-linux-amd64" | grep 'Machine:.*X86-64'
python3 -B docs/stage2/field-tests/test_verify_pair.py
test -s app/client/build/outputs/mapping/fieldRelease/mapping.txt
mkdir "$out"
cp "$apk" "$out/itom-2.0.0-field1-arm64-v8a.apk"
cp "$work"/{itom-field-linux-amd64,signature.txt,permissions.txt,package.txt} "$out/"
cp docs/stage2/field-guide.md "$out/README.md"
cp docs/stage2/field-tests/verify_pair.py "$out/"
echo "$sha" > "$out/SOURCE.txt"
(cd "$out" && sha256sum *.apk itom-field-linux-amd64 SOURCE.txt README.md verify_pair.py signature.txt permissions.txt package.txt > SHA256SUMS)
