"""Offline fixed-rate study. Overload cases can fail the home acceptance gate."""
import argparse
import json
from pathlib import Path
import subprocess
import tempfile

parser = argparse.ArgumentParser(description=__doc__)
parser.add_argument("--writers", action="store_true", help="Run the independent writer availability study")
args = parser.parse_args()
studies = Path(__file__).resolve().parent
engine = studies.parents[2] / "engine"
sources = ["home_writes_test.go"]
test = "TestHomeWrites"
if args.writers:
    sources.append("writer_occupancy_test.go")
    test = "TestWriterOccupancy"

mapping = {}
for name in sources:
    target = engine / "conductor" / name
    if target.exists():
        raise SystemExit(f"Refusing to shadow {target}")
    mapping[str(target)] = str(studies / name)

with tempfile.TemporaryDirectory() as work:
    overlay = Path(work) / "overlay.json"
    overlay.write_text(json.dumps({"Replace": mapping}))
    result = subprocess.run([
        "go", "test", "-mod=readonly", "-count=1", "-v",
        f"-overlay={overlay}", "-run", f"^{test}$", "./conductor"
    ], cwd=engine)
    raise SystemExit(result.returncode)
