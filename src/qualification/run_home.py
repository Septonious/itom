"""Use local generated mailboxes to exercise the production native client and server."""
import argparse
import hashlib
import json
import os
from pathlib import Path
import subprocess
import tempfile
import time

from home_gate import check, ramp_summary, REVISION

HERE = Path(__file__).resolve().parent


def output(path, obj):
    path.write_text(json.dumps(obj, indent=2, allow_nan=False) + "\n")


def build(package, dest):
    subprocess.run(["go", "build", "-trimpath", "-mod=readonly", "-o", dest, "./" + package],
                   cwd=HERE, check=True)
    return hashlib.sha256(dest.read_bytes()).hexdigest()


def run(provider, worker, dest, seconds, mode, cycles, service, encrypted=False, fieldgate=None, exit_rtt="20ms"):
    dest.mkdir()
    with tempfile.TemporaryDirectory() as name, (dest / "log.txt").open("w") as log:
        state = Path(name)
        descriptor = state / "provider.json"
        args = [provider, "-dir", state, "-accounts", "15", "-client-latency-profile", "rambler-home",
                "-client-upload-mbps", "500", "-client-download-mbps", "500", "-variable=true",
                "-field-service", "rc2-home-service-v1", "-download-fetch-delay", "10ms", "-upload-fetch-delay", "15ms"]
        if mode == "minus":
            args.append("-literal-minus")
        if service:
            args.extend(["-field-late-visibility", "-download-fetch-delay", "15ms",
                         "-upload-fetch-delay", "20ms"])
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
                       "-active-grant", "8", "-production-grant", "-account-probes", "-light-cycles", str(cycles),
                       "-duration", f"{seconds}s", "-streams", "8", "-download-first",
                       "-idle-probes", "24", "-post-probes", "24"]
            if encrypted:
                command.extend(["-encrypted-exit", "-exit-rtt", exit_rtt])
            output(dest / "fixture.json", {"provider_args": [str(x) for x in args[1:]],
                    "worker_args": [str(x) for x in command[1:]], "exit_rtt": exit_rtt if encrypted else "0ms",
                    "provider_profile": {k: cfg[k] for k in ("field_service", "field_late_visibility", "client_latency_profile", "download_fetch_delay_ms", "upload_fetch_delay_ms")}})
            result = subprocess.run(command, env=dict(os.environ, SSL_CERT_FILE=cfg["root"]),
                                    stdout=log, stderr=log, timeout=2*seconds + 100 + 75*cycles)
        finally:
            proc.terminate()
            try:
                proc.wait(timeout=10)
            except subprocess.TimeoutExpired:
                proc.kill()
                proc.wait()
    data = json.loads((dest / "result.json").read_text())
    problems = check(data, seconds, cycles)
    if encrypted and (data.get("encrypted_exit") is not True or data.get("exit_rtt_ms", 0) <= 0):
        problems.append("missing encrypted-exit fixture evidence")
    ramp = {}
    for phase in data.get("Phases") or []:
        direction = phase.get("name")
        rates = phase.get(direction, {}).get("half_second_mbps", [])
        if direction in ("download", "upload") and len(rates) >= seconds * 2:
            ramp[direction] = ramp_summary(rates, seconds)
    output(dest / "ramp.json", ramp)
    if result.returncode:
        problems.append(f"worker exit {result.returncode}")
    if fieldgate is not None:
        # Apply Go's strict trace-aware gate, not just the worker's legacy
        # survival targets or the Python result-only checks.
        env = dict(os.environ, ITOM_FIELD_RESULT=str(dest), ITOM_FIELD_REVISION=REVISION,
                   ITOM_FIELD_NORMAL="1", ITOM_FIELD_CELLULAR="0",
                   ITOM_FIELD_EXIT_RTT_MS=str(int(exit_rtt.removesuffix("ms"))) if encrypted else "0")
        gate = subprocess.run([str(fieldgate), "-test.run=^TestRecordedFieldQualification$", "-test.v"],
                              env=env, stdout=subprocess.PIPE, stderr=subprocess.STDOUT, text=True, timeout=30)
        (dest / "strict-fieldgate.log").write_text(gate.stdout)
        if gate.returncode:
            problems.append("strict Go fieldgate failed; see strict-fieldgate.log")
    return problems


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("output", type=Path)
    parser.add_argument("--screen", action="store_true", help="one short measurement; never qualifies an RC")
    parser.add_argument("--screen-literal", default="minus", choices=("minus", "plus", "both"))
    parser.add_argument("--exit-rtt", default="20ms", help="measured inter-VPS RTT; default from RC2 field report")
    parser.add_argument("--encrypted-exit", action="store_true", help="test the same native path via the ITOM encrypted TLS exit")
    args = parser.parse_args()
    if not args.exit_rtt.endswith("ms") or not args.exit_rtt[:-2].isdigit() or not 1 <= int(args.exit_rtt[:-2]) <= 500:
        parser.error("--exit-rtt must be 1..500 integer milliseconds, e.g. 20ms")
    out = args.output.resolve()
    out.mkdir(parents=True, exist_ok=False)
    with tempfile.TemporaryDirectory() as name:
        provider, worker, fieldgate = (Path(name) / n for n in ("provider", "worker", "fieldgate.test"))
        subprocess.run(["go", "test", "-c", "-mod=readonly", "-o", str(fieldgate), "./fieldgate"], cwd=HERE, check=True)
        manifest = {"provider_sha256": build("provider", provider), "worker_sha256": build("worker", worker),
                    "fieldgate_sha256": hashlib.sha256(fieldgate.read_bytes()).hexdigest(),
                    "client_full_duplex_mbps": 500, "provider_service": "rc2-home-service-v1", "exit_rtt": args.exit_rtt if args.encrypted_exit else "0ms", "modes": ["minus", "plus"],
                    "repeats": 1 if args.screen else 5, "screen": args.screen, "runs": []}
        output(out / "gate.json", manifest)
        modes = ["minus", "plus"] if not args.screen or args.screen_literal == "both" else [args.screen_literal]
        manifest["modes"] = modes
        for repeat in range(manifest["repeats"]):
            matrix = [(d, m) for m in modes for d in ((15,) if args.screen else (15, 60))]
            for seconds, mode in matrix:
                label = f"run-{repeat+1}-{mode}-{seconds}s"
                problems = run(provider, worker, out / label, seconds, mode, 2, False, args.encrypted_exit, fieldgate, args.exit_rtt)
                manifest["runs"].append({"name": label, "errors": problems})
                output(out / "gate.json", manifest)
                if problems:
                    print(label, *problems, sep="\n", flush=True)
                    if not args.screen:
                        return 1
                else:
                    print(label, "passed", flush=True)
        if not args.screen:
            problems = run(provider, worker, out / "provider-delay-holdout", 15, "minus", 2, True, args.encrypted_exit, fieldgate, args.exit_rtt)
            manifest["runs"].append({"name": "provider-delay-holdout", "errors": problems})
            output(out / "gate.json", manifest)
            if problems:
                print(*problems, sep="\n")
                return 1
        manifest["qualified_home_matrix"] = not args.screen
        output(out / "gate.json", manifest)
        return int(any(run["errors"] for run in manifest["runs"]))


if __name__ == "__main__":
    raise SystemExit(main())
