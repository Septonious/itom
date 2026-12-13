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
    go test -race -count=3 ./field ./internal/fieldhost ./cmd/itom-field
    CGO_CFLAGS="-I$JAVA_HOME/include -I$JAVA_HOME/include/linux" \
        go build -ldflags "$flags" -tags fieldjni -buildmode=c-shared -o "$work/libitomfield.so" ./cmd/fieldjni
    javac -d "$work" ../scripts/stage2/NativeTrial.java
    java -Xcheck:jni -Djava.library.path="$work" -cp "$work" org.itom.preview.NativeTrial "$sha"
    CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -trimpath -ldflags "$flags" -o "$work/itom-field-linux-amd64" ./cmd/itom-field
    [[ $("$work/itom-field-linux-amd64" -version) == "$sha" ]]
    native() {
        local arch=$1 abi=$2 triple=$3
        local dest="$root/app/client/build/field-jni/$abi"
        mkdir -p "$dest"
        GOOS=android GOARCH="$arch" CGO_ENABLED=1 CC="$ndk/${triple}29-clang" \
            go build -trimpath -ldflags "$flags" -buildmode=c-shared -o "$work/$abi.so" ./cmd/fieldjni
        "$ndk/llvm-readelf" --dyn-syms --wide "$work/$abi.so" > "$work/symbols"
        for method in revision begin cancel execute; do
            grep -F "Java_org_itom_preview_NativeTrial_$method" "$work/symbols"
        done
        cp "$work/$abi.so" "$dest/libitomfield.so"
    }
    native arm64 arm64-v8a aarch64-linux-android
    native amd64 x86_64 x86_64-linux-android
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
if grep '^lib/' "$work/files" | grep -Ev '^lib/(arm64-v8a|x86_64)/'; then
    echo "An ABI with no field engine was packaged" >&2
    exit 1
fi
for abi in arm64-v8a x86_64; do
    grep -Fx "lib/$abi/libitomfield.so" "$work/files"
done
test -s app/client/build/outputs/mapping/fieldRelease/mapping.txt
mkdir "$out"
cp "$apk" "$out/itom-2.0.0-field1.apk"
cp "$work"/{itom-field-linux-amd64,signature.txt,permissions.txt,package.txt} "$out/"
echo "$sha" > "$out/SOURCE.txt"
(cd "$out" && sha256sum *.apk itom-field-linux-amd64 SOURCE.txt > SHA256SUMS)
