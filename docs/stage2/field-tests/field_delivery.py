"""Run the constrained TLS field pair with no external account or service."""
import json
from pathlib import Path
import subprocess
import tempfile

source = Path(__file__).with_name("field_delivery_test.go").resolve()
engine = source.parents[3] / "engine"
sources = [source, source.with_name("field_exit_test.go")]
files = {engine / "field" / path.name: path for path in sources}
for target in files:
    if target.exists():
        raise SystemExit(f"Refusing to shadow {target}")
with tempfile.TemporaryDirectory() as work:
    overlay = Path(work) / "overlay.json"
    overlay.write_text(json.dumps({"Replace": {str(k): str(v) for k, v in files.items()}}))
    for selection, options in [
        ("TestFieldOwnerExit", ["-race", "-count=3"]),
        ("TestPairedLowRates", ["-count=1"]),
    ]:
        subprocess.run([
            "go", "test", "-mod=readonly", *options, "-v", "-timeout=3m",
            f"-overlay={overlay}", "-run", f"^{selection}$", "./field",
        ], cwd=engine, check=True)
