"""Compare all required simulated restarts using fixed, blind-shift and passive timing."""
import argparse
import csv
import hashlib
from itertools import product
import json
from pathlib import Path
import re
import subprocess
import sys

from headroom import EARLIER
from maintenance import run
from owner_floor import ROOT, head, prior
from demand import require
from evidence import milliseconds
from writer_events import read_cases

SUITE = "TestReschedule"
PHASES = ((0, 0), (8, 12), (13, 17), (8, 20), (17, 20))
RULES = ("fixed", "passive", "blind")
KEYS = ("clock_us", "store_ms", "aligned", "start_s", "end_s", "affected", "direction")


def schedules():
    for grid, store, aligned in product((1000, 250), (40, 45), ("false", "true")):
        for a, b in PHASES:
            for affected, rule in product((0, 1, 2) if a else (2,), RULES):
                label = "/".join(map(str, [SUITE, grid, store, aligned, a, b, affected, rule]))
                yield label, dict(clock_us=grid, store_ms=store, aligned=aligned, start_s=a, end_s=b,
                                  affected=("up", "down", "both")[affected], rule=rule,
                                  unit=65536, period_ms=20)


def decisions(choices, rule):
    delay = 0 if rule == "fixed" else 2
    require(re.fullmatch("[YWB-]{30}", choices), "wrong decision count")
    offsets = []
    for i in (0, 10, 20):
        if rule == "blind":
            require(choices[i:i+2] == "WW", "missing time control")
        issued = 0
        for j, action in enumerate(choices[i:i+10]):
            if issued == 8:
                require(action == "-", "extra turn")
                continue
            wait = j-issued
            require(0 <= wait <= delay and action != "-", "invalid deadline")
            if action == "W":
                require(wait < delay, "postponed at deadline")
            else:
                require(action == "Y" or wait == delay, "forced early")
                offsets.append(wait)
                issued += 1
        require(issued == 8, "lost work")
    return offsets


def compare(raw, status):
    cases = dict(schedules())
    rows, missed = read_cases(raw, status, SUITE, cases.items(), per_writer=True)
    require(len(rows) == 624, "incomplete exposure")
    turns, drains = {}, {}
    for event in map(json.loads, raw.splitlines()):
        line, label = event.get("Output", ""), event.get("Test")
        if " DRAINS " in line:
            require(label in cases and label not in drains, "duplicate or foreign drain")
            m = re.fullmatch(r"count=24 waits=\[(.*)\]", line.partition(" DRAINS ")[2].strip())
            require(m is not None, "missing drains")
            values = [milliseconds(v) for v in m[1].split()]
            require(len(values) == 24 and all(0 < v < 500 and v*1000 % cases[label]["clock_us"] == 0
                    for v in values), "invalid drain")
            drains[label] = values
        if " TURNS " in line:
            require(label in drains and label not in turns, "missing or duplicate turn")
            sequence = line.partition(" TURNS choices=")[2].strip()
            offsets = decisions(sequence, cases[label]["rule"])
            turns[label] = dict(choices=sequence, forced=sequence.count("B"),
                                delayed=sum(v > 0 for v in offsets), total_s=sum(offsets),
                                max_s=max(offsets), waits_ms=" ".join(map(str, drains[label])))
    require(cases.keys() == turns.keys() == drains.keys(), "incomplete restarts")
    with EARLIER.open() as f:
        controls = [r for r in csv.DictReader(f) if r["arm"] == "fixed500" and
                    r["gap_ms"] == "12" and r["period_ms"] == "20"]
    require(len(controls) == 16, "missing control")
    labels = {tuple(case.items()): label for label, case in cases.items()}
    grouped = {}
    for row in rows:
        ident = tuple(row[k] for k in KEYS)
        if not row["start_s"] and row["rule"] != "blind":
            old, = [r for r in controls if all(str(row[k]) == r[k] for k in (*KEYS[:3], "direction"))]
            require(all(str(v) == old[k] for k, v in row.items() if k in old), "control mismatch")
        keys = tuple((k, row[k]) for k in next(iter(cases.values())))
        label = labels[keys]
        grouped.setdefault(ident, {})[row["rule"]] = label, dict(row)
        row.update(turns[label])
    require(len(grouped) == 208, "missing pairs")
    for arms in grouped.values():
        b, y = arms["passive"]
        for rule in ("fixed", "blind"):
            a, x = arms[rule]
            if turns[b]["choices"] == turns[a]["choices"]:
                require(drains[a] == drains[b] and all(y[k] == v for k, v in x.items() if k != "rule"),
                        "unchanged timing changed the result")
    return rows, missed


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--qualification", type=Path, required=True)
    parser.add_argument("--out", type=Path, required=True)
    args = parser.parse_args()
    revision = head()
    ref, _ = prior(args.qualification)
    out = args.out.resolve()
    require(not out.is_relative_to(ROOT), "use an external directory")
    out.mkdir(parents=True)
    status = run(out, SUITE, ("headroom_test.go", "reschedule_test.go"), "reschedule.log")
    raw = (out / "reschedule.log").read_bytes()
    rows, missed = compare(raw, status)
    require(head() == revision, "source changed")
    with (out / "reschedule.csv").open("x", newline="") as f:
        writer = csv.DictWriter(f, fieldnames=rows[0], lineterminator="\n")
        writer.writeheader()
        writer.writerows(rows)
    print(f"study={revision} qualification={ref} sha256={hashlib.sha256(raw).hexdigest()}")
    for rule in RULES:
        group = [r for r in rows if r["rule"] == rule]
        n = len({tuple(r[k] for k in KEYS[:-1]) for r in group if r["miss"]})
        delayed = sum(r["delayed"] for r in group if r["direction"] == "up")
        print(f"rule={rule} misses={n}/104 completed=2496 postponed={delayed}",
              *(sum(r[k] for r in group) for k in ("attempts", "lost", "late")),
              f"minimum={min(r['worst10_mbps'] for r in group):.6f}")
    return int(missed != 0)


if __name__ == "__main__":
    try:
        sys.exit(main())
    except (ValueError, KeyError, IndexError, OSError, subprocess.SubprocessError) as err:
        print(f"invalid study: {err}", file=sys.stderr)
        sys.exit(2)
