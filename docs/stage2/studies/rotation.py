"""Equal writer downtime, matched primary and shifted interruption schedules."""
import argparse
import csv
import hashlib
from itertools import product
import json
from pathlib import Path
import subprocess
import sys
import tempfile

from owner_floor import HERE, ROOT, REPLAY, head, prior, key
from demand import manifest, require
from writer_events import read_cases

SUITE = "TestWriterRotation"
PLANS = ("together", "four", "two", "single", "spaced")
SHIFTED = ("together", "single", "spaced", "walking")


def shifted():
    for store, period, aligned, gap, pause in product(
            (41, 44), (19, 20, 22), ("false", "true"), (13, 17, 19), (89, 133)):
        case = dict(clock_us=500, store_ms=store, aligned=aligned, period_ms=period,
                    first_ms=0, unit=65536, gap_ms=gap, policy=f"commonChoose{pause}")
        for plan, width, stride in zip(SHIFTED, (8, 1, 1, 1), (0, pause, 1000, 877), strict=True):
            args = (500, store, aligned, period, 0, gap, pause, width, stride)
            yield SUITE + "Shift/" + "/".join(map(str, args)), dict(
                case, plan=plan, width=width, stride_ms=stride, pause_ms=pause, first_pause_ms=5137)


def schedules():
    for _, case in manifest("owners"):
        if not case["policy"].startswith("commonChoose"):
            continue
        pause = int(case["policy"].removeprefix("commonChoose"))
        for plan, width, stride in zip(PLANS, (8, 4, 2, 1, 1), (0, pause, pause, pause, 1000), strict=True):
            args = (case["clock_us"], case["store_ms"], case["aligned"], case["period_ms"],
                    case["first_ms"], case["gap_ms"], pause, width, stride)
            yield SUITE + "/" + "/".join(map(str, args)), dict(
                case, plan=plan, width=width, stride_ms=stride, pause_ms=pause, first_pause_ms=10000)


def compare_shift(raw, status):
    rows, missed = read_cases(raw, status, SUITE + "Shift", shifted(), per_writer=True)
    require(len(rows) == 2 * 72 * len(SHIFTED), "incomplete shifted set")
    matched = {(key(r), r["direction"]): r["attempts"] for r in rows if r["plan"] == "together"}
    require(len(matched) == 144, "missing shifted controls")
    for plan in SHIFTED:
        series = {(key(r), r["direction"]): r["attempts"] for r in rows if r["plan"] == plan}
        require(series == matched, "changed shifted workload")
    return rows, missed


def compare(raw, status, reference):
    rows, missed = read_cases(raw, status, SUITE, schedules(), per_writer=True)
    original = {(key(r), r["direction"]): r for r in reference if r["policy"].startswith("commonChoose")}
    require(len(original) == 224 and len(rows) == len(PLANS)*len(original), "incomplete shared controls")
    for plan in PLANS:
        matched = set()
        for row in rows:
            if row["plan"] != plan:
                continue
            idx = key(row), row["direction"]
            ref = original[idx]
            require(idx not in matched and ref["attempts"] == row["attempts"], "changed workload")
            matched.add(idx)
            if plan == "together":
                require(all(row[k] == v for k, v in ref.items()), "changed common interruption")
        require(matched == original.keys(), "missing comparison")
    return rows, missed


def run(dest, suite):
    engine = ROOT / "engine"
    pkg = engine / "conductor"
    files = {}
    for name in (*REPLAY, "rotation_test.go"):
        require(not (pkg / name).exists(), "test file collision")
        files[str(pkg / name)] = str(HERE / name)
    with tempfile.TemporaryDirectory() as tmp:
        overlay = Path(tmp) / "overlay.json"
        overlay.write_text(json.dumps({"Replace": files}))
        with (dest / "rotation.log").open("xb") as output:
            return subprocess.run(["go", "test", "-mod=readonly", "-json", "-count=1", "-timeout=15m",
                                   "-overlay=" + str(overlay), "-run=^" + suite + "$", "./conductor"],
                                  cwd=engine, stdout=output).returncode


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--qualification", required=True, type=Path)
    parser.add_argument("--out", required=True, type=Path)
    parser.add_argument("--shift", action="store_true", help="run the shifted validation set")
    args = parser.parse_args()
    revision = head()
    source, reference = prior(args.qualification)
    dest = args.out.resolve()
    require(not dest.is_relative_to(ROOT), "use an external output folder")
    dest.mkdir(parents=True)
    status = run(dest, SUITE + ("Shift" if args.shift else ""))
    raw = (dest / "rotation.log").read_bytes()
    rows, missed = compare_shift(raw, status) if args.shift else compare(raw, status, reference)
    require(head() == revision, "source changed")
    print(f"study={revision} qualification={source} raw_sha256={hashlib.sha256(raw).hexdigest()}")
    for plan in (SHIFTED if args.shift else PLANS):
        selected = [r for r in rows if r["plan"] == plan]
        with (dest / (plan + ".csv")).open("x", newline="") as f:
            writer = csv.DictWriter(f, fieldnames=selected[0], lineterminator="\n")
            writer.writeheader()
            writer.writerows(selected)
        misses = len({key(r) for r in selected if r["miss"]})
        print(plan, f"missed={misses}/{len(selected)//2}", f"attempts={sum(r['attempts'] for r in selected)}",
              f"late={sum(r['late'] for r in selected)}", f"worst10={min(r['worst10_mbps'] for r in selected):.6f}")
    return int(missed != 0)


if __name__ == "__main__":
    try:
        sys.exit(main())
    except (ValueError, KeyError, IndexError, OSError, subprocess.SubprocessError) as err:
        print(f"invalid study: {err}", file=sys.stderr)
        sys.exit(2)
