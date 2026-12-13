"""Paired validation and reference-store costs. Use a clean checkout and a new output path."""
import argparse
import csv
import hashlib
import json
import os
from pathlib import Path
import re
import subprocess
import tempfile

HERE = Path(__file__).resolve().parent
ROOT = HERE.parents[3]
ENGINE = ROOT / "engine"
PKG = "carrier/imap/retention"
LEDGER = "engine/" + PKG + "/ledger.go"
SIZES = (128, 1024, 8192)
STATES = ("pending", "mixed", "complete")


def require(ok, message):
    if not ok:
        raise ValueError(message)


def git(*args):
    return subprocess.check_output(["git", *args], cwd=ROOT, text=True)


def revision():
    require(not git("status", "--porcelain"), "need a clean checkout")
    return git("rev-parse", "HEAD").strip()


def compile_case(tmp, label, base):
    study = HERE / "commit_test.go"
    target = ENGINE / PKG / study.name
    require(not target.exists(), "study would replace an existing test")
    replace = {str(target): str(study)}
    if label == "base":
        source = tmp / "ledger.go"
        source.write_text(git("show", base + ":" + LEDGER))
        replace[str(ROOT / LEDGER)] = str(source)
    overlay = tmp / (label + ".json")
    overlay.write_text(json.dumps({"Replace": replace}))
    binary = tmp / label
    subprocess.run(["go", "test", "-mod=readonly", "-c", "-overlay=" + str(overlay),
                    "-o", str(binary), "./" + PKG], cwd=ENGINE, check=True)
    return binary


def read(lines):
    require(lines and lines[-1] == "PASS" and lines.count("PASS") == 1 and not any("FAIL" in x or "SKIP" in x for x in lines),
            "unsuccessful test process")
    commits, timings, costs = {}, {}, {}
    for line in lines:
        if " COMMIT " in line:
            n, write, size = map(int, re.search(r" COMMIT records=(\d+) write_ns=(\d+) file=(\d+)$", line).groups())
            require(n in SIZES and n not in commits and size > 0, line)
            commits[n] = write, size
            costs[n] = []
        elif " COST " in line:
            i, ns = map(int, re.search(r" COST index=(\d+) ns=(\d+)$", line).groups())
            require(costs and i == len(costs[n]) and ns > 0, line)
            costs[n].append(ns)
        elif line.startswith("BenchmarkAuditRetentionValidation/") and "ns/op" in line:
            words = line.split()
            _, count, state = words[0].split("/")
            key = int(count), state
            require(key not in timings and int(words[1]) > 0, line)
            timings[key] = [float(words[words.index(unit)-1]) for unit in ("ns/op", "B/op", "allocs/op")]
    require(set(timings) == {(n, s) for n in SIZES for s in STATES}, "incomplete validation benchmarks")
    require(set(costs) == set(SIZES) and all(len(v) == 384 for v in costs.values()), "incomplete commits")
    for count in SIZES:
        # Nearest-rank times for the full sequence including growth.
        spans = sorted(costs[count])
        dist = [spans[max(1, (q * len(spans) + 99) // 100) - 1] for q in (0, 50, 95, 99, 100)]
        for state in STATES:
            yield [count, state, *timings[count, state], *([""] * 7)]
        yield [count, "commits", "", "", "", *dist, *commits[count]]


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--base", required=True, help="full pre-change commit ID")
    parser.add_argument("--out", required=True, type=Path)
    parser.add_argument("--pairs", type=int, default=6)
    args = parser.parse_args()
    head = revision()
    require(re.fullmatch(r"[0-9a-f]{40}", args.base) and args.pairs >= 2 and args.pairs % 2 == 0,
            "expected a full revision and a positive even number of pairs")
    changed = git("diff", "--name-only", args.base, head, "--", "engine", "src/core/third_party/go-imap",
                  str(HERE.relative_to(ROOT))).splitlines()
    require(changed == [LEDGER], f"comparison requires only a ledger change, got {changed}")
    args.out.mkdir(parents=True)
    meta = dict(base=args.base, candidate=head, pairs=args.pairs, processors=1,
                go=subprocess.check_output(["go", "version"], text=True).strip(), logs={})
    rows = []
    with tempfile.TemporaryDirectory() as work:
        cases = {k: compile_case(Path(work), k, args.base) for k in ("base", "candidate")}
        for i in range(args.pairs):
            for name in (list(cases) if i % 2 == 0 else reversed(cases)):
                log = args.out / f"{i+1}-{name}.log"
                with log.open("wb") as f:
                    subprocess.run([str(cases[name]), "-test.v", "-test.run=^TestLocalCommitCost$",
                                    "-test.bench=^BenchmarkAuditRetentionValidation$", "-test.benchtime=150ms"],
                                   stdout=f, stderr=subprocess.STDOUT, env=dict(os.environ, GOMAXPROCS="1"),
                                   cwd=ENGINE, check=True)
                meta["logs"][log.name] = hashlib.sha256(log.read_bytes()).hexdigest()
                rows.extend([i+1, name, *r] for r in read(log.read_text().splitlines()))
    require(revision() == head, "source changed during measurement")
    with (args.out / "cost.csv").open("w", newline="") as out:
        writer = csv.writer(out, lineterminator="\n")
        writer.writerow("pair,label,records,state,ns_op,B_op,allocs_op,commit_min_ns,commit_median_ns,commit_p95_ns,commit_p99_ns,commit_max_ns,db_write_ns,file_bytes".split(","))
        writer.writerows(rows)
    (args.out / "manifest.json").write_text(json.dumps(meta, indent=2) + "\n")


if __name__ == "__main__":
    main()
