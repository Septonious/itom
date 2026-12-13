"""Locate delay in the original exclusive-writer runs without changing the model."""
import argparse
import csv
import hashlib
import json
from pathlib import Path
import re
import subprocess
import sys
import tempfile

from owner_floor import HERE, REPLAY, ROOT, head, key, prior
from demand import manifest, parse, require
from evidence import METRICS, fields, milliseconds

CAUSES = ("waitOnly", "serviceOnly", "both", "joint", "orderOnly")


def observe(text):
    for marker, prefix in (
        ("var completed [2][]time.Duration", "var grants [2][]dispatch\n\t"),
        ("e := exchange{ticket: ticket,", "grants[d] = append(grants[d], dispatch{path, b.now})\n\t\t\t\t"),
        ("w.report(t, d, b.stats[0][d], b.bySecond, v, b.sinks[d])",
         "w.explain(t, d, grants[d], v, b.perPath[d])\n\t\t"),
    ):
        require(text.count(marker) == 1, "unexpected replay source")
        text = text.replace(marker, prefix + marker)
    return text


def observe_limits(text):
    for anchor, addition, before in (
        ("var grants [2][]dispatch", "var waits [2]waitTrace\n\t", True),
        ("s.offered += e.n\n\t\t\t}",
         "\n\t\t\twaits[d].take(t, w, b.owner, d, b.now, b.retry[d], s.attempts, blocks)", False),
        ("w.explain(t, d, grants[d], v, b.perPath[d])",
         "\n\t\twaits[d].finish(t, w, d, grants[d], v)", False),
    ):
        require(text.count(anchor) == 1, "unexpected wait observation site")
        text = text.replace(anchor, addition + anchor if before else anchor + addition)
    return text


def replay(out, *, order=False, limits=False):
    engine = ROOT / "engine"
    with tempfile.TemporaryDirectory() as tmp:
        files = {}
        require(not (order and limits), "use separate campaigns")
        extra = ["limits_internal_test.go", "limits_test.go"] if limits else []
        for name in [*REPLAY, "attribution_test.go", *extra]:
            target = engine / "conductor" / name
            require(not target.exists(), f"refusing to shadow {target}")
            src = HERE / name if name in REPLAY else Path(__file__).with_name(name)
            if name == REPLAY[0]:
                text = observe(src.read_text())
                src = Path(tmp) / name
                src.write_text(observe_limits(text) if limits else text)
            files[str(target)] = str(src)
        if order:
            name = "order_test.go"
            target = engine / "conductor" / name
            require(not target.exists(), f"refusing to shadow {target}")
            files[str(target)] = str(Path(__file__).resolve().with_name(name))
            replay_file = Path(tmp) / REPLAY[0]
            marker = "w.explain(t, d, grants[d], v, b.perPath[d])"
            text = replay_file.read_text()
            require(text.count(marker) == 1, "missing attribution check")
            replay_file.write_text(text.replace(marker, marker + "\n\t\tw.orderStudy(t, d, v)"))
        overlay = Path(tmp) / "overlay.json"
        overlay.write_text(json.dumps({"Replace": files}))
        test = ["go", "test", "-mod=readonly", "-count=1", "-timeout=10m", "-v", "-overlay=" + str(overlay)]
        checks = ["TestAttributionBoundaries"]
        if limits:
            checks.append("TestAdmissionLimits")
        with (out / "edges.log").open("xb") as f:
            subprocess.run([*test, "-run=^(" + "|".join(checks) + ")$", "./conductor"], cwd=engine,
                           check=True, stdout=f, stderr=subprocess.STDOUT)
        for check in checks:
            require(f"--- PASS: {check} " in (out / "edges.log").read_text(), "missing edges")
        with (out / "attribution.log").open("xb") as f:
            return subprocess.run([*test, "-run=^TestWriterFlightReplay$", "./conductor"], cwd=engine,
                                  stdout=f, stderr=subprocess.STDOUT).returncode


