"""Compare ledger and store revisions in all six orders on one offline host."""
import argparse
import csv
import hashlib
import itertools
import json
import os
from pathlib import Path
import re
import subprocess
import tempfile

from measure import ENGINE, HERE, LEDGER, PKG, ROOT, SIZES, git, read, require, revision

STORE = "engine/" + PKG + "/store.go"


def build(work, label, sha, head):
    # The same tests and study run on each engine. Pin everything except
    # the two implementations under comparison, including the IMAP fork.
    delta = git("diff", "--name-only", sha, head, "--", "engine", "src/core/third_party/go-imap",
                str(HERE.relative_to(ROOT) / "commit_test.go")).splitlines()
    require(set(delta) <= {LEDGER, STORE}, f"unmatched inputs for {sha}: {delta}")
    study = HERE / "commit_test.go"
    target = ENGINE / PKG / study.name
    require(not target.exists(), "study would replace an existing test")
    files = {str(target): str(study)}
    folder = work / label
    folder.mkdir()
    for path in delta:
        copy = folder / Path(path).name
        copy.write_text(git("show", sha + ":" + path))
        files[str(ROOT / path)] = str(copy)
    overlay = folder / "overlay.json"
    overlay.write_text(json.dumps({"Replace": files}))
    binary = folder / "test"
    subprocess.run(["go", "test", "-mod=readonly", "-c", "-overlay=" + str(overlay),
                    "-o", str(binary), "./" + PKG], cwd=ENGINE, check=True)
    return binary


def observations(lines):
    # Reuse the complete validation and mutation checks. Keep only the
    # snapshot statistics used here, plus raw logs of every operation.
    commits = {row[0]: row[5:] for row in read(lines) if row[1] == "commits"}
    completed = [line.strip().split()[2] for line in lines if "--- PASS: TestLocalCommitCost" in line]
    require(completed == ["TestLocalCommitCost", "TestLocalCommitCost/1", "TestLocalCommitCost/8",
                          "TestLocalCommitCost/64"], "missing full commit or reopen check")
    encoding = {}
    costs = []
    for line in lines:
        if line.startswith("BenchmarkAuditSnapshotEncoding/") and "ns/op" in line:
            words = line.split()
            _, count, name = words[0].split("/")
            if name != "single":
                continue
            n = int(count.removesuffix("_records"))
            require(n not in encoding and int(words[1]) > 0, line)
            encoding[n] = [float(words[words.index(unit)-1]) for unit in ("ns/op", "B/op", "allocs/op")]
        elif " COMMIT " in line:
            costs.append((int(re.search(r"records=(\d+)", line)[1]), []))
        elif " COST " in line:
            costs[-1][1].append(int(line.split("ns=")[-1]))
    require(set(encoding) == set(SIZES), "missing encoding benchmarks")
    for n, times in costs:
        require(len(times) == 384, "missing synchronous operations")
        yield [n, *encoding[n], sum(times) / len(times), *commits[n]]


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--original", required=True)
    parser.add_argument("--ordered", required=True)
    parser.add_argument("--out", type=Path, required=True)
    args = parser.parse_args()
    head = revision()
    variants = dict(original=args.original, ordered=args.ordered, candidate=head)
    require(len(set(variants.values())) == 3 and all(re.fullmatch(r"[0-9a-f]{40}", v)
                                                     for v in variants.values()), "need three distinct commits")
    for a, b, path in [(args.original, args.ordered, LEDGER), (args.ordered, head, STORE)]:
        require(git("diff", "--name-only", a, b, "--", "engine").splitlines() == [path],
                f"expected only {path} to change in the engine")
    args.out.mkdir(parents=True)
    rows = []
    orders = list(itertools.permutations(variants))
    meta = dict(sources=variants, processors=1, orders=orders, logs={},
                go=subprocess.check_output(["go", "version"], text=True).strip())
    with tempfile.TemporaryDirectory() as work:
        runs = {k: build(Path(work), k, sha, head) for k, sha in variants.items()}
        for i, order in enumerate(orders, 1):
            for label in order:
                log = args.out / f"{i}-{label}.log"
                with log.open("xb") as f:
                    subprocess.run([str(runs[label]), "-test.v", "-test.run=^TestLocalCommitCost$",
                                    "-test.bench=^BenchmarkAudit(RetentionValidation|SnapshotEncoding)$",
                                    "-test.benchtime=150ms"], stdout=f, stderr=subprocess.STDOUT,
                                   env=dict(os.environ, GOMAXPROCS="1"), cwd=ENGINE, check=True)
                meta["logs"][log.name] = hashlib.sha256(log.read_bytes()).hexdigest()
                rows.extend([i, label, *r] for r in observations(log.read_text().splitlines()))
    require(revision() == head and len(rows) == 54, "incomplete study or changed source")
    with (args.out / "cost.csv").open("x", newline="") as out:
        w = csv.writer(out, lineterminator="\n")
        w.writerow("run,label,records,encode_ns,encode_bytes,encode_allocs,mean_ns,min_ns,median_ns,p95_ns,p99_ns,max_ns,db_write_ns,file_bytes".split(","))
        w.writerows(rows)
    (args.out / "manifest.json").write_text(json.dumps(meta, indent=2) + "\n")


if __name__ == "__main__":
    main()
