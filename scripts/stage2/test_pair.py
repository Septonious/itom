"""Regression checks for the local TLS pair evidence reader."""
import unittest

import pair_evidence as pair


def sample():
    name = "TestTimedWriterPair"
    lines = [f"=== RUN   {name}"]
    cases = [f"{name}/accounts8/silent={flag}/split=true" for flag in ("false", "true")]
    for case in cases:
        lines.append(f"=== RUN   {case}")
        for d in range(2):
            for p in range(8):
                lines.append(f"fixture: READER d={d} path={p} calls=11 empty=1")
            for i in range(80):
                size = 65536 if i % 8 else 1024
                r = i // 8 * 10_000_000
                lines.append(f"fixture: PAIR d={d} index={i} path={i%8} bytes={size} release={r} "
                             f"grant={r} tag={r+2} verified={r+1} consumed={r+3}")
            lines.append(f"fixture: DELIVERY d={d} verified=80 early=80 useful={70*65536+10*1024}")
    lines.append(f"--- PASS: {name} (0.01s)")
    return lines + [f"    --- PASS: {case} (0.01s)" for case in cases] + ["PASS"]


class TestReaderJoin(unittest.TestCase):
    def rows(self, lines, legacy=False):
        return list(pair.parse(lines, 1, timed=True, legacy_tail=legacy))

    def test_complete_and_unfinished_checks(self):
        lines = sample()
        self.assertEqual(len(self.rows(lines)), 8)
        for calls in (10, 12, 13):
            broken = lines.copy()
            broken[2] = broken[2].replace("calls=11", f"calls={calls}")
            with self.assertRaises(ValueError):
                self.rows(broken)
            if calls == 12:
                self.assertEqual(len(self.rows(broken, legacy=True)), 8)
            else:
                with self.assertRaises(ValueError):
                    self.rows(broken, legacy=True)

    def test_missing_or_duplicated_evidence(self):
        lines = sample()
        for i in (2, 10, 90, -4, -3, -2, -1):
            with self.subTest(i=i), self.assertRaises(ValueError):
                incomplete = lines.copy()
                incomplete.pop(i)
                self.rows(incomplete)
        for i in (2, 10, 90, -4, -3, -2):
            with self.subTest(i=i), self.assertRaises(ValueError):
                duplicate = lines.copy()
                duplicate.insert(i, lines[i])
                self.rows(duplicate)
