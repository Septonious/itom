import copy
import unittest
from rc5_eight_account_gate import evaluate, p95


def fixture():
    accounts = [f"a{i:02}" for i in range(1,9)]
    byte_count = 750000000
    data = dict(verified_bytes=byte_count, full_phase_mbps=100.0, half_second_mbps=[100.0]*120,
                max_receiver_gap_after_ramp_ms=100, stream_progress={str(i):dict(verified_bytes=byte_count//8, writer_bytes=byte_count//8) for i in range(8)})
    def phase(i):
        return ("idle", "duplex", "post_load")[i//240]
    return dict(granted_accounts=accounts, stage="complete", success=True,
                Phases=[dict(name="duplex", send_seconds=60, elapsed_seconds=60, streams=8, completed_downloads=8, completed_uploads=8, download=copy.deepcopy(data), upload=copy.deepcopy(data))],
                account_probe_schedule=dict(start_us=0,end_us=180000000,interval_us=250000),
                account_samples=[dict(phase=phase(i), account=accounts[i%8],since_ms=i*250,rtt_ms=249.9,error="") for i in range(720)],
                application_probes=[dict(phase=phase(i),since_start_us=i*250000,elapsed_us=249900) for i in range(720)],
                targets={"loaded_rtt":True})


class TestGate(unittest.TestCase):
    def test_exact_speed_and_strict_latency(self):
        r=fixture(); self.assertTrue(evaluate(r)["diagnostic_complete"])
        self.assertFalse(evaluate(r)["model_validated"])
        for s in r["account_samples"]:
            if s["phase"]=="duplex": s["rtt_ms"]=250
        self.assertFalse(evaluate(r)["performance_pass"])

    def test_nearest_rank_and_no_pooling(self):
        self.assertEqual(p95([1]*95+[999]*5),1)
        self.assertEqual(p95([1]*94+[999]*6),999)
        r=fixture()
        for s in r["application_probes"][240:253]: s["elapsed_us"]=300000
        self.assertFalse(evaluate(r)["performance_pass"])

    def test_missing_failed_or_wrong_account(self):
        for change in (lambda r:r["account_samples"].pop(),lambda r:r["account_samples"][0].update(error="timeout"),lambda r:r["account_samples"][0].update(account="other")):
            r=fixture();change(r);self.assertFalse(evaluate(r)["performance_pass"])

    def test_verified_not_reported_and_rolling(self):
        r=fixture();r["Phases"][0]["upload"]["verified_bytes"]-=10000000
        self.assertFalse(evaluate(r)["performance_pass"])
        r=fixture();r["Phases"][0]["upload"]["half_second_mbps"][20]=0
        self.assertFalse(evaluate(r)["performance_pass"])

    def test_post_recovery_coverage(self):
        r=fixture();r["application_probes"]=r["application_probes"][:481]
        v=evaluate(r);self.assertTrue(v["performance_pass"]);self.assertFalse(v["diagnostic_complete"])

    def test_unqualified_short_screen(self):
        r=fixture();r["Phases"][0]["send_seconds"]=6
        self.assertFalse(evaluate(r)["performance_pass"])

if __name__=="__main__": unittest.main()
