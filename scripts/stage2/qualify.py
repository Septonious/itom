#!/usr/bin/env python3
"""Stage II's single local and Actions entry point. Requires a Git checkout."""
import argparse
import datetime
import hashlib
import json
import os
from pathlib import Path
import shlex
import subprocess
import sys
import time

import demand
from evidence import collect, render

ROOT = Path(__file__).resolve().parents[2]
ENGINE = ROOT / "engine"
FORK = "src/core/third_party/go-imap"


def checks(quick):
    yield "runner", [sys.executable, "-m", "unittest", "discover", "-s", "../scripts/stage2"]
    yield "modules", ["go", "mod", "verify"]
    yield "vet", ["go", "vet", "-mod=readonly", "./..."]
    test = ["go", "test", "-mod=readonly"]
    if quick:
        yield "smoke", test + ["-count=1", "-short", "./..."]
        return
    yield "regression", test + ["-count=1", "-cover", "-timeout=120s", "-json", "./..."]
    yield "sensitivity", [sys.executable, "../docs/stage2/experiments/home_boundary.py"]
    yield "benchmarks", test + [
        "-run=^$", "-bench=^Benchmark(Audit|Receive)", "-benchmem", "-benchtime=100ms",
        "-count=3", "./estimate", "./session", "./carrier/imap/retention",
    ]
    race = test + ["-race", "-timeout=180s"]
    yield "race", race + ["-short", "-count=20", "./..."]
    # Preserve the non-short checks from the historical branch workflows.
    yield "loopback", race + [
        "-count=3", "-run=^Test(LoopbackConcurrentMailboxEvidence|IndependentWriterPair|RotatingWriterPair|TimedWriterPair|"
        "ProfileMailbox(Handoff|Feedback|Joint|Vacancy)|ProfileStartup.*)$", "./carrier/imap",
    ]
    yield "adapter", race + [
        "-count=10", "-run=TestAdapterAudit|TestMailboxQueuedCancellationDoesNotRetireOwner|TestBlockedOperationRetired",
        "./carrier/imap",
    ]
    yield "persistence", race + [
        "-count=3", "-run=TestSnapshotChecksum|TestDiskStore|TestRetentionPersistenceFailure",
        "./carrier/imap/retention",
    ]
    yield "lifecycle", race + [
        "-count=20", "-run=TestLifecycle|TestParentCancellation|TestEpochFencing|TestCloseWins|TestConcurrentAdvance|TestDrainTimeout",
        "./session",
    ]
    # The original ten-repeat estimator audit predates the two long simulations.
    # Those run in full above and on short fixtures in every race repetition.
    yield "estimator", race + ["-count=10", "-skip=^TestSimulatedEstimator", "./estimate"]
    for package, target, seconds in [
        ("estimate", "AuditRateArithmetic", 10),
        ("estimate", "AuditLiteralTotals", 10),
        ("estimate", "AuditSequenceWindow", 10),
        ("session", "DataAuditByteOracle", 15),
        ("session", "DataAuditSendOracle", 15),
        ("session", "ReceiveOverlap", 10),
        ("carrier/imap/retention", "AuditCanonicalSnapshot", 15),
    ]:
        yield "fuzz-" + target, test + [
            "-run=^$", f"-fuzz=^Fuzz{target}$", f"-fuzztime={seconds}s", "-parallel=2", "./" + package,
        ]


def git(*args):
    return subprocess.check_output(["git", *args], cwd=ROOT, text=True).strip()


def identity():
    return {
        "commit": git("rev-parse", "HEAD"),
        "engine": git("rev-parse", "HEAD:engine"),
        "fork": git("rev-parse", "HEAD:" + FORK),
        "fixtures": git("rev-parse", "HEAD:docs/stage2/experiments"),
        "dirty": bool(git("status", "--porcelain")),
    }


def save(out, report):
    for name, body in [("report.json", json.dumps(report, indent=2) + "\n"),
                       ("report.md", render(report))]:
        tmp = out / (name + ".tmp")
        tmp.write_text(body, encoding="utf-8")
        tmp.replace(out / name)


