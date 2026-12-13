"""Independent fixed application offers. A complete failed study is usable evidence."""
import csv
from itertools import product
from pathlib import Path
import re
import sys

from evidence import METRICS, fields, milliseconds, delivery_window

TOOLS = {
    "fixed": ("TestHomeWrites", []),
    "additional": ("TestAdditionalGrid", ["--additional"]),
    "alternating": ("TestAlternatingWrites", ["--alternating"]),
    "owners": ("TestWriterFlightReplay", ["--owners"]),
}


def checks():
    for name, (_, flags) in TOOLS.items():
        yield name, [sys.executable, "../docs/stage2/studies/home_writes.py", *flags]


def manifest(name):
    """Case names and independent expected inputs, even if a Go loop is truncated."""
    test = TOOLS[name][0]
    grids = ("500µs",) if name == "additional" else ("1ms", "250µs")
    delays = (41, 43, 44) if name == "additional" else (40, 42, 45)
    for grid, store, aligned in product(grids, delays, ("false", "true")):
        prefix = f"{test}/{grid}/store{store}/period"
        base = dict(clock_us=int(milliseconds(grid)*1000), store_ms=store, aligned=aligned)
        if name in ("fixed", "additional"):
            periods = (23, 21, 20) if name == "additional" else (27, 25, 22, 21, 20, 19)
            for period in periods:
                for unit in ((65536, 32768) if period == 20 else (65536,)):
                    yield prefix + f"{period}/aligned={aligned}/unit={unit}", dict(
                        base, period_ms=period, first_ms=0, unit=unit)
        elif name == "alternating":
            for first in (19, 21):
                yield prefix + f"20/first{first}/aligned={aligned}", dict(
                    base, period_ms=20, first_ms=first, unit=65536)
        elif store != 42:
            for period, first in ((27, 0), (21, 0), (20, 0), (19, 0), (20, 19), (20, 21)):
                gaps = (12, 16, 18, 19, 20) if (store, period, first) == (40, 20, 0) else (12,)
                for gap in gaps:
                    for policy in ("choose0", "choose73", "commonChoose73", "choose107", "commonChoose107"):
                        if gap != 12 and policy.endswith("73"):
                            continue
                        yield prefix + f"{period}/first{first}/aligned={aligned}/gap{gap}/{policy}", dict(
                            base, period_ms=period, first_ms=first, unit=65536, gap_ms=gap, policy=policy)


def require(ok, reason):
    if not ok:
        raise ValueError(reason)


def parse_row(line, config):
    data = fields(line)
    count = 60000 // config["period_ms"] * 8
    units = count * (65536 // config["unit"])
    require(int(data["wire"]) == config["unit"] and int(data["attempts"]) == count, "changed workload")
    window = delivery_window(line, config["unit"], config["clock_us"], 60)
    rate = window["worst10_mbps"]
    require(window["aligned10_bytes"] <= count * 65536, "window exceeds offered data")
    late = int(data["late"])
    require(0 <= late <= count and rate <= 500 and data["lost"] == "0", "invalid totals or loss")
    row = dict(config, direction={"0": "up", "1": "down"}[data["dir"]],
               **window, attempts=count, lost=0, late=late)
    for series, expected in (("writes", count), ("observer", 240), ("service", units)):
        dist = re.findall(series + r"=\{([^}]+)\}", line)
        require(len(dist) == 1, f"missing or duplicate {series}")
        info = fields(dist[0])
        times = [milliseconds(info[k]) for k in METRICS]
        require(int(info["Count"]) == expected and times == sorted(times) and times[0] > 0,
                f"incomplete or unordered {series}")
        row[series + "_count"] = expected
        for key, v in zip(METRICS, times):
            row[series + "_" + key.lower()] = v
    waits = [milliseconds(v) for v in data["wait"].split("/")]
    require(len(waits) == len(METRICS) and waits == sorted(waits), "invalid waits")
    for key, v in zip(METRICS, waits):
        row["wait_" + key.lower()] = v
    require(bool(late) == (row["writes_max"] > 200), "inconsistent late count")
    row["miss"] = int(late > 0 or rate < 150 or max(row["observer_max"], row["service_max"]) > 200)
    return row


def parse(name, lines, exit_code):
    expected = dict(manifest(name))
    started, ended, rows, accounts = set(), set(), {}, {}
    case = None
    for line in lines:
        if line.startswith("=== RUN"):
            case = line.split()[-1]
            if case == TOOLS[name][0]:
                continue
            require(case in expected and case not in started, f"unexpected case {case}")
            started.add(case)
        elif "verified units dir=" in line:
            key = case, fields(line)["dir"]
            require(name == "owners" and case in started and key not in accounts, "extra owner series")
            values = [int(x) for x in line.split("[")[-1].split("]")[0].split()]
            require(len(values) == 8 and min(values) > 0, "missing owner")
            accounts[key] = values
        elif "writes={" in line:
            key = case, fields(line)["dir"]
            require(case in started and key not in rows, f"duplicate or stray row {key}")
            rows[key] = parse_row(line, expected[case])
        elif line.lstrip().startswith(("--- PASS:", "--- FAIL:")):
            _, status, label, *_ = line.split()
            if label == TOOLS[name][0]:
                continue
            require(label in started and label not in ended, f"unexpected verdict {label}")
            missed = any(rows[label, d]["miss"] for d in ("0", "1"))
            require((status == "FAIL:") == missed, f"contradictory verdict {label}")
            ended.add(label)
    require(expected.keys() == started == ended and len(rows) == 2*len(expected), "incomplete workload")
    if name == "owners":
        require(accounts.keys() == rows.keys(), "missing owner units")
        for key, values in accounts.items():
            require(sum(values) == rows[key]["service_count"], "owner counts do not reconcile")
            for p, count in enumerate(values, 1):
                rows[key][f"confirmed_units_{p}"] = count
    misses = len({c for (c, _), row in rows.items() if row["miss"]})
    require(exit_code == int(misses != 0), "exit and gate verdict disagree")
    return list(rows.values()), misses


def collect(name: str, log: Path, entry: dict):
    rows, missed = parse(name, log.read_text(encoding="utf-8").splitlines(), entry["exit"])
    with log.with_suffix(".csv").open("w", newline="", encoding="utf-8") as f:
        writer = csv.DictWriter(f, fieldnames=rows[0], lineterminator="\n")
        writer.writeheader()
        writer.writerows(rows)
    entry.update(missed=missed, cases=len(rows)//2, attempts=sum(r["attempts"] for r in rows),
                 late=sum(r["late"] for r in rows), lost=sum(r["lost"] for r in rows),
                 up=min(r["worst10_mbps"] for r in rows if r["direction"] == "up"),
                 down=min(r["worst10_mbps"] for r in rows if r["direction"] == "down"))
