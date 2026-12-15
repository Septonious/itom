"""Encrypted RC3 home sensitivity run. Never substitutes for stage2_screen."""
import argparse
import hashlib
import json
import os
from pathlib import Path
import subprocess
import tempfile

from home_gate import check
from latency_floor import latency_failures
from run_home import CELLULAR_CAP, CUSTOM, OBSERVED, HERE, build, observed_profile, output, paired_mapping, read_field_profile, run
from stage2_screen import distribution, summarize


def server_samples(directory, phases):
    """Retain bounded numeric evidence only. Grant can change after bootstrap."""
    out = []
    first = phases[0]['phase_started_ms'] if phases else None
    paths = sorted(directory.glob('candidate-server-trace.jsonl*'), reverse=True)
    for path in paths:
        for line in path.read_text().splitlines():
            row = json.loads(line)
            if row['Event'] != 'runtime' or not row.get('Session'):
                continue
            if first is None:
                first = row['SampledAtMS']
            sample = dict(ms=row['SampledAtMS']-first)
            for section, fields in (
                ('Mail', ('allocated_accounts', 'ready_accounts', 'grant_changing')),
                ('Session', ('bulk_receipt_rtt_ms', 'bulk_saturated_round_rtt_ms',
                             'bulk_pacing_bytes_per_second', 'bulk_delivery_bytes_per_second',
                             'delivery_window_bytes', 'delivery_flight_bytes', 'pending_bytes', 'pending_packets',
                             'bulk_pacing_deferrals', 'interactive_queue_limited', 'receipt_recovery_probes',
                             'relative_queue_guard_activations', 'retransmissions')),
            ):
                for key in fields:
                    value = row[section].get(key)
                    if isinstance(value, (int, float)):
                        sample[key] = value
            out.append(sample)
    if not out and phases:
        raise ValueError("missing running server trace")
    return out


def client_samples(directory, phases):
    first = phases[0]["phase_started_ms"] if phases else None
    samples = []
    for path in sorted(directory.glob("candidate-client-trace.jsonl*"), reverse=True):
        for line in path.read_text().splitlines():
            row = json.loads(line)
            if row["Event"] != "client_runtime":
                continue
            if first is None:
                first = row["SampledAtMS"]
            lines = row["Mail"]["lines"]
            samples.append(dict(
                ms=row["SampledAtMS"] - first,
                queued=sum(x.get("queued_mime_bytes", 0) for x in lines),
                queue_us=max((x.get("interactive_queue_last_us", 0) for x in lines), default=0),
                feedback_peak_us=max((x.get("feedback_wait_peak_us", 0) for x in lines), default=0),
                feedback_shared=sum(x.get("feedback_shared_records", 0) for x in lines),
                native_download=(row.get("Native") or {}).get("Download"),
                retransmissions=(row.get("Session") or {}).get("retransmissions")))
    return samples


