"""Test optional restarts against all 64 uninterrupted reference schedules."""
import argparse
import csv
import hashlib
import json
from pathlib import Path
import re
import subprocess
import sys

from maintenance import run
from owner_floor import HERE, ROOT, head, prior, key
from demand import require, manifest
from evidence import milliseconds
from writer_events import read_cases

SUITE = "TestPassiveHeadroom"
ARMS = ("fixed", "writers", "both")
EARLIER = HERE.parent / "results" / "52017ddf1823-delivery.csv"


def schedules():
    for _, case in manifest("owners"):
        if case["policy"] == "choose0":
            for name in ARMS:
                label = "/".join(map(str, [SUITE, case["clock_us"], case["store_ms"], case["period_ms"],
                                            case["first_ms"], case["gap_ms"], case["aligned"], name]))
                yield label, dict(case, arm=name)


def turns(raw, cases):
    starts, delays = {}, {}
    for event in map(json.loads, raw.splitlines()):
        label, line = event.get("Test"), event.get("Output", "")
        if " DRAINS " in line:
            require(label in cases and label not in delays, "duplicate or extra drain")
            m = re.fullmatch(r"count=(\d+) waits=\[(.*)\]", line.partition(" DRAINS ")[2].strip())
            require(m is not None, "incomplete timing")
            values = [milliseconds(v) for v in m[2].split()]
            require(int(m[1]) == len(values) <= 24, "wrong drain count")
            require(all(0 < w < 500 and w*1000 % cases[label]["clock_us"] == 0 for w in values), "invalid wait")
            delays[label] = values
        if " TURNS " in line:
            require(label in delays and label not in starts, "missing or duplicated requests")
            m = re.fullmatch(r"choices=([YWC]{24}) deferred=(\d+)", line.partition(" TURNS ")[2].strip())
            require(m is not None and int(m[2]) == 24 - m[1].count("Y") == 24 - len(delays[label]),
                    "inconsistent completed and deferred counts")
            arm = cases[label]["arm"]
            require((arm != "fixed" or int(m[2]) == 0) and (arm == "both" or "C" not in m[1]), "wrong policy")
            starts[label] = m[1]
    require(cases.keys() == starts.keys() == delays.keys(), "missing decisions")
    return starts, delays


def compare(reference, raw, status):
    cases = dict(schedules())
    data, misses = read_cases(raw, status, SUITE, cases.items(), per_writer=True)
    require(len(data) == 384, "wrong directions")
    decisions, delays = turns(raw, cases)
    by_case = {(key(c), c["arm"]): label for label, c in cases.items()}
    base = {(key(r), r["direction"]): r for r in reference}
    fixed = {(key(r), r["direction"]): r for r in data if r["arm"] == "fixed"}
    with EARLIER.open() as f:
        earlier = [r for r in csv.DictReader(f) if r["arm"] == "fixed500"]
    require(len(earlier) == len({(key(r), r["direction"]) for r in earlier}) == 80, "missing earlier schedules")
    known = {(tuple(map(str, k)), d): r for (k, d), r in fixed.items()}
    for r in earlier:
        cur = known[key(r), r["direction"]]
        require(all(str(v) == r[k] for k, v in cur.items() if k != "arm"), "changed fixed reference")
    for r in data:
        ident = key(r), r["direction"]
        row = base[ident]
        require(r["attempts"] == row["attempts"], "unmatched source")
        label = by_case[key(r), r["arm"]]
        choices = decisions[label]
        if "Y" not in choices:
            require(all(r[k] == v for k, v in row.items()), "deferral changed steady evidence")
        if choices == "Y"*24:
            fixed_label = by_case[key(r), "fixed"]
            require(delays[label] == delays[fixed_label], "changed fixed drains")
            require(all(r[k] == v for k, v in fixed[ident].items()
                        if k not in ("arm", "choices", "completed", "waits_ms")), "changed fixed result")
        r.update(choices=choices, completed=choices.count("Y"), waits_ms=" ".join(map(str, delays[label])))
    return data, misses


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
    status = run(out, SUITE, ("headroom_test.go",), "headroom.log")
    raw = (out / "headroom.log").read_bytes()
    rows, misses = compare(reference, raw, status)
    require(head() == revision, "source changed")
    with (out / "headroom.csv").open("x", newline="") as f:
        writer = csv.DictWriter(f, fieldnames=rows[0], lineterminator="\n")
        writer.writeheader()
        writer.writerows(rows)
    print(f"study={revision} qualification={ref} sha256={hashlib.sha256(raw).hexdigest()}")
    for name in ARMS:
        group = [r for r in rows if r["arm"] == name]
        n = len({key(r) for r in group if r["miss"]})
        done = sum(r["completed"] for r in group if r["direction"] == "up")
        print(name, f"misses={n}/64 completed={done}/1536",
              *(sum(r[k] for r in group) for k in ("attempts", "lost", "late")),
              f"minimum={min(r['worst10_mbps'] for r in group):.6f}")
    return int(misses != 0)


if __name__ == "__main__":
    try:
        sys.exit(main())
    except (ValueError, KeyError, IndexError, OSError, subprocess.SubprocessError) as err:
        print(f"invalid study: {err}", file=sys.stderr)
        sys.exit(2)