def detail(line, config):
    prefix, sep, rest = line.partition(" ordered=")
    stats = re.fullmatch(r"\{([^}]+)\} issued=\{([^}]+)\}", rest)
    require(sep and stats, "invalid timings")
    names = ("dir", "scope", "id", *CAUSES, "held", "maxWait", "maxHold")
    tokens = prefix.split(" ATTR ")[1].split()
    require([s.partition("=")[0] for s in tokens] == list(names), "changed fields")
    item = dict(s.split("=") for s in tokens)
    scope = item["scope"]
    index = int(item["id"])
    require(scope in ("writer", "stream") and 1 <= index <= 8, "invalid attribution scope")
    row = dict(config, direction={"0": "up", "1": "down"}[item["dir"]], scope=scope, id=index)
    for label, data in zip(("writes", "service"), stats.groups()):
        sample = fields(data)
        require(len(data.split()) == 6 and set(sample) == {"Count", *METRICS}, "invalid distribution fields")
        n = int(sample["Count"])
        require(n > 0 and n == row.setdefault("attempts", n), "inconsistent counts")
        values = [milliseconds(sample[k]) for k in METRICS]
        require(values == sorted(values) and values[0] > 0, "invalid distribution")
        row.update({label + "_" + k.lower(): v for k, v in zip(METRICS, values)})
    row.update(lost=0, **{k: int(item[k]) for k in (*CAUSES, "held", "maxWait", "maxHold")})
    row["late"] = sum(row[k] for k in CAUSES)
    require(all(0 <= row[k] <= n for k in (*CAUSES, "held", "late")), "bad counts")
    require(row["orderOnly"] <= row["held"] and row["maxHold"] >= 0 and
            bool(row["maxHold"]) == bool(row["held"]), "invalid ordering")
    require(row["maxWait"] >= 0 and (row["maxWait"] > 200000000) == bool(row["waitOnly"] + row["both"]),
            "inconsistent wait")
    require(max(row["maxHold"], row["maxWait"]) <= round(row["writes_max"] * 1e6), "impossible delay")
    for field, late in (("writes", row["late"]), ("service", row["serviceOnly"] + row["both"])):
        for stat, rank in zip(METRICS, (1, (n+1)//2, (n*95+99)//100, (n*99+99)//100, n)):
            require((row[field + "_" + stat.lower()] > 200) == (rank > n-late), "rank disagrees with counts")
    for k in METRICS:
        require(row["writes_" + k.lower()] >= row["service_" + k.lower()], "impossible order")
    return row


def compare(reference, lines, status):
    original, missed = parse("owners", lines, status)
    verdict = "FAIL" if missed else "PASS"
    require(lines.count("=== RUN   TestWriterFlightReplay") == 1 and
            sum(line.startswith("--- " + verdict + ": TestWriterFlightReplay (") for line in lines) == 1,
            "missing suite verdict")
    footer = lines[-2:] if missed else lines[-1:]
    package = "FAIL" if missed else "ok"
    require(footer[0].startswith(package + "\titom.local/engine/conductor\t") and
            (not missed or footer[-1] == "FAIL"), "missing package verdict")
    require(original == reference, "replay changed measured results")
    cases = dict(manifest("owners"))
    observed, output, summary = {}, [], []
    case = None
    for line in lines:
        if line.startswith("=== RUN"):
            case = line.split()[-1]
        elif " ATTR " in line:
            row = detail(line, cases[case])
            ident = (key(row), row["direction"], row["scope"], row["id"])
            require(ident not in observed, "duplicate series")
            observed[ident] = row
    for ref in reference:
        total = None
        for scope in ("writer", "stream"):
            group = [observed.pop((key(ref), ref["direction"], scope, i)) for i in range(1, 9)]
            for item in group:
                n = ref["confirmed_units_" + str(item["id"])] if scope == "writer" else ref["attempts"] // 8
                require(item["attempts"] == n, "wrong number of deliveries")
            for field in ("writes", "service"):
                for op in (min, max):
                    column = field + "_" + op.__name__
                    require(op(r[column] for r in group) == ref[column], "wrong extrema")
            totals = {k: sum(r[k] for r in group) for k in ("attempts", "late", *CAUSES, "held")}
            totals.update({k: max(r[k] for r in group) for k in ("maxWait", "maxHold")})
            require(totals["late"] == ref["late"] and totals["attempts"] == ref["attempts"] and
                    totals["maxWait"] == round(ref["wait_max"] * 1e6), "wrong directional totals")
            require(total is None or totals == total, "writer and stream observations disagree")
            total = totals
            output.extend(group)
        summary.append({**ref, **total})
    require(not observed, "extra series")
    return missed, output, summary


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--qualification", type=Path, required=True)
    parser.add_argument("--out", type=Path, required=True)
    args = parser.parse_args()
    revision = head()
    ref, rows = prior(args.qualification)
    dest = args.out.resolve()
    require(not dest.is_relative_to(ROOT), "use an external output folder")
    dest.mkdir(parents=True)
    status = replay(dest)
    log = (dest / "attribution.log").read_bytes()
    missed, output, summary = compare(rows, log.decode().splitlines(), status)
    require(head() == revision, "source changed")
    for label, data in (("series", output), ("totals", summary)):
        with (dest / (label + ".csv")).open("x", newline="") as f:
            writer = csv.DictWriter(f, fieldnames=data[0], lineterminator="\n")
            writer.writeheader()
            writer.writerows(data)
    print(f"study={revision} qualification={ref} sha256={hashlib.sha256(log).hexdigest()}")
    print(f"cases={len(summary)//2} missed={missed} series={len(output)}")
    for k in ("attempts", "lost", "late", *CAUSES, "held"):
        print(f"{k}={sum(r[k] for r in summary)}")
    return int(missed != 0)


if __name__ == "__main__":
    try:
        sys.exit(main())
    except (ValueError, KeyError, IndexError, OSError, subprocess.SubprocessError) as err:
        print(f"invalid study: {err}", file=sys.stderr)
        sys.exit(2)