def run(out, report, plan):
    for name, command in plan:
        print(f"Running {name}", flush=True)
        log = out / (name + ".log")
        started = time.monotonic()
        entry = {"command": shlex.join(command), "status": "INCOMPLETE"}
        report["checks"][name] = entry
        save(out, report)
        try:
            with log.open("wb") as stream:
                result = subprocess.run(command, cwd=ENGINE, stdout=stream, stderr=subprocess.STDOUT)
            entry["exit"] = result.returncode
            entry["status"] = "PASS" if result.returncode == 0 else "FAIL"
            if name in demand.TOOLS:
                demand.collect(name, log, entry)
            else:
                collect(name, log, report)
        except (OSError, ValueError, KeyError) as exc:
            entry.update(status="INCOMPLETE", error=str(exc))
        entry["seconds"] = round(time.monotonic() - started, 3)
        if log.exists():
            entry["sha256"] = hashlib.sha256(log.read_bytes()).hexdigest()
        print(f"{name} {entry['status']} ({entry['seconds']} s)", flush=True)
        save(out, report)


def verdict(entries, changed, dirty, quick=False):
    states = {v["status"] for v in entries}
    if changed or not states or states - {"PASS", "FAIL"}:
        return "INCOMPLETE"
    if "FAIL" in states:
        return "FAIL"
    if quick:
        return "SMOKE ONLY"
    return "UNPINNED" if dirty else "PASS"


def finish(report, changed):
    report["source_changed"] = changed
    checks = report["checks"]
    dirty = report["source"]["dirty"]
    report["offline"] = verdict([e for k, e in checks.items() if k not in demand.TOOLS],
                                changed, dirty, report["quick"])
    if "independent" in report:
        report["independent"] = verdict([checks[k] for k in demand.TOOLS], changed, dirty)
        if report["independent"] != "PASS":
            return 1
    return 0 if report["offline"] in {"PASS", "SMOKE ONLY"} else 1


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--out", type=Path, help="New evidence directory")
    mode = parser.add_mutually_exclusive_group()
    mode.add_argument("--with-demand", action="store_true",
                      help="Also run independent fixed, additional, alternating and writer studies")
    mode.add_argument("--quick", action="store_true", help="Smoke checks only, no qualification verdict")
    args = parser.parse_args()
    os.environ.update(GOTOOLCHAIN="local", GOWORK="off", GOFLAGS="")
    source = identity()
    now = datetime.datetime.now(datetime.timezone.utc)
    out = args.out or ROOT / "dist/stage2" / (source["commit"][:12] + now.strftime("-%Y%m%dT%H%M%S%fZ"))
    if out.exists():
        parser.error(f"Evidence directory already exists: {out}")
    version = subprocess.check_output(["go", "env", "GOVERSION"], cwd=ENGINE, text=True).strip()
    if version != "go1.27.1":
        parser.error(f"Expected go1.27.1, found {version}")
    out.mkdir(parents=True)
    print(f"Evidence: {out.resolve()}", flush=True)
    plan = list(checks(args.quick))
    if args.with_demand:
        plan.extend(demand.checks())
    report = dict(source=source, started=now.isoformat(), go=version, quick=args.quick,
                  checks={name: {"status": "PENDING"} for name, _ in plan},
                  offline="INCOMPLETE", integration="NOT ASSESSED", field="NOT ASSESSED")
    if args.with_demand:
        report.update(independent="INCOMPLETE", studies=git("rev-parse", "HEAD:docs/stage2/studies"))
    save(out, report)
    try:
        run(out, report, plan)
    except KeyboardInterrupt:
        print("Interrupted. Evidence is incomplete.", file=sys.stderr)
        return 130
    code = finish(report, source != identity())
    save(out, report)
    print(f"Shared offline result: {report['offline']} · {out / 'report.md'}")
    print(f"Independent demand: {report.get('independent', 'NOT RUN')}")
    return code


if __name__ == "__main__":
    sys.exit(main())
