#!/usr/bin/env python3
"""Run the complete, identical qualification workload for three independent matrices per RC.

The historical worker is built from its own frozen source. Provider, Python and
Go gate code are fixed at the harness revision for all candidates. A failure
never suppresses subsequent cases. The report only compares complete triples;
failed, missing, and incomplete measurements remain explicit.
"""
import argparse
import hashlib
import json
import math
import os
from pathlib import Path
import statistics
import subprocess
import tempfile
import time

import home_gate
import run_home
import run_cellular
import run_handover

ROOT = Path(__file__).resolve().parents[2]
FROZEN = {"RC1": "bb7bc76bfa77fb24f3dc2a5afeecd068e257f3ef", "RC2": "038a82ed17992f7437ca2923f5a55d1c86387903", "RC3": "c4c12a96890fe6091abeee5ea6f89bcf978b77f8", "RC4": "0cf6f364833c67762ff1de296013384c316d3904"}


def git(*args, cwd=ROOT):
    return subprocess.check_output(["git", "-C", str(cwd), *args], text=True).strip()


def sha(path):
    return hashlib.sha256(path.read_bytes()).hexdigest()


def write_json(path, value):
    temp = path.with_suffix(path.suffix + ".tmp")
    temp.write_text(json.dumps(value, indent=2, allow_nan=False) + "\n")
    temp.replace(path)


def cases():
    for encrypted in (False, True):
        topology = "encrypted" if encrypted else "direct"
        # Preserve ALL five internal repeats of the existing home matrix.
        for i in range(1, 6):
            for mode in ("minus", "plus"):
                for seconds in (15, 60):
                    yield (f"home-{topology}-{mode}-{seconds}s-{i}", "home", encrypted, seconds, mode, False)
        yield (f"home-{topology}-holdout", "home", encrypted, 15, "minus", True)
        yield (f"cellular-{topology}", "cellular", encrypted, 55, None, False)
        for i in range(1, 3):
            yield (f"handover-{topology}-{i}", "handover", encrypted, None, None, False)


def metric(v):
    return isinstance(v, (int, float)) and not isinstance(v, bool) and math.isfinite(v) and v >= 0


def record_rtt(metrics, scope, values):
    if not values or not all(metric(v) and v > 0 for v in values):
        return
    distribution = run_home.historical_rtt_series(values)["distribution"]
    metrics.update({f"{scope}_{stat}": value for stat, value in distribution.items()})


def measured(result, kind):
    """Extract real verified receiver data; never synthesize a zero on failure."""
    out = {}
    for name, key in (("idle", "IdleMS"), ("post", "AfterMS")):
        record_rtt(out, name, result.get(key))
    for phase in result.get("Phases") or []:
        name = phase.get("name")
        elapsed = phase.get("elapsed_seconds")
        if name not in ("download", "upload", "duplex") or phase.get("success") is not True or not metric(elapsed) or elapsed <= 0:
            continue
        record_rtt(out, f"{name}_loaded", phase.get("loaded_ms"))
        for direction in ((name,) if name != "duplex" else ("download", "upload")):
            data = phase.get(direction) or {}
            n = data.get("verified_bytes")
            if metric(n):
                out[f"{name}_{direction}_mbps"] = n * 8 / elapsed / 1e6
            gap = data.get("max_receiver_gap_after_ramp_ms")
            if metric(gap):
                out[f"{name}_{direction}_max_gap_ms"] = gap
    handover = result.get("handover") or {}
    restored = handover.get("verified_after_restore_ms")
    if kind == "handover" and metric(restored) and handover.get("verified_echoes") == 6:
        out["handover_recovery_ms"] = restored
    return out


def summarize(rows):
    groups = {}
    for row in rows:
        groups.setdefault((row["rc"], row["case"]), []).append(row)
    report = []
    for (rc, case), group in sorted(groups.items()):
        complete = len(group) == 3 and {r["matrix"] for r in group} == {1, 2, 3}
        qualified = complete and all(r["passed"] for r in group)
        metrics = {}
        for name in sorted({key for r in group for key in r.get("metrics", {})}):
            vals = [r.get("metrics", {}).get(name) for r in group]
            # Require all three runs and a completed, integrity-verified worker
            # before publishing a mean. A threshold failure still has real data.
            valid = complete and all(r.get("worker_complete") for r in group) and all(metric(x) for x in vals)
            metrics[name] = {"mean": statistics.mean(vals) if valid else None,
                             "min": min(vals) if valid else None, "max": max(vals) if valid else None,
                             "samples": sum(metric(x) for x in vals)}
        report.append({"rc": rc, "case": case, "runs": len(group), "complete_triple": complete,
                       "qualified": qualified, "passes": sum(r["passed"] for r in group), "metrics": metrics})
    return report


