"""Additional local IMAP receipt checks outside the shared qualification."""
import argparse
import json
from pathlib import Path
import subprocess
import tempfile

parser = argparse.ArgumentParser(description=__doc__)
cases = parser.add_mutually_exclusive_group()
cases.add_argument("--process-budget", action="store_true", help="Independent local endpoints with one admission owner across replacements")
cases.add_argument("--account-budget", action="store_true", help="Two local endpoints with shared disk, role and admission accounting")
cases.add_argument("--opposite", action="store_true", help="Verify a reverse stream while a reader has exited and a tag is withheld")
cases.add_argument("--consumer", action="store_true", help="Stall one independent reader and verify application credit")
cases.add_argument("--overlap", action="store_true", help="Restart a local reader while a writer waits for confirmation")
cases.add_argument("--maintenance", action="store_true", help="Drain, join and reverify a live local mailbox")
cases.add_argument("--process-pair", action="store_true", help="Check writer exit and independent reader recovery")
cases.add_argument("--cost", action="store_true", help="Compare reader command counts and timing")
parser.add_argument("--timing", action="store_true", help="Repeat the process-budget study 20 times without race instrumentation")
args = parser.parse_args()
if args.timing and not args.process_budget:
    parser.error("--timing requires --process-budget")
if args.process_budget:
    name = "process_budget_test.go"
    suite = "^TestProcessBudget$"
    flags = ["-count=20"] if args.timing else ["-race", "-count=3"]
elif args.account_budget:
    name = "account_budget_test.go"
    suite = "^TestSharedAccountDebt$"
    flags = ["-race", "-count=5"]
elif args.opposite:
    name = "opposite_test.go"
    suite = "^TestOppositeProgress$"
    flags = ["-race", "-count=3"]
elif args.consumer:
    name = "consumer_test.go"
    suite = "^TestConsumer(Pressure|Prefix)$"
    flags = ["-race", "-count=5"]
elif args.overlap:
    name = "overlap_test.go"
    suite = "^TestOverlappingProcesses$"
    flags = ["-race", "-count=3"]
elif args.maintenance:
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
files = [source]
if args.opposite:
    files.append(source.with_name("consumer_test.go"))
if args.consumer or args.opposite:
    files.extend(source.with_name(n) for n in ("consumer_restart_test.go", "overlap_test.go"))
if args.process_budget:
    files.extend(source.with_name(n) for n in ("account_budget_test.go", "budget_endpoint_test.go"))
if args.overlap or args.consumer or args.opposite or args.account_budget or args.process_budget:
    files.append(source.with_name("process_pair_test.go"))
replace = {}
for path in files:
    target = engine / "carrier" / "imap" / path.name
    if target.exists():
        raise SystemExit(f"Refusing to shadow {target}")
    replace[str(target)] = str(path)
with tempfile.TemporaryDirectory() as work:
    overlay = Path(work) / "overlay.json"
    overlay.write_text(json.dumps({"Replace": replace}))
    result = subprocess.run([
        "go", "test", "-mod=readonly", *flags, "-v",
        f"-overlay={overlay}", "-run", suite, "./carrier/imap"
    ], cwd=engine)
    raise SystemExit(result.returncode)
