#!/usr/bin/env python3
"""RC35 diagnostic comparison; never promotes a build or changes the release gate."""
import argparse
import hashlib
import json
import math
import os
from pathlib import Path
import statistics
import subprocess
import tempfile
import time
from rc35_trace_evidence import evidence as collect_trace_evidence, compact

def write(path, value):
    path.write_text(json.dumps(value, indent=2, allow_nan=False) + "\n")

def digest(path):
    return hashlib.sha256(path.read_bytes()).hexdigest()

def replace_once(text, old, new):
    if text.count(old) != 1:
        raise RuntimeError("comparison fixture source drift: " + old)
    return text.replace(old, new, 1)

def normalize(source, disable_path_probes):
    # These are changes to the comparison worker, not to production transport.
    # Historical workers used 40 ms idle and 500 ms loaded sampling. All
    # comparisons use one independent TLS echo stream at the RC34 cadence.
    worker = source / "src/qualification/worker/main.go"
    original = worker.read_text()
    text = original
    if "time.Sleep(40 * time.Millisecond)" in text:
        text = replace_once(text, "time.Sleep(40 * time.Millisecond)", "time.Sleep(250 * time.Millisecond)")
        text = replace_once(text, "tick := time.NewTicker(500 * time.Millisecond)", "tick := time.NewTicker(250 * time.Millisecond)")
        text = replace_once(text, "for i := 0; i < *postProbes; i++ {", "for i := 0; i < *postProbes; i++ {\n\t\tif i > 0 { time.Sleep(250 * time.Millisecond) }")
    elif "tick := time.NewTicker(250 * time.Millisecond)" not in text:
        raise RuntimeError("unrecognized TLS echo cadence")
    worker.write_text(text)
    # Independent provider propagation sensitivity: these are controlled input
    # values, not measurements of intrinsic field APPEND service.
    provider = source / "src/qualification/provider/main.go"
    before = provider.read_text()
    after = replace_once(before, '} else if *clientLatencyProfile == "home-icmp" {',
        '} else if *clientLatencyProfile == "rc35-low-rtt" {\n'
        '\t\tclientNet.rtts = []time.Duration{6*time.Millisecond, 7*time.Millisecond, 9*time.Millisecond, 12*time.Millisecond}\n'
        '\t\tserverNet.rtts = []time.Duration{3*time.Millisecond, 4*time.Millisecond}\n'
        '\t} else if *clientLatencyProfile == "home-icmp" {')
    provider.write_text(after)
    if disable_path_probes:
        api = source / "src/core/tunnel/api.go"
        api.write_text(replace_once(api.read_text(),
            "client.workers.Go(func(){client.runMailPathProbes(life)})",
            "// RC35 diagnostic ablation only: suppress production probe scheduler."))
    return {"worker_before": hashlib.sha256(original.encode()).hexdigest(),
            "worker_after": digest(worker), "provider_before": hashlib.sha256(before.encode()).hexdigest(),
            "provider_after": digest(provider), "probe_ablation": disable_path_probes}

def stats(values):
    if not values or any(not isinstance(x, (int, float)) or not math.isfinite(x) or x <= 0 for x in values):
        return None
    v = sorted(values)
    return {"n": len(v), "median_ms": statistics.median(v), "p95_ms": v[math.ceil(.95*len(v))-1], "max_ms": v[-1]}