def run(args):
    refs = dict(FROZEN)
    if args.rc5_ref:
        refs["RC5"] = args.rc5_ref
    refs = {name: git("rev-parse", ref + "^{commit}") for name, ref in refs.items()}
    harness = git("rev-parse", "HEAD")
    matrix = list(cases())
    plan = {"harness": harness, "source_origin": "local checkpoint history", "sources": refs, "outer_repeats": 3,
            "cases_per_matrix": len(matrix), "total_cases": len(matrix) * 3 * len(refs),
            "rc5_excluded": "production cutover not supplied" if "RC5" not in refs else None}
    if args.plan_only:
        print(json.dumps(plan, indent=2)); return 0
    if "RC5" not in refs:
        raise SystemExit("A final RC5 commit is required for the complete comparison; use --plan-only for the inventory.")
    if git("status", "--porcelain", "--untracked-files=no"):
        raise SystemExit("Commit all tracked harness changes before qualification.")
    for file, needle in (("src/core/tunnel/api.go", "ConnectCompactEndpoint("),
                         ("src/core/tunnel/server.go", "ServeCompactEndpoint(")):
        content = git("show", f"{refs['RC5']}:{file}")
        if needle not in content or "NewStoredIMAPLink(" in content:
            raise SystemExit(f"RC5 production cutover not established in {file}")
    output = args.output.resolve()
    output.mkdir(parents=True, exist_ok=False)
    write_json(output / "plan.json", plan)
    rows = []
    with tempfile.TemporaryDirectory(prefix="itom-rc-compare-") as tmp:
        tmp = Path(tmp)
        provider, fieldgate = tmp / "provider", tmp / "fieldgate.test"
        subprocess.run(["go", "build", "-mod=readonly", "-trimpath", "-o", str(provider), "./provider"], cwd=run_home.HERE, check=True)
        subprocess.run(["go", "test", "-c", "-mod=readonly", "-o", str(fieldgate), "./fieldgate"], cwd=run_home.HERE, check=True)
        plan.update(provider_sha256=sha(provider), fieldgate_sha256=sha(fieldgate), workers={})
        workers = {}
        worktrees = []
        try:
            for rc, ref in refs.items():
                tree, worker = tmp / rc, tmp / (rc + "-worker")
                subprocess.run(["git", "-C", str(ROOT), "worktree", "add", "--detach", str(tree), ref], check=True, stdout=subprocess.DEVNULL)
                worktrees.append(tree)
                subprocess.run(["go", "build", "-mod=readonly", "-trimpath", "-o", str(worker), "./worker"], cwd=tree / "src/qualification", check=True)
                workers[rc] = worker
                plan["workers"][rc] = sha(worker)
            write_json(output / "plan.json", plan)
            # Rotate candidate order across repeat blocks, never parallelize
            # workloads on the same CPU/network fixture.
            names = list(refs)
            for repeat in range(1, 4):
                for case in matrix:
                    label, kind, encrypted, seconds, mode, holdout = case
                    for rc in names[repeat-1:] + names[:repeat-1]:
                        revision = f"itom-1-6-0-{rc.lower()}-dev"
                        home_gate.REVISION = run_home.REVISION = revision
                        dest = output / rc / f"matrix-{repeat}" / label
                        dest.parent.mkdir(parents=True, exist_ok=True)
                        started = time.monotonic()
                        errors = []
                        try:
                            if kind == "home":
                                errors = run_home.run(provider, workers[rc], dest, seconds, mode, 2, holdout, encrypted, fieldgate, "20ms",
                                                      require_probe_schedule=False)
                            elif kind == "cellular":
                                errors = run_cellular.run(provider, workers[rc], dest, encrypted, "80ms")
                            else:
                                state = run_handover.run(provider, workers[rc], dest, encrypted)
                                if not state["pass"]:
                                    errors = ["handover gate failed"]
                        except Exception as exc:
                            errors = [f"fixture or worker exception: {type(exc).__name__}: {exc}"]
                        raw = dest / "result.json"
                        try:
                            result = json.loads(raw.read_text())
                        except (OSError, ValueError):
                            result = {}
                            errors.append("missing or invalid result.json")
                        actual = (result.get("diagnostics") or {}).get("Revision")
                        if actual != revision:
                            errors.append(f"revision evidence: expected {revision}, got {actual}")
                        row = {"rc": rc, "commit": refs[rc], "matrix": repeat, "case": label,
                               "elapsed_wall_s": time.monotonic() - started, "errors": errors,
                               "passed": not errors, "worker_complete": result.get("success") is True and result.get("stage") == "complete" and actual == revision,
                               "metrics": measured(result, kind)}
                        rows.append(row)
                        write_json(output / "runs.json", rows)
                        write_json(output / "comparison.json", summarize(rows))
                        print(rc, repeat, label, "PASS" if row["passed"] else "FAIL", flush=True)
        finally:
            for tree in worktrees:
                subprocess.run(["git", "-C", str(ROOT), "worktree", "remove", "--force", str(tree)], check=False, stdout=subprocess.DEVNULL)
    return int(len(rows) != plan["total_cases"] or not all(r["passed"] for r in rows))


if __name__ == "__main__":
    p = argparse.ArgumentParser(description=__doc__)
    p.add_argument("output", type=Path)
    p.add_argument("--rc5-ref", help="final compact production cutover commit")
    p.add_argument("--plan-only", action="store_true")
    raise SystemExit(run(p.parse_args()))
