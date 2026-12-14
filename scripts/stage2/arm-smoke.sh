#!/usr/bin/env bash
# GitHub-hosted disposable x86-64 runner only. No account data or login.
set -euo pipefail
export PATH="$ANDROID_HOME/platform-tools:$ANDROID_HOME/emulator:$ANDROID_HOME/cmdline-tools/latest/bin:$PATH"
(cd pair && sha256sum -c SHA256SUMS && test "$(cat SOURCE.txt)" = "$FIELD_SHA")
if [[ ! -w /dev/kvm ]]; then
    sudo setfacl -m "u:$(id -un):rw" /dev/kvm
fi
image='system-images;android-35;google_apis;x86_64'
sdkmanager --sdk_root="$ANDROID_HOME" 'emulator' 'platform-tools' "$image"
export ANDROID_USER_HOME="$HOME/.android"
export ANDROID_AVD_HOME="$ANDROID_USER_HOME/avd"
mkdir -p "$ANDROID_AVD_HOME"
avdmanager create avd --force --name field --path "$ANDROID_AVD_HOME/field.avd" --package "$image" --device pixel_6 <<< no
test -s "$ANDROID_AVD_HOME/field.avd/config.ini"
if [[ ! -s $ANDROID_AVD_HOME/field.ini ]]; then
    printf 'avd.ini.encoding=UTF-8\npath=%s/field.avd\ntarget=android-35\n' "$ANDROID_AVD_HOME" > "$ANDROID_AVD_HOME/field.ini"
fi
emulator -list-avds | grep -Fx field
adb start-server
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
# sys.boot_completed can precede telephony and Wi-Fi registration.
# Wait for both operations to succeed before installing a test APK.
offline=0
for n in {1..30}; do
    if adb shell svc wifi disable && adb shell svc data disable; then
        offline=1
        break
    fi
    sleep 2
done
if [[ $offline != 1 ]]; then
    echo "Unable to disable emulator connectivity" >&2
    exit 1
fi
adb shell input keyevent KEYCODE_WAKEUP
adb shell wm dismiss-keyguard
adb shell settings put global animator_duration_scale 0
adb shell getprop ro.dalvik.vm.native.bridge
adb shell getprop ro.product.cpu.abilist | grep -F arm64-v8a
if [[ -n ${LAYOUT_APK:-} ]]; then
    adb install "$LAYOUT_APK"
    adb shell am start -W -n org.itom.client.layout/org.itom.client.MainActivity
elif [[ ${FIELD_INTEGRATED:-0} == 1 ]]; then
    adb install pair/itom-2.0-rc16-arm64.apk
    adb shell am start -W -n org.itom.client.rc16/org.itom.client.MainActivity
else
    adb install pair/itom-2.0.0-field1-arm64-v8a.apk
    adb shell am start -W -n org.itom.client.field/org.itom.preview.MainActivity
fi
if ! python3 scripts/stage2/arm-smoke.py; then
    adb logcat -d -s ndk_translation NativeBridge AndroidRuntime GoLog | tail -50
    adb logcat -d -b crash | tail -80
    exit 1
fi
