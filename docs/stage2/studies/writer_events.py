"""Validate complete supplemental go test -json writer runs, including failures."""
from itertools import product
import json
from pathlib import Path
import sys

sys.path.insert(0, str(Path(__file__).resolve().parents[3] / "scripts/stage2"))
from demand import parse_row, fields, require


def read_cases(raw, status, suite, schedules, *, per_writer=False):
    expected, passed, started, owners, rows = dict(schedules), {}, set(), {}, {}
    opened, closed = False, None
    for event in map(json.loads, raw.splitlines()):
        require(event["Package"] == "itom.local/engine/conductor" and closed is None, "unexpected package event")
        action = event["Action"]
        label = event.get("Test")
        if action == "start":
            require(not opened and not label, "duplicate package start")
            opened = True
            continue
        require(opened, "missing package start")
        if not label:
            require(action in ("pass", "fail", "output"), "unexpected package action")
            if action != "output":
                require(suite in passed, "missing suite verdict")
                closed = action == "pass"
            continue
        require(label in expected or label == suite, "unknown case")
        require(suite not in passed and label not in passed, "test already closed")
        if action == "run":
            require(label not in started and (label == suite or suite in started), "invalid test start")
            started.add(label)
        elif action in ("fail", "pass"):
            require(label in started, "stray verdict")
            passed[label] = action == "pass"
        else:
            require(action == "output" and label in started, "unexpected test action")
        line = event.get("Output", "")
        if "verified units dir=" in line:
            key = label, fields(line)["dir"]
            counts = list(map(int, line.split("[")[-1].split("]")[0].split()))
            require(len(counts) == 8 and min(counts) > 0 and key not in owners, "writer census")
            owners[key] = counts
        elif "writes={" in line:
            key = label, fields(line)["dir"]
            require(key not in rows and key in owners, "duplicate or missing series")
            row = parse_row(line, expected[label])
            require(sum(owners[key]) == row["attempts"], "writer totals")
            if per_writer:
                for i, count in enumerate(owners[key], 1):
                    row[f"confirmed_units_{i}"] = count
            rows[key] = row
    keys = set(product(expected, ("0", "1")))
    require(expected and started == passed.keys() == expected.keys() | {suite} and rows.keys() == owners.keys() == keys,
            "incomplete supplemental campaign")
    for label in expected:
        missed = any(rows[label, d]["miss"] for d in ("0", "1"))
        require(missed != passed[label], "case verdict mismatch")
    misses = sum(not passed[label] for label in expected)
    require((misses == 0) == passed[suite] == closed and status == int(misses != 0), "suite verdict mismatch")
    return [rows[k] for k in sorted(rows)], misses
