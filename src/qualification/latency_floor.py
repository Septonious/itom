"""A per-phase usability veto. This cannot award either home throughput policy."""

from math import isfinite


def latency_failures(report):
    failures = []

    def check(name, row):
        median = row.get("median")
        if (not row.get("replies") or not isinstance(median, (int, float))
                or not isfinite(median) or median <= 0):
            failures.append(name + " missing RTT")
        elif median > 400:
            failures.append(name + " median above 400 ms")
        if row.get("lost"):
            failures.append(name + " incomplete")

    for group in ("application", "udp", "paths"):
        rows = report.get(group, {})
        required = set()
        if group == "application":
            required.update(("idle", "download", "upload", "post_load"))
        if group == "udp" and "udp" in report:
            required.update(("download", "upload"))
        for phase in sorted(required | rows.keys()):
            check(group + "/" + phase, rows.get(phase, {}))

    # Each opening measures a 64-byte echo after the TLS dial. Concurrent
    # path probes cannot substitute for that first application round trip.
    if "opening_waves" in report or report.get("profile") in ("rc4-pressure", "rc5-mix", "rc5-tail", "rc6-home"):
        check("opening_waves", report.get("opening_waves") or {})
    return failures
