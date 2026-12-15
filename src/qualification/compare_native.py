"""Measure a candidate and both historical transports on one native fixture."""
import argparse
from collections import defaultdict
import hashlib
import json
import math
import os
from pathlib import Path
import re
import shutil
import subprocess
import tempfile

import replay_home
from home_gate import ALL_IDS, BURSTS, observation_failures
from latency_floor import latency_failures
from run_home import CELLULAR_CAP, CUSTOM, HERE, OBSERVED, build, observed_profile, output, paired_mapping, read_field_profile, run
from stage2_screen import distribution, passed, screen

ROOT = HERE.parents[1]
TIMINGS = ("direct", "exit", "rc16-a", "rc16-b", "rc22-home", "rc22-cell")
CONTROLS = {
    "rc17": "be9ee8cf56d425053d15997ed81d883e8f5fc857",
    "rc18": "d70f19e09315e9c2dd3c6f3d4332b1d255eeed5d",
}
BASE = {"idle", "download", "upload", "post_load"}
LIGHT = [f"{phase}_{rate}k" for rate in BURSTS for phase in ("burst", "idle_after")]
PHASES = BASE | {f"{i}_{name}" for i, name in enumerate(LIGHT * 2, 1)}


def check_receiver(row, seconds):
    size, elapsed, rates = row["verified_bytes"], row["elapsed_s"], row["receiver_mbps"]
    if (type(size) is not int or size <= 0 or elapsed < seconds or not math.isfinite(elapsed)
            or not 2 * seconds <= len(rates) <= 2 * elapsed + 1
            or any(type(r) not in (int, float) or not math.isfinite(r) or r < 0 for r in rates)
            or not math.isclose(sum(rates) * 62500, size, rel_tol=0, abs_tol=.5)):
        raise ValueError("invalid verified transfer or receiver buckets")
    rate = 8 * size / elapsed / 1e6
    minimum = min(sum(rates[i:i+20])/20 for i in range(10, seconds * 2 - 19))
    if (not math.isclose(row["mbps"], rate, rel_tol=1e-12)
            or row["minimum_10s_mbps"] != minimum):
        raise ValueError("inconsistent throughput summary")
    return min(minimum, rate) >= 100 and any(min(rates[i:i+4]) >= 100 for i in range(7))


def profile_metadata(timing, field_profile):
    """Derive the expected metadata from the input, independently of all three reports."""
    version, idle = observed_profile(timing, field_profile)
    if field_profile is None:
        return {}
    return dict(field_profile_sha256=hashlib.sha256(field_profile).hexdigest(),
                field_profile_version=version, idle_seconds=idle)


def check_mixed(report, full, timing, profile):
    """A mixed replay must deliver the side workloads as well as native transfers."""
    if (report["dynamic"] is not False or report["early_visible"] is not False
            or report["field_mix"] != ("exit" if full else "direct") or report["tail_source"] != timing
            or report["profile"] != (timing if timing in OBSERVED else "rc5-tail")
            or report["mapping"] != paired_mapping(timing)
            or report["client_cap_mbps"] != CELLULAR_CAP.get(timing, 500)
            or report["identity"].get("exit_rtt_ms", 0) != report["exit_rtt_ms"]
            or report["replay_exit"] != 0 or report["issues"] != [] or report["latency_failures"] != []
            or not report["client"] or not report["server"] or latency_failures(report)):
        raise ValueError("mixed replay incomplete, unhealthy or mismatched")
    for key in ("field_profile_sha256", "field_profile_version"):
        if (key in report["identity"]) != bool(profile) or report["identity"].get(key) != profile.get(key):
            raise ValueError("unexpected field profile")
    if profile and (type(report["idle_seconds"]) not in (int, float)
                    or report["idle_seconds"] != profile["idle_seconds"]):
        raise ValueError("unexpected field observation duration")
    version = profile.get("field_profile_version")
    required = {"TAIL_PHONE", "TAIL_SERVER"}
    if timing in OBSERVED:
        required.update(("FETCH_PHONE", "FETCH_SERVER"))
    if version in ("rc16-250ms", "rc18-250ms"):
        required.update(("DATA_TAG_PHONE", "DATA_TAG_SERVER"))
    if version == "rc18-250ms":
        blocks = report["reader_blocks"]
        if (set(blocks) != {"STALL_CONTROL_PHONE", "STALL_CONTROL_SERVER", "STALL_DATA_PHONE", "STALL_DATA_SERVER"}
                or any(type(n) is not int or n < 0 for n in blocks.values()) or not any(blocks.values())):
            raise ValueError("incomplete paired reader stall evidence")
    elif "reader_blocks" in report:
        raise ValueError("unexpected paired reader stall evidence")
    if (set(report["tail_samples"]) != required
            or any(type(n) is not int or n <= 0 for n in report["tail_samples"].values())):
        raise ValueError("incomplete paired provider service")
    opening = report["opening_samples_ms"]
    if len(opening) != 32 or distribution(opening) != report["opening_waves"]:
        raise ValueError("incomplete TLS opening waves")
    for direction, count in (("download", 1350), ("upload", 720)):
        values = report["udp_ms"][direction]
        if len(values) != count or distribution(values) != report["udp"][direction]:
            raise ValueError("incomplete UDP train")


