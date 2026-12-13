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


def delivery_window(line, unit, clock_us, seconds):
    data = fields(line)
    for key in ("worst10", "window_bytes", "aligned_bytes", "window_ns"):
        if len(re.findall(rf"\b{key}=", line)) != 1:
            raise ValueError(f"missing or duplicate {key}")
    exact, aligned, start = (int(data[k]) for k in ("window_bytes", "aligned_bytes", "window_ns"))
    if not 0 <= exact <= aligned <= 625_000_000 or exact % unit or aligned % unit:
        raise ValueError("impossible delivery window")
    # The earliest minimum starts at ramp end or immediately after a sink event.
    if not 5_000_000_000 <= start <= (seconds - 10) * 1_000_000_000:
        raise ValueError("invalid minimum start")
    if start == 5_000_000_000:
        if exact != aligned:
            raise ValueError("ramp minimum must also be aligned")
    elif (start - 1) % (clock_us * 1000):
        raise ValueError("minimum does not follow an arrival tick")
    rate = exact / 1_250_000
    if data["worst10"] != f"{rate:.3f}":
        raise ValueError("reported rate disagrees with raw bytes")
    return dict(worst10_mbps=rate, aligned10_bytes=aligned, worst10_bytes=exact, worst10_start_ns=start)


def regression(lines):
    passed = set()
    tests = fuzz = 0
    cells, home = {}, {}
    responsive = set()
    rates = defaultdict(dict)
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
                row = fields(msg)
                key = (int(row["phase"]), int(row["dir"]))
                seconds, clock = test.split("/")[1:]
                if key in rates[test]:
                    raise ValueError("Duplicate home service window")
                rates[test][key] = delivery_window(msg, 65536, int(milliseconds(clock)*1000), int(seconds[:-1]))
            if " QUEUED paced=true" in msg:
                row = fields(msg)
                if rates[test].keys() != {(17, 1), (19, 0), (21, 0), (21, 1)}:
                    raise ValueError("Missing home service windows")
                name = test.split("/", 1)[1]
                if name in home:
                    raise ValueError("Duplicate home results")
                windows = {f"{p}/{d}": v for (p, d), v in rates[test].items()}
                slowest = min(v["worst10_mbps"] for v in windows.values())
                home[name] = dict(lost=int(row["lost"]), worst10=slowest, windows=windows,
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
                    "Ten-second minima in Mbps cover all starts after the five-second ramp. "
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
            out.extend(["", "Worst complete ten-second rates after the five-second ramp, in Mbps. "
                        "All starts use simulated receiver arrivals. Aligned starts use whole seconds.", "",
                        "| Case | Upload | Download | Duplex up | Duplex down | Aligned minimum |",
                        "|---|---:|---:|---:|---:|---:|"])
            for name, row in cases.items():
                w = row["windows"]
                rates = [w[k]["worst10_mbps"] for k in ("19/0", "17/1", "21/0", "21/1")]
                rates.append(min(v["aligned10_bytes"] for v in w.values()) / 1_250_000)
                out.append(f"| {name} | " + " | ".join(f"{v:.3f}" for v in rates) + " |")
    if "benchmarks" in report:
        out.extend(["", "## Median local benchmarks", "", "| Benchmark | ns/op | B/op | Allocations/op |",
                    "|---|---:|---:|---:|"])
        for name, nums in report["benchmarks"].items():
            out.append(f"| {name} | " + " | ".join(f"{n:g}" for n in nums) + " |")
    return "\n".join(out) + "\n"
