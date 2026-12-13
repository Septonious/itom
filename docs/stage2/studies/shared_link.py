"""Check two devices competing on a shared pair of lossless home links."""
import argparse
import csv
import hashlib
from itertools import product
import json
from pathlib import Path
import re
import subprocess
import sys
import tempfile

HERE = Path(__file__).resolve().parent
ROOT = HERE.parents[2]
sys.path.insert(0, str(ROOT / "scripts/stage2"))
from demand import require
from evidence import fields, distribution

GROUPS = {
    "": ("screen", (40, 32, 24), (12, 20), (1, 8, 16)),
    "Stress": ("stress", (36, 28, 25, 23), (15, 18, 21), (8, 16)),
    "Validation": ("validation", (29, 26, 22), (14, 19, 22), (8, 16)),
}
ROLES = ("bulk", "500k", "2M")


def manifest():
    for suffix, (name, periods, holds, caps) in GROUPS.items():
        for period, hold, width, reverse, timed in product(periods, holds, caps, range(2), range(2)):
            if timed and width == 1:
                continue
            order, age = str(bool(reverse)).lower(), str(bool(timed)).lower()
            test = f"TestSharedDevices{suffix}/period{period}/hold{hold}/width{width}/reverse{order}/timed{age}"
            yield test, dict(group=name, period_ms=period, hold_ms=hold, width=width,
                             reverse=reverse, policy="age" if timed else "rotate")


def collect(lines):
    trials = dict(manifest())
    started, passed = set(), set()
    test = None
    sinks, writes = {}, {}
    for line in lines:
        if line.startswith("=== RUN") and "/" in line:
            test = line.split()[-1]
            require(test in trials and test not in started, "unexpected or repeated trial")
            started.add(test)
        end = re.match(r"\s*--- PASS: (\S+/\S+) ", line)
        if end:
            name = end[1]
            require(name in started and name not in passed, "unexpected or repeated result")
            passed.add(name)
        event = re.search(r" (SINK|SHARED) ", line)
        if not event:
            continue
        require(test in trials and test not in passed, "result outside trial")
        r = fields(line[event.end():])
        device, d = int(r["device"]), int(r["dir"])
        require(device in (0, 1) and d in (0, 1), "unknown device or direction")
        key = test, device, d
        spec = trials[test]
        base = dict(**spec, device=device, direction=("up", "down")[d])
        period = spec["period_ms"]
        bulk = (120000+period-1)//period
        if event[1] == "SINK":
            n, worst, ns = int(r["bytes"]), int(r["worst"]), int(r["at_ns"])
            require(key not in sinks and n == bulk*65536+937500 and 0 < worst <= n
                    and 5*10**9 <= ns <= 20*10**9, "invalid receiver window")
            sinks[key] = dict(**base, delivered=n, worst_bytes=worst, window_start_ns=ns)
            continue
        role = int(r["role"])
        require(key in sinks and role in range(3) and (key, role) not in writes, "invalid write group")
        count, issued = int(r["attempted"]), int(r["commands"])
        row = dict(**base, role=ROLES[role], attempts=count, lost=int(r["lost"]), **distribution(r),
                   commands=issued, max_wait_ns=int(r["wait_ns"]))
        require(count == (bulk, 184, 733)[role] and row["replies"] == count and row["lost"] == 0
                and 0 < issued <= count <= issued*(spec["width"] if role else 1)
                and 0 <= row["late"] <= count and bool(row["late"]) == (row["Max"] > 200)
                and 0 <= row["max_wait_ns"] < row["Max"]*1e6, "inconsistent writes")
        writes[key, role] = row
    require(started == passed == set(trials) and len(sinks) == 4*len(trials)
            and len(writes) == 3*len(sinks), "incomplete competition")
    return list(sinks.values()), list(writes.values())


def revision():
    require(not subprocess.check_output(["git", "status", "--porcelain"], cwd=ROOT), "use a clean tree")
    return subprocess.check_output(["git", "rev-parse", "HEAD"], cwd=ROOT, text=True).strip()


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--out", type=Path, required=True)
    dest = parser.parse_args().out.resolve()
    require(not dest.is_relative_to(ROOT), "use a directory outside this checkout")
    head = revision()
    target = ROOT / "engine/conductor/shared_link_test.go"
    require(not target.exists(), "refusing to shadow an engine test")
    dest.mkdir(parents=True, exist_ok=False)
    log = dest / "shared.log"
    with tempfile.TemporaryDirectory() as work, log.open("wb") as out:
        overlay = Path(work) / "test.json"
        overlay.write_text(json.dumps({"Replace": {str(target): str(HERE / target.name)}}))
        subprocess.run(["go", "test", "-mod=readonly", "-count=1", "-v", f"-overlay={overlay}",
                        "-run", "^TestSharedDevices", "./conductor"], cwd=ROOT / "engine",
                       stdout=out, stderr=subprocess.STDOUT, check=True)
    require(head == revision(), "revision changed")
    raw = log.read_bytes()
    sinks, writes = collect(raw.decode().splitlines())
    for name, rows in (("sinks", sinks), ("writes", writes)):
        with (dest / f"{name}.csv").open("w", newline="") as out:
            writer = csv.DictWriter(out, fieldnames=rows[0], lineterminator="\n")
            writer.writeheader()
            writer.writerows(rows)
    misses = sum(r["late"] > 0 for r in writes)
    print(f"source={head} raw_sha256={hashlib.sha256(raw).hexdigest()} missed_groups={misses}/{len(writes)}")
    return int(bool(misses))


if __name__ == "__main__":
    try:
        sys.exit(main())
    except (ValueError, KeyError, TypeError, OSError, subprocess.SubprocessError) as error:
        print(f"invalid study {error}", file=sys.stderr)
        sys.exit(2)
