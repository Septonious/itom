"""Compile the pinned 1.7 relay Go sources beside the current primary/exit."""
import argparse
import json
import os
from pathlib import Path
import subprocess
import tempfile

HERE = Path(__file__).resolve().parent
CORE = HERE.parents[2] / "src/core"
REVISIONS = {
    "field4": "065d2ee5951534c8bf80221de939229f3da23e95",
    "rc12": "1c3da9fb7fb84d2c4ed9683ef620df559ed36734",
    "rc19": "e30f251cbc43189a2751b0ac435481ca38838593",
    "rc40": "1df4289cddbb4241ef961ed9ab05c8bfd30be52d",
    "rc41": "8a9df3e12c3010c4cd15507bb3a4ba96b612f761",
}


def git(*args):
    return subprocess.check_output(["git", *args], cwd=CORE)


def run(label, sha, race):
    path = sha + ":src/core/relay"
    tree = git("rev-parse", path).decode().strip()
    print(label, sha, "relay", tree, flush=True)
    with tempfile.TemporaryDirectory(prefix="_exit170_", dir=CORE) as work:
        root = Path(work)
        fixture = root / "check_test.txt"
        fixture.write_text((HERE / "check_test.go").read_text().replace(
            '"itom.local/core/legacyrelay"', f'"itom.local/core/{root.name}"'))
        mapping = {str(CORE / "manager/exit170_test.go"): str(fixture)}
        for name in git("ls-tree", "--full-tree", "--name-only", path).decode().splitlines():
            if name.endswith(".go") and not name.endswith("_test.go"):
                (root / name).write_bytes(git("show", path + "/" + name))
        overlay = root / "files.json"
        overlay.write_text(json.dumps({"Replace": mapping}))
        cmd = ["go", "test", "-mod=readonly", "-overlay", str(overlay), "-count=1"]
        if race:
            cmd.append("-race")
        env = dict(os.environ, GOWORK="off", GOPROXY="off",
                   ITOM_TEST_EXIT_ECHO=str(int((root / "rtt_echo.go").exists())))
        subprocess.run(cmd + ["-v", "-run", "^TestExit170", "./manager"], cwd=CORE,
                       env=env, check=True)


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--race", action="store_true")
    args = parser.parse_args()
    for label, sha in REVISIONS.items():
        run(label, sha, args.race)
