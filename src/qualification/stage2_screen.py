"""Native workload with historical comparisons and the encrypted exit gate."""
import argparse
import collections
import json
import math
from pathlib import Path
import statistics
import subprocess
import tempfile

from home_gate import check, worker_stage
from latency_floor import latency_failures
from run_home import HERE, build, output, run


def distribution(values):
    ok = sorted(x for x in values if type(x) in (float, int) and x > 0 and math.isfinite(x))
    stats = {}
    if ok:
        stats = dict(min=ok[0], median=statistics.median(ok),
                     p95=ok[math.ceil(.95 * len(ok))-1], p99=ok[math.ceil(.99 * len(ok))-1],
                     max=ok[-1])
    return dict(attempts=len(values), replies=len(ok), lost=len(values)-len(ok),
                late=sum(x > 200 for x in ok), **stats)


def path_failure(probe, key):
    # No raw errors or exception text in published evidence.
    code = probe["error"]
    if code not in ("TIMEOUT", "CANCELED", "CAPACITY", "CARRIER_CLOSED", "INVALID_PATH_EVIDENCE",
                    "SERVER_BUSY", "STORAGE_IO", "AUTHENTICATION", "PROTOCOL"):
        code = "UNAVAILABLE"
    return dict(token=probe["token"], path=key, start_ms=probe["since_ms"],
                elapsed_us=probe.get("elapsed_us"), scope=probe["scope"], error=code)


def summarize(data, revision, seconds=15, *, light_cycles=2):
    series = {"idle": data.get("IdleMS") or []}
    app = {"idle": distribution(series["idle"])}
    for i, phase in enumerate(data.get("light") or []):
        key = f"{i+1}_{phase['name']}"
        series[key] = phase["application_ms"]
        app[key] = distribution(series[key])
    for phase in data.get("Phases") or []:
        direction = phase["name"]
        transfer = phase[direction]
        rates = transfer["half_second_mbps"]
        active = rates[:2 * phase["send_seconds"]]
        windows = [sum(active[i:i+20])/20 for i in range(10, len(active)-19)]
        series[direction] = phase["loaded_ms"]
        app[direction] = dict(distribution(series[direction]),
                              mbps=transfer["full_phase_mbps"],
                              verified_bytes=transfer["verified_bytes"],
                              elapsed_s=phase["elapsed_seconds"],
                              minimum_10s_mbps=min(windows, default=None),
                              receiver_mbps=rates)
    series["post_load"] = data.get("AfterMS") or []
    app["post_load"] = distribution(series["post_load"])
    paths = collections.defaultdict(list)
    timeline = []
    path_failures = []
    for name in ("adaptive_samples", "account_samples"):
        for probe in data.get(name) or []:
            key = probe["phase"] + "/" + (probe.get("account") or "adaptive")
            value = None if probe.get("error") else probe.get("rtt_ms")
            if probe.get("error"):
                path_failures.append(path_failure(probe, key))
            paths[key].append(value)
            timeline.append([probe["since_ms"], key, value])
    policies = ("strict", "latency", "exit") if data.get("encrypted_exit") is True else ("strict", "latency")
    failures = {p: check(data, seconds, light_cycles, revision, policy=p) for p in policies}
    diag = data.get("diagnostics") or {}
    session = diag.get("Session") or {}
    return dict(application=app, application_samples_ms=series, granted=data.get("granted_accounts"),
                stage=worker_stage(data), light_cycles=light_cycles, control_readiness=data.get("control_readiness"),
                path_failures=path_failures,
                path_samples_ms=sorted(timeline, key=lambda row: row[0]),
                client_at_end={k: v for k, v in session.items()
                               if k.startswith(("bulk_", "home_pacing_", "relative_queue_"))
                               and isinstance(v, (int, float, bool))}, paths={k: distribution(v) for k, v in paths.items()},
                failed_checks=failures, startup_ms=data.get("startup_ms"),
                path_counters={k: v for k, v in data.items() if k.startswith("path_probe_")},
                provider=(data.get("Provider") or {}).get("append_by_class"),
                tcp=diag.get("QualificationAppTCP"))