def tails(report, source, revision, full, seconds, mode, holdout, errors, timing, profile):
    """Check a native screen or mixed diagnostic against its requested workload."""
    mixed = timing is not None
    ident = report["identity"]
    if (ident["dirty"] is not False or ident["source"] != source or ident["revision"] != revision
            or not re.fullmatch("[0-9a-f]{40}", ident["fixture"])
            or not all(re.fullmatch("[0-9a-f]{64}", ident[k]) for k in ("provider", "worker"))):
        raise ValueError("dirty or unexpected source, fixture or binary")
    if (report.get("diagnostic_only", False) is not mixed or report["evidence_failures"] != []
            or report["stage"] != "complete"
            or report["path_failures"] != [] or report["light_cycles"] != (0 if mixed else 2)
            or report["encrypted_exit"] is not full or report["requested_exit"] is not full
            or report["exit_rtt_ms"] != (21 if full else 0) or report["seconds"] != seconds
            or report["mode"] != mode or report["holdout"] is not holdout):
        raise ValueError("incomplete or mismatched native evidence")
    if mixed:
        check_mixed(report, full, timing, profile)
    else:
        policies = {"strict", "latency", "exit"} if full else {"strict", "latency"}
        checks = report["failed_checks"]
        if (set(checks) != policies or any(type(checks[k]) is not list for k in policies)
                or type(report["latency_failures"]) is not list
                or type(report["historical_screen"]) is not list
                or any(not isinstance(issue, str) or issue.startswith("worker exit ")
                       for issue in report["historical_screen"])):
            raise ValueError("missing native verdicts")
    if any(type(report["tcp"][k]) is not int or report["tcp"][k] <= 0
           for k in ("segments_sent", "segments_received")):
        raise ValueError("missing TCP evidence")
    readiness = report["control_readiness"]
    if (type(readiness["count"]) is not int or readiness["count"] != 15
            or type(readiness["wait_ms"]) is not int
            or not 0 <= readiness["wait_ms"] <= 45000):
        raise ValueError("incomplete server CONTROL reader readiness")
    accounts = report["granted"]
    if len(accounts) != 8 or len(set(accounts) & set(ALL_IDS)) != 8:
        raise ValueError("invalid native grant")
    counts = report["path_counters"]
    if (counts["path_probe_capture"] != "production_mail_exit_v1" or counts["path_probe_dropped"] != 0
            or any(type(counts[k]) is not int or counts[k] < 0
                   for k in ("path_probe_skipped_adaptive", "path_probe_skipped_pinned"))):
        raise ValueError("invalid probe capture")
    paths, starts = defaultdict(list), defaultdict(list)
    for start, key, value in report["path_samples_ms"]:
        if type(start) is not int or start < 0:
            raise ValueError("invalid probe start")
        paths[key].append(value)
        if key.endswith("/adaptive"):
            starts[key.removesuffix("/adaptive")].append(start)
    phases = BASE if mixed else PHASES
    required = {phase + "/adaptive" for phase in phases}
    for phase in BASE if mixed else BASE | set(LIGHT):
        required.update(f"{phase}/{who}" for who in accounts)
    app = report["application_samples_ms"]
    omissions = observation_failures(seconds, app, starts, counts["path_probe_skipped_adaptive"],
                                     profile.get("idle_seconds", OBSERVED.get(timing, 0)))
    if omissions:
        raise ValueError(", ".join(omissions))
    enforce = full and source not in CONTROLS.values() and timing not in CELLULAR_CAP
    for direction in ("download", "upload"):
        if not check_receiver(report["application"][direction], seconds) and enforce:
            errors.append(f"{direction} failed exit rate, window or ramp")
    result = {}
    for group, rows, expected in (("application", app, phases), ("paths", paths, required)):
        if set(rows) != expected or set(report[group]) != expected:
            raise ValueError(f"{group} incomplete or unexpected phases")
        for key, values in rows.items():
            raw = distribution(values)
            if (not raw["replies"] or raw["lost"]
                    or any(report[group][key][k] != v for k, v in raw.items())):
                raise ValueError(f"{group}/{key} missing, lost or inconsistent RTT")
            pinned = group == "paths" and not key.endswith("/adaptive")
            if enforce and (raw["median"] > (400 if pinned else 150)
                            or not pinned and raw["p95"] >= 200):
                errors.append(f"{group}/{key} failed exit latency")
            result[f"{group}/{key}"] = (raw["p95"], raw["replies"])
    return result