def summarize(data, exitcode, duplex, ceiling=0):
    expected = ["duplex"] if duplex else ["download", "upload"]
    phases = data.get("Phases") or []
    complete = (exitcode == 0 and data.get("success") is True and data.get("stage") == "complete"
                and data.get("encrypted_exit") is True and data.get("configured_accounts") == 15
                and len(set(data.get("granted_accounts") or [])) == 8
                and [p.get("name") for p in phases] == expected)
    client = (data.get("diagnostics") or {}).get("Client", {})
    final_allocated = client.get("AllocatedAccounts")
    negotiated_ceiling = client.get("MaximumAllocatedAccounts")
    if ceiling:
        complete = complete and negotiated_ceiling == ceiling and isinstance(final_allocated, int) and 2 <= final_allocated <= ceiling
    out = {"account_ceiling": ceiling, "negotiated_ceiling": negotiated_ceiling, "final_allocated_accounts": final_allocated, "complete": complete, "exit_code": exitcode, "error": data.get("error"),
           "idle": stats(data.get("IdleMS")), "recovery": stats(data.get("AfterMS")),
           "phases": []}
    for p in phases:
        phase = {"name": p.get("name"), "success": p.get("success") is True, "application_rtt": stats(p.get("loaded_ms")), "elapsed_seconds": p.get("elapsed_seconds"), "send_seconds": p.get("send_seconds")}
        for direction in ("download", "upload"):
            v = p.get(direction) or {}
            rates = v.get("half_second_mbps") or []
            phase[direction] = {"full_phase_mbps": v.get("full_phase_mbps"), "verified_bytes": v.get("verified_bytes"),
                "first_2s_mbps": sum(rates[:4])/4 if len(rates)>=4 else None,
                "time_to_100mbps_s": next(((i+1)/2 for i,r in enumerate(rates) if r>=100),None),
                "max_receiver_gap_after_ramp_ms": v.get("max_receiver_gap_after_ramp_ms"),
                "min_10s_post_ramp_mbps": min((sum(rates[i:i+20])/20 for i in range(10, len(rates)-19)
                    if (i+20)/2 <= min(p.get("elapsed_seconds",0),p.get("send_seconds",0))), default=None)}
        out["phases"].append(phase)
    # Capture selected controller fields from the actual diagnostics without
    # dumping account identifiers or resolver configuration into the CI log.
    def counters(node, path=""):
        found = {}
        if isinstance(node, dict):
            for k,v in node.items():
                key = f"{path}.{k}" if path else k
                if k.startswith("rc35_") and isinstance(v,(int,float)): found[key]=v
                elif isinstance(v,dict): found.update(counters(v,key))
        return found
    out["controller_counters"] = counters(data.get("diagnostics") or {})
    lines = (data.get("diagnostics") or {}).get("Mail",{}).get("lines") or []
    for key in ("rc35_actor_control_starts","rc35_actor_control_overlaps","rc35_piggyback_records"):
        out["controller_counters"][key] = sum(line.get(key,0) for line in lines)
    provider = data.get("Provider") or {}
    out["provider_service"] = {k:provider.get(k) for k in ("append_visibility_us_sum","append_tagged_us_sum","append_service_samples","appended_body_bytes","append_sizes","append_by_class")}
    # Development screen, not an alternative to home_gate.py.
    for name, limit, rate in (("minimum",150,100),("ideal",100,200)):
        passing = complete and all(out[k] and out[k]["median_ms"] < limit for k in ("idle","recovery"))
        for p in out["phases"]:
            passing = passing and p["success"] and p["application_rtt"] and p["application_rtt"]["median_ms"] < limit
            for d in ("download","upload"):
                if p["name"] in (d,"duplex"):
                    passing = passing and p[d]["full_phase_mbps"] is not None and p[d]["full_phase_mbps"] > rate
        out[name+"_screen"] = bool(passing)
    return out

def cpu_cgroup():
    try:
        return {k:int(v) for k,v in (line.split() for line in Path("/sys/fs/cgroup/cpu.stat").read_text().splitlines())}
    except (OSError,ValueError):
        return {}

def profile_summary(binary, profile, dest):
    if not profile.is_file():
        return {"error":"profile missing"}
    try:
        result=subprocess.run(["go","tool","pprof","-top","-nodecount=20",str(binary),str(profile)],
                              capture_output=True,text=True,timeout=30,check=True)
        dest.write_text(result.stdout)
        return {"top":result.stdout.splitlines()[:10]}
    except (OSError,subprocess.SubprocessError) as exc:
        return {"error":str(exc)}

