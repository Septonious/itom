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
        if group == "paths" and report.get("granted") and not report.get("dynamic"):
            # Skipped opportunities have no RTT. Do not silently drop a
            # path just because every opportunity in a phase was skipped.
            phases = {"idle", "download", "upload", "post_load"}
            adaptive = phases.copy()
            for name in report.get("application", {}):
                index, _, phase = name.partition("_")
                if index.isdecimal() and phase:
                    phases.add(phase)
                    adaptive.add(name if report.get("light_cycles", 1) > 1 else phase)
            required.update(phase + "/adaptive" for phase in adaptive)
            for phase in phases:
                required.update(phase + "/" + account for account in report["granted"])
        if group == "udp" and "udp" in report:
            required.update(("download", "upload"))
        for phase in sorted(required | rows.keys()):
            check(group + "/" + phase, rows.get(phase, {}))

    # Each opening measures a 64-byte echo after the TLS dial. Concurrent
    # path probes cannot substitute for that first application round trip.
    if "opening_waves" in report or report.get("profile") in ("rc4-pressure", "rc5-mix", "rc5-tail", "rc6-home"):
        check("opening_waves", report.get("opening_waves") or {})
    return failures
