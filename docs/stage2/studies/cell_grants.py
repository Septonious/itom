"""Replay cellular profile grants against the unchanged fixed-depth baseline."""
import argparse
import csv
import hashlib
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
from evidence import distribution, fields


def samples(row):
    r = distribution(row)
    n, lost = int(row["attempted"]), int(row["lost"])
    require(n == r["replies"] + lost and 0 <= r["late"] <= r["replies"] and lost >= 0, "unbalanced RTT")
    return dict(attempts=n, lost=lost, **r)


def record(table, key, row):
    require(key not in table, f"duplicate {key}")
    table[key] = row


def collect(lines, status, validation):
    test = "TestCellGrantsValidation" if validation else "TestCellGrants"
    commands, setup = ((60, 120), 750) if validation else ((20, 100), 500)
    seeds = range(4001, 4033) if validation else range(1, 17)
    groups = {(cmd, n, floor) for cmd in commands for n, floor in ((4, 0), (8, 0), (8, 1), (8, 2), (8, 4))}
    names = {f"{test}/command{cmd}/start{n}/min{floor}": (cmd, n, floor) for cmd, n, floor in groups}
    started, ended, errors = set(), {}, set()
    refs, cell, owners, sender, pooled = {}, {}, {}, {}, {}
    group = None
    for line in lines:
        if line.startswith("=== RUN") and "/" in line:
            group = names[line.split()[-1]]
            require(group not in started, "duplicate trial")
            started.add(group)
            continue
        end = re.match(r"\s*--- (FAIL|PASS): (\S+/\S+) ", line)
        if end:
            record(ended, names[end[2]], end[1] == "FAIL")
            continue
        kind = re.search(r" (CELL|SENDER|OWN|POOLED|cell grant miss) ", line)
        if not kind:
            continue
        row = fields(line[kind.end():])
        if kind[1] == "POOLED":
            record(pooled, (group, int(row["dir"]), row["series"]), samples(row))
            continue
        seed = int(row["seed"])
        require(seed in seeds, "unrecognized seed")
        if kind[1] == "OWN":
            o = {k: int(v) for k, v in row.items() if k != "seed"}
            require(o["ticks"] == 160 and 0 < o["floor"] <= o["ending"] <= o["peak"] <= 15
                    and o["floor"] >= group[2] and o["opens"] >= o["peak"] and 0 <= o["joins"] < o["opens"]
                    and 4*o["owners"] <= o["socketTicks"] <= 160*o["peakSockets"] <= 160*60, "invalid grant count")
            if group[2] == 0:
                require(o["peakSockets"] == group[1]*4 and o["owners"] == 160*group[1] and o["opens"] == group[1] and o["joins"] == 0
                        and o["socketTicks"] == 640*group[1], "changed control")
            record(owners, (group, seed), o)
            continue
        direction = int(row["dir"])
        key = (group, seed, direction)
        require(direction in (0, 1), "unexpected direction")
        if kind[1] == "cell grant miss":
            require(key not in errors, "duplicate miss")
            errors.add(key)
        elif kind[1] == "SENDER":
            require(row["miss"] in ("true", "false"), "missing gate")
            record(sender, key, dict(**samples(row), miss=row["miss"] == "true"))
        else:
            stats = samples(row)
            numbers = {k: int(row[k]) for k in ("useful", "tail", "submitted", "drain", "missing", "unconfirmed", "expired")}
            require(stats["attempts"] == 160 and numbers["useful"] >= numbers["tail"] > 0
                    and min(numbers.values()) >= 0 and numbers["useful"] + numbers["drain"]
                    + numbers["missing"] == numbers["submitted"], "invalid sink accounting")
            require(row["policy"] == ("fixed" if group is None else "grants"), "unexpected policy")
            record(refs if group is None else cell, (seed, direction) if group is None else key, dict(**stats, **numbers))

    expected = {(g, s, i) for g in groups for s in seeds for i in (0, 1)}
    require(groups == started == ended.keys() and expected == cell.keys() == sender.keys()
            and len(refs) == 2*len(seeds) and len(owners) == len(expected)//2
            and len(pooled) == 4*len(groups), "incomplete study")
    rows, series, failed = [], [], set()
    for group in sorted(groups):
        params = dict(command_ms=group[0], setup_ms=setup, initial=group[1], minimum=group[2])
        for i, direction in enumerate(("up", "down")):
            for name, source in (("observer", cell), ("ready", sender)):
                total = pooled[group, i, name]
                for k in ("attempts", "lost", "late", "replies"):
                    require(total[k] == sum(source[group, s, i][k] for s in seeds), "unbalanced pool")
                series.append(dict(**params, direction=direction, series=name, **total))
            for seed in seeds:
                key = group, seed, i
                v, r, data = cell[key], refs[seed, i], sender[key]
                require(data["attempts"]*16384 == v["submitted"] and data["lost"]*16384 ==
                        v["missing"] + v["unconfirmed"] and v["expired"] >= data["lost"], "sender accounting")
                reasons = dict(service=v["useful"]*10 < r["useful"]*7, recovery=v["tail"]*10 < r["tail"]*7,
                               delay=v["P95"]*2 >= r["P95"], loss_late=(v["lost"] + v["late"])*2 >= r["lost"] + r["late"])
                miss = any(reasons.values())
                require(miss == data["miss"] == (key in errors), "incorrect verdict")
                if miss:
                    failed.add(group)
                row = dict(**params, seed=seed, direction=direction, **v, **owners[group, seed])
                row.update({"ready_"+k: x for k, x in data.items() if k != "miss"})
                row.update({"ref_"+k: r[k] for k in ("useful", "tail", "lost", "late", "P95")})
                rows.append(dict(**row, miss=int(miss), reasons="+".join(k for k, m in reasons.items() if m)))
    require(errors <= expected and failed == {g for g, bad in ended.items() if bad}
            and status == int(bool(failed)), "inconsistent test exit")
    return rows, series


