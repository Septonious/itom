"""Parse the pinned fixtures. Raw logs remain authoritative for individual runs."""
from collections import defaultdict
import json
import re
import statistics

VARIANTS = {
    (1000, 0, 40), (500, 0, 40), (250, 0, 40), (100, 0, 40),
    (1000, 35, 40), (1000, 125, 40), (1000, 225, 40), (250, 125, 40),
    (1000, 0, 41), (1000, 0, 45), (250, 0, 45),
}
METRICS = ("Min", "Median", "P95", "P99", "Max")


def fields(line):
    return dict(re.findall(r"(\w+)[=:]([^\s{}]+)", line))


def milliseconds(value):
    match = re.fullmatch(r"([0-9.]+)(ms|s|µs|ns)", value)
    if not match:
        raise ValueError(f"Unknown duration {value}")
    return float(match[1]) * {"s": 1000, "ms": 1, "µs": 0.001, "ns": 0.000001}[match[2]]


def distribution(row):
    values = [milliseconds(row[key]) for key in METRICS]
    replies = int(row["Count"])
    if values != sorted(values) or values[0] <= 0 or replies <= 0:
        raise ValueError("Invalid RTT distribution")
    return dict(replies=replies, late=int(row["late"]), **dict(zip(METRICS, values)))


def sensitivity(lines):
    cases = {}
    for line in lines:
        if "grid_us=" not in line:
            continue
        row = fields(line)
        key = tuple(int(row[x]) for x in ("grid_us", "shift_ms", "store_ms"))
        rtt = distribution(row)
        if key in cases or int(row["attempts"]) != rtt["replies"] or int(row["loss"]) != 0:
            raise ValueError(f"Duplicate or incomplete sensitivity case {key}")
        cases[key] = dict(grid_us=key[0], shift_ms=key[1], store_ms=key[2],
                          lost=0, exact=int(row["exact"]), fixture=row["fixture"], **rtt)
    if set(cases) != VARIANTS:
        raise ValueError(f"Unexpected sensitivity matrix {set(cases) ^ VARIANTS}")
    return list(cases.values())


def regression(lines):
    passed = set()
    tests = fuzz = 0
    cells, home = {}, {}
    responsive = set()
    rates = defaultdict(list)
    for line in lines:
        event = json.loads(line)
        test = event.get("Test", "")
        if event["Action"] == "pass":
            if not test:
                passed.add(event["Package"])
            elif "/" not in test:
                tests += test.startswith("Test")
                fuzz += test.startswith("Fuzz")
        msg = event.get("Output", "")
        if " POOLED " in msg:
            row = fields(msg)
            name = test.split("/")[-1].replace("TestCellularSharedReturnPath", "original")
            direction = {"0": "up", "1": "down"}[row["dir"]]
            series = f"{name} {direction} {row['series']}"
            data = distribution(row)
            lost = int(row["lost"])
            if series in cells or data["replies"] + lost != int(row["attempted"]):
                raise ValueError("Unbalanced cellular evidence")
            cells[series] = dict(lost=lost, **data)
        if " HOME policy=responsive" in msg:
            responsive.add(test)
        if test in responsive:
            if " BULK paced=true" in msg:
                rates[test].append(float(fields(msg)["worst10"]))
            if " QUEUED paced=true" in msg:
                row = fields(msg)
                if len(rates[test]) != 4:
                    raise ValueError("Missing home service windows")
                home[test.split("/", 1)[1]] = dict(lost=int(row["lost"]), worst10=min(rates[test]),
                                                   **distribution(row))
    required = {f"{schedule} {direction} {kind}" for schedule in ("original", "asymmetric", "delayed-rtt")
                for direction in ("up", "down") for kind in ("ready", "observer")}
    if set(cells) != required or set(home) != {"15s/1ms", "60s/1ms", "15s/500µs", "60s/500µs"}:
        raise ValueError("Missing or unexpected fixture series")
    if len(passed) < 11 or not tests or not fuzz:
        raise ValueError("Incomplete package verdicts")
    return dict(packages=len(passed), tests=tests, fuzz_seeds=fuzz, cellular=cells, home=home)