def compare(reports, candidate, revision, route, seconds, mode="minus", holdout=False):
    """Only native screens can return a native verdict."""
    return paired(reports, candidate, revision, route, seconds, mode, holdout, None)


def diagnostic(reports, route, timing, candidate, revision, field_profile=None):
    """Mixed replays have no light workload and cannot qualify an RC."""
    if timing not in (*TIMINGS, *CUSTOM):
        raise ValueError("unknown replay timing")
    return paired(reports, candidate, revision, route, 15, "plus", False, timing, field_profile)


def paired(reports, candidate, revision, route, seconds, mode, holdout, timing, field_profile=None):
    mixed = timing is not None
    verdict = dict(route=route, seconds=seconds, mode=mode, holdout=holdout, diagnostic_only=mixed,
                   failures=[], p95_ms={}, p95_increases=[])
    if mixed:
        verdict.update(timing=timing, client_cap_mbps=CELLULAR_CAP.get(timing, 500),
                       home_exit_failures={}, home_thresholds_applied=route == "full" and timing not in CELLULAR_CAP)
    errors = verdict["failures"]
    try:
        profile = profile_metadata(timing, field_profile)
    except ValueError:
        errors.append("invalid or mismatched field profile")
        return verdict
    verdict.update(profile)
    sources = {"candidate": candidate, **CONTROLS}
    if (set(reports) != set(sources) or len(set(sources.values())) != 3
            or not re.fullmatch("[0-9a-f]{40}", candidate) or not revision
            or route not in ("full", "direct") or seconds not in (15, 60)
            or mode not in ("minus", "plus") or type(holdout) is not bool):
        errors.append("expected one candidate and both pinned controls on a matched workload")
        return verdict
    trial = reports["candidate"]
    full = route == "full"
    measures = {}
    for label, source in sources.items():
        report = reports[label]
        try:
            expected = revision if label == "candidate" else "itom-2-0-" + label
            if mixed and full:
                misses = report["exit_diagnostic_failures"]
                if not isinstance(misses, list):
                    raise ValueError("missing exit assessment")
                verdict["home_exit_failures"][label] = misses
                if label == "candidate" and verdict["home_thresholds_applied"]:
                    errors.extend(f"{label} {issue}" for issue in misses)
            if (any(report["identity"][k] != trial["identity"][k] for k in ("fixture", "provider"))
                    or report["granted"] != trial["granted"]):
                raise ValueError("fixture, provider or grant mismatch")
            rows = tails(report, source, expected, full, seconds, mode, holdout, errors, timing, profile)
            if not mixed:
                if report["exit_gate_passed"] is not (full and passed(report)):
                    raise ValueError("inconsistent native verdict")
                if label == "candidate" and not passed(report):
                    errors.append(f"{route} native screen failed")
                    for gate in (("exit",) if full else ("strict", "latency")):
                        for failure in report["failed_checks"].get(gate, []):
                            errors.append(f"{route} {gate} — {failure}")
            measures[label] = rows
        except (KeyError, TypeError, ValueError, OverflowError, AttributeError) as err:
            errors.append(f"{label} invalid evidence: {err}")
    if len(measures) == len(sources):
        compare_tails(verdict, measures)
    return verdict


