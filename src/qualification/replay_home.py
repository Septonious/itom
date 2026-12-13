"""Encrypted RC3 home sensitivity run. Never substitutes for stage2_screen."""
import argparse
import json
import os
from pathlib import Path
import subprocess
import tempfile

from run_home import HERE, build, output, run
from stage2_screen import distribution, summarize


def server_samples(directory, phases):
    """Retain bounded numeric evidence only. Grant can change after bootstrap."""
    if not phases:
        return []
    out = []
    first = phases[0]['phase_started_ms']
    paths = sorted(directory.glob('candidate-server-trace.jsonl*'), reverse=True)
    for path in paths:
        for line in path.read_text().splitlines():
            row = json.loads(line)
            if row['Event'] != 'runtime' or not row.get('Session'):
                continue
            sample = dict(ms=row['SampledAtMS']-first)
            for section, fields in (
                ('Mail', ('allocated_accounts', 'ready_accounts', 'grant_changing')),
                ('Session', ('bulk_receipt_rtt_ms', 'bulk_saturated_round_rtt_ms',
                             'bulk_pacing_bytes_per_second', 'bulk_delivery_bytes_per_second',
                             'delivery_window_bytes', 'delivery_flight_bytes', 'pending_bytes',
                             'relative_queue_guard_activations', 'retransmissions')),
            ):
                for key in fields:
                    value = row[section].get(key)
                    if isinstance(value, (int, float)):
                        sample[key] = value
            out.append(sample)
    if not out:
        raise ValueError("missing running server trace")
    return out


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('out', type=Path)
    parser.add_argument('--revision', required=True)
    parser.add_argument('--dynamic', action='store_true', help='allow real grant changes above eight')
    parser.add_argument("--pressure", action="store_true", help="RC4 slow APPEND and 32 TLS connections")
    parser.add_argument("--packets", action="store_true", help="add measured RC4 UDP cadence")
    args = parser.parse_args()
    if args.packets:
        args.pressure = True
    with tempfile.TemporaryDirectory() as work:
        provider, worker = Path(work)/'provider', Path(work)/'worker'
        identity = dict(source=subprocess.check_output(['git', 'rev-parse', 'HEAD'], cwd=HERE,
                                                       text=True).strip(),
                        dirty=bool(subprocess.check_output(['git', 'status', '--porcelain'], cwd=HERE)),
                        provider=build('provider', provider), worker=build('worker', worker),
                        gomaxprocs=os.getenv('GOMAXPROCS', 'auto'))
        issues = run(provider, worker, args.out, 15, 'plus' if args.pressure else 'minus', 0, False, encrypted=True,
                     profile='rc3-home', diagnostic=True, account_ceiling=0 if args.dynamic else 8,
                     expected_revision=args.revision, trace_home=True, churn=args.pressure, packets=args.packets)
    data = json.loads((args.out/'result.json').read_text())
    if (data.get('diagnostics') or {}).get('Revision') != args.revision:
        issues.append('unexpected revision')
    if not args.dynamic and len(data.get('granted_accounts') or []) != 8:
        issues.append('missing eight-account grant')
    report = summarize(data, args.revision)
    # This transfer-only diagnostic has no light cycles and cannot qualify.
    report.pop('failed_checks')
    if args.pressure:
        times = data.get("churn_ms") or []
        report["opening_waves"] = distribution(times)
        if len(times) != 32:
            issues.append("incomplete TLS opening waves")
    if args.packets:
        series = data.get("packet_train") or {}
        report["udp_ms"] = series
        report["udp"] = {k: distribution(v) for k,v in series.items()}
        for direction, count in (("download",600),("upload",300)):
            if len(series.get(direction, [])) != count:
                issues.append("incomplete UDP train " + direction)
    report.update(identity=identity, profile="rc4-pressure" if args.pressure else "rc3-home",
                  dynamic=args.dynamic,
                  diagnostic_only=True, issues=issues, stage=data.get('stage'),
                  server=server_samples(args.out, data.get('Phases')))
    output(args.out/'replay.json', report)
    print(identity, issues)
    for name, row in {**report['application'], **report['paths']}.items():
        print(name, *(row.get(k) for k in ('attempts', 'lost', 'min', 'median', 'p95', 'max', 'mbps')))
    return int(bool(issues))


if __name__ == '__main__':
    raise SystemExit(main())
