"""Run from a checkout with the pinned Go toolchain. Independent fixed-rate study. Overload cases can fail."""
import json
from pathlib import Path
import subprocess
import tempfile

source = Path(__file__).resolve().with_name("home_writes_test.go")
engine = source.parents[3] / "engine"
target = engine / "conductor" / source.name
if target.exists():
    raise SystemExit(f"Refusing to shadow {target}")
with tempfile.TemporaryDirectory() as work:
    overlay = Path(work) / "overlay.json"
    overlay.write_text(json.dumps({"Replace": {str(target): str(source)}}))
    result = subprocess.run([
        "go", "test", "-mod=readonly", "-count=1", "-v",
        f"-overlay={overlay}", "-run", "^TestHomeWrites$", "./conductor"
    ], cwd=engine)
    raise SystemExit(result.returncode)
