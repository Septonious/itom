"""Check one complete go test -json startup run and emit timing distributions."""
import argparse
import collections
import csv
import json
import math
import sys

from evidence import fields, milliseconds

TIMES = ("first", "full", "warm", "warmFull")
BASE = "TestProfileStartup"


def manifest(group):
    if group == "equal":
        name = BASE + "EqualBudget"
        return {**{
            f"{name}/login{delay}ms/accounts{n}/roles{4//n}": (n, 4 // n, delay, False)
            for delay in (0, 40) for n in (1, 2, 4)
        }, name + "/stalled": (2, 2, 0, True)}
    return {**{
        f"{BASE}{suffix}/workers{n}": (n, 1, delay, False)
        for delay, suffix in ((0, ""), (40, "Delayed")) for n in (1, 2, 4, 8)
    }, BASE + "/stalled": (2, 1, 0, True)}


def collect(lines, group, repeats):
    expected = manifest(group)
    parents = {name.split("/")[0] for name in expected}
    if group == "equal":
        parents.add(BASE + "Partial")
    runs = collections.Counter()
    active = set()
    cases = collections.defaultdict(list)
    finished = False
    for line in lines:
        row = json.loads(line)
        event, name = row["Action"], row.get("Test", "")
        if (finished or row["Package"] != "itom.local/engine/carrier/imap"
                or event in ("fail", "skip", "build-fail")):
            raise ValueError("incomplete or mixed startup run")
        if event == "run":
            if name in active or name not in parents | expected.keys():
                raise ValueError(f"unexpected test {name}")
            active.add(name)
        if "START workers=" in row.get("Output", ""):
            if name not in active or name not in expected or len(cases[name]) != runs[name]:
                raise ValueError(f"unexpected sample {name}")
            f = fields(row["Output"])
            workers, roles, delay, stall = expected[name]
            if (int(f["workers"]), int(f["roles"]), int(f["login_ms"]), f["stall"]) != (
                    workers, roles, delay, str(stall).lower()):
                raise ValueError(f"wrong settings for {name}")
            times = tuple(milliseconds(f[k]) for k in TIMES)
            first, full, warm, ready = times
            if (not all(0 < v < math.inf for v in times)
                    or first > full or warm > ready or first < delay * 4 / roles
                    or full < delay * 32 / (workers * roles)):
                raise ValueError(f"invalid duration for {name}")
            cases[name].append(times)
        if event == "pass":
            if not name:
                finished = True
                continue
            if name not in active:
                raise ValueError(f"unexpected completion {name}")
            active.remove(name)
            runs[name] += 1
            if name in expected and len(cases[name]) != runs[name]:
                raise ValueError(f"missing sample {name}")
    if (not finished or active or repeats < 1 or
            any(runs[name] != repeats for name in parents | expected.keys())):
        raise ValueError("incomplete startup matrix")
    return cases


def distributions(cases):
    yield ("test", "metric", "attempts", "verified", "lost", "late", "min_ms", "median_ms",
           "p95_ms", "p99_ms", "max_ms")
    for name, values in sorted(cases.items()):
        for metric, samples in zip(TIMES, zip(*values), strict=True):
            ms = sorted(samples)
            limit = 2000 if metric in ("first", "warm") else 5000
            n = len(ms)
            ranks = [0, (n-1)//2, (95*n-1)//100, (99*n-1)//100, n-1]
            yield (name, metric, n, n, 0, sum(v > limit for v in ms),
                   *(f"{ms[i]:.6f}" for i in ranks))


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("group", choices=["equal", "serial"])
    parser.add_argument("repeats", type=int)
    parser.add_argument("log", type=argparse.FileType("r"))
    args = parser.parse_args()
    csv.writer(sys.stdout, lineterminator="\n").writerows(
        distributions(collect(args.log, args.group, args.repeats)))
