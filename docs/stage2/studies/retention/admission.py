"""Compare rejected requests, optional replay and synchronous writes on pinned engines."""
import argparse
import csv
import hashlib
import json
import os
from pathlib import Path
import subprocess
import sys
import tempfile

sys.path.insert(0, str(Path.cwd() / "docs/stage2/studies/retention"))
from measure import ENGINE, HERE, LEDGER, PKG, ROOT, SIZES, git, read, require, revision

BASE = "748c3a9acad1fc5dc32f53342cc278450280d00d"
CANDIDATE = "eef086bae1516376e6a250ad6d9736479b93901e"
REPLAY = "629dfc9660eec220df3d65e48e9aeec7db366b1e"


def build(work, name, rev, replay):
    changes = git("diff", "--name-only", rev, "HEAD", "--", "engine",
                  "src/core/third_party/go-imap", str(HERE.relative_to(ROOT) / "commit_test.go")).splitlines()
    tests = ["engine/" + PKG + "/" + p for p in ("reservation_test.go", "reservation_benchmark_test.go")]
    if replay:
        tests.append("engine/" + PKG + "/replay_test.go")
    expected = [LEDGER, *tests] if rev == BASE else []
    require(sorted(changes) == sorted(expected), "unmatched inputs")
    target = ENGINE / PKG / "commit_test.go"
    require(not target.exists(), "study target already exists")
    files = {str(target): str(HERE / target.name)}
    if replay:
        oracle = Path(__file__).with_name("replay_comparison_test.go")
        require(not (target.parent / oracle.name).exists(), "comparison already exists in package")
        files[str(target.parent / oracle.name)] = str(oracle)
    # Drop only the tests of the new API in BOTH builds, keep the same benchmark.
    empty = work / "empty.go"
    empty.write_text("package retention\n")
    files[str(ROOT / tests[0])] = str(empty)
    if rev == BASE:
        ledger = work / "ledger.go"
        ledger.write_text(git("show", rev + ":" + LEDGER))
        files[str(ROOT / LEDGER)] = str(ledger)
    overlay = work / (name + ".json")
    overlay.write_text(json.dumps({"Replace": files}))
    binary = work / name
    subprocess.run(["go", "test", "-mod=readonly", "-c", "-overlay=" + str(overlay),
                    "-o", str(binary), "./" + PKG], cwd=ENGINE, check=True)
    return binary


def costs(lines, replay):
    rows = list(read(lines))
    means, reject, repeated = {}, {}, {}
    for line in lines:
        if " COMMIT " in line:
            n = int(line.split("records=")[1].split()[0])
            means[n] = []
        elif " COST " in line:
            means[n].append(int(line.split(" ns=")[1]))
        elif line.startswith(("BenchmarkReservationLimit/", "BenchmarkEvidenceReplay/")) and "ns/op" in line:
            w = line.split()
            k = int(w[0].split("/")[1])
            target = repeated if "EvidenceReplay" in line else reject
            require(k not in target and int(w[1]) > 0, "duplicate or empty benchmark")
            target[k] = [float(w[w.index(unit)-1]) for unit in ("ns/op", "B/op", "allocs/op")]
    require(sorted(reject) == [n-1 for n in SIZES], "incomplete rejection data")
    require(sorted(repeated) == (list(SIZES) if replay else []), "wrong replay coverage")
    for row in rows:
        n, kind = row[:2]
        if kind == "commits":
            yield [n-1, "reject", *reject[n-1], *([""] * 8)]
            if replay:
                yield [n, "replay", *repeated[n], *([""] * 8)]
            yield [*row, sum(means[n]) / len(means[n])]
        else:
            yield [*row, ""]


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--out", type=Path, required=True)
    parser.add_argument("--replay", action="store_true", help="Compare the later duplicate-evidence revision")
    args = parser.parse_args()
    pattern = "BenchmarkAuditRetentionValidation|BenchmarkReservationLimit"
    if args.replay:
        pattern += "|BenchmarkEvidenceReplay"
    head = revision()
    args.out.mkdir(parents=True)
    manifest = dict(base=BASE, candidate=REPLAY if args.replay else CANDIDATE,
                    harness=head, processors=1, logs={},
                    go=subprocess.check_output(["go", "version"], text=True).strip())
    data = []
    with tempfile.TemporaryDirectory() as work:
        cases = {k: build(Path(work), k, manifest[k], args.replay) for k in ("base", "candidate")}
        if args.replay:
            summaries = []
            for name, binary in cases.items():
                log = args.out / (name + "-comparison.log")
                with log.open("wb") as out:
                    subprocess.run([str(binary), "-test.v", "-test.run=^TestEvidenceComparison$"],
                                   cwd=ENGINE, check=True, stdout=out, stderr=subprocess.STDOUT)
                manifest["logs"][log.name] = hashlib.sha256(log.read_bytes()).hexdigest()
                (summary,) = [line.split("REPLAY ")[1] for line in log.read_text().splitlines() if "REPLAY " in line]
                summaries.append(summary)
            require(summaries[0] == summaries[1], "replay evidence changed")
            manifest["comparison"] = summaries[0]
            print(summaries[0], flush=True)
        for i in range(6):
            for name in (list(cases) if i % 2 == 0 else reversed(cases)):
                log = args.out / f"{i+1}-{name}.log"
                print(log.name, flush=True)
                with log.open("wb") as out:
                    subprocess.run([str(cases[name]), "-test.v", "-test.run=^TestLocalCommitCost$",
                                    f"-test.bench=^({pattern})$",
                                    "-test.benchtime=150ms", "-test.benchmem"], cwd=ENGINE, check=True,
                                   env=dict(os.environ, GOMAXPROCS="1"), stdout=out, stderr=subprocess.STDOUT)
                manifest["logs"][log.name] = hashlib.sha256(log.read_bytes()).hexdigest()
                data.extend([i+1, name, *row] for row in costs(log.read_text().splitlines(), args.replay))
    require(revision() == head, "source changed during run")
    with (args.out / "cost.csv").open("w", newline="") as out:
        writer = csv.writer(out, lineterminator="\n")
        writer.writerow("pair,label,records,state,ns_op,B_op,allocs_op,commit_min_ns,commit_median_ns,commit_p95_ns,commit_p99_ns,commit_max_ns,db_write_ns,file_bytes,commit_mean_ns".split(","))
        writer.writerows(data)
    (args.out / "manifest.json").write_text(json.dumps(manifest, indent=2) + "\n")


if __name__ == "__main__":
    main()
