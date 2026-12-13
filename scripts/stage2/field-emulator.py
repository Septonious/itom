"""Tap the UI9 planet and require the packaged Go revision on a clean emulator."""
import os
import re
import subprocess
import time
from xml.etree import ElementTree


def adb(*args):
    return subprocess.check_output(["adb", *args], timeout=15)


def find(attr, label):
    for _ in range(10):
        time.sleep(1)
        try:
            adb("shell", "uiautomator", "dump", "/data/local/tmp/itom-ui.xml")
            root = ElementTree.fromstring(adb("exec-out", "cat", "/data/local/tmp/itom-ui.xml"))
        except (ElementTree.ParseError, subprocess.SubprocessError):
            continue
        for node in root.iter("node"):
            if node.get("package") == "org.itom.client.field" and node.get(attr) == label:
                return node
    raise SystemExit("Field smoke failed to find " + label)


planet = find("content-desc", "IMAP field test")
left, top, right, bottom = map(int, re.findall(r"\d+", planet.get("bounds")))
adb("shell", "input", "tap", str((left + right) // 2), str((top + bottom) // 2))
engine = "Engine " + os.environ["GITHUB_SHA"][:12]
find("text", engine)
print("UI9 opened Diagnostics and loaded", engine)
adb("shell", "input", "keyevent", "KEYCODE_BACK")
find("content-desc", "IMAP field test")
print("Return to Home passed")
