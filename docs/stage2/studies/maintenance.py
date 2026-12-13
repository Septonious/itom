"""Compare serialized planned restarts at equal setup cost and unchanged demand."""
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

from owner_floor import HERE, REPLAY, ROOT, head, prior, key
from demand import require
from evidence import milliseconds
from writer_events import read_cases

SUITE = "TestAccountMaintenance"
ARMS = {"steady": (0, "false"), "fixed107": (107, "false"), "oldest107": (107, "true"),
        "fixed500": (500, "false"), "oldest500": (500, "true")}


def schedules():
    for grid, store, period, aligned in product((1000, 250), (40, 45), (19, 20, 21, 27), ("false", "true")):
        for gap in ((12, 18, 20) if period == 20 and store == 40 else (12,)):
            for arm, (setup, oldest) in ARMS.items():
                label = "/".join(map(str, (SUITE, grid, store, period, aligned, gap, setup, oldest)))
                yield label, dict(clock_us=grid, store_ms=store, period_ms=period, aligned=aligned, gap_ms=gap,
                                  unit=65536, first_ms=0, policy="choose0", arm=arm, setup_ms=setup)


def compare(reference, raw, status):
    cases = dict(schedules())
    data, misses = read_cases(raw, status, SUITE, cases.items(), per_writer=True)
    require(len(data) == 400, "missing directions")
    original = {(key(r), r["direction"]): r for r in reference}
    for row in data:
        ref = original[key(row), row["direction"]]
        require(row["attempts"] == ref["attempts"], "unmatched demand")
        if row["arm"] == "steady":
            require(all(row[k] == v for k, v in ref.items()), "changed steady profile")
    counts = {}
    for event in map(json.loads, raw.splitlines()):
        line = event.get("Output", "")
        if " DRAINS " not in line:
            continue
        label = event["Test"]
        require(label in cases and label not in counts, "extra drain report")
        c = cases[label]
        m = re.fullmatch(r"count=(\d+) waits=\[(.*)\]", line.partition(" DRAINS ")[2].strip())
        require(m is not None, "missing drain times")
        waits = [milliseconds(x) for x in m[2].split()]
        require(len(waits) == int(m[1]) == (24 if c["setup_ms"] else 0), "wrong number of drains")
        require(all(0 < v < 1000 - c["setup_ms"] and v * 1000 % c["clock_us"] == 0 for v in waits),
                "invalid drain times")
        counts[label] = waits
    require(counts.keys() == cases.keys(), "missing drain reports")
    intervals = [dict(cases[label], turn=i, drain_ms=v, unavailable_ms=v + cases[label]["setup_ms"])
                 for label, times in counts.items() for i, v in enumerate(times, 1)]
    require(len(intervals) == 3840, "incomplete maintenance")
    return data, intervals, misses


def run(out, suite=SUITE, extra=(), log="maintenance.log"):
    engine = ROOT / "engine"
    files = {}
    for name in [*REPLAY, "maintenance_study_test.go", *extra]:
        dest = engine / "conductor" / name
        require(not dest.exists(), "test file collision")
        files[str(dest)] = str(HERE / name)
    with tempfile.TemporaryDirectory() as tmp:
        overlay = Path(tmp) / "trial.json"
        overlay.write_text(json.dumps({"Replace": files}))
        with (out / log).open("xb") as f:
            return subprocess.run(["go", "test", "-mod=readonly", "-count=1", "-timeout=10m", "-json",
                                   "-overlay=" + str(overlay), "-run=^" + suite + "$", "./conductor"],
                                  cwd=engine, stdout=f).returncode


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--qualification", type=Path, required=True)
    parser.add_argument("--out", type=Path, required=True)
    args = parser.parse_args()
    revision = head()
    ref, reference = prior(args.qualification)
    out = args.out.resolve()
    require(not out.is_relative_to(ROOT), "use an external directory")
    out.mkdir(parents=True)
    status = run(out)
    raw = (out / "maintenance.log").read_bytes()
    rows, drains, misses = compare(reference, raw, status)
    require(head() == revision, "source changed")
    for stem, group in (("delivery", rows), ("drains", drains)):
        with (out / (stem + ".csv")).open("x", newline="") as f:
            writer = csv.DictWriter(f, fieldnames=group[0], lineterminator="\n")
            writer.writeheader()
            writer.writerows(group)
    print(f"study={revision} qualification={ref} sha256={hashlib.sha256(raw).hexdigest()}")
    print(f"directions={len(rows)} interruptions={len(drains)} misses={misses}")
    for name in ARMS:
        group = [r for r in rows if r["arm"] == name]
        n = len({key(r) for r in group if r["miss"]})
        print(name, f"misses={n}/40", *(sum(r[k] for r in group) for k in ("attempts", "lost", "late")),
              f"minimum={min(r['worst10_mbps'] for r in group):.6f}")
    return int(misses != 0)


if __name__ == "__main__":
    try:
        sys.exit(main())
    except (ValueError, KeyError, IndexError, OSError, subprocess.SubprocessError) as err:
        print(f"invalid study: {err}", file=sys.stderr)
        sys.exit(2)
