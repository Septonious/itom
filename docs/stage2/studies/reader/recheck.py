"""Additional local IMAP receipt checks outside the shared qualification."""
import json
from pathlib import Path
import subprocess
import tempfile

source = Path(__file__).resolve().with_name("reader_recheck_test.go")
engine = source.parents[4] / "engine"
target = engine / "carrier" / "imap" / source.name
if target.exists():
    raise SystemExit(f"Refusing to shadow {target}")
with tempfile.TemporaryDirectory() as work:
    overlay = Path(work) / "overlay.json"
    overlay.write_text(json.dumps({"Replace": {str(target): str(source)}}))
    result = subprocess.run([
        "go", "test", "-mod=readonly", "-race", "-count=20", "-v",
        f"-overlay={overlay}", "-run", "^TestReader(WindowRecheck|TruncatedResponse)$", "./carrier/imap"
    ], cwd=engine)
    raise SystemExit(result.returncode)
