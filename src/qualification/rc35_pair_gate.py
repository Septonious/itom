"""Additional matched-fixture regression screen; never substitutes for home/mobile qualification."""
import argparse
import json
import math
from pathlib import Path
from statistics import median

# Experimental comparison guardrails, not a change to the original home gate.
# Keep baseline-relative tolerances explicit and independent of the absolute
# development thresholds checked on every candidate repetition.
PROVENANCE=("source_sha","fixture_patch_sha256","go","account_ceiling","bulk_profile",
            "append_tag_delay_ms","dns","dns_propagation_rtt_ms")
RUN_FIELDS=("profile","extra_append_service_ms","append_tag_delay_ms","duration_s",
            "duplex","dns_mode","dns_propagation_rtt_ms")

def positive(value):
    return isinstance(value,(int,float)) and not isinstance(value,bool) and math.isfinite(value) and value>0

def compare(baseline, candidate, repeats=3):
    errors=[]
    for field in PROVENANCE:
        if field not in baseline or field not in candidate or baseline[field]!=candidate[field]:
            errors.append("provenance mismatch: "+field)
    if not baseline.get("controller") or baseline.get("controller")==candidate.get("controller") or not candidate.get("controller"):
        errors.append("distinct known controller labels required")
    def index(manifest):
        result={}
        for r in manifest.get("runs",[]):
            name=r.get("name")
            if not isinstance(name,str) or not name or name in result:
                errors.append("duplicate or missing run identity")
                continue
            result[name]=r
        return result
    b,c=index(baseline),index(candidate)
    if len(b)!=2*repeats or b.keys()!=c.keys():
        errors.append("missing or unmatched repetitions")
    if errors:
        return {"pass":False,"errors":errors,"comparisons":[],"qualification":False}
    observations={}
    for name in sorted(b):
        old,new=b[name],c[name]
        for field in RUN_FIELDS:
            if field not in old or field not in new or old[field]!=new[field]:
                errors.append(name+": fixture mismatch "+field)
        if old.get("complete") is not True or new.get("complete") is not True:
            errors.append(name+": incomplete execution")
        if new.get("minimum_screen") is not True:
            errors.append(name+": absolute minimum screen failed")
        if new.get("extra_append_service_ms")==0 and new.get("append_tag_delay_ms")==0 and new.get("dns_mode")=="off":
            if new.get("ideal_screen") is not True:
                errors.append(name+": ideal fixture target failed")
        expected=["duplex"] if new.get("duplex") is True else ["download","upload"]
        if [p.get("name") for p in old.get("phases",[])]!=expected or [p.get("name") for p in new.get("phases",[])]!=expected:
            errors.append(name+": missing or unexpected phase")
            continue
        for op,np in zip(old["phases"],new["phases"]):
            phase=np["name"]
            if op.get("success") is not True or np.get("success") is not True:
                errors.append(name+": unsuccessful phase "+phase)
            metrics=[("median_ms",(op.get("application_rtt") or {}).get("median_ms"),(np.get("application_rtt") or {}).get("median_ms")),
                     ("p95_ms",(op.get("application_rtt") or {}).get("p95_ms"),(np.get("application_rtt") or {}).get("p95_ms"))]
            for direction in ("download","upload"):
                if phase in (direction,"duplex"):
                    metrics.append((direction+"_mbps",(op.get(direction) or {}).get("full_phase_mbps"),(np.get(direction) or {}).get("full_phase_mbps")))
            for metric,ov,nv in metrics:
                if not positive(ov) or not positive(nv):
                    errors.append(name+": invalid "+phase+" "+metric)
                    continue
                observations.setdefault((phase,metric),[]).append((ov,nv))
    summaries=[]
    for (phase,metric),values in sorted(observations.items()):
        if len(values)!=repeats:
            errors.append(phase+" "+metric+": incorrect repeat count")
        old=median(x[0] for x in values)
        new=median(x[1] for x in values)
        if metric.endswith("_mbps"):
            passes=new>=old*.90
        elif metric=="median_ms":
            passes=new<=old+max(10,old*.15)
        else:
            passes=new<=old+max(25,old*.25)
        summaries.append({"phase":phase,"metric":metric,"baseline":old,"candidate":new,"pass":passes})
        if not passes:
            errors.append(phase+" "+metric+": material regression")
    return {"pass":not errors,"errors":errors,"comparisons":summaries,"qualification":False}

def main():
    parser=argparse.ArgumentParser(description=__doc__)
    parser.add_argument("baseline",type=Path)
    parser.add_argument("candidate",type=Path)
    parser.add_argument("--repeats",type=int,default=3)
    parser.add_argument("--output",type=Path)
    args=parser.parse_args()
    if args.repeats<3: parser.error("at least three repeats required")
    result=compare(json.loads(args.baseline.read_text()),json.loads(args.candidate.read_text()),args.repeats)
    raw=json.dumps(result,indent=2,allow_nan=False)+"\n"
    if args.output: args.output.write_text(raw)
    print(raw,end="")
    return 0 if result["pass"] else 1

if __name__=="__main__":
    raise SystemExit(main())
