"""Exercise the checker with reports from the Go TLS fixture at this checkout."""
from pathlib import Path
import re
import subprocess
import unittest

from verify_pair import verify

ENGINE = Path(__file__).resolve().parents[3] / "engine"


class VerifyPair(unittest.TestCase):
    @classmethod
    def setUpClass(cls):
        cls.revision = subprocess.check_output(
            ["git", "rev-parse", "HEAD"], cwd=ENGINE, text=True).strip()
        output = subprocess.check_output([
            "go", "test", "-mod=readonly", "-count=1", "-v",
            "-ldflags=-X itom.local/engine/field.Revision=" + cls.revision,
            "-run=^TestFieldPair$/^complete$", "./field",
        ], text=True, cwd=ENGINE)
        cls.phone, cls.peer = re.findall("ITOM Stage II • .*?throughput verdict[.]", output, re.S)

    def test_matched(self):
        self.assertIn("matching complete", verify(self.phone, self.peer, self.revision))

    def test_wrong_direction_and_build(self):
        with self.assertRaises(ValueError):
            verify(self.peer, self.phone, self.revision)
        with self.assertRaises(ValueError):
            verify(self.phone, self.peer, "0" * 40)

    def test_mutations(self):
        trial = re.search(r"Trial ([0-9a-f]{12})", self.phone).group(1)
        for label, bad in [
            ("trial", self.phone.replace(trial, f"{int(trial, 16) ^ 1:012x}")),
            ("status", self.phone.replace("complete", "cancelled")),
            ("missing", self.phone.rsplit("\n", 1)[0]),
            ("size", self.phone.replace("64/64", "64/65", 1)),
            ("sequence", self.phone.replace("3  64/64", "4  64/64", 1)),
            ("percentile", re.sub(r"(20/20/0/\d+  )\S+", r"\g<1>99999.999", self.phone)),
            ("count", self.phone.replace("335000 B", "334999 B")),
            ("late", re.sub("20/20/0/[0-9]+", "20/20/0/21", self.phone)),
            ("unconfirmed", self.phone.replace("no tag 0", "no tag 1")),
        ]:
            with self.subTest(label=label), self.assertRaises(ValueError):
                verify(bad, self.peer, self.revision)


if __name__ == "__main__":
    unittest.main()
