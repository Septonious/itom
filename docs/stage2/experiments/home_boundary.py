"""Run from a checkout with the pinned Go toolchain. Any 200 ms breach fails."""
import json
from pathlib import Path
import subprocess
import tempfile

source = Path(__file__).resolve().with_name("home_boundary_test.go")
engine = source.parents[3] / "engine"
target = engine / "conductor" / source.name
if target.exists():
    raise SystemExit(f"Refusing to shadow {target}")
with tempfile.TemporaryDirectory() as work:
    overlay = Path(work) / "overlay.json"
    overlay.write_text(json.dumps({"Replace": {str(target): str(source)}}))
    result = subprocess.run([
        "go", "test", "-mod=readonly", "-count=1", "-v",
        f"-overlay={overlay}", "-run", "^TestHomeBoundaryStudy$", "./conductor"
    ], cwd=engine)
    raise SystemExit(result.returncode)