def trial(provider, worker, dest, mode, delay, duration, duplex, label, capture, dns_mode='off', dns_rtt=6, tag_ms=0, ceiling=0, trace_evidence=False, cpu_profile=False):
    dest.mkdir(parents=True)
    with tempfile.TemporaryDirectory() as work, (dest/"log.txt").open("w") as log:
        state = Path(work)
        cfg = state/"provider.json"
        args = [str(provider), "-dir", work, "-accounts", "15", "-client-upload-mbps", "500",
                "-client-download-mbps", "500", "-variable=true", "-literal-minus",
                "-client-latency-profile", mode, "-append-service", f"{delay}ms"]
        if tag_ms: args.extend(["-append-tag-delay", f"{tag_ms}ms"])
        if cpu_profile: args.extend(["-cpu-profile",str(dest/"provider.cpu.pprof")])
        cgroup_before=cpu_cgroup() if cpu_profile else {}
        trial_started=time.monotonic()
        proc = subprocess.Popen(args, stdout=log, stderr=log)
        code = -1
        error = None
        try:
            until = time.monotonic()+15
            while not cfg.is_file():
                if proc.poll() is not None or time.monotonic() >= until:
                    raise RuntimeError("provider startup failed")
                time.sleep(.05)
            # Descriptor contains only generated local fixture endpoints.
            cert = json.loads(cfg.read_text())["root"]
            command = [str(worker), "-provider", str(cfg), "-out", str(dest/"result.json"),
                "-state", str(state/"state"), "-label", label, "-frontend", "native-tun",
                "-active-grant", "8", "-production-grant", "-encrypted-exit", "-duration", f"{duration}s",
                "-streams", "8", "-download-first", "-idle-probes", "24", "-post-probes", "24"]
            if cpu_profile: command.extend(["-cpu",str(dest/"worker.cpu.pprof")])
            if ceiling: command.extend(["-account-ceiling",str(ceiling)])
            if duplex: command.append("-duplex")
            if capture: command.append("-account-probes")
            if dns_mode != "off": command.extend(["-fixture-dns-mode",dns_mode,"-fixture-dns-rtt",f"{dns_rtt}ms"])
            code = subprocess.run(command, env=dict(os.environ, SSL_CERT_FILE=cert), stdout=log,
                stderr=log, timeout=2*duration+180).returncode
        except (RuntimeError, ValueError, OSError, subprocess.TimeoutExpired) as exc:
            error = str(exc)
        finally:
            proc.terminate()
            try: proc.wait(timeout=10)
            except subprocess.TimeoutExpired:
                proc.kill()
                proc.wait()
        try:
            data = json.loads((dest/"result.json").read_text())
        except (OSError, ValueError):
            data = {}
        summary = summarize(data, code, duplex, ceiling)
        if cpu_profile:
            after=cpu_cgroup()
            evidence={"wall_seconds":time.monotonic()-trial_started,"cgroup_delta":{k:after[k]-v for k,v in cgroup_before.items() if k in after},
                      "worker":profile_summary(worker,dest/"worker.cpu.pprof",dest/"worker.cpu.txt"),
                      "provider":profile_summary(provider,dest/"provider.cpu.pprof",dest/"provider.cpu.txt")}
            try: evidence["cpu_max"]=Path("/sys/fs/cgroup/cpu.max").read_text().strip()
            except OSError: pass
            if hasattr(os,"sched_getaffinity"): evidence["available_cpus"]=len(os.sched_getaffinity(0))
            summary["cpu_profile"]=evidence
        if trace_evidence:
            trace = collect_trace_evidence(state/"state",data.get("Phases") or [])
            write(dest/"trace_evidence.json",trace)
            summary["trace_evidence"] = compact(trace)
        if error: summary["harness_error"] = error
        summary.update({"profile":mode, "extra_append_service_ms":delay, "append_tag_delay_ms":tag_ms, "duration_s":duration, "duplex":duplex,
                        "dns_mode":dns_mode,"dns_propagation_rtt_ms":dns_rtt,"fixture_dns":data.get("fixture_dns")})
        if dns_mode != "off":
            evidence = data.get("fixture_dns") or {}
            client = (data.get("diagnostics") or {}).get("Client",{})
            status = client.get("DNS") or {}
            summary["dns_status"] = status
            summary["dns_evidence_complete"] = evidence.get("queries",0)>0 and evidence.get("replies",0)>0
            if dns_mode == "outage": summary["dns_evidence_complete"] = summary["dns_evidence_complete"] and evidence.get("drops",0)>0
            if not summary["dns_evidence_complete"]:
                summary["complete"] = summary["minimum_screen"] = summary["ideal_screen"] = False
        write(dest/"summary.json", summary)
        return summary