def main(argv=None, *, prebuilt=None, field_profile=None):
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('out', type=Path)
    parser.add_argument('--revision', required=True)
    parser.add_argument('--dynamic', action='store_true', help='allow real grant changes above eight')
    parser.add_argument("--pressure", action="store_true", help="RC4 slow APPEND and 32 TLS connections")
    parser.add_argument("--packets", action="store_true", help="add measured RC4 UDP cadence")
    parser.add_argument("--field-mix", choices=["direct","exit"], help="RC5 simultaneous TLS openings, short writes and six UDP streams")
    parser.add_argument("--field-tail", action="store_true", help="time-varying CONTROL service from a field capture")
    parser.add_argument("--tail-source", choices=["direct", "exit", "rc6", "rc6-lines", "rc6-adverse", *OBSERVED],
                        help="select the timing capture independently of the test route")
    parser.add_argument("--rc6-retention", action="store_true", help="restore the initial RC6 server ledger in the generated profile")
    parser.add_argument("--early-visible", action="store_true", help="control visibility sensitivity with constant tag budget")
    parser.add_argument("--field-profile", type=Path, help="numeric CSV from the paired RC8 Go importer")
    parser.add_argument("--exit-rtt-ms", type=int, default=0, help="added RTT on the encrypted loopback exit")
    args = parser.parse_args(argv)
    if args.exit_rtt_ms and (args.field_mix != "exit" or not 1 <= args.exit_rtt_ms <= 500):
        parser.error("--exit-rtt-ms requires --field-mix exit and 1 to 500 ms")
    if args.field_profile and field_profile is not None:
        parser.error("supply exactly one field profile")
    if args.dynamic and args.tail_source in CUSTOM:
        parser.error("paired replay requires an eight-account ceiling")
    try:
        profile_bytes = read_field_profile(args.field_profile) if args.field_profile else field_profile
        version, idle_seconds = observed_profile(args.tail_source, profile_bytes)
    except (OSError, ValueError):
        parser.error("rc8-home and rc8-cell require a valid paired profile up to 1 MiB")
    if args.rc6_retention and args.tail_source != "rc6-lines":
        parser.error("--rc6-retention requires --tail-source rc6-lines")
    if args.tail_source and not args.field_tail:
        parser.error("--tail-source requires --field-tail")
    if args.early_visible and not args.field_tail:
        parser.error("--early-visible requires --field-tail")
    if args.field_tail and not args.field_mix:
        parser.error("--field-tail requires --field-mix")
    if args.field_mix:
        args.packets = True
    if args.packets:
        args.pressure = True
    with tempfile.TemporaryDirectory() as work:
        if prebuilt is not None:
            provider, worker, identity = prebuilt
        else:
            provider, worker = Path(work)/'provider', Path(work)/'worker'
            identity = dict(source=subprocess.check_output(['git', 'rev-parse', 'HEAD'], cwd=HERE,
                                                           text=True).strip(),
                            dirty=bool(subprocess.check_output(['git', 'status', '--porcelain'], cwd=HERE)),
                            provider=build('provider', provider), worker=build('worker', worker),
                            gomaxprocs=os.getenv('GOMAXPROCS', 'auto'))
        if args.exit_rtt_ms:
            identity["exit_rtt_ms"] = args.exit_rtt_ms
        if profile_bytes is not None:
            identity["field_profile_sha256"] = hashlib.sha256(profile_bytes).hexdigest()
            identity["field_profile_version"] = version
        issues = run(provider, worker, args.out, 15, 'plus' if args.pressure else 'minus', 0, False, encrypted=args.field_mix != 'direct',
                     profile='rc3-home', diagnostic=True, account_ceiling=0 if args.dynamic else 8,
                     expected_revision=args.revision, trace_home=True, churn=args.pressure, packets=args.packets, field_mix=bool(args.field_mix),
                     field_tail=args.field_tail, early_visible=args.early_visible, tail_source=args.tail_source, rc6_retention=args.rc6_retention, field_profile=profile_bytes, exit_rtt_ms=args.exit_rtt_ms,
                     paired=prebuilt is not None)
    data = json.loads((args.out/'result.json').read_text())
    if (data.get('diagnostics') or {}).get('Revision') != args.revision:
        issues.append('unexpected revision')
    if not args.dynamic and len(data.get('granted_accounts') or []) != 8:
        issues.append('missing eight-account grant')
    report = summarize(data, args.revision, light_cycles=0)
    # This transfer-only diagnostic has no light cycles and cannot qualify.
    checks = report.pop("failed_checks")
    if "exit" in checks:
        report["exit_diagnostic_failures"] = checks["exit"]
    if args.pressure:
        times = data.get("churn_ms") or []
        report["opening_samples_ms"] = times
        report["opening_waves"] = distribution(times)
        if len(times) != 32 or report["opening_waves"]["lost"]:
            issues.append("incomplete TLS opening waves")
    if args.packets:
        series = data.get("packet_train") or {}
        report["udp_ms"] = series
        report["udp"] = {k: distribution(v) for k,v in series.items()}
        expected = (1350, 720) if args.field_mix else (600, 300)
        for direction, count in zip(("download", "upload"), expected):
            if len(series.get(direction, [])) != count:
                issues.append("incomplete UDP train " + direction)
    if args.field_mix:
        identity["revision"] = (data.get("diagnostics") or {}).get("Revision")
        report.update(field_mix=args.field_mix, seconds=15, idle_seconds=idle_seconds, mode="plus", holdout=False,
                      encrypted_exit=data.get("encrypted_exit"), requested_exit=args.field_mix == "exit",
                      exit_rtt_ms=data.get("exit_rtt_ms", 0), client_cap_mbps=CELLULAR_CAP.get(args.tail_source, 500))
        if prebuilt is not None:
            report["mapping"] = paired_mapping(args.tail_source)
        if not args.dynamic:
            report["evidence_failures"] = check(data, 15, 0, args.revision, policy="evidence",
                                                idle_seconds=idle_seconds)
        if data.get("encrypted_exit") != (args.field_mix == "exit"):
            issues.append("route mismatch")
        if any(not ms for values in series.values() for ms in values):
            issues.append("UDP echo deadline missed")
        report["client"] = client_samples(args.out, data.get("Phases"))
        if not report["client"]:
            issues.append("missing running client trace")
        for stage in ("idle", "download", "upload", "post_load"):
            app = report["application"].get(stage) or {}
            if not app.get("replies") or app.get("lost"):
                issues.append("missing application replies " + stage)
    if args.field_tail:
        report["tail_source"] = args.tail_source or args.field_mix
        commands = (data.get("Provider") or {}).get("commands", {})
        report["tail_samples"] = {k: commands.get(k, 0) for k in ("TAIL_PHONE", "TAIL_SERVER")}
        if args.tail_source in OBSERVED:
            report["tail_samples"].update({k: commands.get(k, 0) for k in ("FETCH_PHONE", "FETCH_SERVER")})
        if version in ("rc16-250ms", "rc18-250ms"):
            report["tail_samples"].update({k: commands.get(k, 0) for k in ("DATA_TAG_PHONE", "DATA_TAG_SERVER")})
        if version == "rc18-250ms":
            report["reader_blocks"] = {k: commands.get(k, 0) for k in ("STALL_CONTROL_PHONE", "STALL_CONTROL_SERVER", "STALL_DATA_PHONE", "STALL_DATA_SERVER")}
            if not any(report["reader_blocks"].values()):
                issues.append("no observed reader stall exercised")
        if not all(report["tail_samples"].values()):
            issues.append("missing asymmetric service samples")
    report.update(identity=identity, early_visible=args.early_visible, profile=args.tail_source if args.tail_source in OBSERVED else "rc6-home" if (args.tail_source or "").startswith("rc6") else "rc5-tail" if args.field_tail else "rc5-mix" if args.field_mix else "rc4-pressure" if args.pressure else "rc3-home",
                  dynamic=args.dynamic,
                  diagnostic_only=True, issues=issues,
                  server=server_samples(args.out, data.get('Phases')))
    if args.rc6_retention:
        rows = [json.loads(line) for path in args.out.glob("candidate-server-trace.jsonl*")
                for line in path.read_text().splitlines() if '"session_ready"' in line]
        if len(rows) != 1:
            issues.append("missing single session-ready record")
        else:
            lines = rows[0]["Mail"]["lines"]
            report["recovered_bytes"] = [line["recovered_retention_bytes"] for line in lines]
            report["startup_pressure"] = [line["account"] for line in lines if line["storage_pressure"]]
            if len(lines) != 15 or report["startup_pressure"] != ["a09"] or report["recovered_bytes"][8] != 17783416:
                issues.append("RC6 inherited pressure missing")
    report['latency_failures'] = latency_failures(report)
    output(args.out/'replay.json', report)
    print(identity, issues)
    for name, row in {**report['application'], **report['paths']}.items():
        print(name, *(row.get(k) for k in ('attempts', 'lost', 'min', 'median', 'p95', 'max', 'mbps')))
    print("400 ms screen", report["latency_failures"])
    return int(bool(issues or report["latency_failures"] or report.get("evidence_failures")))


if __name__ == '__main__':
    raise SystemExit(main())
