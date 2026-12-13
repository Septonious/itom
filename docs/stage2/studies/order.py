"""Compare service positions within simultaneous, equal-sized release groups."""
import argparse
import csv
import hashlib
from pathlib import Path
import subprocess
import sys

from attribution import compare, replay
from owner_floor import ROOT, head, key, prior
from demand import manifest, require
from evidence import fields, milliseconds, METRICS

POLICIES = ("fixed", "advance", "defer", "mirror")


def evaluate(reference, log, status):
    lines = log.decode().splitlines()
    missed, base, totals = compare(reference, lines, status)
    series = {(key(r), r["direction"], r["id"]): r for r in base if r["scope"] == "stream"}
    observed = {}
    cases = dict(manifest("owners"))
    case = None
    for line in lines:
        if line.startswith("=== RUN"):
            case = line.split()[-1]
        elif " ORDER " in line:
            config = cases[case]
            v = fields(line)
            policy, direction, i = v["policy"], {"0": "up", "1": "down"}[v["dir"]], int(v["id"])
            label = (key(config), direction, policy, i)
            require(config["aligned"] == "true" and policy in POLICIES
                    and 0 <= i <= 8 and label not in observed, "unexpected tie")
            row = dict(config, direction=direction, order=policy, stream=i, attempts=int(v["Count"]),
                       lost=0, **{k: int(v[k]) for k in ("late", "held", "extra")})
            n = row["attempts"]
            require(n == 60000 // config["period_ms"] * (1 if i else 8) and
                    0 <= row["extra"] <= row["held"] <= n and row["extra"] <= row["late"] <= n,
                    "bad counts")
            times = [milliseconds(v[k]) for k in METRICS]
            require(times == sorted(times) and times[0] > 0, "bad timing")
            for stat, value, rank in zip(METRICS, times, (1, (n+1)//2, (95*n+99)//100, (99*n+99)//100, n)):
                require((rank > n-row["late"]) == (value > 200), "inconsistent late count")
                row["writes_" + stat.lower()] = value
            observed[label] = row
    results = []
    for ref in totals:
        if ref["aligned"] != "true":
            continue
        k, d = key(ref), ref["direction"]
        for policy in POLICIES:
            rows = [observed.pop((k, d, policy, i)) for i in range(9)]
            combined = rows[0]
            for field in ("attempts", "late", "held", "extra"):
                require(combined[field] == sum(r[field] for r in rows[1:]), "bad sum")
            require(combined["late"] == ref["late"] - ref["orderOnly"] + combined["extra"] and
                    combined["writes_max"] == ref["writes_max"] == max(r["writes_max"] for r in rows[1:]) and
                    combined["writes_min"] == min(r["writes_min"] for r in rows[1:]), "extrema or delay mismatch")
            for row in rows:
                if policy == "fixed":
                    original = series[k, d, row["stream"]] if row["stream"] else ref
                    require(all(row[f] == original[f] for f in ("attempts", "lost", "late", "held")) and
                            row["extra"] == original["orderOnly"] and
                            all(row[f] == original[f] for f in row if f.startswith("writes_")), "changed control")
            results.extend(rows)
    require(not observed and len(results) == 288*4*9, "incomplete ordering campaign")
    return missed, results


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--out", type=Path, required=True)
    parser.add_argument("--qualification", type=Path, required=True)
    args = parser.parse_args()
    revision = head()
    ref, reference = prior(args.qualification)
    out = args.out.resolve()
    require(not out.is_relative_to(ROOT), "use a separate evidence directory")
    out.mkdir(parents=True)
    status = replay(out, order=True)
    log = (out / "attribution.log").read_bytes()
    missed, rows = evaluate(reference, log, status)
    require(head() == revision, "source changed")
    with (out / "order.csv").open("x", newline="") as f:
        writer = csv.DictWriter(f, fieldnames=rows[0], lineterminator="\n")
        writer.writeheader()
        writer.writerows(rows)
    print(f"study={revision} qualification={ref} sha256={hashlib.sha256(log).hexdigest()}")
    print(f"all_original_misses={missed} aligned_cases=144 rows={len(rows)}")
    for policy in POLICIES:
        selected = [r for r in rows if r["order"] == policy and r["stream"] == 0]
        print(policy, {k: sum(r[k] for r in selected) for k in ("attempts", "lost", "late", "held", "extra")})
    return int(missed != 0)


if __name__ == "__main__":
    try:
        sys.exit(main())
    except (ValueError, KeyError, IndexError, OSError, subprocess.SubprocessError) as err:
        print(f"invalid study: {err}", file=sys.stderr)
        sys.exit(2)
