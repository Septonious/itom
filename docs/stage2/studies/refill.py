"""Matched supplemental cases for the exclusive writer pacing change."""
import argparse
import csv
import hashlib
from itertools import product
import json
from pathlib import Path
import subprocess
import sys
import tempfile

HERE = Path(__file__).resolve().parent
ROOT = HERE.parents[2]
sys.path.insert(0, str(ROOT / "scripts/stage2"))
from demand import parse_row, fields, require

BASE = "6f23d8097dc3b302b86f8c8ffcee9bacb1977667"
NEW = "489a1e7579d344c9ef9cfa4244e6844739c6e68a"
STUDIES = ("home_writes_test.go", "writer_flight_test.go", "refill_test.go")
SUITE = "TestRefillHoldout"


def git(*args):
    return subprocess.check_output(["git", *args], cwd=ROOT, text=True).strip()


def identity():
    require(not git("status", "--porcelain"), "use a clean tree")
    engine = git("rev-parse", "HEAD:engine")
    require(engine == git("rev-parse", NEW + ":engine"), "candidate engine changed")
    paths = ["src/core/third_party/go-imap", "scripts/stage2",
             *(str((HERE / study).relative_to(ROOT)) for study in STUDIES[:2])]
    for revision in (BASE, NEW):
        require(not git("diff", "--name-only", revision, "HEAD", "--", *paths), "study inputs changed")
    return git("rev-parse", "HEAD")


def schedules():
    for grid, delay, (period, first), aligned, (pause, shared) in product(
            (500, 1000), (41, 44), ((19, 0), (22, 0), (20, 18), (20, 22)),
            ("false", "true"), ((0, "false"), (89, "false"), (42, "true"))):
        label = f"{SUITE}/{grid}/{delay}/{period}/{first}/{aligned}/{pause}/{shared}"
        yield label, dict(clock_us=grid, store_ms=delay, period_ms=period, first_ms=first, aligned=aligned,
                          unit=65536, gap_ms=17, pause_ms=pause, shared=shared)


def read(raw, status):
    expected, passed, started, owners, rows = dict(schedules()), {}, set(), {}, {}
    opened, closed = False, None
    for event in map(json.loads, raw.splitlines()):
        require(event["Package"] == "itom.local/engine/conductor" and closed is None, "unexpected package event")
        action = event["Action"]
        label = event.get("Test")
        if action == "start":
            require(not opened and not label, "duplicate package start")
            opened = True
            continue
        require(opened, "missing package start")
        if not label:
            require(action in ("pass", "fail", "output"), "unexpected package action")
            if action != "output":
                require(SUITE in passed, "missing suite verdict")
                closed = action == "pass"
            continue
        require(label in expected or label == SUITE, "unknown case")
        require(SUITE not in passed and label not in passed, "test already closed")
        if action == "run":
            require(label not in started and (label == SUITE or SUITE in started), "invalid test start")
            started.add(label)
        elif action in ("fail", "pass"):
            require(label in started, "stray verdict")
            passed[label] = action == "pass"
        else:
            require(action == "output" and label in started, "unexpected test action")
        line = event.get("Output", "")
        if "verified units dir=" in line:
            key = label, fields(line)["dir"]
            counts = list(map(int, line.split("[")[-1].split("]")[0].split()))
            require(len(counts) == 8 and min(counts) > 0 and key not in owners, "writer census")
            owners[key] = counts
        elif "writes={" in line:
            key = label, fields(line)["dir"]
            require(key not in rows and key in owners, "duplicate or missing series")
            row = parse_row(line, expected[label])
            require(sum(owners[key]) == row["attempts"], "writer totals")
            rows[key] = row
    keys = set(product(expected, ("0", "1")))
    require(started == passed.keys() == expected.keys() | {SUITE} and rows.keys() == owners.keys() == keys,
            "incomplete supplemental campaign")
    for label in expected:
        missed = any(rows[label, d]["miss"] for d in ("0", "1"))
        require(missed != passed[label], "case verdict mismatch")
    misses = sum(not passed[label] for label in expected)
    require((misses == 0) == passed[SUITE] == closed and status == int(misses != 0), "suite verdict mismatch")
    return [rows[k] for k in sorted(rows)], misses


def run(revision, out):
    engine = ROOT / "engine"
    pkg = engine / "conductor"
    files = {}
    for study in STUDIES:
        require(not (pkg / study).exists(), "study name collision")
        files[str(pkg / study)] = str(HERE / study)
    with tempfile.TemporaryDirectory() as tmp:
        changed = git("diff", "--name-only", BASE, NEW, "--", "engine").splitlines()
        require(changed == ["engine/conductor/" + n for n in ("bulk_refill_test.go", "flight.go", "response.go")],
                "different change set")
        if revision == BASE:
            files[str(pkg / "bulk_refill_test.go")] = ""
            for path in changed[1:]:
                old = Path(tmp) / Path(path).name
                old.write_bytes(subprocess.check_output(["git", "show", BASE + ":" + path], cwd=ROOT))
                files[str(ROOT / path)] = str(old)
        overlay = Path(tmp) / "study.json"
        overlay.write_text(json.dumps({"Replace": files}))
        with out.open("xb") as log:
            status = subprocess.run(["go", "test", "-mod=readonly", "-json", "-count=1", "-overlay=" + str(overlay),
                                     "-run=^" + SUITE + "$", "./conductor"], cwd=engine, stdout=log).returncode
    raw = out.read_bytes()
    values, misses = read(raw, status)
    print(f"source={revision} sha256={hashlib.sha256(raw).hexdigest()} misses={misses}/96", flush=True)
    return misses, values


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--out", type=Path, required=True)
    dest = parser.parse_args().out.resolve()
    require(not dest.is_relative_to(ROOT), "write outside the checkout")
    head = identity()
    dest.mkdir(parents=True)
    failed = False
    for label, revision in (("baseline", BASE), ("candidate", NEW)):
        misses, rows = run(revision, dest / (label + ".log"))
        failed |= misses > 0
        with (dest / (label + ".csv")).open("x", newline="") as f:
            writer = csv.DictWriter(f, fieldnames=rows[0], lineterminator="\n")
            writer.writeheader()
            writer.writerows(rows)
    require(head == identity(), "source changed")
    print(f"study={head}")
    return int(failed)


if __name__ == "__main__":
    try:
        sys.exit(main())
    except (ValueError, KeyError, IndexError, OSError, subprocess.SubprocessError) as err:
        print(f"invalid study: {err}", file=sys.stderr)
        sys.exit(2)
