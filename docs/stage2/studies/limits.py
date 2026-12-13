"""Attribute queued time to overlapping limits on unchanged fixed-offer grids."""
import argparse
import csv
import hashlib
import subprocess
from pathlib import Path
import sys

from attribution import compare, replay
from demand import manifest, require
from owner_floor import head, key, prior, KEY, ROOT

BARRIER = ((1, "credit"), (2, "pacing"), (4, "no-ready"), (8, "occupied"), (16, "slots"), (32, "adaptive"))
COLUMNS = ("front_ns", "all_ns", "late_front_ns", "late_all_ns")


def rounding(row, grid):
    # For these grids group releases and both halves of each alternating
    # second fall on exact grid boundaries. Only within-group offsets round.
    if row["aligned"] == "true":
        return 0
    first = row["first_ms"] or row["period_ms"]
    second = 2 * row["period_ms"] - first
    groups = row["attempts"] // 8
    leading = groups // 50 * 25 + min(groups % 50, 25)
    return sum(n * ((-i * width * 125_000) % grid)
               for n, width in ((leading, first), (groups - leading, second)) for i in range(8))


def numbers(data, names):
    parts = data.split()
    require([p.partition("=")[0] for p in parts] == names.split(), "unexpected wait fields")
    values = [int(p.partition("=")[2]) for p in parts]
    require(min(values) >= 0 and values[0] in (0, 1), "invalid wait value")
    return values


def waits(reference, lines):
    configs = dict(manifest("owners"))
    observed, totals = {}, {}
    config = None
    for line in lines:
        if line.startswith("=== RUN"):
            config = configs.get(line.split()[-1])
        elif " STALL " in line:
            d, mask, front, q, lf, lq = numbers(
                line.split(" STALL ")[1], "dir mask front queue lateFront lateQueue")
            require(config and 0 < mask < 64 and mask & 33 != 33 and (mask & 28) in (0, 4, 8, 16, 24),
                    "contradictory writer states")
            require(not mask & 4 or config["policy"].startswith("commonChoose"), "impossible outage")
            require(front > 0 and lf <= front and lf <= lq and front - lf <= q - lq,
                    "inconsistent queued time")
            k = key(config), ("up", "down")[d]
            group = observed.setdefault(k, {})
            require(k not in totals and mask not in group, "extra stall")
            group[mask] = (front, q, lf, lq)
        elif " WAITS " in line:
            d, *counts = numbers(line.split(" WAITS ")[1],
                                  "dir states late front lateFront waitNS gridNS lateNS lateGridNS")
            require(config is not None, "wait outside trial")
            k = key(config), ("up", "down")[d]
            require(k not in totals, "duplicate total")
            totals[k] = counts
    rows = []
    for ref in reference:
        k = key(ref), ref["direction"]
        group = observed.pop(k, {})
        states, late, front, lf, ns, grid_ns, late_ns, late_grid = totals.pop(k)
        grid = ref["clock_us"] * 1000
        require(states == len(group) and late == ref["late"] and front * grid <= 65_000_000_000,
                "wrong grid or counts")
        require(grid_ns == rounding(ref, grid) and late_grid <= min(grid_ns, late * (grid - 1)),
                "wrong initial rounding")
        require(late_ns <= ns and late_ns <= late * ref["maxWait"] and
                ref["maxWait"] <= ns <= ref["attempts"] * ref["maxWait"], "wait out of bounds")
        expected = (front * grid, ns - grid_ns, lf * grid, late_ns - late_grid)
        actual = tuple(sum(v[i] for v in group.values()) * grid for i in range(4))
        require(expected == actual, "grid accounting mismatch")
        if ref["policy"].startswith("commonChoose"):
            paused = int(ref["policy"].removeprefix("commonChoose")) * 3_000_000
            require(sum(v[0] for m, v in group.items() if m & 4) * grid <= paused, "excessive outage")
        labels = dict(zip(KEY, key(ref)))
        labels.update(direction=ref["direction"])
        for mask, values in sorted(group.items()):
            name = "+".join(label for bit, label in BARRIER if mask & bit)
            rows.append(dict(labels, cause=name, **dict(zip(COLUMNS, (n * grid for n in values)))))
        rows.append(dict(labels, cause="rounding", front_ns=0, all_ns=grid_ns,
                         late_front_ns=0, late_all_ns=late_grid))
    require(not observed and not totals, "unmatched waits")
    return rows


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--qualification", type=Path, required=True)
    parser.add_argument("--out", type=Path, required=True)
    args = parser.parse_args()
    revision = head()
    source, reference = prior(args.qualification)
    out = args.out.resolve()
    require(not out.is_relative_to(ROOT), "use an external directory")
    out.mkdir(parents=True)
    status = replay(out, limits=True)
    raw = (out / "attribution.log").read_bytes()
    lines = raw.decode().splitlines()
    misses, _, summary = compare(reference, lines, status)
    rows = waits(summary, lines)
    require(head() == revision, "source changed")
    with (out / "limits.csv").open("x", newline="") as f:
        writer = csv.DictWriter(f, fieldnames=rows[0], lineterminator="\n")
        writer.writeheader()
        writer.writerows(rows)
    print(f"study={revision} qualification={source} sha256={hashlib.sha256(raw).hexdigest()}")
    print(f"original_misses={misses} directions={len(summary)} rows={len(rows)}")
    for name in sorted({r["cause"] for r in rows}):
        print(name, *(sum(r[k] for r in rows if r["cause"] == name) for k in COLUMNS))
    return int(misses != 0)


if __name__ == "__main__":
    try:
        sys.exit(main())
    except (ValueError, KeyError, IndexError, OSError, subprocess.SubprocessError) as err:
        print(f"invalid study: {err}", file=sys.stderr)
        sys.exit(2)
