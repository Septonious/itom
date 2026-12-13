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


EDGES = (10, 12, 13, 20, 21, 28, 29, 38, 39, 50)


def phase_summary(records, group, direction, total):
    rows = []
    for start, stop in zip(EDGES, EDGES[1:]):
        key = (group, direction, start)
        if (key, "EMPTY_BAND") in records:
            row = records[key, "EMPTY_BAND"]
            lost = int(row["lost"])
            require(int(row["until"]) == stop and lost >= 0 and lost == int(row["attempted"]),
                    "invalid empty cohort")
            rows.append(dict(from_s=start, until_s=stop, attempts=lost, replies=0, lost=lost, late=0,
                             service_attempts=lost, service_replies=0, service_lost=lost, service_late=0))
            continue
        row = records[key, "BAND"]
        ready = samples(row)
        service = samples(records[key, "SERVICE"])
        parts = {k: int(row[k]) for k in ("wait_only", "service_only", "both", "combined")}
        wait, elapsed = int(row["max_wait_ns"]), int(row["max_service_ns"])
        require(int(row["until"]) == stop and min(parts.values()) >= 0 and sum(parts.values()) == ready["late"]
                and service["late"] == parts["service_only"] + parts["both"]
                and ready["attempts"] == service["attempts"] and ready["lost"] == service["lost"]
                and wait >= 0 and 0 < elapsed <= round(service["Max"] * 1e6)
                and wait + elapsed == round(ready["Max"] * 1e6), "unbalanced paired delays")
        rows.append(dict(from_s=start, until_s=stop, **ready, **parts, max_wait_ns=wait, max_service_ns=elapsed,
                         **{"service_" + k: v for k, v in service.items()}))
    for field in ("attempts", "lost", "late", "replies"):
        require(sum(r[field] for r in rows) == total[field], "unbalanced cohort totals")
    observed = [r for r in rows if r["replies"]]
    require(max(r["Max"] for r in observed) == total["Max"] and min(r["Min"] for r in observed) == total["Min"],
            "unbalanced cohort extrema")
    return rows


def collect(lines, status, validation):
    test = "TestCellGrantsValidation" if validation else "TestCellGrants"
    commands, setup = ((60, 120), 750) if validation else ((20, 100), 500)
    seeds = range(4001, 4033) if validation else range(1, 17)
    groups = {(cmd, n, floor) for cmd in commands for n, floor in ((4, 0), (8, 0), (8, 1), (8, 2), (8, 4))}
    names = {f"{test}/command{cmd}/start{n}/min{floor}": (cmd, n, floor) for cmd, n, floor in groups}
    started, ended, errors = set(), {}, set()
    refs, cell, owners, sender, pooled = {}, {}, {}, {}, {}
    records = {}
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
        kind = re.search(r" (CELL|SENDER|OWN|POOLED|EMPTY_BAND|BAND|SERVICE|cell grant miss) ", line)
        if not kind:
            continue
        row = fields(line[kind.end():])
        if kind[1] in ("EMPTY_BAND", "BAND", "SERVICE"):
            key = group, int(row["dir"]), int(row["from"])
            record(records, (key, kind[1]), row)
            continue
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
    expected_records = 4 * len(groups) * (len(EDGES) - 1)
    empty = sum(kind == "EMPTY_BAND" for _, kind in records)
    require(groups == started == ended.keys() and expected == cell.keys() == sender.keys()
            and len(refs) == 2*len(seeds) and len(owners) == len(expected)//2
            and len(pooled) == 4*len(groups) and len(records) + empty == expected_records, "incomplete study")
    rows, series, bands, failed = [], [], [], set()
    for group in sorted(groups):
        params = dict(command_ms=group[0], setup_ms=setup, initial=group[1], minimum=group[2])
        for i, direction in enumerate(("up", "down")):
            for name, source in (("observer", cell), ("ready", sender)):
                total = pooled[group, i, name]
                for k in ("attempts", "lost", "late", "replies"):
                    require(total[k] == sum(source[group, s, i][k] for s in seeds), "unbalanced pool")
                series.append(dict(**params, direction=direction, series=name, **total))
            for part in phase_summary(records, group, i, pooled[group, i, "ready"]):
                bands.append(dict(**params, direction=direction, **part))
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
    return rows, series, bands


