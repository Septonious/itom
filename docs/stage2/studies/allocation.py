"""Independent fixed-eight versus adaptive trials. Every late write remains a miss."""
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
from demand import fields, milliseconds, parse_row, require

TEST = "TestAllocationDemand"


def cases(holdout, validation=False):
    if holdout or validation:
        profiles = [(42, 21, 0, 22), (45, 21, 0, 22), (42, 20, 19, 20),
                    (42, 20, 21, 20), (42, 20, 19, 21), (45, 20, 21, 21)]
        name, setups = "TestAllocationHoldout", (0, 250, 500, 1500)
        if validation:
            name, setups = "TestAllocationValidation", (0, 750, 1000)
            profiles = [(43, 22, 0, 23), (44, 23, 0, 24), (43, 20, 18, 20),
                        (44, 20, 22, 20), (43, 20, 18, 21), (44, 20, 22, 21)]
        for (store, period, first, gap), aligned, setup in product(profiles, ("false", "true"), setups):
            label = f"{name}/store{store}/period{period}/first{first}/gap{gap}/aligned{aligned}/setup{setup}"
            yield label, dict(clock_us=500, store_ms=store, period_ms=period, first_ms=first, aligned=aligned,
                              unit=65536, gap_ms=gap, setup_ms=setup)
        return
    for grid, gap, aligned, setup in product([1000, 250], [12, 19, 20, 21], ("false", "true"), [0, 250, 500, 1500]):
        yield (f"{TEST}/g{grid}/gap{gap}/aligned{aligned}/setup{setup}",
               dict(clock_us=grid, store_ms=40, period_ms=20, first_ms=0, aligned=aligned,
                    unit=65536, gap_ms=gap, setup_ms=setup))


def vector(line, key, length):
    match = re.findall(key + r"=\[([0-9 ]+)\]", line)
    require(len(match) == 1, f"missing {key}")
    result = list(map(int, match[0].split()))
    require(len(result) == length, f"wrong length {key}")
    return result


def collect(lines, status, holdout=False, validation=False):
    expected = dict(cases(holdout, validation))
    test = "TestAllocationValidation" if validation else "TestAllocationHoldout" if holdout else TEST
    name = None
    started, ended, misses = set(), set(), set()
    grants, traffic, rows = {}, {}, {}
    for line in lines:
        if line.startswith("=== RUN"):
            name = line.split()[-1]
            if name == test:
                continue
            require(name in expected and name not in started, f"unexpected case {name}")
            started.add(name)
        elif "GRANTS " in line:
            require(name in started and name not in grants, f"unexpected summary {name}")
            conf = expected[name]
            data = fields(line)
            hist = vector(line, "ticks", 16)
            count = 60000000 // conf["clock_us"]
            peak, opened, joined = (int(data[k]) for k in ("peak", "opened", "joined"))
            grow, first = (milliseconds(data[k]) for k in ("expand", "first_use"))
            require(sum(hist) == count and 8 <= peak <= 15 and peak == max(i for i, n in enumerate(hist) if n),
                    f"incomplete occupancy {name}")
            require(0 <= joined <= opened and opened >= peak and opened-joined <= 15, "socket accounting")
            require(first == 0 or (grow > 0 and first >= grow + conf["setup_ms"]), "early delivery")
            if conf["setup_ms"] == 0:
                require(hist[8] == count and opened == 8 and not (joined or grow or first), "changed control")
            grants[name] = dict(peak=peak, opened=opened, joined=joined, expand_ms=grow, first_use_ms=first,
                                mean_usable=sum(i*n for i, n in enumerate(hist))/count)
        elif "GRANTED " in line:
            key = name, fields(line)["dir"]
            require(name in grants and key not in traffic, "unexpected physical totals")
            traffic[key] = vector(line, "paths", 15)
        elif "writes={" in line:
            key = name, fields(line)["dir"]
            require(key in traffic and key not in rows, f"missing path data or duplicate {key}")
            row = parse_row(line, expected[name])
            require(sum(traffic[key]) == row["attempts"], f"unreconciled grants {key}")
            row.update(grants[name])
            for path, n in enumerate(traffic[key], 1):
                row[f"path_{path}"] = n
            rows[key] = row
        elif line.lstrip().startswith(("--- PASS:", "--- FAIL:")):
            _, verdict, label, *_ = line.split()
            if label == test:
                continue
            require(label in started and label not in ended, f"unexpected test result {label}")
            pairs = [(label, d) for d in ("0", "1")]
            miss = any(rows[k]["miss"] for k in pairs)
            require((verdict == "FAIL:") == miss, f"verdict mismatch {label}")
            require(any(sum(traffic[k][8:]) for k in pairs) == bool(grants[label]["first_use_ms"]),
                    "expansion evidence mismatch")
            if miss:
                misses.add(label)
            ended.add(label)
    require(expected.keys() == started == ended and len(rows) == 2*len(expected)
            and rows.keys() == traffic.keys() and status == int(bool(misses)), "incomplete replay")
    return list(rows.values()), len(misses)


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--out", type=Path, required=True)
    group = parser.add_mutually_exclusive_group()
    group.add_argument("--validation", action="store_true", help="Run reserved validation schedules")
    group.add_argument("--holdout", action="store_true", help="Use additional service and release schedules")
    args = parser.parse_args()
    test = "TestAllocationValidation" if args.validation else "TestAllocationHoldout" if args.holdout else TEST
    dest = args.out.resolve()
    require(not dest.is_relative_to(ROOT), "store results outside the checkout")
    require(not subprocess.check_output(["git", "status", "--porcelain"], cwd=ROOT), "use a clean source")
    head = subprocess.check_output(["git", "rev-parse", "HEAD"], cwd=ROOT, text=True).strip()
    engine = ROOT / "engine"
    mapping = {}
    for name in ("home_writes_test.go", "allocation_test.go"):
        target = engine / "conductor" / name
        require(not target.exists(), f"refusing to shadow {target}")
        mapping[str(target)] = str(HERE / name)
    dest.mkdir(parents=True, exist_ok=False)
    log = dest / "allocation.log"
    with tempfile.TemporaryDirectory() as work, log.open("wb") as stream:
        overlay = Path(work) / "overlay.json"
        overlay.write_text(json.dumps({"Replace": mapping}))
        result = subprocess.run(["go", "test", "-mod=readonly", "-count=1", "-v", f"-overlay={overlay}",
                                 "-run", f"^{test}$", "./conductor"], cwd=engine,
                                stdout=stream, stderr=subprocess.STDOUT)
    require(head == subprocess.check_output(["git", "rev-parse", "HEAD"], cwd=ROOT, text=True).strip()
            and not subprocess.check_output(["git", "status", "--porcelain"], cwd=ROOT),
            "source changed during replay")
    raw = log.read_bytes()
    rows, misses = collect(raw.decode().splitlines(), result.returncode, args.holdout, args.validation)
    with (dest / "allocation.csv").open("w", newline="") as stream:
        writer = csv.DictWriter(stream, fieldnames=rows[0], lineterminator="\n")
        writer.writeheader()
        writer.writerows(rows)
    print(f"source={head} raw_sha256={hashlib.sha256(raw).hexdigest()} misses={misses}/{len(rows)//2}")
    return int(bool(misses))


if __name__ == "__main__":
    try:
        sys.exit(main())
    except (ValueError, KeyError, OSError, subprocess.SubprocessError) as err:
        print(f"invalid study: {err}", file=sys.stderr)
        sys.exit(2)
