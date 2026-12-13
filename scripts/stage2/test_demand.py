import unittest

import demand
import qualify


def sample(name="alternating", peak=200):
    test = demand.TOOLS[name][0]
    lines = ["=== RUN   " + test]
    for case, config in demand.manifest(name):
        lines.append("=== RUN   " + case)
        count = 60000 // config["period_ms"] * 8
        units = count * (65536 // config["unit"])
        late = int(peak > 200)
        for d in (0, 1):
            if name == "owners":
                inventory = " ".join([str(units // 8)] * 8)
                lines.append(f"verified units dir={d} per_path=[{inventory}]")
            ranks = " Min:100ms Median:145ms P95:160ms P99:180ms Max:"
            lines.append(f"dir={d} wire={config['unit']} worst10=150.051 attempts={count} lost=0 late={late}"
                         " aligned_bytes=187629568 window_bytes=187564032 window_ns=5000000001"
                         f" writes={{Count:{count}{ranks}{peak}ms}} observer={{Count:240{ranks}200ms}}"
                         f" service={{Count:{units}{ranks}200ms}} wait=0s/300µs/3ms/10ms/20ms")
        lines.append(f"    --- {'FAIL' if late else 'PASS'}: {case} (0.12s)")
    return lines


class TestIndependentDemand(unittest.TestCase):
    def test_exact_matrices_and_inclusive_boundary(self):
        for name, n in {"fixed": 84, "additional": 24, "alternating": 24, "owners": 288}.items():
            rows, missed = demand.parse(name, sample(name), 0)
            self.assertEqual(len(rows), 2*n)
            self.assertEqual(missed, 0)
            self.assertEqual(rows[1]["wait_median"], 0.3)

    def test_subsecond_dip_can_fail_a_passing_aligned_window(self):
        lines = sample()
        rows = [s.replace("150.051", "149.999").replace("187564032", "187498496")
                .replace("--- PASS:", "--- FAIL:") for s in lines]
        records, misses = demand.parse("alternating", rows, 1)
        self.assertEqual(misses, 24)
        self.assertEqual(records[0]["worst10_mbps"], 149.9987968)
        self.assertEqual(records[0]["aligned10_bytes"], 187629568)
        for bad in ("", "window_ns=0", "window_ns=5000000000", "window_ns=5000000002",
                    "window_ns=5000000001 window_ns=5000000001", "window_ns=50000000001"):
            with self.assertRaises(ValueError):
                demand.parse("alternating", [s.replace("window_ns=5000000001", bad) for s in lines], 0)
        for bad in ("187564031", "187695104"):
            with self.assertRaises(ValueError):
                demand.parse("alternating", [s.replace("187564032", bad) for s in lines], 0)

    def test_misses_are_counted_once_per_duplex_case(self):
        rows = sample(peak=200.001)
        self.assertEqual(demand.parse("alternating", rows, 1)[1], 24)
        with self.assertRaises(ValueError):
            demand.parse("alternating", rows, 0)

    def test_incomplete_or_contradictory_evidence(self):
        rows = sample()
        for bad in (rows[:-4], rows + rows[1:5], rows[:3] + rows[2:],
                    [*rows[:2], rows[2].replace("Count:240 ", "Count:239 "), *rows[3:]],
                    [*rows[:2], rows[2].replace("late=0", "late=1"), *rows[3:]],
                    [*rows[:2], rows[2].replace("150.051", "149.999"), *rows[3:]],
                    [*rows[:2], rows[2].replace("150.051", "nan"), *rows[3:]]):
            with self.assertRaises((ValueError, KeyError)):
                demand.parse("alternating", bad, 0)
        owners = sample("owners")
        owners[2] = owners[2].replace("2222", "0", 1)
        with self.assertRaises(ValueError):
            demand.parse("owners", owners, 0)

    def test_shared_success_does_not_override_a_miss(self):
        report = dict(quick=False, source={"dirty": False}, independent="INCOMPLETE",
                      checks={k: {"status": "PASS"} for k in ("regression", *demand.TOOLS)})
        report["checks"]["owners"]["status"] = "FAIL"
        self.assertEqual(qualify.finish(report, False), 1)
        self.assertEqual((report["offline"], report["independent"]), ("PASS", "FAIL"))
        report["checks"]["owners"]["status"] = "PASS"
        self.assertEqual(qualify.finish(report, False), 0)
        self.assertEqual(qualify.finish(report, True), 1)
        self.assertEqual(report["independent"], "INCOMPLETE")
        report["source"]["dirty"] = True
        self.assertEqual(qualify.finish(report, False), 1)
        self.assertEqual(report["independent"], "UNPINNED")
