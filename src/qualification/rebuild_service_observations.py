"""Reproduce the numeric IMAP fixture from the eight original archives, in any order."""
import argparse
import hashlib
import json
import math
from pathlib import Path
import re
import sys
import zipfile

SOURCE = Path(__file__).with_name("provider") / "service_observations.go"
# Seconds since the first client runtime in the last ready session.
WINDOWS = {
    "rc16-a": (40, 58.4, 58.4, 70.5),
    "rc16-b": (58, 76.4, 76.4, 94.5),
    "rc22-home": (26, 46.6, 46.6, 60.5),
    "rc22-cell": (38, 56.5, 58, 74.5),
}


def records(path):
    with zipfile.ZipFile(path) as archive:
        for name in archive.namelist():
            if "jsonl" in name:
                with archive.open(name) as stream:
                    for line in stream:
                        if line.strip():
                            yield json.loads(line)


def timestamp(row):
    return row.get("SampledAtMS") or row["StartedAtUS"] / 1000


def allocated(row):
    return {line["account"]: line for line in row["Mail"]["lines"] if line["allocated"]}


def values(samples, origin, lo, hi):
    accounts = list(allocated(samples[2]))[:8]
    if len(accounts) != 8:
        raise ValueError("incomplete initial grant")
    phase = [(timestamp(row) - origin, row) for row in samples
             if lo * 1000 <= timestamp(row) - origin <= hi * 1000]
    for i in range(math.ceil((hi - lo) / 2)):
        midpoint = 1000 * (lo + 2 * i + 1)
        _, nearest = min(phase, key=lambda pair: abs(pair[0] - midpoint))
        lines = allocated(nearest)
        ordered = [lines.get(account, {}) for account in accounts]
        fetch = [row.get("imap_latency_ms", 0) if row.get("imap_latency_fresh") else 0
                 for row in ordered]
        append = [round(row.get("interactive_append_last_us", 0) / 1000) for row in ordered]
        yield fetch, append


def vector(numbers):
    if any(type(n) is not int or not 0 <= n <= 65535 for n in numbers):
        raise ValueError("invalid service measurement")
    return "[8]uint16{" + ", ".join(map(str, numbers)) + "}"


def capture(paths, name):
    server = [r for r in records(paths[1]) if r["Event"] in ("session_ready", "runtime")]
    ready = max(timestamp(r) for r in server if r["Event"] == "session_ready")
    server = [r for r in server if r["Event"] == "runtime" and r["Session"] and timestamp(r) >= ready]
    phone = [r for r in records(paths[0]) if r["Event"] == "client_runtime" and timestamp(r) >= ready]
    origin = timestamp(phone[0])
    end = (timestamp(phone[-1]) - origin) / 1000
    a, b, c, d = WINDOWS[name]
    for phase, lo, hi in (("pre", 0, a), ("dl", a, b), ("ul", c, d), ("post", d, end)):
        yield "\t\t{ // " + phase
        for samples in (phone, server):
            yield "\t\t\t{"
            for fetch, append in values(samples, origin, lo, hi):
                yield "\t\t\t\t{" + vector(fetch) + ", " + vector(append) + "},"
            yield "\t\t\t},"
        yield "\t\t},"


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("archives", type=Path, nargs=8)
    parser.add_argument("--emit", action="store_true", help="emit regenerated Go source to stdout")
    args = parser.parse_args()
    original = SOURCE.read_text()
    hashes = re.findall(r'// Phone and server SHA256 ([0-9a-f]{64}) ([0-9a-f]{64})', original)
    files = {hashlib.sha256(path.read_bytes()).hexdigest(): path for path in args.archives}
    if len(files) != 8 or set(files) != {h for pair in hashes for h in pair}:
        parser.error("expected eight distinct archives matching the pinned SHA256 values")
    output = [original.partition("\n\t// Phone and server SHA256")[0]]
    for name, pair in zip(WINDOWS, hashes, strict=True):
        output += ["\t// Phone and server SHA256 " + " ".join(pair), f'\t"{name}": {{']
        output.extend(capture([files[h] for h in pair], name))
        output.append("\t},")
    rebuilt = "\n".join(output + ["}", ""])
    if args.emit:
        sys.stdout.write(rebuilt)
    if rebuilt != original:
        sys.exit("fixture mismatch")
    print("All four paired fixtures reproduced exactly", file=sys.stderr)


if __name__ == "__main__":
    main()
