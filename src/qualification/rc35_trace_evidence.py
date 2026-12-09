"""Summarize numerical evidence from existing generated-fixture trace files."""
import json
from pathlib import Path

SESSION = ("streams","pending_bytes","delivery_flight_bytes","delivery_window_bytes",
           "bulk_delivered_bytes","bulk_delivery_bytes_per_second","bulk_pacing_bytes_per_second",
           "bulk_receipt_rtt_ms","interactive_receipt_rtt_ms","receipt_backpressure",
           "retransmissions","relative_queue_guard_active","bulk_window_limited",
           "rc35_provider_tagged_ms","rc35_provider_command_ms","rc35_provider_accounts",
           "rc35_startup_hints","rc35_provider_tail_receipts")
LINE_SUM = ("queued_mime_bytes","data_appended_messages","control_appended_messages",
            "data_mime_bytes","control_mime_bytes","rc35_actor_control_starts",
            "rc35_actor_control_overlaps")

def evidence(root, phases):
    rows, invalid = [], 0
    for path in sorted(Path(root).rglob("transport-trace.jsonl*")):
        relative = path.relative_to(root)
        side = relative.parts[0] if relative.parts else ""
        if side not in ("client","server") or not path.is_file():
            continue
        for line in path.read_text(errors="replace").splitlines():
            try:
                v=json.loads(line)
            except ValueError:
                invalid+=1
                continue
            if not isinstance(v,dict) or not isinstance(v.get("SampledAtMS"),int):
                continue
            at=v["SampledAtMS"]
            phase=next((p for p in phases if p.get("phase_started_ms",0)<=at<=p.get("phase_completed_ms",0)),None)
            if phase is None: continue
            row={"side":side,"phase":phase["name"],"t_ms":at-phase["phase_started_ms"]}
            if v.get("Event") in ("runtime","client_runtime") and isinstance(v.get("Session"),dict):
                sess=v["Session"]
                mail=v.get("Mail") or {}
                row.update({k:sess[k] for k in SESSION if isinstance(sess.get(k),(int,float,bool))})
                row["allocated"]=mail.get("allocated_accounts")
                row["grant_changing"]=mail.get("grant_changing")
                for k in LINE_SUM:
                    row[k]=sum(l.get(k,0) for l in mail.get("lines",[]) if isinstance(l.get(k,0),(int,float)))
                rows.append(row)
            elif v.get("Event")=="account_controller":
                row["target_accounts"]=v.get("TargetAccounts")
                row["reason"]=v.get("Reason")
                row["account_controller"]=True
                rows.append(row)
    rows.sort(key=lambda r:(r["phase"],r["t_ms"],r["side"]))
    return {"rows":rows,"invalid_lines":invalid,"runtime_samples":{
        side:sum(r["side"]==side and not r.get("account_controller") for r in rows) for side in ("client","server")}}

def compact(trace):
    # First six seconds plus late runtime samples; bounded stdout.
    out={}
    for side in ("client","server"):
        for phase in ("download","upload","duplex"):
            rows=[r for r in trace["rows"] if r["side"]==side and r["phase"]==phase and not r.get("account_controller")]
            if not rows: continue
            selected=[r for r in rows if r["t_ms"]<=6500]
            if rows[-1] not in selected: selected.append(rows[-1])
            out[side+"_"+phase]=[
                [r.get("t_ms"),r.get("allocated"),r.get("pending_bytes"),r.get("delivery_flight_bytes"),
                 r.get("delivery_window_bytes"),r.get("bulk_delivery_bytes_per_second"),
                 r.get("bulk_receipt_rtt_ms"),r.get("interactive_receipt_rtt_ms"),
                 r.get("queued_mime_bytes"),r.get("rc35_provider_tagged_ms"),r.get("relative_queue_guard_active")]
                for r in selected]
    return {"columns":["t_ms","allocated","pending_B","flight_B","window_B","delivery_Bps",
                        "bulk_receipt_ms","control_receipt_ms","queued_MIME_B","tagged_ms","guard"],
            "runtime_samples":trace["runtime_samples"],"series":out}
