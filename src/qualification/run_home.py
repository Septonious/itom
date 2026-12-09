"""Use local generated mailboxes to exercise the production native client and server."""
import argparse
import hashlib
import json
import os
from pathlib import Path
import subprocess
import tempfile
import time

from home_gate import check, ramp_summary

HERE = Path(__file__).resolve().parent


def output(path, obj):
    path.write_text(json.dumps(obj, indent=2, allow_nan=False) + "\n")


def build(package, dest):
    subprocess.run(["go", "build", "-trimpath", "-mod=readonly", "-o", dest, "./" + package],
                   cwd=HERE, check=True)
    return hashlib.sha256(dest.read_bytes()).hexdigest()


def run(provider, worker, dest, seconds, mode, cycles, service, encrypted=False, profile='home', upload_mbps=500, download_mbps=500, diagnostic=False, fixed_accounts=None, account_ceiling=0, phase_evidence=False):
    dest.mkdir()
    with tempfile.TemporaryDirectory() as name, (dest / "log.txt").open("w") as log:
        state = Path(name)
        descriptor = state / "provider.json"
        args = [provider, "-dir", state, "-accounts", "15", "-client-latency-profile", profile,
                "-client-upload-mbps", str(upload_mbps), "-client-download-mbps", str(download_mbps), "-variable=true"]
        if mode == "minus":
            args.append("-literal-minus")
        if service:
            args.extend(["-append-service", "6ms", "-download-fetch-delay", "15ms",
                         "-upload-fetch-delay", "20ms"])
        if phase_evidence:
            from rc35_compare import cpu_cgroup, profile_summary
            from rc35_trace_evidence import evidence, compact
            args.extend(["-cpu-profile", str(dest / "provider.cpu.pprof")])
            cgroup_before = cpu_cgroup()
            started = time.monotonic()
        proc = subprocess.Popen(args, stdout=log, stderr=log)
        try:
            deadline = time.monotonic() + 12
            while not descriptor.is_file():
                if proc.poll() is not None or time.monotonic() >= deadline:
                    raise RuntimeError("fixture provider startup failed")
                time.sleep(.03)
            cfg = json.loads(descriptor.read_text())
            command = [worker, "-provider", descriptor, "-out", dest / "result.json",
                       "-state", state / "state", "-label", "candidate", "-frontend", "native-tun",
                       "-active-grant", str(fixed_accounts or 8), "-account-probes", "-light-cycles", str(cycles),
                       "-duration", f"{seconds}s", "-streams", "8", "-download-first",
                       "-idle-probes", "24", "-post-probes", "24"]
            if phase_evidence:
                command.extend(["-cpu", str(dest / "worker.cpu.pprof")])
            if fixed_accounts is None:
                command.append("-production-grant")
            if account_ceiling:
                if fixed_accounts is not None:
                    raise ValueError("ceiling requires full-profile production grant")
                command.extend(["-account-ceiling",str(account_ceiling)])
            if encrypted:
                command.append("-encrypted-exit")
            result = subprocess.run(command, env=dict(os.environ, SSL_CERT_FILE=cfg["root"]),
                                    stdout=log, stderr=log, timeout=2*seconds + 100 + 75*cycles)
        finally:
            proc.terminate()
            try:
                proc.wait(timeout=10)
            except subprocess.TimeoutExpired:
                proc.kill()
                proc.wait()
        if phase_evidence:
            data = json.loads((dest / "result.json").read_text())
            trace = evidence(state / "state", data.get("Phases") or [])
            after = cpu_cgroup()
            report = {"trace": compact(trace), "cpu": {
                "wall_seconds": time.monotonic()-started,
                "cgroup_delta": {k: after[k]-v for k,v in cgroup_before.items() if k in after},
                "worker": profile_summary(worker, dest / "worker.cpu.pprof", dest / "worker.cpu.txt"),
                "provider": profile_summary(provider, dest / "provider.cpu.pprof", dest / "provider.cpu.txt")},
                "phases": [{"name": q.get("name"), "elapsed_seconds": q.get("elapsed_seconds"),
                            "half_second_mbps": (q.get(q.get("name")) or {}).get("half_second_mbps"),
                            "verified_bytes": (q.get(q.get("name")) or {}).get("verified_bytes")}
                           for q in data.get("Phases", [])]}
            output(dest / "trace_evidence.json", trace)
            output(dest / "phase_evidence.json", report)
            print("home_phase_evidence", json.dumps(report, allow_nan=False), flush=True)
    data = json.loads((dest / "result.json").read_text())
    problems = [] if diagnostic and data.get('success') is True and data.get('stage') == 'complete' else (['worker did not complete'] if diagnostic else check(data, seconds, cycles))
    if encrypted and data.get("encrypted_exit") is not True:
        problems.append("missing encrypted-exit fixture evidence")
    ramp = {}
    for phase in data.get("Phases", []):
        direction = phase.get("name")
        rates = phase.get(direction, {}).get("half_second_mbps", [])
        if direction in ("download", "upload") and len(rates) >= seconds * 2:
            ramp[direction] = ramp_summary(rates, seconds)
    output(dest / "ramp.json", ramp)
    if result.returncode:
        problems.append(f"worker exit {result.returncode}")
    return problems


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("output", type=Path)
    parser.add_argument("--screen", action="store_true", help="one short measurement; never qualifies an RC")
    parser.add_argument("--encrypted-exit", action="store_true", help="test the same native path via the OLCRTC-compatible TLS exit")
    parser.add_argument("--account-ceiling", type=int, choices=[0,8], default=0, help="explicit authenticated eight-account fixture; preserves all gate checks")
    parser.add_argument("--phase-evidence", action="store_true", help="profile and capture the unchanged home screen; diagnostic only")
    parser.add_argument("--screen-repeats", type=int, default=1, help="repeat short diagnostic screen without early exit")
    args = parser.parse_args()
    if args.screen_repeats < 1 or (not args.screen and (args.screen_repeats != 1 or args.phase_evidence)):
        parser.error("phase evidence and screen repeats require --screen; repeats must be positive")
    out = args.output.resolve()
    out.mkdir(parents=True, exist_ok=False)
    with tempfile.TemporaryDirectory() as name:
        provider, worker = (Path(name) / n for n in ("provider", "worker"))
        manifest = {"provider_sha256": build("provider", provider), "worker_sha256": build("worker", worker),
                    "client_full_duplex_mbps": 500, "modes": ["minus", "plus"],
                    "repeats": args.screen_repeats if args.screen else 5, "phase_evidence": args.phase_evidence, "build_goflags": os.environ.get("GOFLAGS", ""), "screen": args.screen, "account_ceiling": args.account_ceiling, "runs": []}
        output(out / "gate.json", manifest)
        screen_failed = False
        for repeat in range(manifest["repeats"]):
            matrix = [(15, "minus")] if args.screen else [(d, m) for m in ("minus", "plus") for d in (15, 60)]
            for seconds, mode in matrix:
                label = f"run-{repeat+1}-{mode}-{seconds}s"
                problems = run(provider, worker, out / label, seconds, mode, 2, False, args.encrypted_exit, account_ceiling=args.account_ceiling, phase_evidence=args.phase_evidence)
                manifest["runs"].append({"name": label, "errors": problems})
                output(out / "gate.json", manifest)
                if problems:
                    print(label, *problems, sep="\n", flush=True)
                    if not args.screen:
                        return 1
                    screen_failed = True
                else:
                    print(label, "passed", flush=True)
        if not args.screen:
            problems = run(provider, worker, out / "provider-delay-holdout", 15, "minus", 2, True, args.encrypted_exit, account_ceiling=args.account_ceiling)
            manifest["runs"].append({"name": "provider-delay-holdout", "errors": problems})
            output(out / "gate.json", manifest)
            if problems:
                print(*problems, sep="\n")
                return 1
        manifest["qualified_home_matrix"] = not args.screen
        output(out / "gate.json", manifest)
        return int(screen_failed)


if __name__ == "__main__":
    raise SystemExit(main())
