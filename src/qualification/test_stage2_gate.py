import unittest

from home_gate import check
from test_home_gate import control


def case(rate=150):
    r = control()
    for p in r["Phases"]:
        p["loaded_ms"] = [100, 100, 150]
        p[p["name"]].update(verified_bytes=rate * 15 * 125000, half_second_mbps=[rate] * 30)
    for p in r["light"]:
        p["application_ms"] = [95]
    for s in r["adaptive_samples"] + r["account_samples"]:
        s["rtt_ms"] = 100
    return r


class StageTwo(unittest.TestCase):
    def test_two_independent_paths(self):
        for rate, strict, latency in [(149, False, False), (150, False, True),
                                      (200, False, True), (201, True, True)]:
            r = case(rate)
            self.assertEqual(not check(r, 15, 1, policy="strict"), strict)
            self.assertEqual(not check(r, 15, 1, policy="latency"), latency)

    def test_no_mixing_and_no_quiet_only_exemption(self):
        r = case()
        r["Phases"][0] = case(210)["Phases"][0]
        r["Phases"][0]["loaded_ms"] = [105, 110, 180]
        for policy in ["strict", "latency"]:
            self.assertTrue(check(r, 15, 1, policy=policy))
        for values in ([101], [100, 100, 151], [90]*20 + [201]):
            r = case()
            r["Phases"][1]["loaded_ms"] = values
            self.assertTrue(check(r, 15, 1, policy="latency"))

    def test_paths_and_accounting(self):
        for policy in ["strict", "latency"]:
            r = case(220)
            r["account_samples"].pop()
            self.assertTrue(check(r, 15, 1, policy=policy))
            r = case(220)
            r["Phases"][1]["upload"]["verified_bytes"] += 10
            self.assertTrue(check(r, 15, 1, policy=policy))
            r = case(220)
            r["Phases"][0]["download"]["half_second_mbps"][:12] = [0, 440]*6
            self.assertTrue(any("ramp" in e for e in check(r, 15, 1, policy=policy)))

    def test_failed_probe_visible_and_counted(self):
        from stage2_screen import summarize
        from home_gate import REVISION
        r = case(210)
        for phase in r["Phases"]:
            phase[phase["name"]]["full_phase_mbps"] = 210
        for probe in r["account_samples"] + r["adaptive_samples"]:
            probe.update(since_ms=1000, elapsed_us=100000)
        for probe, code in zip(r["account_samples"], ("TIMEOUT", "private error text")):
            probe.update(error=code, elapsed_us=2012500, scope=0, rtt_ms=0)
        out = summarize(r, REVISION)
        self.assertEqual([x["error"] for x in out["path_failures"]], ["TIMEOUT", "UNAVAILABLE"])
        self.assertEqual(out["path_failures"][0]["elapsed_us"], 2012500)
        self.assertEqual(out["paths"]["idle/a01"]["lost"], 1)
        self.assertEqual(out["application_samples_ms"]["upload"], [100, 100, 150])
        self.assertEqual(out["application_samples_ms"].keys(), out["application"].keys())
        self.assertNotIn("private error text", str(out))
        self.assertTrue(all(out["failed_checks"].values()))

    def test_long_screen_requires_all_receiver_buckets(self):
        from stage2_screen import summarize
        from home_gate import REVISION
        r = case(220)
        for probe in r["adaptive_samples"] + r["account_samples"]:
            probe.update(since_ms=1000, elapsed_us=100000)
        for phase in r["Phases"]:
            phase.update(send_seconds=60, elapsed_seconds=60)
            phase[phase["name"]].update(full_phase_mbps=220, half_second_mbps=[220]*120,
                                       verified_bytes=220*60*125000)
        r["light"] *= 2
        report = summarize(r, REVISION, 60)
        self.assertEqual(report["failed_checks"], {"strict": [], "latency": []})
        r["Phases"][0]["download"]["half_second_mbps"].pop()
        for errors in summarize(r, REVISION, 60)["failed_checks"].values():
            self.assertIn("download incomplete or invalid receiver buckets", errors)


class Usability(unittest.TestCase):
    def test_ceiling_is_per_phase_and_missing_is_not_success(self):
        from latency_floor import latency_failures
        from stage2_screen import distribution
        good = distribution([399, 401])
        app = {k: good for k in ("idle", "download", "upload", "post_load")}
        report = dict(application=app)
        self.assertEqual(latency_failures(report), [])
        app["upload"] = distribution([401, 405, 100])
        app["download"] = distribution([1, 0, 40])
        del app["post_load"]
        report["udp"] = {"download": distribution([401])}
        report["paths"] = {"idle/a01": distribution([410])}
        self.assertEqual(len(latency_failures(report)), 6)

    def test_entirely_skipped_paths_are_missing_not_zero_latency(self):
        from latency_floor import latency_failures
        from stage2_screen import distribution
        healthy = distribution([110, 125])
        app = {k: healthy for k in ("idle", "download", "upload", "post_load")}
        accounts = ["a02", "a10"]
        paths = {f"{k}/{id_}": healthy for k in app for id_ in [*accounts, "adaptive"]}
        report = dict(application=app, granted=accounts, paths=paths)
        self.assertEqual(latency_failures(report), [])
        del paths["download/a10"]
        del paths["post_load/adaptive"]
        self.assertEqual(latency_failures(report), [
            "paths/download/a10 missing RTT", "paths/post_load/adaptive missing RTT"])
        app["2_idle_after_100k"] = healthy
        self.assertIn("paths/idle_after_100k/a02 missing RTT", latency_failures(report))
        report["dynamic"] = True
        self.assertEqual(latency_failures(report), [])

    def test_first_echo_is_independent_of_path_probes(self):
        from latency_floor import latency_failures
        from stage2_screen import distribution
        healthy = distribution([80, 90])
        report = dict(application={k: healthy for k in ("idle", "download", "upload", "post_load")},
                      paths={"opening_waves/adaptive": healthy})
        self.assertEqual(latency_failures(report), [])
        for profile in ("rc4-pressure", "rc5-mix", "rc5-tail"):
            report["profile"] = profile
            self.assertEqual(latency_failures(report), ["opening_waves missing RTT"])
        for samples, expected in (([399, 401], []), ([397, 406, 490], ["opening_waves median above 400 ms"]),
                                  ([0, 100], ["opening_waves incomplete"])):
            report["opening_waves"] = distribution(samples)
            self.assertEqual(latency_failures(report), expected)
