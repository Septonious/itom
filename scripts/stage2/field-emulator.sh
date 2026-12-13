#!/usr/bin/env bash
# GitHub-hosted disposable x86-64 runner only. No account data or login.
set -euo pipefail
export PATH="$ANDROID_HOME/platform-tools:$ANDROID_HOME/emulator:$ANDROID_HOME/cmdline-tools/latest/bin:$PATH"
(cd pair && sha256sum -c SHA256SUMS && test "$(cat SOURCE.txt)" = "$GITHUB_SHA")
if [[ ! -w /dev/kvm ]]; then
    sudo setfacl -m "u:$(id -un):rw" /dev/kvm
fi
image='system-images;android-35;google_apis;x86_64'
sdkmanager --sdk_root="$ANDROID_HOME" 'emulator' 'platform-tools' "$image"
echo no | avdmanager create avd --name field --package "$image" --device pixel_6
emulator -avd field -no-window -no-boot-anim -no-audio -no-snapshot -gpu swiftshader_indirect \
    -memory 3072 > "$RUNNER_TEMP/emulator.log" 2>&1 &
emu=$!
trap 'adb emu kill >/dev/null 2>&1 || true' EXIT
for n in {1..120}; do
    if ! kill -0 "$emu" 2>/dev/null; then tail -40 "$RUNNER_TEMP/emulator.log"; exit 1; fi
    if [[ $(adb shell getprop sys.boot_completed 2>/dev/null | tr -d '\r') == 1 ]]; then break; fi
    sleep 2
done
[[ $(adb shell getprop sys.boot_completed | tr -d '\r') == 1 ]]
adb shell svc wifi disable
adb shell svc data disable
adb shell input keyevent KEYCODE_WAKEUP
adb shell wm dismiss-keyguard
adb shell settings put global animator_duration_scale 0
adb install pair/itom-2.0.0-field1.apk
adb shell am start -W -n org.itom.client.field/org.itom.preview.MainActivity
python3 scripts/stage2/field-emulator.py
