"""Check an optimistic bound at every receipt in the exclusive-writer replay."""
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
from demand import fields, manifest, parse, require

REPLAY = ["home_writes_test.go", "writer_flight_test.go"]
BOUNDS = ("ideal_ns", "ideal_late", "clocked_ns", "clocked_late")
KEY = tuple(next(manifest("owners"))[1])


def source(*args):
    return subprocess.check_output(["git", *args], cwd=ROOT, text=True).strip()


def head():
    require(not source("status", "--porcelain"), "use a clean checkout")
    return source("rev-parse", "HEAD")


def prior(root):
    report = json.loads((root / "report.json").read_text())
    entry = report["checks"]["owners"]
    src = report["source"]
    require(not src["dirty"], "dirty reference")
    for path in ["engine", "src/core/third_party/go-imap", "scripts/stage2",
                 *(str((HERE / name).relative_to(ROOT)) for name in REPLAY)]:
        old, new = source("rev-parse", f"{src['commit']}:{path}", "HEAD:" + path).splitlines()
        require(old == new and (path != "engine" or old == src["engine"]), f"changed {path}")
    data = (root / "owners.log").read_bytes()
    require(hashlib.sha256(data).hexdigest() == entry["sha256"], "bad raw digest")
    rows, misses = parse("owners", data.decode().splitlines(), entry["exit"])
    require(entry["missed"] == misses and len(rows) == 576, "incomplete reference")
    return src["commit"], rows


def key(row):
    return tuple(row[k] for k in KEY)


def compare(reference, lines, status):
    rows, missed = parse("owners", lines, status)
    require(rows == reference, "replay changed measured results")
    cases = dict(manifest("owners"))
    bounds = {}
    case = None
    for line in lines:
        if line.startswith("=== RUN"):
            case = line.split()[-1]
        elif " BOUND " in line:
            data = fields(line)
            ident = (key(cases[case]), {"0": "up", "1": "down"}[data["dir"]])
            require(ident not in bounds, "duplicate receipt check")
            bounds[ident] = {k: int(data[k]) for k in ("count", *BOUNDS)}
    output = []
    for row in rows:
        b = bounds.pop((key(row), row["direction"]))
        require(b.pop("count") == row["attempts"] and
                0 < b["ideal_ns"] <= b["clocked_ns"] <= round(row["writes_max"] * 1e6) and
                0 <= b["ideal_late"] <= b["clocked_late"] <= row["late"], "invalid lower bound")
        for mode in ("ideal", "clocked"):
            require((b[mode + "_ns"] > 200_000_000) == bool(b[mode + "_late"]), "threshold mismatch")
        output.append(dict(row, **b))
    require(not bounds, "unused receipt checks")
    return missed, output


def replay(out):
    # Insert a read-only check at the report boundary, after virtual time
    # has stopped. Never change issue, service or observer code.
    root = ROOT / "engine"
    with tempfile.TemporaryDirectory() as tmp:
        files = {}
        for name in [*REPLAY, "writer_floor_test.go"]:
            target = root / "conductor" / name
            require(not target.exists(), f"refusing to shadow {target}")
            src = HERE / name
            if name == REPLAY[0]:
                text = src.read_text()
                marker = "w.report(t, d, b.stats[0][d], b.bySecond, v, b.sinks[d])"
                require(text.count(marker) == 1, "unexpected report site")
                src = Path(tmp) / name
                src.write_text(text.replace(marker, "writers.(*writerReplay).checkOwnerFloor(t, w, c, d, v)\n\t\t" + marker))
            files[str(target)] = str(src)
        overlay = Path(tmp) / "overlay.json"
        overlay.write_text(json.dumps({"Replace": files}))
        test = ["go", "test", "-mod=readonly", "-count=1", "-v", "-overlay=" + str(overlay)]
        with (out / "edges.log").open("xb") as f:
            subprocess.run([*test, "-run=^TestOwnerFloorEdges$", "./conductor"], cwd=root, check=True,
                           stdout=f, stderr=subprocess.STDOUT)
        require("--- PASS: TestOwnerFloorEdges " in (out / "edges.log").read_text(), "missing edges")
        with (out / "receipts.log").open("xb") as f:
            return subprocess.run([*test, "-run=^TestWriterFlightReplay$", "./conductor"], cwd=root,
                                  stdout=f, stderr=subprocess.STDOUT).returncode


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--qualification", type=Path, required=True)
    parser.add_argument("--out", type=Path, required=True)
    args = parser.parse_args()
    revision = head()
    ref, rows = prior(args.qualification)
    dest = args.out.resolve()
    require(not dest.is_relative_to(ROOT), "use an external output folder")
    dest.mkdir(parents=True)
    status = replay(dest)
    log = (dest / "receipts.log").read_bytes()
    missed, output = compare(rows, log.decode().splitlines(), status)
    require(head() == revision, "source changed")
    with (dest / "bounds.csv").open("x", newline="") as f:
        writer = csv.DictWriter(f, fieldnames=output[0], lineterminator="\n")
        writer.writeheader()
        writer.writerows(output)
    print(f"study={revision} qualification={ref} receipts_sha256={hashlib.sha256(log).hexdigest()}")
    print(f"attempts={sum(r['attempts'] for r in output)} missed={missed} cases={len(output)//2}")
    for k in ("ideal_late", "clocked_late", "late"):
        subset = [r for r in output if r[k]]
        print(f"{k}: cases={len({key(r) for r in subset})} late={sum(r[k] for r in subset)}")
    return int(missed != 0)


if __name__ == "__main__":
    try:
        sys.exit(main())
    except (ValueError, KeyError, IndexError, OSError, subprocess.SubprocessError) as err:
        print(f"invalid study: {err}", file=sys.stderr)
        sys.exit(2)
