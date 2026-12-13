import json
import unittest

import startup


def fixture():
    def event(kind, name="", output=""):
        return json.dumps(dict(Package="itom.local/engine/carrier/imap", Action=kind,
                               Test=name, Output=output))
    for parent in ("TestProfileStartupEqualBudget", "TestProfileStartupPartial"):
        yield event("run", parent)
        for name, (workers, roles, delay, stall) in startup.manifest("equal").items():
            if not name.startswith(parent + "/"):
                continue
            yield event("run", name)
            yield event("output", name,
                        f"START workers={workers} roles={roles} login_ms={delay} "
                        f"stall={str(stall).lower()} first=180ms full=360ms warm=1ms warmFull=18ms")
            yield event("pass", name)
        yield event("pass", parent)
    yield event("pass")


class StartupTests(unittest.TestCase):
    def test_complete(self):
        rows = startup.collect(fixture(), "equal", 1)
        self.assertEqual(len(rows), 7)
        self.assertEqual(len(list(startup.distributions(rows))), 29)

    def test_missing_or_mixed(self):
        lines = list(fixture())
        for changed in (lines[:-1], lines[:2] + lines[3:], lines[:3] + lines[2:],
                        [s.replace("roles=4", "roles=2") for s in lines],
                        [s.replace("first=180ms", "first=1ms") for s in lines],
                        [s.replace('"pass"', '"fail"') for s in lines]):
            with self.assertRaises(ValueError):
                startup.collect(changed, "equal", 1)
        with self.assertRaises(ValueError):
            startup.collect(lines, "equal", 2)

    def test_nearest_rank_and_late(self):
        values = [(i, 5000, 1, 5001) for i in range(1, 21)]
        values[-1] = (2001, 5000, 1, 5001)
        _, first, full, warm, ready = startup.distributions({"example": values})
        self.assertEqual(first[5:], (1, "1.000000", "10.000000", "19.000000", "2001.000000", "2001.000000"))
        self.assertEqual((full[5], warm[5], ready[5]), (0, 0, 20))
