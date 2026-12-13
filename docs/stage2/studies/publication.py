"""Keep the original endpoint grids and remove the two internal rounding steps."""
import argparse
import csv
import hashlib
import json
from pathlib import Path
import subprocess
import sys
import tempfile

from owner_floor import HERE, REPLAY, ROOT, head, key, prior
from demand import manifest, parse, require


def instrument(text):
    for anchor, addition in (("var completed [2][]time.Duration", "var internal publications"),
                             ("for _, e := range b.events {", "internal.relay(t,&b)"),
                             ("b.verifyTimeline(t)", "internal.report(t,grid,2*(blocks+int(load/conductor.MinTick)))")):
        require(text.count(anchor) == 1, "unexpected replay loop")
        text = text.replace(anchor, addition + "\n" + anchor)
    return text


def replay(out):
    engine = ROOT / "engine"
    with tempfile.TemporaryDirectory() as tmp:
        fixture = Path(tmp) / REPLAY[0]
        fixture.write_text(instrument((HERE / fixture.name).read_text()))
        paths = [fixture, HERE / REPLAY[1], HERE / "publication_test.go"]
        overlay = Path(tmp) / "relay.json"
        files = {str(engine / "conductor" / p.name): str(p) for p in paths}
        require(all(not Path(path).exists() for path in files), "refusing to shadow a test")
        overlay.write_text(json.dumps({"Replace": files}))
        with (out / "publication.log").open("xb") as log:
            return subprocess.run(["go", "test", "-mod=readonly", "-count=1", "-timeout=10m", "-v",
                                   "-overlay=" + str(overlay), "-run=^TestWriterFlightReplay$", "./conductor"],
                                  cwd=engine, stdout=log, stderr=subprocess.STDOUT).returncode


def evaluate(reference, raw, status):
    lines = raw.decode().splitlines()
    after, misses = parse("owners", lines, status)
    inputs = dict(manifest("owners"))
    events = {}
    label = None
    for line in lines:
        if line.startswith("=== RUN"):
            label = line.split()[-1]
        elif " RELAY " in line:
            require(label in inputs and label not in events, "duplicate or unknown relay")
            row = inputs[label]
            values = line.split(" RELAY ")[1].split()
            require([s.partition("=")[0] for s in values] ==
                    ["eligible", "data", "receipt", "dataNS", "receiptNS"], "relay fields")
            n, a, b, ns, rs = (int(v.partition("=")[2]) for v in values)
            grid = row["clock_us"] * 1000
            require(n == 2 * ((60000 // row["period_ms"]) * 8 + 240) and
                    0 < a <= n and 0 < b <= n and 0 < ns < a * grid and 0 < rs < b * grid,
                    "unmatched hop counts or intervals")
            events[label] = dict(row, eligible=n, data=a, receipt=b, data_ns=ns, receipt_ns=rs)
    require(events.keys() == inputs.keys(), "missing relay comparison")
    require(len(reference) == len(after) == 2 * len(inputs), "incomplete directional totals")
    for old, new in zip(reference, after):
        require(key(old) == key(new) and old["direction"] == new["direction"] and
                old["attempts"] == new["attempts"], "unmatched offers")
    verdict = "FAIL" if misses else "PASS"
    require(lines.count("=== RUN   TestWriterFlightReplay") == 1 and
            sum(line.startswith("--- " + verdict + ": TestWriterFlightReplay (") for line in lines) == 1,
            "missing suite verdict")
    footer = lines[-2:] if misses else lines[-1:]
    package = "FAIL" if misses else "ok"
    require(footer[0].startswith(package + "\titom.local/engine/conductor\t") and
            (not misses or footer[-1] == "FAIL"), "missing package verdict")
    return misses, after, list(events.values())


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--qualification", type=Path, required=True)
    parser.add_argument("--out", type=Path, required=True)
    args = parser.parse_args()
    revision = head()
    ref, reference = prior(args.qualification)
    out = args.out.resolve()
    require(not out.is_relative_to(ROOT), "use an external directory")
    out.mkdir(parents=True)
    status = replay(out)
    raw = (out / "publication.log").read_bytes()
    misses, after, events = evaluate(reference, raw, status)
    require(head() == revision, "source changed")
    for name, group in (("delivery", after), ("relay", events)):
        with (out / (name + ".csv")).open("x", newline="") as f:
            writer = csv.DictWriter(f, fieldnames=group[0], lineterminator="\n")
            writer.writeheader()
            writer.writerows(group)
    print(f"study={revision} qualification={ref} sha256={hashlib.sha256(raw).hexdigest()}")
    print(f"cases={len(events)} directions={len(after)} misses={misses}")
    for name, group in (("original", reference), ("supplemental", after)):
        print(name, *(sum(r[k] for r in group) for k in ("attempts", "lost", "late")))
    return int(misses != 0)


if __name__ == "__main__":
    try:
        sys.exit(main())
    except (ValueError, KeyError, IndexError, OSError, subprocess.SubprocessError) as err:
        print(f"invalid study: {err}", file=sys.stderr)
        sys.exit(2)
