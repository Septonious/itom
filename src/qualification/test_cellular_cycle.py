import copy
import unittest

from cellular_cycle import LINK, capacity_bits, receiver, summarize


def phase(name, begin=10_000, seconds=15):
    end = begin + 1000 * seconds
    # Valid 2 Mbps verified receiver buckets.
    count = 250000 * seconds
    active = dict(verified_bytes=count, half_second_mbps=[2.]*(2*seconds), full_phase_mbps=2.)
    return dict(name=name, streams=8, phase_started_ms=begin, phase_completed_ms=end,
                send_seconds=seconds, elapsed_seconds=seconds, loaded_ms=([43, 210, 80] * (4 * seconds))[:4 * seconds],
                success=True, deadline_aborted_downloads=8 if name == "download" else 0,
                completed_downloads=0, **{name: active})


class CellularCycleTest(unittest.TestCase):
    def test_capacity_includes_startup_boundaries_and_period_wrap(self):
        origin = 20_000
        for direction, high in (("download", 20), ("upload", 10)):
            with self.subTest(direction):
                self.assertEqual(capacity_bits(origin-500, origin, origin, direction), high * 500000)
                # Endpoints cross the collapse and recovery boundaries within one window.
                self.assertEqual(capacity_bits(origin+2500, origin+6500, origin, direction),
                                 high * 1_000_000 + 3_000_000)
                self.assertEqual(capacity_bits(origin, origin+36_000, origin, direction),
                                 4 * (6 * high + 3) * 1_000_000)
                self.assertEqual(capacity_bits(origin+8999, origin+9001, origin, direction), high * 2000)
        for args in ((0,1,1,"upload"), (2,1,1,"download"), (1,2,None,"download")):
            with self.assertRaises(ValueError):
                capacity_bits(*args)

    def test_offset_and_full_phase_include_receiver_drain(self):
        p = phase("download", 12_500)
        p.update(elapsed_seconds=17, phase_completed_ms=29_500)
        p["download"]["full_phase_mbps"] = 30 / 17
        row = receiver(p, 10_000, 15)
        self.assertEqual(row["phase_start_offset_ms"], 2500)
        self.assertEqual(row["modeled_wire_capacity_bits"], capacity_bits(12500,29500,10000,"download"))
        self.assertAlmostEqual(row["efficiency_vs_modeled_link"], 30e6 / row["modeled_wire_capacity_bits"])
        self.assertEqual(row["loaded_rtt_ms"]["min"],43)
        self.assertEqual(row["loaded_rtt_ms"]["median"],80)
        self.assertEqual(row["loaded_rtt_ms"]["p95"],210)
        self.assertEqual(row["loaded_rtt_ms"]["max"],210)

    def test_mismatched_or_unverified_evidence_rejected(self):
        p = phase("upload")
        for field, value in (("elapsed_seconds",17), ("streams",4), ("success", False),
                             ("send_seconds",9), ("completed_downloads",1), ("loaded_ms",[-1])):
            broken = copy.deepcopy(p)
            broken[field] = value
            with self.assertRaises(ValueError):
                receiver(broken, 10_000, 15)
        for field, value in (("verified_bytes",0),("half_second_mbps",[0.]*30),("full_phase_mbps",42.)):
            broken = copy.deepcopy(p)
            broken["upload"][field] = value
            with self.assertRaises(ValueError):
                receiver(broken, 10_000, 15)

    def test_summary_separates_70_percent_and_incomplete_run(self):
        data = dict(stage="complete", success=True, encrypted_exit=False, configured_accounts=4,
                    granted_accounts=["a01","a02","a03","a04"], diagnostics={"Revision":"expected"},
                    AfterMS=[50]*24, IdleMS=[30]*24, Provider={"cellular_cycle_start_ms":10000},
                    Phases=[phase("download"),phase("upload",26_000)])
        data["LoadedMS"] = [x for p in data["Phases"] for x in p["loaded_ms"]]
        row = summarize(data, LINK,"expected",15,False)
        self.assertEqual(row["issues"],[])
        self.assertFalse(row["phases"]["download"]["at_least_70pct"])
        self.assertFalse(row["phases"]["upload"]["at_least_70pct"])
        incomplete = dict(data, Phases=data["Phases"][:1], stage="upload",success=False)
        row = summarize(incomplete, LINK,"expected",15,False)
        self.assertIn("download",row["phases"])
        self.assertTrue(row["issues"])
        for bad in [dict(data, diagnostics={}),dict(data, encrypted_exit=True),dict(data,configured_accounts=15)]:
            with self.assertRaises(ValueError):
                summarize(bad, LINK,"expected",15,False)
        with self.assertRaises(ValueError):
            summarize(data, {"step_ms":2500}, "expected",15,False)

    def test_sparse_or_impossible_receiver_evidence(self):
        for seconds in (15,60):
            for direction in ("download","upload"):
                base = phase(direction,seconds=seconds)
                for values in ([1], [float("inf")], [3001]*20):
                    with self.assertRaises(ValueError):
                        receiver(dict(base,loaded_ms=values),10_000,seconds)
                for trailing, buckets in ((False,[100.]*(seconds*2)), (True,[2.]*(2*seconds)+[0.,100.])):
                    bad=copy.deepcopy(base)
                    if trailing:
                        bad["elapsed_seconds"]+=.01
                        bad["phase_completed_ms"]+=10
                    row=bad[direction]
                    row["half_second_mbps"]=buckets
                    row["verified_bytes"]=round(sum(buckets)*62500)
                    row["full_phase_mbps"]=row["verified_bytes"]*8/bad["elapsed_seconds"]/1e6
                    with self.assertRaises(ValueError):
                        receiver(bad,10_000,seconds)
                # Same total and legal bin count, but all bytes arrived before
                # enough wire service was available.
                bad=copy.deepcopy(base)
                bad[direction]["half_second_mbps"]=[4.*seconds]+[0.]*(2*seconds-1)
                with self.assertRaises(ValueError):
                    receiver(bad,10_000,seconds)

    def test_invalid_timelines_aggregate_and_deadline_reporting(self):
        def normal():
            phases=[phase("download"),phase("upload",26_000)]
            return dict(stage="complete",success=True, encrypted_exit=False,configured_accounts=4,
                        granted_accounts=["a01","a02","a03","a04"],diagnostics={"Revision":"expected"},
                        IdleMS=[30]*24,AfterMS=[50]*24, Provider={"cellular_cycle_start_ms":10000},
                        Phases=phases,LoadedMS=phases[0]["loaded_ms"]+phases[1]["loaded_ms"])
        def summary(data): return summarize(data,LINK,"expected",15,False)
        data=normal()
        data["Phases"][1]=phase("upload",24000)
        self.assertIn("overlapping transfer windows",summary(data)["issues"])
        data=normal()
        data["Provider"]["cellular_cycle_start_ms"]=50_000
        self.assertTrue(summary(data)["issues"])
        data=normal()
        data["LoadedMS"][0]+=1
        self.assertTrue(summary(data)["issues"])

        # Legacy fail-fast capture has successes, then one real lost echo.
        data=normal()
        data.update(success=False,stage="upload",error="loaded ping: read private:/secrets i/o timeout",
                    Phases=data["Phases"][:1],LoadedMS=data["Phases"][0]["loaded_ms"]+[121]*10)
        row=summary(data)
        self.assertEqual(row["failures"],[dict(phase="upload",operation="loaded_echo",reason="deadline",replies_before_failure=10)])
        self.assertNotIn("private:",str(row))

        # In diagnostic-only mode a verified transfer may finish despite
        # a separately recorded failed echo. It must remain unscored.
        data=normal()
        data["Phases"][0]["loaded_ms"]=[100]*10
        data.update(success=False,cellular_echo_timeouts=[dict(phase="download",started_after_ms=2750,elapsed_ms=3000)],
                    LoadedMS=[100]*10+data["Phases"][1]["loaded_ms"])
        row=summary(data)
        self.assertTrue(row["issues"])
        self.assertEqual(row["failures"][0]["deadline_ms"],3000)
        self.assertGreater(row["phases"]["download"]["receiver_mbps"],0)
        self.assertIsNone(row["phases"]["download"]["loaded_rtt_ms"])
        self.assertEqual(row["phases"]["download"]["observed_replies_rtt_ms"]["replies"],10)
        self.assertTrue(all(p["at_least_70pct"] is None for p in row["phases"].values()))


if __name__ == "__main__":
    unittest.main()
