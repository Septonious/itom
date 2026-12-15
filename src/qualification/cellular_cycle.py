"""Diagnostic-only paired cellular collapse/recovery on the local native-TUN fixture."""
import argparse
import json
import math
import os
from pathlib import Path
import re
import subprocess
import tempfile

from compare_native import ROOT, build_worker, git, verify
from home_gate import worker_stage
from run_home import build, output, run
from stage2_screen import distribution


LINK = {"step_ms": 3000, "states": [
    {"down_mbps": 20, "up_mbps": 10, "raw_rtt_ms": 30},
    {"down_mbps": 1, "up_mbps": 1, "raw_rtt_ms": 200},
    {"down_mbps": 20, "up_mbps": 10, "raw_rtt_ms": 50},
]}
DIRECTIONS = ("download", "upload")


def capacity_bits(begin, end, origin, direction):
    """Integral in bits, from local wall timestamps in ms shared by both processes."""
    if any(type(x) is not int or x <= 0 for x in (begin, end, origin)) or begin >= end:
        raise ValueError("invalid transfer clock")
    key = {"upload": "up_mbps", "download": "down_mbps"}[direction]
    rates = [row[key] for row in LINK["states"]]
    step = LINK["step_ms"]

    def cumulative(at):
        elapsed = at - origin
        if elapsed < 0:
            return elapsed * rates[0] * 1000  # stable startup path
        cycles, rem = divmod(elapsed, step * len(rates))
        total = cycles * step * sum(rates)
        for rate in rates:
            span = min(step, rem)
            total += span * rate
            rem -= span
        return total * 1000

    return cumulative(end) - cumulative(begin)


def receiver(phase, origin, seconds, timeout=None):
    name = phase["name"]
    row = phase[name]
    count, buckets = row["verified_bytes"], row["half_second_mbps"]
    begin, end, elapsed = phase["phase_started_ms"], phase["phase_completed_ms"], phase["elapsed_seconds"]
    if (phase["success"] is not True or phase["send_seconds"] != seconds or phase["streams"] != 8
            or type(elapsed) not in (int, float) or not math.isfinite(elapsed)
            or elapsed < seconds - .002 or abs((end - begin) / 1000 - elapsed) > .002):
        raise ValueError("mismatched transfer duration or stream contract")
    if (type(count) is not int or count <= 0 or len(buckets) < 2 * seconds
            or len(buckets) > math.floor(2 * elapsed) + 1
            or any(type(x) not in (float, int) or not math.isfinite(x) or x < 0 for x in buckets)
            or not math.isclose(sum(buckets) * 62500, count, abs_tol=.5, rel_tol=0)):
        raise ValueError("receiver byte or bucket mismatch")
    aborted, completed = phase["deadline_aborted_downloads"], phase["completed_downloads"]
    if (type(aborted) is not int or type(completed) is not int or min(aborted, completed) < 0
            or aborted + completed != (8 if name == "download" else 0)
            or name == "download" and count < 8 * (128 << 10)):
        raise ValueError("incomplete timed stream accounting")
    bps = 8 * count / elapsed
    if not math.isclose(bps / 1e6, row["full_phase_mbps"], rel_tol=1e-10):
        raise ValueError("inconsistent full-phase goodput")
    bits = capacity_bits(begin, end, origin, name)
    efficiency = 8 * count / bits
    if begin + seconds * 1000 - max(begin, origin) < LINK["step_ms"] * len(LINK["states"]):
        raise ValueError("send interval lacks a complete capacity cycle")
    # Buckets reflect delivery to the application, which can bunch up after
    # a stall. Check cumulative bytes available since this transfer began,
    # never impose instantaneous wire speed on one receiver bucket. Allow
    # 1 ms at each timestamp for the provider/worker UnixMilli truncation.
    seen_bits = 0
    for i, rate in enumerate(buckets, 1):
        seen_bits += rate * 500_000
        cutoff = min(end, begin + 500 * i)
        if seen_bits > capacity_bits(begin-1, cutoff+1, origin, name) + 4:
            raise ValueError("received bytes exceed cumulative directional wire service")
    samples = phase.get("loaded_ms") or []
    loaded = distribution(samples)
    if loaded["lost"] or any(x > 3000 for x in samples):
        raise ValueError("invalid loaded RTT sample or deadline")
    if timeout is None:
        coverage_ms = seconds * 1000
    else:
        coverage_ms = timeout["started_after_ms"]
        if coverage_ms > elapsed * 1000 + 250:
            raise ValueError("loaded timeout outside transfer")
    if (sum(max(250, x) for x in samples) + 250 < coverage_ms
            or len(samples) > math.floor(elapsed * 4) + 1
            or not samples and timeout is None):
        raise ValueError("incomplete or inconsistent loaded RTT coverage")
    return dict(verified_bytes=count, receiver_mbps=bps/1e6, elapsed_s=elapsed,
                phase_start_offset_ms=begin-origin, phase_end_offset_ms=end-origin,
                modeled_wire_capacity_bits=bits, modeled_average_mbps=bits/elapsed/1e6,
                efficiency_vs_modeled_link=efficiency, at_least_70pct=efficiency >= .70 if timeout is None else None,
                loaded_rtt_ms=loaded if timeout is None else None, observed_replies_rtt_ms=loaded, aborted_downloads=aborted, completed_downloads=completed)


