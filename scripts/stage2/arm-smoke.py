"""Tap the UI9 planet and require the packaged Go revision on a clean emulator."""
import os
import re
import subprocess
import time
from xml.etree import ElementTree


def adb(*args):
    return subprocess.check_output(["adb", *args], timeout=15)


def find(attr, label):
    seen = []
    for _ in range(6):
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
            if node.get("package") != "org.itom.client.field":
                continue
            value = node.get(attr, "")
            if value:
                seen.append(value[:60])
            if label in value.splitlines():
                return node
    # The disposable emulator has no accounts and the test never enters any text.
    print("Visible field labels", seen[:12])
    raise SystemExit("Field smoke failed to find " + label)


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