def streams(lines, status, validation):
    """Check whole original writes separately from physical commands."""
    require(status == 0, "stream study did not complete")
    if validation:
        test = "TestCellStreamValidation"
        rates, commands, widths, seeds = (100000, 330000, 850000), (85, 115, 185), (1, 8), 16
    else:
        test = "TestCellStream"
        rates, commands, widths, seeds = (500000,), (60, 100, 120, 160, 200), (1, 2, 4, 8, 16), 8
    groups = {f"{test}/bps{r}/cmd{c}/start{n}/width{w}": (r, c, n, w)
              for r in rates for c in commands for n in (4, 8) for w in widths}
    started, passed, rows, pending = {}, {}, {}, {}
    group = None
    for line in lines:
        if line.startswith("=== RUN") and "/" in line:
            group = groups[line.split()[-1]]
            record(started, group, True)
        end = re.match(r"\s*--- PASS: (\S+/\S+) ", line)
        if end:
            record(passed, groups[end[1]], True)
        if " PENDING " in line:
            r = fields(line.split(" PENDING ", 1)[1])
            values = {k: int(r[k]) for k in ("span_ms", "over_ms", "longest_ms", "collapse")}
            require(values["span_ms"] == 160000*seeds and 0 <= values["over_ms"] < values["span_ms"]
                    and 0 < values["longest_ms"] <= 40000 and values["collapse"] >= 0,
                    "invalid source coverage")
            record(pending, (group, int(r["dir"])), values)
            continue
        if " STREAM " not in line:
            continue
        r = fields(line.split(" STREAM ", 1)[1])
        rate, command, accounts, width = group
        phase, direction = r["phase"], int(r["dir"])
        require(phase in ("light", "bulk") and direction in (0, 1), "wrong stream or direction")
        v = samples(r)
        n, num, over = v["attempts"], int(r["commands"]), int(r["over200"])
        size, tail = int(r["received"]), int(r["tail"])
        require(v["late"] <= over <= v["replies"] and 0 < num <= n <= num*width, "invalid counts")
        if phase == "light":
            offered = rate*5//8
            require(n == seeds*((offered+1023)//1024) and tail == 0 and 0 <= size <= seeds*offered,
                    "changed application demand")
        else:
            require(0 < tail <= size <= n*16384 and n == num and size % 16384 == tail % 16384 == 0,
                    "invalid bulk counters")
        row = dict(bps=rate, command_ms=command, grants=accounts, width=width, seeds=seeds, phase=phase,
                   direction=("up", "down")[direction], **v, over200=over, commands=num,
                   in_window_bytes=size, final_5s_bytes=tail)
        record(rows, (group, direction, phase), row)
    require(started.keys() == passed.keys() == set(groups.values()) and len(rows) == 4*len(groups),
            "incomplete stream matrix")
    require(len(pending) == 2*len(groups), "missing source times")
    for (group, direction, phase), row in rows.items():
        if phase == "bulk":
            values = pending[group, direction]
            require(values["collapse"] <= row["commands"], "impossible admissions")
            row.update(values)
    return list(rows.values())



def main():
    p = argparse.ArgumentParser(description=__doc__)
    p.add_argument("--out", type=Path, required=True)
    p.add_argument("--validation", action="store_true")
    p.add_argument("--streams", action="store_true", help="compare consecutive ready writes on one stream")
    args = p.parse_args()
    dest = args.out.resolve()
    require(not dest.is_relative_to(ROOT), "store results outside the checkout")

    def revision():
        require(not subprocess.check_output(["git", "status", "--porcelain"], cwd=ROOT), "use a clean source")
        return subprocess.check_output(["git", "rev-parse", "HEAD"], cwd=ROOT, text=True).strip()

    head = revision()
    mapping = {}
    for file in ("home_writes_test.go", "allocation_test.go", "cell_grants_test.go", "cell_bands_test.go", "cell_stream_test.go"):
        target = ROOT / "engine/conductor" / file
        require(not target.exists(), f"refusing to shadow {target}")
        mapping[str(target)] = str(HERE / file)
    dest.mkdir(parents=True, exist_ok=False)
    test = "TestCellStream" if args.streams else "TestCellGrants"
    if args.validation:
        test += "Validation"
    log = dest / "cell.log"
    with tempfile.TemporaryDirectory() as work, log.open("wb") as out:
        overlay = Path(work) / "test.json"
        overlay.write_text(json.dumps({"Replace": mapping}))
        run = subprocess.run(["go", "test", "-mod=readonly", "-count=1", "-v", f"-overlay={overlay}",
                              "-run", f"^({test}|TestCellBandBoundaries|TestStreamSourceTime)$", "./conductor"], cwd=ROOT / "engine", stdout=out, stderr=subprocess.STDOUT)
    require(revision() == head, "source changed")
    raw = log.read_bytes()
    lines = raw.decode().splitlines()
    require(sum(line.startswith("--- PASS: TestCellBandBoundaries ") for line in lines) == 1,
            "cohort boundary test did not pass")
    require(sum(line.startswith("--- PASS: TestStreamSourceTime ") for line in lines) == 1,
            "source coverage test did not pass")
    if args.streams:
        rows = streams(lines, run.returncode, args.validation)
        tables = (("streams", rows),)
    else:
        rows, series, bands = collect(lines, run.returncode, args.validation)
        tables = (("cell", rows), ("pooled", series), ("bands", bands))
    for name, table in tables:
        with (dest / (name+".csv")).open("w", newline="") as out:
            columns = dict.fromkeys(k for row in table for k in row)
            writer = csv.DictWriter(out, fieldnames=columns, lineterminator="\n")
            writer.writeheader()
            writer.writerows(table)
    if args.streams:
        print(f"source={head} raw_sha256={hashlib.sha256(raw).hexdigest()} stream_rows={len(rows)} measurement_only")
        return 0
    misses = sum(row["miss"] for row in rows)
    print(f"source={head} raw_sha256={hashlib.sha256(raw).hexdigest()} directional_misses={misses}/{len(rows)}")
    return int(bool(misses))


if __name__ == "__main__":
    try:
        sys.exit(main())
    except (ValueError, KeyError, TypeError, OSError, subprocess.SubprocessError) as err:
        print(f"invalid study: {err}", file=sys.stderr)
        sys.exit(2)
