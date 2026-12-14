"""Android native bearer, generated mailboxes and two distinct transfer contracts."""
import argparse
import json
from pathlib import Path
import subprocess
import tempfile

from latency_floor import latency_failures
from run_home import HERE, build, output, run
from stage2_screen import summarize


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("out", type=Path)
    parser.add_argument("--revision", required=True)
    parser.add_argument("--workload", choices=("timed", "file", "drain"), required=True)
    parser.add_argument("--rates", choices=("5-5", "20-10", "170-88"), required=True)
    parser.add_argument("--exit", action="store_true")
    args = parser.parse_args()
    down, up = map(int, args.rates.split("-"))
    with tempfile.TemporaryDirectory() as work:
        provider, worker = Path(work)/"provider", Path(work)/"worker"
        identity = dict(source=subprocess.check_output(["git", "rev-parse", "HEAD"], cwd=HERE,
                                                       text=True).strip(),
                        dirty=bool(subprocess.check_output(["git", "status", "--porcelain"], cwd=HERE)),
                        provider=build("provider", provider), worker=build("worker", worker))
        issues = run(provider, worker, args.out, 15, "minus", 1, False, encrypted=args.exit,
                     profile="mobile", download_mbps=down, upload_mbps=up, diagnostic=True,
                     account_ceiling=8, expected_revision=args.revision, mobile_trial=args.workload)
    data = json.loads((args.out/"result.json").read_text())
    report = summarize(data, args.revision)
    report.pop("failed_checks")
    if (data.get("diagnostics") or {}).get("Revision") != args.revision:
        issues.append("unexpected revision")
    if len(report.get("granted") or []) != 8 or data.get("encrypted_exit") is not args.exit:
        issues.append("unexpected grant or route")
    for direction in ("download", "upload"):
        count = report["application"].get(direction, {}).get("verified_bytes")
        if not count or args.workload == "file" and count != 8 * 512 * 1024:
            issues.append("unverified " + direction)
    failures = latency_failures(report)
    report.update(identity=identity, diagnostic_only=True, requested_exit=args.exit, rates=args.rates,
                  workload=args.workload, stage=data.get("stage"), issues=issues,
                  latency_failures=failures, aborted_downloads=sum(
                      p.get("deadline_aborted_downloads", 0) for p in data.get("Phases") or []))
    output(args.out/"mobile.json", report)
    print(identity, issues, failures)
    for k, row in report["application"].items():
        print(k, *(row.get(f) for f in ("replies", "lost", "min", "median", "p95", "max", "mbps")))
    return int(bool(issues or failures))


if __name__ == "__main__":
    raise SystemExit(main())
