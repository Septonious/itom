"""Recompute directional distributions and check all shared-account outcomes."""
import argparse
from decimal import Decimal
from hashlib import sha256
from pathlib import Path
import re

SUITE = "TestSharedAccountDebt"
SCALE = {"ns": 1, "µs": 1_000, "ms": 1_000_000, "s": 1_000_000_000}


def duration(field):
    match = re.fullmatch(r"(\d+(?:\.\d+)?)(ns|µs|ms|s)", field)
    if not match:
        raise ValueError("bad duration")
    ns = Decimal(match[1]) * SCALE[match[2]]
    if ns != int(ns) or ns <= 0:
        raise ValueError("invalid precision or interval")
    return int(ns)


def distribution(values):
    ordered = sorted(values)
    n = len(values)
    return (
        ordered[0], *(ordered[(n*p+99)//100-1] for p in (50, 95, 99)), ordered[-1]
    )


def parse(raw, rounds):
    lines = raw.decode().splitlines()
    if rounds < 1 or len(lines) < 2 or lines[-2] != "PASS" or not re.fullmatch(
        r"ok\s+itom\.local/engine/carrier/imap\s+\d+\.\d+s", lines[-1]
    ):
        raise ValueError("missing package verdict")
    it = iter(lines[:-2])

    def take(pattern):
        line = re.sub(r"^account_budget_test\.go:\d+: ", "", next(it, "").strip())
        result = re.fullmatch(pattern, line)
        if not result:
            raise ValueError(f"unexpected or missing record {line!r}")
        return result.groups()

    groups = {key: [] for key in ("up-first", "up-held", "down")}
    for _ in range(rounds):
        take("=== RUN   " + SUITE)
        for mode in ("early", "late"):
            take(f"=== RUN   {SUITE}/{mode}")
            stats = {}
            for d, count in enumerate((2, 34)):
                for series in ("verified", "ordered"):
                    row = take(
                        f"device=0 direction={d} series={series} attempts={count} lost=0 "
                        rf"late=(\d+) times=\{{Count:{count} Min:(\S+) Median:(\S+) "
                        r"P95:(\S+) P99:(\S+) Max:(\S+)\}"
                    )
                    stats[d, series] = int(row[0]), tuple(map(duration, row[1:]))
            for d, count in enumerate((2, 34)):
                (text,) = take(rf"VERIFIED order={mode} dir={d} ns=\[([\d ]+)\]")
                ns = list(map(int, text.split()))
                if len(ns) != count or min(ns) <= 0:
                    raise ValueError("incomplete samples")
                expected = sum(v > 200_000_000 for v in ns), distribution(ns)
                for series in ("verified", "ordered"):
                    if stats[d, series] != expected:
                        raise ValueError("inconsistent distribution")
                if d == 0:
                    first = int(mode == "late")
                    groups["up-first"].append(ns[first])
                    groups["up-held"].append(ns[1-first])
                else:
                    groups["down"].extend(ns)
            take(rf"DEBT order={mode} records=40 data=47440 reserve=1186 "
                 r"failed_tags=2 endpoint_roles=4\+4 remaining_roles=0")
        for suffix in ("", "/early", "/late"):
            take(rf"--- PASS: {SUITE}{suffix} \(\d+\.\d+s\)")
    if next(it, None) is not None:
        raise ValueError("extra records")
    return groups


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("log", type=Path)
    parser.add_argument("--rounds", type=int, default=5)
    args = parser.parse_args()
    raw = args.log.read_bytes()
    groups = parse(raw, args.rounds)
    print("sha256", sha256(raw).hexdigest())
    print("phase attempts verified lost late min_ms median_ms p95_ms p99_ms max_ms")
    for key, samples in groups.items():
        print(key, len(samples), len(samples), 0, sum(v > 200_000_000 for v in samples),
              *(f"{v/1e6:.6f}" for v in distribution(samples)))


if __name__ == "__main__":
    main()
