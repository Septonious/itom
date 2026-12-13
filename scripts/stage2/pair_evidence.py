"""Summarize complete verbose local TLS writer pair logs in milliseconds.

Only plain, unsampled 'go test -count=N -v' logs are supported. The displayed
rates describe the finite localhost fixture, including its initial ramp.
"""
import argparse
import csv
from pathlib import Path
import re
import sys

CASES = {(1, False, False), (4, True, False)} | {
    (8, silent, split) for silent in (False, True) for split in (False, True)
}
TEST = "Test(Independent|Rotating|Timed)WriterPair"
START = re.compile(r"=== RUN\s+" + TEST + r"/accounts(\d+)/silent=(true|false)/split=(true|false)")


def require(condition, detail):
    if not condition:
        raise ValueError(detail)


def parse(lines, repeats, rotating=False, timed=False, *, legacy_tail=False):
    require(not (rotating and timed), "choose one admission policy")
    suite = "Timed" if timed else "Rotating" if rotating else "Independent"
    cases = {c for c in CASES if c[2]} if rotating or timed else CASES
    case, runs = None, 0
    started, passed, parents = set(), set(), set()
    last_complete = 0
    messages, observations, readers = {}, {}, {}
    for line in lines:
        require("FAIL" not in line and "SKIP" not in line, line)
        if line == "PASS":
            last_complete = runs
        if line.startswith(f"--- PASS: Test{suite}WriterPair ("):
            require(1 <= runs <= repeats and runs not in parents, line)
            parents.add(runs)
            case = None
        success = re.match(r"\s*--- PASS: (Test\w+WriterPair/\S+) ", line)
        if success:
            done = START.fullmatch("=== RUN   " + success[1])
            if done and done[1] == suite:
                key = runs, int(done[2]), done[3] == "true", done[4] == "true"
                require(key in started and key not in passed, line)
                passed.add(key)
        if line.startswith("=== RUN   Test") and "/" not in line:
            case = None
        if line.strip() == f"=== RUN   Test{suite}WriterPair":
            runs += 1
            case = None
        match = START.fullmatch(line)
        if match:
            which, a, silent, split = match.groups()
            if which != suite:
                case = None
                continue
            case = (int(a), silent == "true", split == "true")
            require(case in cases and (runs, *case) not in started, line)
            started.add((runs, *case))
        marker = re.search(r": (PAIR|DELIVERY|READER) (.+)$", line)
        if not marker or case is None:
            continue
        require(case and 1 <= runs <= repeats, line)
        typ, fields = marker.groups()
        values = {k: int(v) for k, v in (part.split("=") for part in fields.split())}
        direction = values.pop("d")
        require(direction in (0, 1), line)
        key = (runs, *case, direction)
        if typ == "DELIVERY":
            require(key not in observations, line)
            observations[key] = values
        else:
            obj = messages if typ == "PAIR" else readers
            index = values.pop("index" if typ == "PAIR" else "path")
            bucket = obj.setdefault(key, {})
            require(index not in bucket, line)
            bucket[index] = values

    require(last_complete == runs and len(parents) == repeats and started == passed,
            "missing completion or case pass")
    expected = {(n, *c, d) for n in range(1, repeats + 1) for c in cases for d in (0, 1)}
    require(runs == repeats and expected == messages.keys() == observations.keys() == readers.keys(),
            "missing or extra run, case or direction")
    for key in sorted(expected):
        n, accounts, silent, split, d = key
        msgs, seen, calls = messages[key], observations[key], readers[key]
        require(msgs.keys() == set(range(80)) and calls.keys() == set(range(accounts)), key)
        frontier = {}
        for i in range(80):
            m = msgs[i]
            last = frontier.get(m["bytes"] if split else 0, 0)
            require(m["path"] in calls and m["bytes"] == (65536 if i % 8 else 1024), (key, i))
            require(m["release"] == i // 8 * 10_000_000, (key, i))
            require(m["release"] <= m["grant"] <= m["verified"] <= m["consumed"] and
                    m["tag"] >= m["grant"] and m["consumed"] >= last, (key, i))
            frontier[m["bytes"] if split else 0] = m["consumed"]

        early = sum(m["verified"] < m["tag"] for m in msgs.values())
        total = sum(m["bytes"] for m in msgs.values())
        require(seen == dict(verified=80, early=early, useful=total) and early >= 1, key)
        for p, r in calls.items():
            completed = sum(m["path"] == p for m in msgs.values())
            # Older pairs cancelled leases with their loops. Only those
            # fixtures can have a single interrupted tail check per path.
            require(r.keys() == {"calls", "empty"} and r["empty"] >= 0, (key, p))
            extra = r["calls"] - r["empty"] - completed
            require(extra == 0 or (legacy_tail and extra == 1), (key, p, extra))
        span = max(max(m["consumed"], m["tag"]) for m in msgs.values())
        for size in (1024, 65536):
            items = [m for m in msgs.values() if m["bytes"] == size]
            late = sum(m["consumed"] - m["release"] > 200_000_000 for m in items)
            row = dict(run=n, accounts=accounts, silent_last=silent, split=split,
                       direction=("up", "down")[d], size=size, attempts=len(items),
                       verified=len(items), lost=0, late=late,
                       before_tag=sum(m["verified"] < m["tag"] for m in items),
                       all_sizes_mbps=round(total * 8000 / span, 3),
                       all_sizes_calls=sum(r["calls"] for r in calls.values()),
                       all_sizes_empty=sum(r["empty"] for r in calls.values()))
            for label, start, end in (("ordered", "release", "consumed"),
                                      ("wait", "release", "grant"),
                                      ("receipt", "grant", "verified"),
                                      ("command", "grant", "tag"),
                                      ("ordering", "verified", "consumed")):
                vals = sorted(m[end] - m[start] for m in items)
                for name, pct in (("min", 0), ("median", 50), ("p95", 95), ("p99", 99), ("max", 100)):
                    rank = max(1, (pct * len(vals) + 99) // 100)
                    row[f"{label}_{name}"] = vals[rank-1] / 1e6
            yield row


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("log", type=Path)
    parser.add_argument("--repeats", type=int, required=True)
    parser.add_argument("--legacy-tail", action="store_true",
                        help="Allow one interrupted tail inventory per path in logs through 89584662")
    policy = parser.add_mutually_exclusive_group()
    policy.add_argument("--timed", action="store_true", help="Extract the age-based admission cases")
    policy.add_argument("--rotating", action="store_true", help="Extract the rotating admission cases")
    args = parser.parse_args()
    require(args.repeats > 0, "positive repeat count required")
    rows = list(parse(args.log.read_text().splitlines(), args.repeats, args.rotating, args.timed,
                      legacy_tail=args.legacy_tail))
    writer = csv.DictWriter(sys.stdout, fieldnames=rows[0], lineterminator="\n")
    writer.writeheader()
    writer.writerows(rows)


if __name__ == "__main__":
    main()
