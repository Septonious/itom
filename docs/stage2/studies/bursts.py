"""Replay fixed application writes with occupied writers and no artificial batching delay."""
import argparse
import csv
import hashlib
from itertools import product
import json
from pathlib import Path
import re
import subprocess
import sys
import tempfile

HERE = Path(__file__).resolve().parent
ROOT = HERE.parents[2]
sys.path.insert(0, str(ROOT / "scripts/stage2"))
from demand import require
from evidence import fields, distribution

COSTS = ("cmd10", "cmd20", "cmd40", "cmd80", "cmd120", "mixed", "spread")
WIDTHS = (1, 8, 16)
OFFERS = ((100000, 1), (500000, 4), (2000000, 8), (5000000, 8)) * 2
NAMES = ("all", "idle", "loaded") + tuple(f"{kind}{n}" for kind in ("account", "stream") for n in range(1, 9))


def check_totals(total, parts):
    for name in ("attempts", "replies", "lost", "late"):
        require(sum(p[name] for p in parts) == total[name], "inconsistent application counts")
    require(min(p["Min"] for p in parts) == total["Min"] and max(p["Max"] for p in parts) == total["Max"],
            "inconsistent application extrema")


def collect(lines):
    names = {f"TestStreamBursts/{cost}/width{width}": (cost, width)
             for cost, width in product(COSTS, WIDTHS)}
    started, passed, phases, series = set(), set(), {}, {}
    trial = None
    for line in lines:
        if line.startswith("=== RUN") and "/" in line:
            trial = names[line.split()[-1]]
            require(trial not in started, "duplicate trial")
            started.add(trial)
        end = re.match(r"\s*--- PASS: (\S+/\S+) ", line)
        if end:
            name = names[end[1]]
            require(name not in passed, "duplicate result")
            passed.add(name)
        event = re.search(r" (BURST|SERIES) ", line)
        if not event:
            continue
        r = fields(line[event.end():])
        d = int(r["dir"])
        require(trial and d in (0, 1), "missing trial or invalid direction")
        cost, width = trial
        n = int(r["attempted"])
        row = dict(occupancy=cost, width=width, direction=("up", "down")[d],
                   attempts=n, lost=int(r["lost"]), **distribution(r))
        require(row["lost"] == 0 and row["replies"] == n and 0 <= row["late"] <= n
                and (row["Max"] > 200) == bool(row["late"]), "invalid timing evidence")
        if event[1] == "SERIES":
            key = trial, d, r["group"]
            require(r["group"] in NAMES and key not in series, "invalid series")
            series[key] = dict(**row, group=r["group"])
            continue
        phase = int(r["phase"])
        key = trial, d, phase
        require(phase in range(1, 17, 2) and key not in phases, "invalid phase")
        bps, streams = OFFERS[phase//2]
        commands, sink = int(r["commands"]), int(r["sink"])
        offered = bps*3//8
        require((int(r["bps"]), int(r["streams"])) == (bps, streams)
                and n == (offered+1023)//1024 and 0 < commands <= n <= commands*width
                and 0 <= sink <= offered, "changed application offer")
        phases[key] = dict(**row, phase=phase, bps=bps, streams=streams, commands=commands, in_window_bytes=sink)
    require(started == passed == set(names.values()), "incomplete trials")
    for trial, d in product(started, range(2)):
        total = series[trial, d, "all"]
        check_totals(total, [phases[trial, d, i] for i in range(1, 17, 2)])
        for kind in ("stream", "account"):
            check_totals(total, [series[trial, d, f"{kind}{i}"] for i in range(1, 9)])
        require(series[trial, d, "idle"]["attempts"] == 116 and series[trial, d, "loaded"]["attempts"] == 96,
                "missing observer samples")
    return list(phases.values()), list(series.values())


def revision():
    require(not subprocess.check_output(["git", "status", "--porcelain"], cwd=ROOT), "use a clean tree")
    return subprocess.check_output(["git", "rev-parse", "HEAD"], cwd=ROOT, text=True).strip()


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--out", type=Path, required=True)
    dest = parser.parse_args().out.resolve()
    require(not dest.is_relative_to(ROOT), "use a directory outside this checkout")
    head = revision()
    target = ROOT / "engine/conductor/bursts_test.go"
    require(not target.exists(), "refusing to shadow an engine test")
    dest.mkdir(parents=True, exist_ok=False)
    log = dest / "bursts.log"
    with tempfile.TemporaryDirectory() as work, log.open("wb") as out:
        overlay = Path(work) / "test.json"
        overlay.write_text(json.dumps({"Replace": {str(target): str(HERE / target.name)}}))
        subprocess.run(["go", "test", "-mod=readonly", "-count=1", "-v", f"-overlay={overlay}",
                        "-run", "^TestStreamBursts$", "./conductor"], cwd=ROOT / "engine",
                       stdout=out, stderr=subprocess.STDOUT, check=True)
    require(head == revision(), "revision changed")
    raw = log.read_bytes()
    phases, series = collect(raw.decode().splitlines())
    for name, rows in (("phases", phases), ("series", series)):
        with (dest / f"{name}.csv").open("w", newline="") as out:
            writer = csv.DictWriter(out, fieldnames=rows[0], lineterminator="\n")
            writer.writeheader()
            writer.writerows(rows)
    misses = sum(r["late"] > 0 for r in phases)
    print(f"source={head} raw_sha256={hashlib.sha256(raw).hexdigest()} missed_phases={misses}/{len(phases)}")
    return int(bool(misses))


if __name__ == "__main__":
    try:
        sys.exit(main())
    except (ValueError, KeyError, TypeError, OSError, subprocess.SubprocessError) as error:
        print(f"invalid study {error}", file=sys.stderr)
        sys.exit(2)
