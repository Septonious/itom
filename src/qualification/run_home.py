"""Use local generated mailboxes to exercise the production native client and server."""
import argparse
import csv
import hashlib
import io
import json
import os
from pathlib import Path
import subprocess
import tempfile
import time

from home_gate import REVISION, check, ramp_summary

CUSTOM = ("rc8-home", "rc8-cell")
MAX_PROFILE_BYTES = 1 << 20
OBSERVED = {**dict.fromkeys(CUSTOM, 0), "rc16-a": 40, "rc16-b": 58, "rc22-home": 26, "rc22-cell": 38}

CELLULAR_CAP = {"rc22-cell": 40, "rc8-cell": 40}

HERE = Path(__file__).resolve().parent


def paired_mapping(timing):
    return "grant-ordinal-v1" if timing in ("direct", "exit") else "observed-ordinal-v1"


def read_field_profile(path):
    if not path.is_file():
        raise ValueError("invalid field profile")
    with path.open("rb") as stream:
        return stream.read(MAX_PROFILE_BYTES + 1)


def _profile_uint16(field):
    # ParseUint accepts leading zeros, even in a long field. Never echo its contents.
    digits = field.lstrip("0") or "0"
    if not field.isdecimal() or len(digits) > 5 or int(digits) > 65535:
        raise ValueError("invalid observed timing value")
    return int(digits)


def observed_profile(tail_source, field_profile=None):
    """Validate frozen CSV like internal/fieldprofile.Read, including offline rescoring."""
    if (tail_source in CUSTOM) != (field_profile is not None):
        raise ValueError("use a paired profile only with an RC8 tail source")
    if field_profile is None:
        return None, OBSERVED.get(tail_source, 0)
    if type(field_profile) is not bytes or len(field_profile) > MAX_PROFILE_BYTES:
        raise ValueError("invalid field profile")
    # Go recognizes LF and CRLF, and strips a trailing CR at EOF.
    if b"\r" in field_profile.replace(b"\r\n", b"\n").removesuffix(b"\r"):
        raise ValueError("invalid observed timing CSV")
    widths = {"rc8-250ms": 20, "rc16-250ms": 28, "rc18-250ms": 60}
    version = None
    bins = [[0, 0] for _ in range(4)]
    try:
        rows = csv.reader(io.StringIO(field_profile.decode("ascii"), newline=""), strict=True)
        for row in rows:
            if not row:
                continue
            if version is None:
                version = row[0]
            if row[0] != version or len(row) != widths.get(version):
                raise ValueError("invalid observed timing format")
            values = [_profile_uint16(field) for field in row[1:]]
            phase, side, index = values[:3]
            if phase >= 4 or side >= 2 or index >= 1200 or index != bins[phase][side]:
                raise ValueError("invalid observed bin order or bounds")
            bins[phase][side] += 1
            # Only rc18 has reader blocks, after the three groups of eight services.
            for start, until in zip(values[27::2], values[28::2]):
                if (start or until) and not (start < 250 and 0 < until - start <= 5000):
                    raise ValueError("invalid observed reader block")
    except (csv.Error, UnicodeDecodeError):
        raise ValueError("invalid observed timing CSV") from None
    if any(not phone or phone != server for phone, server in bins):
        raise ValueError("incomplete paired phase")
    return version, bins[0][0] / 4


def observed_idle_seconds(tail_source, field_profile=None):
    return observed_profile(tail_source, field_profile)[1]


def output(path, obj):
    path.write_text(json.dumps(obj, indent=2, allow_nan=False) + "\n")


def build(package, dest, *, module=HERE):
    subprocess.run(["go", "build", "-trimpath", "-mod=readonly", "-o", dest, "./" + package],
                   cwd=module, check=True)
    return hashlib.sha256(dest.read_bytes()).hexdigest()