def summarize(data, link, revision, seconds, encrypted):
    if (link != LINK or (data.get("diagnostics") or {}).get("Revision") != revision
            or data.get("encrypted_exit") is not encrypted or data.get("exit_rtt_ms", 0) != 0
            or data.get("configured_accounts") != 4 or data.get("granted_accounts") != ["a01", "a02", "a03", "a04"]):
        raise ValueError("mismatched link, transport identity, grant or route")
    issues = []
    stage = worker_stage(data)
    failed = data.get("success") is not True or stage != "complete"
    origin = (data.get("Provider") or {}).get("cellular_cycle_start_ms")
    phases = {}
    raw = data.get("Phases") or []
    names = [p["name"] for p in raw]
    if names != list(DIRECTIONS):
        issues.append("incomplete or unexpected transfer sequence")
    for previous, current in zip(raw, raw[1:]):
        if current["phase_started_ms"] < previous["phase_completed_ms"]:
            issues.append("overlapping transfer windows")
    if raw and (type(origin) is not int or origin <= 0 or origin >= raw[0]["phase_completed_ms"]):
        issues.append("invalid cellular cycle origin")
    timeouts = {}
    failures = []
    for event in data.get("cellular_echo_timeouts") or []:
        name, start, duration = event.get("phase"), event.get("started_after_ms"), event.get("elapsed_ms")
        if (name not in DIRECTIONS or name in timeouts or type(start) is not int or start < 0
                or type(duration) is not int or duration < 2999):
            issues.append("invalid timeout evidence")
            continue
        timeouts[name] = dict(phase=name, operation="loaded_echo", reason="deadline",
                              deadline_ms=3000, started_after_ms=start, elapsed_ms=duration)
        failures.append(timeouts[name])
        issues.append(f"{name}: loaded echo reached the 3 s deadline")
    # Older captures abort immediately. Identify only known stage/operation
    # combinations; a transport error can include private paths or endpoints.
    if failed and not timeouts:
        err = data.get("error")
        if stage in DIRECTIONS and isinstance(err, str) and err.startswith("loaded ping:"):
            reason = "deadline" if "i/o timeout" in err or "deadline exceeded" in err else "failed"
            failures.append(dict(phase=stage, operation="loaded_echo", reason=reason))
            issues.append(f"{stage}: loaded echo {reason}")
    if failed:
        issues.append("worker did not complete successfully")
    elif timeouts:
        issues.append("worker claimed success after a loaded echo timeout")
    aggregate = data.get("LoadedMS") or []
    prefix = [x for p in raw for x in p.get("loaded_ms") or []]
    # An aborted in-progress phase can leave a tail of successful replies
    # in the aggregate. Completed phase arrays must still be its exact prefix.
    partial = failed and stage in DIRECTIONS and stage not in names and names == list(DIRECTIONS[:len(names)])
    if (aggregate[:len(prefix)] != prefix or not partial and aggregate != prefix
            or any(type(x) not in (int, float) or not 0 < x <= 3000 for x in aggregate)):
        issues.append("loaded RTT aggregate disagrees with directional evidence")
    if partial and failures and "started_after_ms" not in failures[-1]:
        failures[-1]["replies_before_failure"] = len(aggregate) - len(prefix)
    for p in raw:
        name = p["name"]
        if name in DIRECTIONS and name not in phases:
            try:
                phases[name] = receiver(p, origin, seconds, timeouts.get(name))
            except (TypeError, KeyError, ValueError, OverflowError) as err:
                issues.append(f"{name}: {err}")
    idle = distribution(data.get("IdleMS") or [])
    after = distribution(data.get("AfterMS") or [])
    if any(s["replies"] != 24 or s["lost"] or s["max"] > 3000 for s in (idle, after)):
        issues.append("incomplete idle or post-load RTT")
    if issues:
        for phase in phases.values():
            phase["at_least_70pct"] = None
    return dict(issues=issues, failures=failures, stage=stage, startup_ms=data.get("startup_ms"),
                raw_link=link, cycle_start_ms=origin, idle_rtt_ms=idle, post_rtt_ms=after,
                phases=phases)