def compare_tails(verdict, measures):
    if any(rows.keys() != measures["candidate"].keys() for rows in measures.values()):
        verdict["failures"].append("different measurement series")
        return
    for key in sorted(measures["candidate"]):
        row = {label: series[key][0] for label, series in measures.items()}
        verdict["p95_ms"][key] = row
        for label in CONTROLS:
            if row["candidate"] <= row[label]:
                continue
            if verdict["route"] == "full" and (key.startswith("application/") or key.endswith("/adaptive")):
                verdict["failures"].append(f"{key} p95 {row['candidate']} ms worse than {label} {row[label]} ms")
            else:
                verdict["p95_increases"].append(dict(
                    series=key, control=label, candidate_ms=row["candidate"], control_ms=row[label],
                    candidate_samples=measures["candidate"][key][1], control_samples=measures[label][key][1]))


def git(root, *args):
    return subprocess.check_output(["git", *args], cwd=root, text=True).strip()


def verify(root, source):
    if (git(root, "rev-parse", "HEAD") != source or git(root, "status", "--porcelain")
            or Path(git(root, "rev-parse", "--show-toplevel")) != root):
        raise ValueError(f"expected a clean checkout of {source}")


def build_worker(work, root):
    # Resolve all local go.mod replacements against the selected transport.
    # Neither the candidate nor a baseline checkout is overwritten.
    module = work / "src/qualification"
    shutil.copytree(HERE, module)
    for name in ("engine", "src/core", "src/mailstream", "src/native", "src/multidns"):
        (work / name).symlink_to(root / name, target_is_directory=True)
    return build("worker", work / "worker", module=module)


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("out", type=Path)
    parser.add_argument("--candidate", required=True, help="exact clean candidate commit")
    parser.add_argument("--revision", required=True, help="expected transport marker")
    for label in CONTROLS:
        parser.add_argument("--" + label, type=Path, required=True)
    parser.add_argument("--route", choices=("direct", "full"), required=True)
    workload = parser.add_mutually_exclusive_group(required=True)
    workload.add_argument("--seconds", choices=(15, 60), type=int)
    workload.add_argument("--replay", choices=(*TIMINGS, *CUSTOM),
                          help="mixed diagnostic only, never a native screen")
    parser.add_argument("--field-profile", type=Path, help="local paired timing CSV for rc8-home or rc8-cell")
    parser.add_argument("--mode", choices=("minus", "plus"), default="minus")
    parser.add_argument("--holdout", action="store_true")
    parser.add_argument("--reverse", action="store_true", help="repeat in RC18, candidate, RC17 order")
    args = parser.parse_args()
    if args.replay and (args.mode != "minus" or args.holdout):
        parser.error("mode and holdout apply to native screens only")
    if (args.replay in CUSTOM) != bool(args.field_profile):
        parser.error("--field-profile requires rc8-home or rc8-cell and vice versa")
    try:
        field_profile = read_field_profile(args.field_profile) if args.field_profile else None
        profile = profile_metadata(args.replay, field_profile)
    except (OSError, ValueError):
        parser.error("expected a valid paired field profile up to 1 MiB")
    args.out.mkdir(exist_ok=False, parents=True)
    roots = dict(rc17=args.rc17.resolve(), candidate=ROOT, rc18=args.rc18.resolve())
    if args.reverse:
        roots = dict(reversed(roots.items()))
    order = []
    sources = dict(candidate=args.candidate, **CONTROLS)
    os.environ.update(GOWORK="off", GOFLAGS="", GOTOOLCHAIN="local", GOPROXY="off")
    # Keep a bounded, public record even if a worker fails before producing JSON.
    # Never include raw exception text, process arguments, logs or credentials.
    manifest = args.out / "comparison.json"
    failures, reports = {}, {}

    def progress(label, phase):
        output(manifest, dict(sources=sources, order=order, route=args.route, seconds=args.seconds or 15,
                              timing=args.replay, diagnostic_only=bool(args.replay),
                              active=label, phase=phase, failures=["incomplete trial"], interrupted=failures, **profile))

    def failed(label, phase, err):
        record = dict(source=sources[label], phase=phase, error=type(err).__name__)
        if isinstance(err, subprocess.CalledProcessError):
            record["exit"] = err.returncode
        failures[label] = record
        output(args.out / label / "failure.json", record)
        print(label, record, flush=True)

    for label, root in roots.items():
        (args.out / label).mkdir()
        progress(label, "source")
        try:
            verify(root, sources[label])
        except (ValueError, OSError, subprocess.SubprocessError) as err:
            failed(label, "source", err)

    full = args.route == "full"
    delay = 21 if full else 0
    with tempfile.TemporaryDirectory() as tmp:
        if "candidate" not in failures:
            progress("candidate", "fixture")
            try:
                fixture = git(ROOT, "rev-parse", "HEAD:src/qualification")
                provider = Path(tmp) / "provider"
                digest = build("provider", provider)
            except (ValueError, OSError, subprocess.SubprocessError) as err:
                failed("candidate", "fixture", err)
        if "candidate" in failures:
            progress("candidate", "unavailable fixture")
            return 1
        for label, root in roots.items():
            if label in failures:
                continue
            work = Path(tmp) / label
            revision = args.revision if label == "candidate" else "itom-2-0-" + label
            phase = "worker build"
            progress(label, phase)
            try:
                identity = dict(source=sources[label], dirty=False, fixture=fixture, provider=digest,
                                worker=build_worker(work, root))
                print(label, identity, flush=True)
                dest = work / "trial"
                phase = "mixed replay" if args.replay else "native trial"
                order.append(label)
                progress(label, phase)
                if args.replay:
                    status = replay_home.main(
                        [str(dest), "--revision", revision, "--field-mix", "exit" if full else "direct",
                         "--field-tail", "--tail-source", args.replay, "--exit-rtt-ms", str(delay)],
                        prebuilt=(provider, work / "worker", identity),
                        **({"field_profile": field_profile} if field_profile is not None else {}))
                    phase = "replay evidence"
                    report = json.loads((dest / "replay.json").read_text())
                    report["replay_exit"] = status
                    output(args.out / label / "replay.json", report)
                else:
                    issues = run(provider, work / "worker", dest, args.seconds, args.mode, 2, args.holdout,
                                 encrypted=full, exit_rtt_ms=delay, account_ceiling=8,
                                 expected_revision=revision, paired=True)
                    phase = "native evidence"
                    data = json.loads((dest / "result.json").read_text())
                    report = screen(data, identity, issues, revision, args.seconds, args.mode, args.holdout, full, delay)
                    output(args.out / label / "screen.json", report)
                reports[label] = report
            except (OSError, RuntimeError, ValueError, KeyError, TypeError, AttributeError,
                    IndexError, OverflowError, subprocess.SubprocessError) as err:
                failed(label, phase, err)

    for label, root in roots.items():
        if label not in reports:
            continue
        try:
            verify(root, sources[label])
        except (ValueError, OSError, subprocess.SubprocessError) as err:
            failed(label, "final source check", err)
            del reports[label]
    if args.replay:
        result = diagnostic(reports, args.route, args.replay, args.candidate, args.revision, field_profile)
    else:
        result = compare(reports, args.candidate, args.revision, args.route, args.seconds, args.mode, args.holdout)
    result.update(sources=sources, order=order, interrupted=failures)
    output(manifest, result)
    print(json.dumps(result, indent=2))
    return int(bool(result["failures"] or failures))


if __name__ == "__main__":
    raise SystemExit(main())
