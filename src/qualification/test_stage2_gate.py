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
