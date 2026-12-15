"""Tap the UI9 planet and require the packaged Go revision on a clean emulator."""
from pathlib import Path
import os
import re
import subprocess
import time
from xml.etree import ElementTree


integrated = os.getenv("FIELD_INTEGRATED") == "1"
package = "org.itom.client.rc20" if integrated else "org.itom.client.field"


def adb(*args):
    return subprocess.check_output(["adb", *args], timeout=15)


def capture(name):
    # This emulator is offline, newly installed and has no imported profile.
    folder = Path("emulator-ui")
    folder.mkdir(exist_ok=True)
    (folder / (name + ".png")).write_bytes(adb("exec-out", "screencap", "-p"))


def find(attr, label, *, scroll=False):
    seen = []
    for attempt in range(12 if scroll else 6):
        time.sleep(1)
        try:
            output = adb("shell", "uiautomator", "dump", "/data/local/tmp/itom-ui.xml")
            if b"dumped" not in output.lower():
                continue
            root = ElementTree.fromstring(adb("exec-out", "cat", "/data/local/tmp/itom-ui.xml"))
        except (ElementTree.ParseError, subprocess.SubprocessError):
            continue
        seen = []
        for node in root.iter("node"):
            if node.get("package") != package:
                continue
            value = node.get(attr, "")
            if value:
                seen.append(value[:60])
            if label in value.splitlines():
                return node
        if scroll and seen and attempt % 2 == 1:
            adb("shell", "input", "swipe", "540", "1440", "540", "770", "450")
    # The disposable emulator has no accounts and the test never enters any text.
    print("Visible field labels", seen[:12])
    raise SystemExit("Field smoke failed to find " + label)


def tap(label, attr="text"):
    node = find(attr, label)
    left, top, right, bottom = map(int, re.findall(r"\d+", node.get("bounds")))
    adb("shell", "input", "tap", str((left + right) // 2), str((top + bottom) // 2))


if os.getenv("LAYOUT_APK"):
    package = "org.itom.client.layout"
    find("text", "Direct RTT")
    find("text", "399.9")
    capture("populated")
    find("text", "Account a01", scroll=True)
    tap("Account a01")
    find("text", "258", scroll=True)
    capture("expanded")
    find("text", "Account a08", scroll=True)
    capture("last-account")
    print("Synthetic connected diagnostics passed")
    raise SystemExit(0)

if integrated:
    tap("Select a profile", "content-desc")
    find("text", "No server profiles")
    tap("Rules")
    find("text", "Applications", scroll=True)
    tap("Settings")
    find("text", "VPN networks")
    capture("settings")
    tap("DNS")
    find("text", "Direct DNS")
    find("text", "31.131.251.83")
    find("text", "77.88.8.8")
    find("text", "Both resolvers race. Positive answers are cached for 1,000 seconds.")
    capture("dns")
    find("text", "IMAP fallback", scroll=True)
    find("text", "DNS stays outside IMAP and the exit server. If both resolvers fail, the lookup fails.", scroll=True)
    adb("shell", "input", "keyevent", "KEYCODE_BACK")
    tap("VPN networks")
    find("text", "Whitelist detection")
    capture("networks")
    find("text", "Android kill switch", scroll=True)
    adb("shell", "input", "keyevent", "KEYCODE_BACK")
    tap("SOCKS5")
    find("text", "Authentication", scroll=True)
    adb("shell", "input", "keyevent", "KEYCODE_BACK")
    tap("Diagnostics")
    find("text", "Connection")
    find("text", "Select a complete server profile to test its mail provider.", scroll=True)
    find("text", "Test mail provider", scroll=True)
    find("text", "Logs and tracing", scroll=True)
    find("text", "Export diagnostics", scroll=True)
    capture("diagnostics")
    find("text", "Engine itom-2-0-rc20 · ARM64", scroll=True)
    tap("Home")
    find("content-desc", "Select a profile")
    capture("home")
    adb("shell", "settings", "put", "system", "font_scale", "1.3")
    time.sleep(2)
    tap("Settings")
    tap("VPN networks")
    find("text", "Whitelist detection", scroll=True)
    capture("large-type")
    find("text", "Open VPN settings", scroll=True)
    print("Integrated UI9 navigation, direct DNS defaults and native engine passed")
    raise SystemExit(0)


planet = find("content-desc", "IMAP field test")
left, top, right, bottom = map(int, re.findall(r"\d+", planet.get("bounds")))
adb("shell", "input", "tap", str((left + right) // 2), str((top + bottom) // 2))
engine = "Engine " + os.environ["FIELD_SHA"][:12]
find("text", engine)
print("UI9 opened Diagnostics and loaded", engine)
adb("shell", "input", "keyevent", "KEYCODE_BACK")
# Diagnostics is a Settings child, including when launched from the planet.
find("text", "Wi-Fi and mobile")
adb("shell", "input", "keyevent", "KEYCODE_BACK")
find("content-desc", "IMAP field test")
print("Return through Settings to Home passed")
