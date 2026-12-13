"""Encrypted RC3 home sensitivity run. Never substitutes for stage2_screen."""
import argparse
import json
import os
from pathlib import Path
import subprocess
import tempfile

from run_home import HERE, build, output, run
from stage2_screen import summarize


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('out', type=Path)
    parser.add_argument('--revision', required=True)
    parser.add_argument('--dynamic', action='store_true', help='allow real grant changes above eight')
    args = parser.parse_args()
    with tempfile.TemporaryDirectory() as work:
        provider, worker = Path(work)/'provider', Path(work)/'worker'
        identity = dict(source=subprocess.check_output(['git', 'rev-parse', 'HEAD'], cwd=HERE,
                                                       text=True).strip(),
                        dirty=bool(subprocess.check_output(['git', 'status', '--porcelain'], cwd=HERE)),
                        provider=build('provider', provider), worker=build('worker', worker),
                        gomaxprocs=os.getenv('GOMAXPROCS', 'auto'))
        issues = run(provider, worker, args.out, 15, 'minus', 0, False, encrypted=True,
                     profile='rc3-home', diagnostic=True, account_ceiling=0 if args.dynamic else 8,
                     expected_revision=args.revision, trace_home=True)
    data = json.loads((args.out/'result.json').read_text())
    if (data.get('diagnostics') or {}).get('Revision') != args.revision:
        issues.append('unexpected revision')
    if not args.dynamic and len(data.get('granted_accounts') or []) != 8:
        issues.append('missing eight-account grant')
    report = summarize(data, args.revision)
    # This transfer-only diagnostic has no light cycles and cannot qualify.
    report.pop('failed_checks')
    report.update(identity=identity, profile='rc3-home', dynamic=args.dynamic,
                  diagnostic_only=True, issues=issues, stage=data.get('stage'))
    output(args.out/'replay.json', report)
    print(identity, issues)
    for name, row in {**report['application'], **report['paths']}.items():
        print(name, *(row.get(k) for k in ('attempts', 'lost', 'min', 'median', 'p95', 'max', 'mbps')))
    return int(bool(issues))


if __name__ == '__main__':
    raise SystemExit(main())
