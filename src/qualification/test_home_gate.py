import unittest

from home_gate import ALL_IDS, BURSTS, IDS, REVISION, check, ramp_summary


def control():
    # Boundary tests for the release decision only. The runner supplies socket data.
    phases = []
    for direction in ("download", "upload"):
        phases.append({"name": direction, "streams": 8, "success": True, "elapsed_seconds": 15,
                       "send_seconds": 15, "loaded_ms": [80], "completed_downloads": 8, "completed_uploads": 8,
                       direction: {"verified_bytes": 400_000_000, "half_second_mbps": [215]*30, "max_receiver_gap_after_ramp_ms": 80}})
    light = []
    for rate, streams in BURSTS.items():
        for name, bps, n in [(f"burst_{rate}k", rate*1000, streams), (f"idle_after_{rate}k", 0, 0)]:
            light.append(dict(name=name, streams=n, offered_bps=bps, elapsed_s=3,
                              verified_echo_bytes=bps*3//8, application_ms=[80]))
    stages = ["idle", "download", "upload", "post_load", *(p["name"] for p in light)]
    return {
        "success": True, "stage": "complete", "configured_accounts": 15, "granted_accounts": IDS,
        "Provider": {"connection_rejections": 0, "peak": {i: 8 if i in IDS else 2 for i in ALL_IDS},
                     "successful_logins": {i: 8 if i in IDS else 2 for i in ALL_IDS}},
        "diagnostics": {"Revision": REVISION, "QualificationAppTCP": {"segments_sent": 2, "segments_received": 2},
                        "Client": {"ActiveLines": 32, "TotalLines": 32},
                        "Mail": {"accounts": 15, "allocated_accounts": 8, "grant_negotiated": True,
                                 "lines": [dict(account=i, allocated=i in IDS, ready=i in IDS, data=i in IDS, peer_verified=i in IDS,
                                                UploadBytes=90000, DownloadBytes=90000) for i in ALL_IDS]}},
        "IdleMS": [80], "AfterMS": [80], "Phases": phases, "light": light,
        "account_samples": [dict(phase=s, account=i, rtt_ms=80) for s in stages for i in IDS],
    }


class HomeGateTests(unittest.TestCase):
    def test_exact_latency_limit(self):
        self.assertEqual(check(control(), 15, 1), [])
        r = control()
        r["Phases"][1]["loaded_ms"].append(200.001)
        self.assertTrue(check(r, 15, 1))

    def test_50kbps_burst_and_upload_completion(self):
        r = control()
        next(p for p in r["light"] if p["name"] == "burst_50k")["application_ms"] = [70]*100 + [201]
        self.assertTrue(any("burst_50k" in e for e in check(r, 15, 1)))
        r = control()
        r["Phases"][1]["completed_uploads"] = 7
        self.assertTrue(check(r, 15, 1))

    def test_pinned_and_censored_tail(self):
        for change in ({"rtt_ms": 300}, {"error": "deadline"}, {"rtt_ms": float("nan")}):
            r = control()
            r["account_samples"][-1].update(change)
            self.assertTrue(check(r, 15, 1))
        r = control()
        r["account_samples"].pop()
        self.assertTrue(check(r, 15, 1))

    def test_throughput_window_and_grant(self):
        r = control()
        r["Phases"][0]["download"]["half_second_mbps"][10:] = [149]*20
        self.assertTrue(check(r, 15, 1))
        r = control()
        r["Provider"]["peak"]["a09"] = 3
        self.assertTrue(check(r, 15, 1))

    def test_duplex_checks_both_transfers_and_pinned_probes(self):
        r = control()
        self.assertIn("expected speedtest phases ['duplex']", check(r, 15, 1, duplex=True))
        download, upload = r["Phases"]
        download.update(name="duplex", upload=upload["upload"])
        r["Phases"] = [download]
        r["account_samples"] = [sample for sample in r["account_samples"] if sample["phase"] != "upload"]
        for sample in r["account_samples"]:
            if sample["phase"] == "download":
                sample["phase"] = "duplex"
        self.assertEqual(check(r, 15, 1, duplex=True), [])
        download["upload"]["verified_bytes"] = 1
        self.assertTrue(any("duplex upload verified goodput" in e for e in check(r, 15, 1, duplex=True)))
        r["account_samples"] = [sample for sample in r["account_samples"]
                                if not (sample["phase"] == "duplex" and sample["account"] == "a08")]
        self.assertIn("duplex a08 missing or invalid RTT", check(r, 15, 1, duplex=True))

    def test_acceptance_floor_and_aspirational_target(self):
        r = control()
        phase = r["Phases"][0]
        phase["download"]["verified_bytes"] = int(18_750_000 * phase["elapsed_seconds"])
        phase["download"]["half_second_mbps"] = [150]*30
        self.assertEqual(check(r, 15, 1), [])
        self.assertEqual(ramp_summary([150]*30, 15)["ramp_to_150_seconds"], 2)
        self.assertIsNone(ramp_summary([150]*30, 15)["ramp_to_200_seconds"])
        phase["download"]["verified_bytes"] -= 1
        self.assertTrue(any("goodput" in e for e in check(r, 15, 1)))

    def test_full_profile_required(self):
        r = control()
        r["diagnostics"]["Mail"]["accounts"] = 8
        self.assertTrue(check(r, 15, 1))
        r = control()
        r["diagnostics"]["Client"]["ActiveLines"] = 60
        self.assertTrue(check(r, 15, 1))

    def test_ramp_requires_four_consecutive_active_buckets(self):
        r = control()
        r["Phases"][0]["download"]["half_second_mbps"][:10] = [500, 149] * 5
        self.assertTrue(any("ramp" in e for e in check(r, 15, 1)))
        self.assertEqual(ramp_summary([100]*6 + [250]*24, 15)["ramp_to_200_seconds"], 5)
        self.assertIsNone(ramp_summary([199]*30 + [900]*4, 15)["ramp_to_200_seconds"])
        self.assertTrue(ramp_summary([200]*20 + [250]*10, 15)["still_ramping"])

    def test_complete_trace_and_stream_churn(self):
        r = control()
        r["light"][0]["verified_echo_bytes"] -= 1
        self.assertTrue(check(r, 15, 1))
        r = control()
        r["light"][0]["application_ms"] = []
        self.assertTrue(check(r, 15, 1))


if __name__ == "__main__":
    unittest.main()
