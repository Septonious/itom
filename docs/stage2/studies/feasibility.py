"""Check credit lower bounds against a clean demand run and two finer clock holdouts."""
import argparse
import csv
import hashlib
import json
from pathlib import Path
import subprocess
import sys
import tempfile

HERE = Path(__file__).resolve().parent
ROOT = HERE.parents[2]
sys.path.insert(0, str(ROOT / "scripts/stage2"))
from demand import fields, parse, parse_row, require

INPUTS = ("clock_us", "store_ms", "period_ms", "first_ms", "aligned", "unit")
BOUNDS = ("continuous_ns", "continuous_late", "clocked_ns", "clocked_late")
OFFERS = [(42, 19, 0), (45, 19, 0), (45, 20, 0), (45, 20, 19), (45, 20, 21)]


def key(row):
    return tuple(row[k] for k in INPUTS)


def prior(folder):
    report = json.loads((folder / "report.json").read_text())
    source = report["source"]
    require(not source["dirty"], "dirty qualification source")
    ref = source["commit"]
    for item in ["engine", "docs/stage2/studies/home_writes_test.go", "scripts/stage2/demand.py",
                 "scripts/stage2/evidence.py"]:
        a, b = subprocess.check_output(["git", "rev-parse", f"{ref}:{item}", f"HEAD:{item}"],
                                       cwd=ROOT, text=True).splitlines()
        require(a == b and (item != "engine" or a == source["engine"]), f"changed {item}")
    rows = []
    for name in ("fixed", "additional", "alternating"):
        entry = report["checks"][name]
        data = (folder / f"{name}.log").read_bytes()
        require(hashlib.sha256(data).hexdigest() == entry["sha256"], f"changed log {name}")
        values, misses = parse(name, data.decode().splitlines(), entry["exit"])
        require(misses == entry["missed"], "changed demand verdict")
        rows.extend(dict(r, study=name) for r in values)
    return rows, ref


def compare(rows, lines, status):
    initial = {key(r) for r in rows}
    extra = {(grid, ms, period, first, aligned, 65536)
             for grid in (100, 50) for ms, period, first in OFFERS for aligned in ("false", "true")}
    require(len(initial) == 132 and not initial & extra, "changed study matrix")
    expected = initial | extra
    bounds, names, finished, holdout = {}, {}, set(), {}
    case = None
    for line in lines:
        if line.startswith("=== RUN"):
            case = line.split()[-1]
        elif "FLOOR " in line:
            raw = fields(line)
            config = {k: raw[k] if k == "aligned" else int(raw[k]) for k in INPUTS}
            ident = key(config)
            require(ident in expected and ident not in bounds and case not in names, "unexpected floor")
            require(case is not None and case.startswith("TestClockHoldout/" if ident in extra else "TestIndependentFloor/"),
                    "wrong study")
            bounds[ident] = {k: int(raw[k]) for k in BOUNDS}
            names[case] = ident
        elif "writes={" in line:
            ident = names[case]
            require(ident in extra, "unexpected replay")
            row = parse_row(line, dict(zip(INPUTS, ident)))
            where = ident, row["direction"]
            require(where not in holdout, "duplicate replay")
            holdout[where] = dict(row, study="holdout")
        elif line.lstrip().startswith(("--- PASS:", "--- FAIL:")):
            _, verdict, name, *_ = line.split()
            if "/" not in name:
                continue
            ident = names[name]
            miss = ident in extra and any(holdout[ident, d]["miss"] for d in ("up", "down"))
            require(ident not in finished and (verdict == "FAIL:") == miss, "invalid subtest verdict")
            finished.add(ident)
    require(finished == expected and set(holdout) == {(i, d) for i in extra for d in ("up", "down")},
            "incomplete floor study")
    require(status == int(any(r["miss"] for r in holdout.values())), "unexpected Go exit")
    output = []
    for row in rows + list(holdout.values()):
        b = bounds[key(row)]
        require(0 < b["continuous_ns"] <= b["clocked_ns"] <= round(row["writes_max"] * 1e6)
                and 0 <= b["continuous_late"] <= b["clocked_late"] <= row["late"],
                f"inconsistent lower bound {key(row)}")
        output.append(dict(row, **b))
    return output


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--qualification", required=True, type=Path)
    parser.add_argument("--out", required=True, type=Path)
    args = parser.parse_args()
    require(not subprocess.check_output(["git", "status", "--porcelain"], cwd=ROOT), "use a clean checkout")
    rows, ref = prior(args.qualification)
    engine = ROOT / "engine"
    mapping = {}
    for name in ("home_writes_test.go", "feasibility_test.go"):
        target = engine / "conductor" / name
        require(not target.exists(), f"refusing to shadow {target}")
        mapping[str(target)] = str(HERE / name)
    dest = args.out.resolve()
    require(not dest.is_relative_to(ROOT), "store raw results outside the checkout")
    dest.mkdir(parents=True, exist_ok=False)
    head = subprocess.check_output(["git", "rev-parse", "HEAD"], cwd=ROOT, text=True).strip()
    print(f"qualification={ref} study={head}", flush=True)
    log = dest / "bounds.log"
    with tempfile.TemporaryDirectory() as work, log.open("wb") as stream:
        overlay = Path(work) / "overlay.json"
        overlay.write_text(json.dumps({"Replace": mapping}))
        result = subprocess.run(["go", "test", "-mod=readonly", "-count=1", "-v", f"-overlay={overlay}",
                                 "-run", "^Test(IndependentFloor|ClockHoldout)$", "./conductor"],
                                stdout=stream, stderr=subprocess.STDOUT, cwd=engine)
    require(head == subprocess.check_output(["git", "rev-parse", "HEAD"], cwd=ROOT, text=True).strip()
            and not subprocess.check_output(["git", "status", "--porcelain"], cwd=ROOT),
            "source changed during study")
    values = compare(rows, log.read_text().splitlines(), result.returncode)
    with (dest / "bounds.csv").open("w", newline="") as stream:
        writer = csv.DictWriter(stream, fieldnames=values[0], lineterminator="\n")
        writer.writeheader()
        writer.writerows(values)
    for name in ("fixed", "additional", "alternating", "holdout"):
        subset = [r for r in values if r["study"] == name]
        stats = [len({key(r) for r in subset if r[k] > limit}) for k, limit in
                 (("miss", 0), ("continuous_ns", 200000000), ("clocked_ns", 200000000))]
        print(f"{name} cases={len(subset)//2} misses={stats[0]} continuous={stats[1]} clocked={stats[2]}")
    return int(any(r["miss"] for r in values))


if __name__ == "__main__":
    try:
        sys.exit(main())
    except (ValueError, KeyError, OSError, subprocess.SubprocessError) as err:
        print(f"invalid study: {err}", file=sys.stderr)
        sys.exit(2)