def main(argv=None):
    ap = argparse.ArgumentParser(description=__doc__)
    ap.add_argument("out", type=Path)
    ap.add_argument("--fixture-sha", required=True, help="exact clean commit containing provider and worker harness")
    for label in ("reference", "candidate"):
        ap.add_argument("--"+label, type=Path, required=True, help="clean transport checkout")
        ap.add_argument("--"+label+"-sha", required=True)
        ap.add_argument("--"+label+"-revision", required=True, help="expected runtime Revision")
    ap.add_argument("--account-mode", required=True, choices=["fixed-four"])
    ap.add_argument("--order", required=True, choices=["reference-first", "candidate-first"])
    ap.add_argument("--seconds", choices=[15, 60], type=int, default=15)
    ap.add_argument("--encrypted-exit", action="store_true")
    args = ap.parse_args(argv)
    roots = {"reference": args.reference.resolve(), "candidate": args.candidate.resolve()}
    shas = {"reference": args.reference_sha, "candidate": args.candidate_sha}
    if not all(re.fullmatch(r"[0-9a-f]{40}", x) for x in (*shas.values(), args.fixture_sha)):
        ap.error("pin full 40-character commit IDs")
    revisions = {"reference": args.reference_revision, "candidate": args.candidate_revision}
    os.environ.update(GOWORK="off", GOFLAGS="", GOTOOLCHAIN="local", GOPROXY="off")
    verify(ROOT, args.fixture_sha)
    for label, root in roots.items():
        verify(root, shas[label])
    out = args.out.resolve()
    out.mkdir(parents=True, exist_ok=False)
    order = list(roots) if args.order == "reference-first" else list(reversed(roots))
    report = dict(diagnostic_only=True, account_mode=args.account_mode, fixture_source=args.fixture_sha,
                  fixture_tree=git(ROOT, "rev-parse", "HEAD:src/qualification"), transport_sources=shas,
                  revisions=revisions, encrypted_exit=args.encrypted_exit, seconds=args.seconds,
                  order=order, runs={}, issues=["incomplete comparison"])
    manifest = out / "comparison.json"
    output(manifest, report)
    with tempfile.TemporaryDirectory() as name:
        work = Path(name)
        provider = work / "provider"
        report["provider_sha256"] = build("provider", provider)
        for label in order:
            worker_hash = build_worker(work / label, roots[label])
            verify(roots[label], shas[label])
            tag = revisions[label]
            dest = out / label
            report["runs"][label] = {"worker_sha256": worker_hash, "issues": ["incomplete run"]}
            output(manifest, report)
            try:
                issues = run(provider, work / label / "worker", dest, args.seconds, "plus", 0, False,
                             encrypted=args.encrypted_exit, profile="mobile", diagnostic=True, fixed_accounts=4,
                             expected_revision=tag, mobile_trial="timed", cellular_cycle=True)
                row = summarize(json.loads((dest / "result.json").read_text()),
                                json.loads((dest / "cellular-link.json").read_text()), tag,
                                args.seconds, args.encrypted_exit)
                row["issues"] += [s for s in issues if s not in row["issues"]]
            except (OSError, KeyError, TypeError, ValueError, subprocess.SubprocessError, RuntimeError) as err:
                # The raw results and worker log remain private, including on failure.
                row = {"issues": ["invalid or incomplete run (" + type(err).__name__ + ")"]}
            report["runs"][label].update(row)
            output(manifest, report)
    verify(ROOT, args.fixture_sha)
    report["issues"] = [f"{label}: {issue}" for label in order for issue in report["runs"][label]["issues"]]
    if not report["issues"]:
        report["candidate_minus_reference"] = {
            d: {k: report["runs"]["candidate"]["phases"][d][k] - report["runs"]["reference"]["phases"][d][k]
                for k in ("receiver_mbps", "efficiency_vs_modeled_link")} for d in DIRECTIONS
        }
    output(manifest, report)
    print(manifest, report["issues"], flush=True)
    return int(bool(report["issues"]))


if __name__ == "__main__":
    raise SystemExit(main())
