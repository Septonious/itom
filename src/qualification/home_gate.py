"""Check real TLS/TUN application and same-account round trips from a home run."""
import math
from statistics import median
from collections import Counter, defaultdict

IDS = [f"a{i:02}" for i in range(1, 9)]
ALL_IDS = [f"a{i:02}" for i in range(1, 16)]
BURSTS = {100: 1, 500: 4, 2000: 8, 5000: 4}
REVISION = "itom-1-7-0-rc34"


def ramp_summary(rates, seconds):
    """Receiver-only active-interval evidence; exclude post-send drain."""
    active = rates[:seconds * 2]
    ramp = next(((i + 4) / 2 for i in range(len(active) - 3)
                 if min(active[i:i+4]) > 200), None)
    previous = sum(active[-20:-10]) / 10 if len(active) >= 20 else None
    tail = sum(active[-10:]) / 10 if len(active) >= 10 else None
    return {"ramp_to_200_seconds": ramp,
            "first_second_mbps": sum(active[:2]) / 2 if len(active) >= 2 else None,
            "preceding_5s_mbps": previous, "last_5s_mbps": tail,
            "still_ramping": tail > previous * 1.10 if previous is not None else None}


def check(result, seconds, light_cycles, expected_revision=REVISION, *, policy="historical"):
    """Keep archived checks unchanged. Evaluate each Stage II policy on the whole trial."""
    if policy not in ("historical", "strict", "latency", "exit"):
        raise ValueError("unknown qualification policy")
    latency = policy == "latency"
    exit_gate = policy == "exit"
    target = 100 if exit_gate else 150 if latency else 200

    def sufficient(rate):
        return rate >= target if exit_gate or latency else rate > target

    problems = []

    def require(ok, message):
        if not ok:
            problems.append(message)

    def rtts(values, where, quiet=False, *, pinned=False):
        if not values or any(type(x) not in (int, float) or not math.isfinite(x) or x <= 0 for x in values):
            problems.append(f"{where} missing or invalid RTT")
            return
        values = sorted(values)
        p95 = values[math.ceil(.95 * len(values)) - 1]
        if exit_gate:
            mid = median(values)
            if pinned:
                # Single-account diagnostics retain their own coverage and
                # usability veto. They cannot stand in for end-to-end RTT.
                require(mid <= 400, f"{where} median {mid:.3f} ms > 400")
            else:
                require(mid <= 150, f"{where} median {mid:.3f} ms > 150")
                require(p95 < 200, f"{where} p95 {p95:.3f} ms >= 200")
            return
        require(values[-1] <= 200, f"{where} max {values[-1]:.3f} ms > 200")
        if policy == "strict":
            require(median(values) < 125, f"{where} median {median(values):.3f} ms >= 125")
        if latency:
            require(median(values) <= 100, f"{where} median {median(values):.3f} ms > 100")
        if quiet or latency:
            require(p95 <= 150, f"{where} p95 {p95:.3f} ms > 150")

    require(result.get("success") is True and result.get("stage") == "complete",
            "worker failed: " + str(result.get("error", result.get("stage"))))
    if exit_gate:
        require(result.get("encrypted_exit") is True, "encrypted exit required")
    granted = result.get("granted_accounts") or []
    grant_set = set(granted)
    require(result.get("configured_accounts") == 15 and len(granted) == 8
            and len(grant_set) == 8 and grant_set <= set(ALL_IDS),
            "expected eight negotiated accounts from fifteen configured mailboxes")
    provider = result.get("Provider") or {}
    require(provider.get("connection_rejections") == 0, "provider refused a login or did not report admission")
    for metric in ("peak", "successful_logins"):
        counts = provider.get(metric) or {}
        require(set(counts) == set(ALL_IDS), f"{metric}: missing physical account evidence")
        for who in ALL_IDS:
            n = counts.get(who, 0)
            # All server control readers remain warm. Unallocated clients may
            # bootstrap a single reader before the authenticated grant arrives.
            require(n == 8 if who in grant_set else 1 <= n <= 2,
                    f"{metric}: unexpected physical connections on {who}: {n}")
    diag = result.get("diagnostics") or {}
    require(bool(expected_revision) and diag.get("Revision") == expected_revision, "unexpected transport revision")
    tcp = diag.get("QualificationAppTCP", {})
    require(tcp.get("segments_sent", 0) > 0 and tcp.get("segments_received", 0) > 0,
            "no native TUN application TCP evidence")
    mail = diag.get("Mail", {})
    client = diag.get("Client", {})
    require(mail.get("accounts") == 15 and mail.get("allocated_accounts") == 8
            and mail.get("grant_negotiated") is True and client.get("ActiveLines") == 32
            and client.get("TotalLines") == 32,
            "missing full-profile authenticated grant or physical client capacity")
    lines = mail.get("lines", [])
    require(len(lines) == 15 and {row["account"] for row in lines} == set(ALL_IDS),
            "missing configured account diagnostics")
    require({row["account"] for row in lines if row.get("allocated")} == grant_set,
            "diagnostic grant mismatch")
    require(not any(row.get("ready") or row.get("data") or row.get("writer") or row.get("control_writer")
                    for row in lines if row["account"] not in grant_set),
            "unallocated client account remained active")
    payload = {row["account"] for row in lines
               if row.get("ready") and row.get("data") and row.get("peer_verified")
               and min(row.get("UploadBytes", 0), row.get("DownloadBytes", 0)) > 65536}
    require(payload == grant_set, "eight verified bidirectional physical accounts required")
    rtts(result.get("IdleMS"), "idle app", True)
    rtts(result.get("AfterMS"), "post-load app", True)
    phases = result.get("Phases") or []
    require([p["name"] for p in phases] == ["download", "upload"], "missing or reordered speedtest phase")
    for p in phases:
        direction = p["name"]
        if direction not in ("download", "upload"):
            continue
        samples = p[direction]
        require(p.get("success") is True and p["streams"] == 8 and p["send_seconds"] == seconds,
                f"{direction} incomplete transfer")
        elapsed, size = p["elapsed_seconds"], samples["verified_bytes"]
        require(math.isfinite(elapsed) and elapsed >= seconds, f"{direction} invalid phase duration")
        rate = 8 * size / (max(elapsed, .000001) * 1e6)
        require(math.isfinite(rate) and sufficient(rate), f"{direction} verified goodput {rate:.2f} Mbps")
        rates = samples["half_second_mbps"]
        n = seconds * 2
        if n < 30 or len(rates) < n or any(not math.isfinite(x) or x < 0 for x in rates):
            problems.append(f"{direction} incomplete or invalid receiver buckets")
        else:
            floor = min(sum(rates[i:i+20])/20 for i in range(10, n - 19))
            require(sufficient(floor), f"{direction} weakest post-ramp 10s {floor:.2f} Mbps")
            ramp = next(((i + 4) / 2 for i in range(n - 3)
                         if sufficient(min(rates[i:i+4]))), None)
            require(ramp is not None and ramp <= 5,
                    f"{direction} failed sustained {target} Mbps ramp within 5s (observed {ramp})")
            if policy != "historical":
                require(math.isclose(sum(rates) * 62500, size, abs_tol=0.5),
                        f"{direction} receiver buckets disagree with verified bytes")
        rtts(p.get("loaded_ms"), f"{direction} app")
    light = result.get("light") or []
    expected = {}
    for rate, streams in BURSTS.items():
        expected[f"burst_{rate}k"] = (rate * 1000, streams)
        expected[f"idle_after_{rate}k"] = (0, 0)
    require(Counter(p["name"] for p in light) == Counter({k: light_cycles for k in expected}),
            "incomplete burst/idle cycles")
    for p in light:
        phase = p["name"]
        if phase not in expected:
            continue
        rate, streams = expected[phase]
        require(p["offered_bps"] == rate and p["streams"] == streams
                and p["verified_echo_bytes"] == rate * 3 // 8, phase + " incomplete echoed payload")
        require(math.isfinite(p["elapsed_s"]) and p["elapsed_s"] >= 3, phase + " incomplete interval")
        rtts(p["application_ms"], phase + " app", True)
    require(result.get("path_probe_capture") == "production_mail_exit_v1", "missing production path probe evidence")
    require(result.get("path_probe_dropped") == 0, "incomplete path probe capture")
    scope = 2 if result.get("encrypted_exit") else 1
    tokens = set()
    samples = defaultdict(list)
    adaptive = defaultdict(list)
    errors = 0
    for pinned, records in ((True, result.get("account_samples", [])), (False, result.get("adaptive_samples", []))):
        for s in records:
            token = s.get("token")
            require(isinstance(token, int) and token > 0 and token not in tokens, "missing or duplicated probe identity")
            tokens.add(token)
            if s.get("error") or s.get("scope") != scope:
                errors += 1
            if pinned:
                require(s.get("account") in grant_set, "probe outside committed account grant")
                samples[s["phase"], s["account"]].append(s.get("rtt_ms"))
            else:
                require(s.get("account") == "", "adaptive probe must use normal scheduler")
                adaptive[s["phase"]].append(s.get("rtt_ms"))
    require(errors == 0, f"{errors} account probe errors")
    stages = ["idle", "download", "upload", "post_load", *expected] if light_cycles else ["idle", "download", "upload", "post_load"]
    for stage in stages:
        rtts(adaptive[stage], f"{stage} adaptive mail-to-exit", stage not in ("download", "upload"))
        for who in granted:
            rtts(samples[stage, who], f"{stage} {who}", stage not in ("download", "upload"), pinned=True)
    return problems
