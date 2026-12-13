"""Verify complete independent endpoint runs before reporting local timing."""
import argparse
from hashlib import sha256
from pathlib import Path
import re

from budget_results import distribution


def parse(raw, rounds):
    lines = iter(raw.decode().splitlines())
    if rounds < 1:
        raise ValueError("invalid round count")

    def take(pattern):
        line = re.sub(r"^process_budget_test\.go:\d+: ", "", next(lines, "").strip())
        match = re.fullmatch(pattern, line)
        if not match:
            raise ValueError(f"unexpected or missing record {line!r}")
        return match.groups()

    groups = {name: [] for name in ("up-first", "up-held", "down")}

    def pair(index, early):
        gen, offset = 2*index+1, 20*index
        up = "up-first" if early else "up-held"

        def sample(g, uid):
            values = take(rf"SAMPLE gen={g} id={uid} visible=(\d+) reserve=(\d+) "
                          r"wait=(\d+) call=(\d+) service=(\d+) persist=(\d+) total=(\d+)")
            visible, reserve, wait, call, service, persist, total = map(int, values)
            if (min(visible, reserve, call, service, persist) <= 0 or reserve > visible
                    or service > call or total != visible + wait + call + persist):
                raise ValueError("inconsistent timing")
            return total, wait, service, reserve, persist, call - service

        def command(g, uid, hidden):
            (duration,) = take(rf"COMMAND gen={g} id={uid} hidden={hidden} service=([1-9]\d*)")
            return int(duration)

        if early:
            upload = sample(gen, offset+3)
        for i in range(4, 21):
            down = sample(gen+1, offset+i)
            if i != 20:
                groups["down"].append((*down, command(gen+1, offset+i, "false")))
        if not early:
            upload = sample(gen, offset+3)
        if index:
            groups["down"].append((*down, command(gen+1, offset+20, "false")))
        groups[up].append((*upload, command(gen, offset+3, "true")))
        if not index:
            groups["down"].append((*down, command(gen+1, offset+20, "false")))
        take(rf"JOIN round={index} records={offset+20} hidden=1 roles=0")

    for _ in range(rounds):
        take("=== RUN   TestProcessBudget")
        for order in ("early", "late"):
            take(f"=== RUN   TestProcessBudget/{order}")
            pair(0, order == "early")
            pair(1, order == "late")
            take(f"ACCOUNT order={order} records=40 data=47440 reserve=1186 denied=1")
        for suffix in ("", "/early", "/late"):
            take(rf"--- PASS: TestProcessBudget{suffix} \(\d+\.\d+s\)")
    take("PASS")
    take(r"ok\s+itom\.local/engine/carrier/imap\s+\d+\.\d+s")
    if next(lines, None) is not None:
        raise ValueError("extra records")
    return groups


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("log", type=Path)
    parser.add_argument("--rounds", type=int, default=3)
    args = parser.parse_args()
    raw = args.log.read_bytes()
    groups = parse(raw, args.rounds)
    print("sha256", sha256(raw).hexdigest())
    print("direction metric count over_200_ms min_ms median_ms p95_ms p99_ms max_ms")
    metrics = ("receipt", "wait", "read", "reserve", "persist", "call_remainder", "append")
    for group, samples in groups.items():
        for metric, series in zip(metrics, zip(*samples, strict=True), strict=True):
            print(group, metric, len(series), sum(ns > 200_000_000 for ns in series),
                  *(f"{v/1e6:.6f}" for v in distribution(series)))


if __name__ == "__main__":
    main()