def benchmarks(lines):
    samples = defaultdict(list)
    for line in lines:
        if line.startswith("Benchmark") and "ns/op" in line:
            v = line.split()
            name = re.sub(r"-\d+$", "", v[0])
            samples[name].append([float(v[v.index(unit)-1]) for unit in ("ns/op", "B/op", "allocs/op")])
    if not all(any(name.startswith(prefix) for name in samples)
               for prefix in ("BenchmarkAuditSnapshotEncoding", "BenchmarkAuditTimingSnapshot", "BenchmarkReceive")):
        raise ValueError("Missing benchmark family")
    return {name: list(map(statistics.median, zip(*group))) for name, group in samples.items()}


def collect(name, path, report):
    with path.open(encoding="utf-8") as lines:
        if name == "regression":
            report.update(regression(lines))
        elif name == "benchmarks":
            report[name] = benchmarks(lines)
        elif name == "sensitivity":
            report[name] = sensitivity(lines)
            if any(row["late"] or row["Max"] > 200 for row in report[name]):
                report["checks"][name]["status"] = "FAIL"
        elif name.startswith("fuzz-"):
            counts = re.findall(r"execs: (\d+)", lines.read())
            if not counts:
                raise ValueError("Missing fuzz executions")
            report["checks"][name]["executions"] = int(counts[-1])


def render(report):
    src = report["source"]
    out = ["# Stage II qualification", "", f"Shared offline **{report['offline']}** · "
           f"Independent demand **{report.get('independent', 'NOT RUN')}** · "
           f"Integration **{report['integration']}** · Field **{report['field']}**", "",
           f"Commit `{src['commit']}` · {report['go']} · dirty checkout {src['dirty']}",
           f"Engine `{src['engine']}`", "",
           "| Check | Result | Seconds |", "|---|---|---:|"]
    for name, entry in report["checks"].items():
        out.append(f"| {name} | {entry['status']} | {entry.get('seconds', '–')} |")
    if "independent" in report:
        out.extend(["", "## Independent demand", "",
                    f"Studies `{report['studies']}`. Each miss counts a duplex case once. "
                    "The two minimum ten-second windows are in Mbps. "
                    "See the CSV files for all per-direction counts, timings and waits.", "",
                    "| Schedule | Missed / cases | Writes | Lost | Late | Min up | Min down |",
                    "|---|---:|---:|---:|---:|---:|---:|"])
        for name, entry in report["checks"].items():
            if "missed" in entry:
                out.append(f"| {name} | {entry['missed']} / {entry['cases']} | {entry['attempts']} | "
                           f"{entry['lost']} | {entry['late']} | {entry['up']:.3f} | {entry['down']:.3f} |")
        out.extend(["", "No automatic standalone promotion. Integration and field checks remain separate.", ""])
    if "tests" in report:
        out.extend(["", f"{report['tests']} tests and {report['fuzz_seeds']} fuzz seed suites passed "
                    f"across {report['packages']} packages."])
    for key, label in [("home", "Home ready to receipt"), ("cellular", "Cellular"),
                       ("sensitivity", "Home sensitivity · grid µs / start shift ms / store ms")]:
        if key not in report:
            continue
        out.extend(["", f"## {label}", "", "RTT in milliseconds. Late means over "
                    + ("750 ms." if key == "cellular" else "200 ms."), "",
                    "| Case | Attempts | Replies | Lost | Late | Min | Median | p95 | p99 | Max |",
                    "|---|---:|---:|---:|---:|---:|---:|---:|---:|---:|"])
        cases = report[key]
        if key == "sensitivity":
            cases = {f"{x['grid_us']} / {x['shift_ms']} / {x['store_ms']}": x for x in cases}
        for name, x in cases.items():
            nums = [x["replies"]+x["lost"], x["replies"], x["lost"], x["late"], *(x[k] for k in METRICS)]
            out.append(f"| {name} | " + " | ".join(f"{n:g}" for n in nums) + " |")
        if key == "home":
            out.extend(["", f"Slowest complete home service window {min(x['worst10'] for x in cases.values()):.3f} Mbps."])
    if "benchmarks" in report:
        out.extend(["", "## Median local benchmarks", "", "| Benchmark | ns/op | B/op | Allocations/op |",
                    "|---|---:|---:|---:|"])
        for name, nums in report["benchmarks"].items():
            out.append(f"| {name} | " + " | ".join(f"{n:g}" for n in nums) + " |")
    return "\n".join(out) + "\n"
