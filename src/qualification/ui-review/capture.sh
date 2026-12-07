#!/usr/bin/env bash
set -euo pipefail
apk="$1"; out="$2"; mkdir -p "$out"
adb wait-for-device
for i in $(seq 1 150); do
  [ "$(adb shell getprop sys.boot_completed | tr -d '\r')" = 1 ] && break
  sleep 2
done
[ "$(adb shell getprop sys.boot_completed | tr -d '\r')" = 1 ]
adb shell input keyevent 82
adb shell settings put global window_animation_scale 0
adb shell settings put global transition_animation_scale 0
adb shell settings put global animator_duration_scale 0
adb install -r "$apk"
package=org.itom.client.uireview
capture() {
  local name="$1" screen="$2" expected="$3"
  adb shell am force-stop "$package"
  adb shell am start -W -n "$package/org.itom.client.UiReviewActivity" --es screen "$screen"
  for i in $(seq 1 5); do
    sleep 1
    adb shell uiautomator dump /sdcard/itom-review.xml >/dev/null
    adb pull /sdcard/itom-review.xml "$out/$name.xml" >/dev/null
    if grep -Fq "$expected" "$out/$name.xml"; then break; fi
  done
  grep -Fq "$expected" "$out/$name.xml"
  adb exec-out screencap -p > "$out/$name.png"
  test "$(wc -c < "$out/$name.png")" -gt 10000
}
adb shell wm size 1080x2340
adb shell wm density 440
adb shell settings put system font_scale 1.0
capture home home 'Tap to disconnect'
capture disconnected off 'Tap the circle to connect'
capture connecting connecting 'Cancel connection'
capture error error 'Disconnected due to an error'
capture rules rules 'Russian sites'
capture profiles profiles 'Server profiles'
capture empty-profiles empty-profiles 'No server profiles'
capture settings settings 'VPN networks'
capture networks networks 'Mobile'
capture dns dns 'Primary resolver'
adb shell wm size 720x1280
adb shell wm density 360
adb shell settings put system font_scale 1.0
capture compact-rules rules 'Russian sites'
capture compact-home home 'Tap to disconnect'
adb shell settings put system font_scale 1.3
capture large-text-networks networks 'Mobile'
capture large-text-rules rules 'Russian sites'
adb logcat -d -s AndroidRuntime > "$out/android-runtime.log"
if grep -Fq 'FATAL EXCEPTION' "$out/android-runtime.log"; then exit 1; fi
