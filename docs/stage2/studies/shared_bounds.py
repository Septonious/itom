"""Optimistic command capacity for each burst in the shared-link replay."""
import argparse
import csv
from pathlib import Path
import sys

from shared_link import collect, require


def capacity(period_ms, hold_ms, width, device, role):
    """All four writers are idle at release, with zero queue and scheduler cost."""
    start = (5 + 6*device + (12 if role == "2M" else 0))*1000
    # Staggered releases are exactly j*period/4 in ms. Include both
    # endpoints as the last light write is released exactly at the end.
    bulk = (start+3000)*4//period_ms - (start*4+period_ms-1)//period_ms + 1
    light = 733 if role == "2M" else 184
    commands = bulk + (light+width-1)//width
    # Each publication takes 40 ms. The minimum raw legs add at least
    # 15 + 20 ms. Even the last release has only 85 ms to start.
    available = 4*(1+(3000+200-115)//hold_ms)
    return commands, available


def bounds(writes):
    groups = {}
    for r in writes:
        key = tuple(r[k] for k in ("group", "period_ms", "hold_ms", "width", "reverse",
                                   "device", "direction", "policy"))
        groups.setdefault(key, {})[r["role"]] = r["late"]
    for (group, period, hold, width, reverse, device, direction, policy), late in groups.items():
        # The two release intervals are disjoint. An outstanding command
        # from outside the interval can only reduce the available service.
        minimum = 0
        for role in ("500k", "2M"):
            need, available = capacity(period, hold, width, device, role)
            minimum += max(0, need-available)
        observed = sum(late.values())
        require(observed >= minimum, "observations contradict the release bound")
        yield dict(group=group, period_ms=period, hold_ms=hold, width=width,
                   reverse=reverse, device=device, direction=direction, policy=policy,
                   late_floor=minimum, late=observed)


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("log", type=Path)
    _, series = collect(parser.parse_args().log.read_text().splitlines())
    rows = list(bounds(series))
    writer = csv.DictWriter(sys.stdout, fieldnames=rows[0], lineterminator="\n")
    writer.writeheader()
    writer.writerows(rows)