def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--source", type=Path, required=True)
    parser.add_argument("--output", type=Path, required=True)
    parser.add_argument("--expected-sha", required=True)
    parser.add_argument("--label", required=True)
    parser.add_argument("--probe-ablation", action="store_true")
    parser.add_argument("--capture", action="store_true")
    parser.add_argument("--trace-evidence", action="store_true")
    parser.add_argument("--cpu-profile", action="store_true", help="diagnostic-only whole-process CPU profiles and runner CPU quota evidence")
    parser.add_argument("--dns-mode", choices=["off","healthy","slow","outage","parallel"], default="off")
    parser.add_argument("--dns-rtt", type=int, default=6)
    parser.add_argument("--service-ms", type=int, choices=[0,40,120])
    parser.add_argument("--bulk-profile", choices=["legacy","bulk512","bulk1024"], default="legacy")
    parser.add_argument("--controller", choices=["legacy","receipt-clocked","service-aware","service-batch","service-empty-first","service-startup","service-feedback-order","service-background","service-shared-occupancy","service-fast-start","service-recovery-publisher","service-urgent-receipts","service-discovery-cadence","service-discovery-simplex","service-feedback-piggyback","service-piggyback-ready"], default="legacy")
    parser.add_argument("--tag-ms", type=int, default=0)
    parser.add_argument("--account-ceiling", type=int, choices=[0,8], default=0)
    parser.add_argument("--duration", type=int, default=15)
    parser.add_argument("--repeats", type=int, default=3)
    parser.add_argument("--require-minimum", action="store_true", help="fail if any complete development screen misses minimum performance")
    parser.add_argument("--profiles", choices=["all","ideal","low-rtt"], default="all")
    a = parser.parse_args()
    if a.repeats < 1 or a.duration < 1: parser.error("positive repeats and duration required")
    if a.tag_ms < 0 or a.tag_ms > 1000: parser.error("--tag-ms must be 0..1000")
    source = a.source.resolve()
    out = a.output.resolve()
    out.mkdir(parents=True, exist_ok=False)
    sha = subprocess.check_output(["git","rev-parse","HEAD"], cwd=source, text=True).strip()
    if sha != a.expected_sha:
        raise RuntimeError("unexpected source identity")
    changes = normalize(source, a.probe_ablation)
    diff = subprocess.check_output(["git","diff","--binary"], cwd=source)
    (out/"fixture.patch").write_bytes(diff)
    manifest = {"source_sha":sha,"label":a.label,"fixture_changes":changes,
                "fixture_patch_sha256":hashlib.sha256(diff).hexdigest(),
                "qualification":False,"cpu_profile":a.cpu_profile,"account_ceiling":a.account_ceiling,"controller":a.controller,"bulk_profile":a.bulk_profile,"append_tag_delay_ms":a.tag_ms,"dns":a.dns_mode,"dns_propagation_rtt_ms":a.dns_rtt,
                "go":subprocess.check_output(["go","version"],text=True).strip(),"runs":[]}
    write(out/"manifest.json",manifest)
    with tempfile.TemporaryDirectory() as bins:
        provider, worker = (Path(bins)/n for n in ("provider","worker"))
        for name,path in (("provider",provider),("worker",worker)):
            enabled = []
            if a.controller != "legacy": enabled.append("itom_rc35_controller")
            if a.controller in ("service-aware","service-batch","service-empty-first","service-startup","service-feedback-order","service-background","service-shared-occupancy","service-fast-start","service-recovery-publisher","service-urgent-receipts","service-discovery-cadence","service-discovery-simplex","service-feedback-piggyback","service-piggyback-ready"): enabled.append("itom_rc35_service_tail")
            if a.controller in ("service-batch","service-empty-first","service-startup","service-feedback-order","service-background","service-shared-occupancy","service-fast-start","service-recovery-publisher","service-urgent-receipts","service-discovery-cadence","service-discovery-simplex","service-feedback-piggyback","service-piggyback-ready"): enabled.append("itom_rc35_ack_batch")
            if a.controller in ("service-empty-first","service-startup","service-feedback-order","service-background","service-shared-occupancy","service-fast-start","service-recovery-publisher","service-urgent-receipts","service-discovery-cadence","service-discovery-simplex","service-feedback-piggyback","service-piggyback-ready"): enabled.append("itom_rc35_empty_first")
            if a.controller in ("service-startup","service-feedback-order","service-background","service-shared-occupancy","service-fast-start","service-recovery-publisher","service-urgent-receipts","service-discovery-cadence","service-discovery-simplex","service-feedback-piggyback","service-piggyback-ready"): enabled.append("itom_rc35_startup")
            if a.controller == "service-feedback-order": enabled.append("itom_rc35_feedback_order")
            if a.controller in ("service-background","service-discovery-cadence","service-discovery-simplex","service-feedback-piggyback","service-piggyback-ready"): enabled.append("itom_rc35_background_receipts")
            if a.controller in ("service-discovery-cadence","service-discovery-simplex"): enabled.append("itom_rc35_discovery_cadence")
            if a.controller == "service-discovery-simplex": enabled.append("itom_rc35_discovery_simplex")
            if a.controller in ("service-feedback-piggyback","service-piggyback-ready"): enabled.append("itom_rc35_feedback_piggyback")
            if a.controller == "service-piggyback-ready": enabled.append("itom_rc35_piggyback_ready")
            if a.controller == "service-shared-occupancy": enabled.append("itom_rc35_shared_occupancy")
            if a.controller == "service-fast-start": enabled.append("itom_rc35_fast_start")
            if a.controller in ("service-recovery-publisher","service-urgent-receipts"): enabled.extend(["itom_rc35_recovery_publisher","itom_rc35_background_receipts","itom_rc35_fast_start"])
            if a.controller == "service-urgent-receipts": enabled.append("itom_rc35_urgent_receipts")
            if a.bulk_profile == "bulk512": enabled.append("itom_rc35_bulk512")
            if a.bulk_profile == "bulk1024": enabled.append("itom_rc35_bulk1024")
            tags = ["-tags="+",".join(enabled)] if enabled else []
            subprocess.run(["go","build","-trimpath","-mod=readonly",*tags,"-o",str(path),"./"+name],
                cwd=source/"src/qualification",check=True)
            manifest[name+"_sha256"]=digest(path)
        profiles = [("home",0),("rc35-low-rtt",0),("rc35-low-rtt",40),("rc35-low-rtt",120)]
        if a.profiles == "ideal": profiles=profiles[:1]
        elif a.profiles == "low-rtt": profiles=profiles[1:]
        if a.service_ms is not None: profiles=[x for x in profiles if x[1]==a.service_ms]
        for mode,delay in profiles:
            for repeat in range(a.repeats):
                for duplex in (False,True):
                    label=f"{mode}-{delay}ms-r{repeat+1}-{'duplex' if duplex else 'sequential'}"
                    result=trial(provider,worker,out/label,mode,delay,a.duration,duplex,a.label,
                                 (a.capture or a.label=="rc34") and not a.probe_ablation,a.dns_mode,a.dns_rtt,a.tag_ms,a.account_ceiling,a.trace_evidence,a.cpu_profile)
                    manifest["runs"].append({"name":label,**result})
                    write(out/"manifest.json",manifest)
                    print(label,json.dumps(result),flush=True)
    runs = manifest["runs"]
    manifest["development_verdict"] = {
        "expected": len(profiles)*a.repeats*2,
        "completed": sum(r["complete"] is True for r in runs),
        "minimum_passes": sum(r["minimum_screen"] is True for r in runs),
        "ideal_passes": sum(r["ideal_screen"] is True for r in runs),
        "minimum_all": len(runs)==len(profiles)*a.repeats*2 and all(r["minimum_screen"] is True for r in runs),
    }
    write(out/"manifest.json",manifest)
    print("development_verdict",json.dumps(manifest["development_verdict"]),flush=True)
    return 0 if runs and all(r["complete"] for r in runs) and (not a.require_minimum or manifest["development_verdict"]["minimum_all"]) else 1

if __name__ == "__main__":
    raise SystemExit(main())
