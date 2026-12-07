"""Matched mobile diagnostics, not a production or VLESS qualification."""
import argparse
import json
import math
from pathlib import Path
import tempfile
from run_home import build, run, output

def rtt(values):
    samples = sorted(x for x in values if isinstance(x, (int, float)) and math.isfinite(x) and x > 0)
    return dict(count=len(samples), p50=samples[math.ceil(.5*len(samples))-1], p95=samples[math.ceil(.95*len(samples))-1], p99=samples[math.ceil(.99*len(samples))-1], max=samples[-1]) if samples else dict(count=0)

def summarize(data, seconds, down, up):
    phases = {}
    for p in data.get("Phases") or []:
        direction = p["name"]
        if direction not in ("download", "upload"):
            continue
        d = p[direction]
        rates = d.get("half_second_mbps", [])[:2*seconds]
        offered = down if direction == "download" else up
        target = .8 * offered
        phases[direction] = {
            "receiver_goodput_mbps": 8*d["verified_bytes"]/max(p["elapsed_seconds"], 1e-6)/1e6,
            "first_5s_mbps": sum(rates[:10])/10 if len(rates)>=10 else None,
            "first_10s_mbps": sum(rates[:20])/20 if len(rates)>=20 else None,
            "first_15s_mbps": sum(rates[:30])/30 if len(rates)>=30 else None,
            "ramp_to_80pct_of_link_seconds": next(((i+4)/2 for i in range(len(rates)-3) if min(rates[i:i+4])>=target), None),
            "rtt_ms": rtt(p.get("loaded_ms") or []),
            "success": p.get("success"),
        }
    probes = data.get("account_samples") or []
    return {"version": (data.get("diagnostics") or {}).get("Revision"), "fixture_label": data.get("version"), "success": data.get("success"), "startup_ms": data.get("startup_ms"), "idle_rtt_ms": rtt(data.get("IdleMS") or []), "post_rtt_ms": rtt(data.get("AfterMS") or []), "account_rtt_ms": rtt([s.get("rtt_ms") for s in probes if not s.get("error")]), "account_errors": sum(bool(s.get("error")) for s in probes), "phases": phases}

def main():
    ap = argparse.ArgumentParser(description=__doc__)
    ap.add_argument("output", type=Path)
    ap.add_argument("--profile", choices=["home","mobile"], default="mobile")
    ap.add_argument("--revision", default="itom-1-7-0-rc22")
    ap.add_argument("--fixed-accounts", type=int, choices=[8,10,12,15], help="fixed configured-account diagnostic, not dynamic grant qualification")
    ap.add_argument("--down", type=int, required=True)
    ap.add_argument("--up", type=int, required=True)
    ap.add_argument("--seconds", type=int, choices=[15,60], required=True)
    a = ap.parse_args()
    out = a.output.resolve()
    out.mkdir(parents=True, exist_ok=False)
    with tempfile.TemporaryDirectory() as name:
        provider, worker = (Path(name) / n for n in ("provider","worker"))
        manifest = {"provider_sha256": build("provider",provider), "worker_sha256":build("worker",worker), "down_mbps":a.down,"up_mbps":a.up,"seconds":a.seconds, "fixed_configured_accounts":a.fixed_accounts}
        output(out/"manifest.json",manifest)
        errors = run(provider,worker,out/"run",a.seconds,"minus",1,False,profile=a.profile,upload_mbps=a.up,download_mbps=a.down,diagnostic=True,fixed_accounts=a.fixed_accounts)
        data = json.loads((out/"run"/"result.json").read_text())
        revision = (data.get("diagnostics") or {}).get("Revision")
        if revision != a.revision:
            errors.append("unexpected transport revision: " + str(revision))
        if a.fixed_accounts is not None:
            diag = (data.get("diagnostics") or {}).get("Mail") or {}
            allocated = diag.get("allocated_accounts")
            if allocated != a.fixed_accounts:
                errors.append(f"fixed allocation was not achieved: {allocated!r} != {a.fixed_accounts}")
        output(out/"summary.json",summarize(data,a.seconds,a.down,a.up))
        output(out/"errors.json",errors)
        return bool(errors)

if __name__ == "__main__":
    raise SystemExit(main())
