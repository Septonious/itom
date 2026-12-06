#!/usr/bin/env python3
"""RC5 eight-account diagnostic screen. Never a production qualification.

Independently recompute goodput and nearest-rank P95 from raw common-worker
results. Keep earlier correctness, ramp/gap and calibration gates separate.
"""
import argparse
import json
import math
from pathlib import Path

FLOOR_MBPS = 100.0
P95_LIMIT_MS = 250.0


def valid_number(v):
    return isinstance(v, (int, float)) and not isinstance(v, bool) and math.isfinite(v)


def p95(values):
    ordered = sorted(values)
    return ordered[math.ceil(.95 * len(ordered)) - 1] if ordered else None


def evaluate(result):
    failures, integrity, coverage, guards = [], [], [], []
    report = {"throughput": {}, "rtt": {}}
    accounts = result.get("granted_accounts", [])
    if len(accounts) != 8 or len(set(accounts)) != 8:
        integrity.append("expected exactly eight distinct granted accounts")
    if result.get("stage") != "complete" or result.get("success") is not True:
        integrity.append("worker did not complete successfully")
    phases = result.get("Phases", [])
    expected = {"duplex"} if any(x.get("name") == "duplex" for x in phases) else {"download", "upload"}
    if len(phases) != len(expected) or {x.get("name") for x in phases} != expected:
        integrity.append("missing or duplicate throughput phase")
    for phase in phases:
        name = phase["name"]
        send = phase.get("send_seconds", 0)
        elapsed = phase.get("elapsed_seconds", 0)
        if not valid_number(send) or not valid_number(elapsed) or send < 60 or elapsed < send:
            integrity.append(f"{name}: insufficient or invalid sustained duration")
            continue
        for direction in ("download", "upload") if name == "duplex" else (name,):
            key = f"{name}/{direction}"
            data = phase.get(direction, {})
            byte_count = data.get("verified_bytes", -1)
            if not isinstance(byte_count, int) or isinstance(byte_count, bool) or byte_count <= 0:
                integrity.append(f"{key}: no valid sink bytes")
                continue
            actual = byte_count * 8 / elapsed / 1e6
            claimed = data.get("full_phase_mbps")
            if not valid_number(claimed) or abs(actual - claimed) > .01:
                integrity.append(f"{key}: inconsistent goodput")
            streams = phase.get("streams", 0)
            complete = phase.get("completed_downloads" if direction == "download" else "completed_uploads", 0)
            progress = data.get("stream_progress", {})
            if streams != 8 or complete != streams or len(progress) != streams or sum(x.get("verified_bytes", -1) for x in progress.values()) != byte_count or any(x.get("verified_bytes") != x.get("writer_bytes") for x in progress.values()):
                integrity.append(f"{key}: incomplete or inconsistent stream accounting")
            if direction == "download" and phase.get("deadline_aborted_downloads", 0):
                integrity.append(f"{key}: deadline-aborted stream")
            rates = data.get("half_second_mbps", [])
            n = int(send * 2)
            rolling = None
            ramp = False
            if len(rates) < n or any(not valid_number(v) or v < 0 for v in rates):
                integrity.append(f"{key}: missing/invalid rate bins")
            else:
                ramp = any(min(rates[i:i+4]) >= FLOOR_MBPS for i in range(7))
                rolling = min(sum(rates[i:i+20])/20 for i in range(10, n-19))
                if rolling < FLOOR_MBPS:
                    failures.append(f"{key}: rolling 10s {rolling:.2f} Mbps")
            gap = data.get("max_receiver_gap_after_ramp_ms")
            if not ramp:
                guards.append(f"{key}: no sustained ramp within 5s")
            if not valid_number(gap) or gap >= 500:
                guards.append(f"{key}: receiver gap >=500ms or missing")
            if actual < FLOOR_MBPS:
                failures.append(f"{key}: full phase {actual:.2f} Mbps")
            report["throughput"][key] = dict(full_phase_mbps=actual, rolling10_min_mbps=rolling, ramp_within_5s=ramp, receiver_gap_ms=gap)
    required_phases = expected | {"idle", "post_load"}
    for kind, samples, key, scale in (("application", result.get("application_probes", []), "elapsed_us", .001), ("pinned", result.get("account_samples", []), "rtt_ms", 1)):
        for phase in sorted(required_phases):
            subset = [s for s in samples if s.get("phase") == phase]
            values = [s[key]*scale for s in subset if not s.get("error") and valid_number(s.get(key)) and s[key] > 0]
            if len(values) != len(subset):
                integrity.append(f"{kind}/{phase}: {len(subset)-len(values)} failed or invalid probes")
            if not values:
                integrity.append(f"{kind}/{phase}: no valid samples")
            latency = p95(values)
            if latency is not None and latency >= P95_LIMIT_MS:
                failures.append(f"{kind}/{phase}: P95 {latency:.2f}ms >=250ms")
            report["rtt"][f"{kind}/{phase}"] = {"count": len(values), "p95_ms": latency, "max_ms": max(values, default=None)}
            if phase in ("idle", "post_load"):
                # Schedule/timestamp span is a coverage check, not an inferred
                # latency sample. A few post probes cannot qualify recovery.
                field, divisor = ("since_start_us", 1e6) if kind == "application" else ("since_ms", 1000)
                times = [s[field] for s in subset if valid_number(s.get(field))]
                # Nominal 60-second phase, account for subsecond boundary granularity.
                if len(times) < 2 or (max(times)-min(times))/divisor < 59:
                    coverage.append(f"{kind}/{phase}: less than 60s observation coverage")
    sched = result.get("account_probe_schedule") or {}
    start,end,interval = (sched.get(k) for k in ("start_us","end_us","interval_us"))
    samples = result.get("account_samples", [])
    if not all(isinstance(v,int) for v in (start,end,interval)) or interval != 250000 or start < 0 or end <= start:
        integrity.append("missing or invalid pinned schedule")
    else:
        count = (end-start+interval-1)//interval
        if len(samples) != count or len(accounts) != 8 or any(s.get("since_ms") != (start+i*interval)//1000 or s.get("account") != accounts[i%8] for i,s in enumerate(samples)):
            integrity.append("pinned schedule has missing, duplicated or wrongly attributed observations")
    report.update(performance_pass=not failures and not integrity and bool(report["throughput"]) and bool(report["rtt"]), performance_failures=failures, integrity_failures=integrity, coverage_gaps=coverage, ramp_stall_failures=guards, diagnostic_complete=not (failures or integrity or coverage or guards), model_validated=False)
    return report


def main():
    p=argparse.ArgumentParser(description=__doc__)
    p.add_argument("result", type=Path)
    args=p.parse_args()
    r=evaluate(json.loads(args.result.read_text()))
    print(json.dumps(r, indent=2, allow_nan=False))
    return 0 if r["diagnostic_complete"] else 1

if __name__ == "__main__":
    raise SystemExit(main())