def passed(report):
    if report["latency_failures"] or report.get("evidence_failures"):
        return False
    failures = report["failed_checks"]
    if report["requested_exit"]:
        return report["encrypted_exit"] is True and failures.get("exit") == []
    # Direct is a control. Its historical verdict cannot qualify the exit.
    return report["encrypted_exit"] is False and (failures.get("strict") == [] or failures.get("latency") == [])


def screen(data, identity, issues, revision, seconds, mode, holdout, encrypted, delay):
    report = summarize(data, revision, seconds)
    report.update(identity=identity, historical_screen=issues, seconds=seconds,
                  mode=mode, holdout=holdout, exit_rtt_ms=data.get("exit_rtt_ms", 0),
                  encrypted_exit=data.get("encrypted_exit"), requested_exit=encrypted)
    report["identity"]["revision"] = (data.get("diagnostics") or {}).get("Revision")
    # Keep baseline completeness independent of historical performance targets.
    errors = check(data, seconds, 2, revision, policy="evidence")
    errors.extend(issue for issue in issues if issue.startswith("worker exit "))
    if data.get("encrypted_exit") is not encrypted:
        errors.append("missing or mismatched exit fixture evidence")
    if report["exit_rtt_ms"] != delay:
        errors.append("missing or mismatched exit RTT setting")
    if identity["dirty"]:
        errors.append("uncommitted source changes")
    report["evidence_failures"] = errors
    report["latency_failures"] = latency_failures(report)
    report["exit_gate_passed"] = encrypted and passed(report)
    return report


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("out", type=Path)
    parser.add_argument("--expected-revision", required=True)
    parser.add_argument("--encrypted-exit", action="store_true")
    parser.add_argument("--seconds", type=int, choices=[15, 60], default=15)
    parser.add_argument("--mode", choices=["plus", "minus"], default="minus")
    parser.add_argument("--holdout", action="store_true", help="apply the separate provider delay profile")
    parser.add_argument("--exit-rtt-ms", type=int, help="added relay RTT in ms, default 21 with encrypted exit")
    opt = parser.parse_args()
    if opt.exit_rtt_ms is None:
        opt.exit_rtt_ms = 21 if opt.encrypted_exit else 0
    if not 0 <= opt.exit_rtt_ms <= 500 or (opt.exit_rtt_ms and not opt.encrypted_exit):
        parser.error("relay delay requires --encrypted-exit and 0 to 500 ms")
    opt.out.mkdir(exist_ok=False, parents=True)
    with tempfile.TemporaryDirectory() as work:
        provider, worker = (Path(work) / n for n in ("provider", "worker"))
        identity = dict(source=subprocess.check_output(["git", "rev-parse", "HEAD"], cwd=HERE,
                                                       text=True).strip(),
                        dirty=bool(subprocess.check_output(["git", "status", "--porcelain"], cwd=HERE)),
                        provider=build("provider", provider), worker=build("worker", worker))
        dest = Path(work) / "trial"
        issues = run(provider, worker, dest, opt.seconds, opt.mode, 2, opt.holdout,
                     encrypted=opt.encrypted_exit, exit_rtt_ms=opt.exit_rtt_ms,
                     account_ceiling=8, expected_revision=opt.expected_revision)
        data = json.loads((dest / "result.json").read_text())
        report = screen(data, identity, issues, opt.expected_revision, opt.seconds, opt.mode,
                        opt.holdout, opt.encrypted_exit, opt.exit_rtt_ms)
        output(opt.out / "screen.json", report)
        print(identity, "encrypted_exit", data.get("encrypted_exit"), "exit_rtt_ms", report["exit_rtt_ms"])
        for phase in ("idle", "download", "upload", "post_load"):
            print(phase, {k: v for k, v in report["application"].get(phase, {}).items()
                          if k != "receiver_mbps"})
        print("Adaptive", json.dumps({k: v for k, v in report["paths"].items() if k.endswith("/adaptive")}))
        print(report["path_counters"], report["evidence_failures"])
        for policy, misses in report["failed_checks"].items():
            print(policy, len(misses), "failures", misses[:10])
        return int(not passed(report))


if __name__ == "__main__":
    raise SystemExit(main())
