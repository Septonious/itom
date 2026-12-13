"""Compare scheduler-only failure recovery with explicit owner reconciliation."""
import argparse
import csv
import hashlib
from itertools import product
import json
from pathlib import Path
import subprocess
import sys
import tempfile

from owner_floor import ROOT, head, source
from demand import require
from evidence import METRICS, fields, milliseconds

OLD = "d936a0b77fb453e1ac4401d2dd8c5f5a88830b3e"
REPAIR = "574aae542d3da401a93110c726827ace6f9e5bb9"
TEST = "TestVacancyStudy"
PARAMS = ("devices", "copies", "failures", "setup", "manual", "reverse", "tail")


def schedules():
    for n, copies, fail, delay, manual, reverse, tail in product(
            (10, 20, 50), (1, 2), (0, 1, 5), (2, 6), (0, 1), (0, 1), (0, 1)):
        if tail and not fail:
            continue
        flags = "".join(f"/{k}{str(bool(v)).lower()}" for k, v in zip(PARAMS[-3:], (manual, reverse, tail)))
        label = f"{TEST}/n{n}/copies{copies}/fail{fail}/setup{delay}" + flags
        yield label, (n, copies, fail, delay, manual, reverse, tail)


def collect(log):
    expected = dict(schedules())
    runs, passed, counts, times = set(), set(), {}, {}
    case = None
    lines = log.decode().splitlines()
    require(lines[-2] == "PASS" and lines[-1].startswith("ok  \titom.local/engine/conductor\t"), "package verdict")
    for line in lines:
        if line.startswith("=== RUN"):
            case = line.split()[-1]
            require(case not in runs and (case == TEST or case in expected), "duplicate or foreign scenario")
            runs.add(case)
        elif line.strip().startswith("--- "):
            _, status, label, _ = line.split()
            require(label in runs and label not in passed and status == "PASS:", "case verdict")
            passed.add(label)
        elif " GRANTS " in line:
            v = fields(line)
            n, copies, fail, delay, *_ = expected[case]
            require(case not in counts and int(v["failures"]) == fail, "grant case")
            row = {k: int(v[k]) for k in ("unresolved", "joined", "started", "covered", "blocked", "first", "all")}
            require(min(row.values()) >= 0 and row["unresolved"] <= fail and row["joined"] >= fail and
                    row["covered"] + row["blocked"] == n*32 and row["covered"] <= min(15*copies, n)*32 and
                    max(row["first"], row["all"]) <= 27 and
                    (not row["all"] or 0 < row["first"] <= row["all"]), "invalid capacity")
            counts[case] = row
        elif " RECEIPTS " in line:
            v = fields(line)
            n, _, fail, *_ = expected[case]
            d = int(v["dir"])
            row = {k: int(v[k]) for k in ("offered", "denied", "uncertain", "late", "affectedOK", "Count")}
            values = [milliseconds(v[k]) for k in METRICS]
            require(d in (0, 1) and (case, d) not in times and min(row.values()) >= 0 and
                    row["offered"] == n*32 == row["denied"] + row["uncertain"] + row["Count"] and
                    row["uncertain"] == (0 if d else fail) and row["late"] == 0 and
                    row["affectedOK"] <= min(fail*27, row["Count"]) and
                    values == sorted(values) and 120 <= values[0] <= values[-1] <= 190, "invalid delivery")
            row.update(zip(METRICS, values))
            times[case, d] = row
    require(runs == passed == expected.keys() | {TEST} and counts.keys() == expected.keys() and
            len(times) == len(expected)*2, "incomplete trial")
    result = {}
    for case, key in expected.items():
        for d in (0, 1):
            v = times[case, d]
            require(counts[case]["blocked"] == v["denied"] and
                    v["affectedOK"] == times[case, 1-d]["affectedOK"] and
                    bool(v["affectedOK"]) == bool(counts[case]["first"]), "different coverage")
            result[key, d] = {**counts[case], **v}
    for (key, d), row in result.items():
        reverse = (*key[:5], 1-key[5], key[6])
        require(row == result[reverse, d], "order-dependent results")
    return result


def execute(out, revision):
    engine = ROOT / "engine"
    name = "vacancies_test.go"
    target = engine / "conductor" / name
    require(not target.exists(), "refusing to shadow a test")
    files = {str(target): str(Path(__file__).resolve().with_name(name))}
    with tempfile.TemporaryDirectory() as tmp:
        for path in source("diff", "--name-only", revision, "HEAD", "--", "engine").splitlines():
            # Pre-maintenance revisions have neither the planned-drain
            # methods nor their tests. Remove both in the temporary overlay.
            if path in {"engine/conductor/maintenance.go", "engine/conductor/maintenance_test.go"}:
                require(not source("ls-tree", revision, "--", path), "recheck maintenance source")
                files[str(ROOT / path)] = ""
                continue
            if path.endswith("_test.go"):
                continue
            require(path in {"engine/conductor/writer.go", "engine/conductor/feedback.go", "engine/conductor/accounts.go",
                             "engine/conductor/queue.go", "engine/conductor/profile.go"}, "recheck production changes")
            old = Path(tmp) / Path(path).name
            old.write_bytes(subprocess.check_output(["git", "show", revision + ":" + path], cwd=ROOT))
            files[str(ROOT / path)] = str(old)
        overlay = Path(tmp) / "replay.json"
        overlay.write_text(json.dumps({"Replace": files}))
        with out.open("xb") as f:
            subprocess.run(["go", "test", "-mod=readonly", "-count=1", "-v", "-overlay=" + str(overlay),
                            "-run=^" + TEST + "$", "./conductor"], cwd=engine,
                           stdout=f, stderr=subprocess.STDOUT, check=True)
    log = out.read_bytes()
    print(f"{out.stem}={revision} sha256={hashlib.sha256(log).hexdigest()}")
    return collect(log)


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--out", type=Path, required=True)
    out = parser.parse_args().out.resolve()
    require(not out.is_relative_to(ROOT), "use an external output directory")
    out.mkdir(parents=True)
    current = head()
    rows = []
    baseline = None
    for name, revision in (("old", OLD), ("repair", REPAIR), ("current", current)):
        data = execute(out / (name + ".log"), revision)
        if name == "old":
            baseline = data
        for (key, d), row in data.items():
            manual = (*key[:4], 1, *key[5:])
            require(row["unresolved"] == (key[2] if name == "old" and not key[4] else 0), "failed grant retained")
            if name == "repair":
                require(row == baseline[manual, d], "different from explicit reconciliation")
            if name == "current":
                require(row == data[manual, d], "implicit and explicit recovery disagree")
            rows.append(dict(source=name, **dict(zip(PARAMS, key)),
                             direction=("up", "down")[d], **row))
    require(head() == current, "source changed")
    with (out / "coverage.csv").open("x", newline="") as f:
        w = csv.DictWriter(f, fieldnames=rows[0], lineterminator="\n")
        w.writeheader()
        w.writerows(rows)
    print(f"directional_rows={len(rows)}")


if __name__ == "__main__":
    try:
        main()
    except (ValueError, KeyError, IndexError, OSError, subprocess.SubprocessError) as err:
        print(f"invalid study: {err}", file=sys.stderr)
        sys.exit(2)
