"""A per-phase usability veto. This cannot award either home throughput policy."""

from math import isfinite


def latency_failures(report):
    failures = []
    for group in ("application", "udp", "paths"):
        rows = report.get(group, {})
        required = set()
        if group == "application":
            required.update(("idle", "download", "upload", "post_load"))
        if group == "udp" and "udp" in report:
            required.update(("download", "upload"))
        for phase in sorted(required | rows.keys()):
            row = rows.get(phase, {})
            median = row.get("median")
            name = group + "/" + phase
            if (not row.get("replies") or not isinstance(median, (int, float))
                    or not isfinite(median) or median <= 0):
                failures.append(name + " missing RTT")
            elif median > 400:
                failures.append(name + " median above 400 ms")
            if row.get("lost"):
                failures.append(name + " incomplete")
    return failures
