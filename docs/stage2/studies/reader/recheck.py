"""Additional local IMAP receipt checks outside the shared qualification."""
import argparse
import json
from pathlib import Path
import subprocess
import tempfile

parser = argparse.ArgumentParser(description=__doc__)
parser.add_argument("--cost", action="store_true", help="Compare reader command counts and timing")
args = parser.parse_args()
name = "selection_cost_test.go" if args.cost else "reader_recheck_test.go"
suite = "^TestSelectionCost$" if args.cost else "^TestReader(WindowRecheck|TruncatedResponse)$"
flags = ["-count=3"] if args.cost else ["-race", "-count=20"]
source = Path(__file__).resolve().with_name(name)
engine = source.parents[4] / "engine"
target = engine / "carrier" / "imap" / source.name
if target.exists():
    raise SystemExit(f"Refusing to shadow {target}")
with tempfile.TemporaryDirectory() as work:
    overlay = Path(work) / "overlay.json"
    overlay.write_text(json.dumps({"Replace": {str(target): str(source)}}))
    result = subprocess.run([
        "go", "test", "-mod=readonly", *flags, "-v",
        f"-overlay={overlay}", "-run", suite, "./carrier/imap"
    ], cwd=engine)
    raise SystemExit(result.returncode)