def run(provider, worker, dest, seconds, mode, cycles, service, encrypted=False, profile='home', upload_mbps=500, download_mbps=500, diagnostic=False, fixed_accounts=None, account_ceiling=0, expected_revision=REVISION, *, trace_home=False, churn=False, packets=False, field_mix=False, field_tail=False, early_visible=False, tail_source=None, rc6_retention=False, mobile_trial=None, field_profile=None, exit_rtt_ms=0, paired=False, cellular_cycle=False):
    if exit_rtt_ms and not (encrypted and 1 <= exit_rtt_ms <= 500 and (field_mix if diagnostic else profile == "home")):
        raise ValueError("exit RTT requires an encrypted home or mixed diagnostic run")
    if mobile_trial is not None and (not diagnostic or profile != "mobile" or
                                     mobile_trial not in ("timed", "file", "drain")):
        raise ValueError("the mobile workload is diagnostic only")
    if cellular_cycle and (mobile_trial != "timed" or tail_source or trace_home or field_profile
                           or fixed_accounts != 4 or account_ceiling or cycles or seconds < 9):
        raise ValueError("the cellular cycle requires the standalone timed four-account diagnostic")
    idle_seconds = observed_idle_seconds(tail_source, field_profile)
    dest.mkdir()
    with tempfile.TemporaryDirectory() as name, (dest / "log.txt").open("w") as log:
        state = Path(name)
        descriptor = state / "provider.json"
        args = [provider, "-dir", state, "-accounts", "15", "-client-latency-profile", profile,
                "-client-upload-mbps", str(upload_mbps), "-client-download-mbps", str(download_mbps), "-variable=true"]
        if cellular_cycle:
            args = [provider, "-dir", state, "-accounts", "4", "-client-cellular-cycle", "-variable=false"]
        if churn and (not trace_home or mode != "plus"):
            raise ValueError("RC4 churn requires the encrypted LITERAL+ fixture")
        if mode == "minus":
            args.append("-literal-minus")
        if trace_home:
            if not diagnostic or service or profile != 'rc3-home' or not (encrypted or field_mix):
                raise ValueError("the RC3 trace is a separate encrypted diagnostic")
            # Fast command ACKs do not imply fast APPEND visibility. The split
            # between visibility and the tag is a sensitivity assumption.
            args.extend(["-append-service", "96ms" if churn else "64ms",
                         "-append-tag-delay", "6ms" if churn else "4ms",
                         "-bulk-publish-delay", "6ms"])
        if early_visible:
            if not field_tail:
                raise ValueError("early visibility requires field-tail")
            args.append("-early-visible")
        if tail_source is not None and (not field_tail or tail_source not in ("direct", "exit", "rc6", "rc6-lines", "rc6-adverse", *OBSERVED)):
            raise ValueError("tail source requires a known field-tail capture")
        if field_tail:
            if not field_mix or not churn or not trace_home:
                raise ValueError("tail requires mixed pressure replay")
            args.extend(["-field-tail", tail_source or ("exit" if encrypted else "direct")])
        if paired:
            args.append("-watch-control-readers")
        if paired and diagnostic:
            if not field_tail or not tail_source or not diagnostic or account_ceiling != 8:
                raise ValueError("paired replay requires a fixed eight-account timing profile")
            if tail_source in ("direct", "exit"):
                args.append("-grant-ordinal")
        if field_profile is not None:
            # Freeze exactly the bytes whose SHA-256 is recorded by the caller.
            profile_path = state / "profile.csv"
            profile_path.write_bytes(field_profile)
            args.extend(["-field-profile", profile_path])
        if tail_source in OBSERVED:
            if not diagnostic or account_ceiling != 8 or fixed_accounts is not None:
                raise ValueError("observed reader replay requires eight-account diagnostic")
            if tail_source in CELLULAR_CAP:
                # Sensitivity limits, independent of observed application goodput.
                args[args.index("-client-upload-mbps")+1] = str(CELLULAR_CAP[tail_source])
                args[args.index("-client-download-mbps")+1] = str(CELLULAR_CAP[tail_source])
        if service:
            args.extend(["-append-service", "6ms", "-download-fetch-delay", "15ms",
                         "-upload-fetch-delay", "20ms"])
        proc = subprocess.Popen(args, stdout=log, stderr=log)
        try:
            deadline = time.monotonic() + 12
            while not descriptor.is_file():
                if proc.poll() is not None or time.monotonic() >= deadline:
                    raise RuntimeError("fixture provider startup failed")
                time.sleep(.03)
            cfg = json.loads(descriptor.read_text())
            if cellular_cycle:
                output(dest / "cellular-link.json", cfg["cellular_cycle"])
            if paired and diagnostic:
                cap = CELLULAR_CAP.get(tail_source, 500)
                if (cfg.get("mapping") != paired_mapping(tail_source) or cfg.get("tail_source") != tail_source
                        or cfg.get("client_upload_mbps") != cap or cfg.get("client_download_mbps") != cap):
                    raise RuntimeError("paired provider mapping or rate mismatch")
            command = [worker, "-provider", descriptor, "-out", dest / "result.json",
                       "-state", state / "state", "-label", "candidate", "-frontend", "native-tun",
                       "-active-grant", str(fixed_accounts or 8), "-account-probes", "-light-cycles", str(cycles),
                       "-duration", f"{seconds}s", "-streams", "8", "-download-first",
                       "-idle-probes", "24", "-post-probes", "24"]
            if cellular_cycle:
                command.append("-cellular-cycle-diagnostic-only")
            if paired:
                command.append("-wait-control-readers")
            if tail_source in OBSERVED:
                command.extend(["-idle-observe", f"{idle_seconds}s"])
                if tail_source in CELLULAR_CAP:
                    command.append("-cellular")
            if rc6_retention:
                if tail_source != "rc6-lines" or fixed_accounts is not None:
                    raise ValueError("RC6 reservations require the paired account replay")
                command.append("-rc6-retention")
            if mobile_trial:
                command.append("-cellular")
                if mobile_trial == "timed":
                    command.extend(["-timed-speedtest", "-cancel-download-after", f"{seconds}s"])
                elif mobile_trial == "file":
                    command.append("-fixed-file")
            if field_mix:
                command.append("-field-mix")
            if packets:
                command.append("-packet-train")
            if churn:
                command.append("-churn")
            if fixed_accounts is None:
                command.append("-production-grant")
            if account_ceiling:
                if fixed_accounts is not None:
                    raise ValueError("ceiling requires full-profile production grant")
                command.extend(["-account-ceiling",str(account_ceiling)])
            if encrypted:
                command.append("-encrypted-exit")
            if exit_rtt_ms:
                command.extend(["-exit-rtt-ms", str(exit_rtt_ms)])
            result = subprocess.run(command, env=dict(os.environ, SSL_CERT_FILE=cfg["root"]),
                                    stdout=log, stderr=log, timeout=2*seconds + 100 + 75*cycles + idle_seconds)
        finally:
            proc.terminate()
            try:
                proc.wait(timeout=10)
            except subprocess.TimeoutExpired:
                proc.kill()
                proc.wait()
    data = json.loads((dest / "result.json").read_text())
    problems = [] if diagnostic and data.get('success') is True and data.get('stage') == 'complete' else (['worker did not complete'] if diagnostic else check(data, seconds, cycles, expected_revision))
    if data.get("exit_rtt_ms", 0) != exit_rtt_ms:
        problems.append("unexpected exit RTT setting")
    if encrypted and data.get("encrypted_exit") is not True:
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
    return problems


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("output", type=Path)
    parser.add_argument("--screen", action="store_true", help="one short measurement; never qualifies an RC")
    parser.add_argument("--encrypted-exit", action="store_true", help="test the same native path via the paired TLS exit over TCP")
    parser.add_argument("--account-ceiling", type=int, choices=[0,8], default=0, help="explicit authenticated eight-account fixture; preserves all gate checks")
    parser.add_argument("--expected-revision", default=REVISION, help="exact intended transport identity, not inferred from result")
    args = parser.parse_args()
    out = args.output.resolve()
    out.mkdir(parents=True, exist_ok=False)
    with tempfile.TemporaryDirectory() as name:
        provider, worker = (Path(name) / n for n in ("provider", "worker"))
        manifest = {"provider_sha256": build("provider", provider), "worker_sha256": build("worker", worker),
                    "client_full_duplex_mbps": 500, "modes": ["minus", "plus"],
                    "repeats": 1 if args.screen else 5, "screen": args.screen, "account_ceiling": args.account_ceiling, "expected_revision": args.expected_revision, "runs": []}
        output(out / "gate.json", manifest)
        for repeat in range(manifest["repeats"]):
            matrix = [(15, "minus")] if args.screen else [(d, m) for m in ("minus", "plus") for d in (15, 60)]
            for seconds, mode in matrix:
                label = f"run-{repeat+1}-{mode}-{seconds}s"
                problems = run(provider, worker, out / label, seconds, mode, 2, False, args.encrypted_exit, account_ceiling=args.account_ceiling, expected_revision=args.expected_revision)
                manifest["runs"].append({"name": label, "errors": problems})
                output(out / "gate.json", manifest)
                if problems:
                    print(label, *problems, sep="\n", flush=True)
                    return 1
                print(label, "passed", flush=True)
        if not args.screen:
            problems = run(provider, worker, out / "provider-delay-holdout", 15, "minus", 2, True, args.encrypted_exit, account_ceiling=args.account_ceiling, expected_revision=args.expected_revision)
            manifest["runs"].append({"name": "provider-delay-holdout", "errors": problems})
            output(out / "gate.json", manifest)
            if problems:
                print(*problems, sep="\n")
                return 1
        manifest["qualified_home_matrix"] = not args.screen
        output(out / "gate.json", manifest)
        return 0


if __name__ == "__main__":
    raise SystemExit(main())
