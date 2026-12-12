import json
from pathlib import Path
import sys
import tempfile
import unittest

import evidence
import qualify


def sample(key, peak=200):
    grid, shift, store = key
    return (f"grid_us={grid} shift_ms={shift} store_ms={store} attempts=3 loss=0 "
            f"exact=0 late={int(peak > 200)} rtt={{Count:3 Min:110ms Median:145ms "
            f"P95:{peak}ms P99:{peak}ms Max:{peak}ms}} fixture=test")


class TestRunner(unittest.TestCase):
    def test_matrix_requires_every_case_once(self):
        rows = [sample(k) for k in evidence.VARIANTS]
        self.assertEqual(len(evidence.sensitivity(rows)), 11)
        for incomplete in (rows[:-1], rows + rows[:1], [rows[0].replace("attempts=3", "attempts=4"), *rows[1:]]):
            with self.assertRaises(ValueError):
                evidence.sensitivity(incomplete)

    def test_failed_gate_cannot_be_hidden_by_later_success(self):
        rows = [sample(k, 204) for k in evidence.VARIANTS]
        plan = [
            ("sensitivity", [sys.executable, "-c", f"print({chr(10).join(rows)!r})"]),
            ("following", [sys.executable, "-c", "pass"]),
        ]
        with tempfile.TemporaryDirectory() as work:
            out = Path(work)
            report = dict(offline="INCOMPLETE", integration="NOT ASSESSED", field="NOT ASSESSED",
                          source=dict(commit="test", engine="tree", dirty=False), go="go1.27.1", checks={})
            qualify.run(out, report, plan)
            checks = json.loads((out / "report.json").read_text())["checks"]
            self.assertEqual(checks["sensitivity"]["status"], "FAIL")
            self.assertEqual(checks["following"]["status"], "PASS")
            self.assertIn("204", (out / "report.md").read_text())

    def test_incomplete_logs(self):
        with self.assertRaises(ValueError):
            evidence.regression([])
        with self.assertRaises(ValueError):
            evidence.benchmarks([])
        self.assertEqual(evidence.milliseconds("1.356s"), 1356)

    def test_plan(self):
        full = dict(qualify.checks(False))
        self.assertEqual(len(full), len(list(qualify.checks(False))))
        self.assertEqual(sum(name.startswith("fuzz-") for name in full), 7)
        self.assertIn("-count=20", full["race"])
        self.assertIn("sensitivity", full)
        self.assertNotIn("sensitivity", dict(qualify.checks(True)))
