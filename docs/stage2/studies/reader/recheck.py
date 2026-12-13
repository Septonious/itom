"""Additional local IMAP receipt checks outside the shared qualification."""
import argparse
import json
from pathlib import Path
import subprocess
import tempfile

parser = argparse.ArgumentParser(description=__doc__)
cases = parser.add_mutually_exclusive_group()
cases.add_argument("--maintenance", action="store_true", help="Drain, join and reverify a live local mailbox")
cases.add_argument("--process-pair", action="store_true", help="Check writer exit and independent reader recovery")
cases.add_argument("--cost", action="store_true", help="Compare reader command counts and timing")
args = parser.parse_args()
if args.maintenance:
    name = "maintenance_tls_test.go"
    suite = "^TestMailboxMaintenanceTLS$"
    flags = ["-race", "-count=5"]
elif args.process_pair:
    name = "process_pair_test.go"
    suite = "^TestProcessPairEvidence$"
    flags = ["-race", "-count=3"]
elif args.cost:
    name = "selection_cost_test.go"
    suite = "^TestSelectionCost$"
    flags = ["-count=3"]
else:
    name = "reader_recheck_test.go"
    suite = "^TestReader(WindowRecheck|TruncatedResponse)$"
    flags = ["-race", "-count=20"]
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