def main():
    p = argparse.ArgumentParser(description=__doc__)
    p.add_argument("--out", type=Path, required=True)
    p.add_argument("--validation", action="store_true")
    args = p.parse_args()
    dest = args.out.resolve()
    require(not dest.is_relative_to(ROOT), "store results outside the checkout")

    def revision():
        require(not subprocess.check_output(["git", "status", "--porcelain"], cwd=ROOT), "use a clean source")
        return subprocess.check_output(["git", "rev-parse", "HEAD"], cwd=ROOT, text=True).strip()

    head = revision()
    mapping = {}
    for file in ("home_writes_test.go", "allocation_test.go", "cell_grants_test.go"):
        target = ROOT / "engine/conductor" / file
        require(not target.exists(), f"refusing to shadow {target}")
        mapping[str(target)] = str(HERE / file)
    dest.mkdir(parents=True, exist_ok=False)
    test = "TestCellGrantsValidation" if args.validation else "TestCellGrants"
    log = dest / "cell.log"
    with tempfile.TemporaryDirectory() as work, log.open("wb") as out:
        overlay = Path(work) / "test.json"
        overlay.write_text(json.dumps({"Replace": mapping}))
        run = subprocess.run(["go", "test", "-mod=readonly", "-count=1", "-v", f"-overlay={overlay}",
                              "-run", f"^{test}$", "./conductor"], cwd=ROOT / "engine", stdout=out, stderr=subprocess.STDOUT)
    require(revision() == head, "source changed")
    raw = log.read_bytes()
    rows, series = collect(raw.decode().splitlines(), run.returncode, args.validation)
    for name, table in (("cell", rows), ("pooled", series)):
        with (dest / (name+".csv")).open("w", newline="") as out:
            writer = csv.DictWriter(out, fieldnames=table[0], lineterminator="\n")
            writer.writeheader()
            writer.writerows(table)
    misses = sum(row["miss"] for row in rows)
    print(f"source={head} raw_sha256={hashlib.sha256(raw).hexdigest()} directional_misses={misses}/{len(rows)}")
    return int(bool(misses))


if __name__ == "__main__":
    try:
        sys.exit(main())
    except (ValueError, KeyError, TypeError, OSError, subprocess.SubprocessError) as err:
        print(f"invalid study: {err}", file=sys.stderr)
        sys.exit(2)
