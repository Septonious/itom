"""Score custom replay profiles with the same bytes and idle clock as the worker."""
import contextlib
import copy
import hashlib
import io
import json
import os
from pathlib import Path
import subprocess
import sys
import tempfile
import unittest
from unittest.mock import Mock, patch

import compare_native
import replay_home
from run_home import observed_idle_seconds, output
from test_compare_native import CANDIDATE, REVISION, reports


def profile(version, bins):
    columns = {8: 16, 16: 24, 18: 56}[version]
    return b"".join((f"rc{version}-250ms,{phase},{side},{i}" + ",0" * columns + "\n").encode()
                    for phase in range(4) for side in range(2)
                    for i in range(bins if phase == 0 else 1))


class ObservedIdle(unittest.TestCase):
    def test_only_phone_idle_bins_count(self):
        for version in (8, 16, 18):
            self.assertEqual(observed_idle_seconds("rc8-home", profile(version, 80)), 20)
            self.assertEqual(observed_idle_seconds("rc8-cell", profile(version, 128)), 32)
            self.assertEqual(observed_idle_seconds("rc8-home", profile(version, 5)), 1.25)
        valid = profile(8, 80)
        for source, data in (("rc8-home", None), ("exit", valid),
                             ("rc8-cell", profile(8, 0)), ("rc8-home", profile(8, 1201)),
                             ("rc8-home", valid + profile(16, 5)),
                             ("rc8-home", valid.replace(b"rc8-250ms", b"rc18-250ms")),
                             ("rc8-home", valid.replace(b",0,0,", b",0,2,")),
                             ("rc8-home", valid.replace(b",0,0,", b",4,0,"))):
            with self.assertRaises(ValueError):
                observed_idle_seconds(source, data)
        self.assertEqual(observed_idle_seconds("rc22-home"), 26)
        self.assertEqual(observed_idle_seconds("exit"), 0)
        record = reports(edit=lambda _, r: r["IdleMS"].append(150))["candidate"]
        self.assertIn("unexpected idle application count", record["evidence_failures"])

    def test_profile_bounds_and_reader_blocks(self):
        self.assertEqual(observed_idle_seconds("rc8-home", profile(8, 1200)), 300)
        lines = profile(18, 1).splitlines()
        row = lines[0].split(b",")
        row[4] = b"0"*5000 + b"65535"
        row[28:30] = [b"0", b"5000"]
        row[-2:] = [b"249", b"5249"]

        def check_row():
            data = b"\n".join([b",".join(row), *lines[1:]])
            return observed_idle_seconds("rc8-cell", data)

        self.assertEqual(check_row(), .25)
        for value in (b"65536", b"+0", b"-1", b"1_0", b"", b" 1", b"1.0"):
            row[27] = value
            with self.subTest(value=value), self.assertRaises(ValueError):
                check_row()
        row[27] = b"0"
        for start, until in ((250, 251), (2, 1), (1, 1), (1, 0), (249, 5250)):
            row[-2:] = [str(start).encode(), str(until).encode()]
            with self.subTest(start=start, until=until), self.assertRaises(ValueError):
                check_row()

    def test_worker_and_replay_evidence_share_frozen_duration(self):
        # Reuse the complete native fixture with enough idle samples for both profiles.
        raw = {}
        reports(timing="rc16-a", edit=lambda label, r: raw.update(r) if label == "candidate" else None)
        raw.update(churn_ms=[100]*32, packet_train=dict(download=[100]*1350, upload=[100]*720))
        commands = dict(TAIL_PHONE=1, TAIL_SERVER=1, FETCH_PHONE=1, FETCH_SERVER=1,
                        DATA_TAG_PHONE=1, DATA_TAG_SERVER=1, STALL_CONTROL_PHONE=1)
        raw["Phases"][0]["phase_started_ms"] = 1000
        idle = [s for s in raw["adaptive_samples"] if s["phase"] == "idle"]
        other = [s for s in raw["adaptive_samples"] if s["phase"] != "idle"]
        for seconds, replies, probes, failure, missing in (
                (20, 50, 40, None, None), (32, 80, 64, None, None),
                (20, 24, 40, "idle incomplete application coverage", None),
                (32, 80, 1, "idle incomplete adaptive coverage", None),
                (32, 80, 64, None, "DATA_TAG_SERVER"), (32, 80, 64, None, "STALL_CONTROL_PHONE")):
            raw.update(IdleMS=[150]*replies, adaptive_samples=other + idle[:probes])
            raw["Provider"]["commands"] = {k: v for k, v in commands.items() if k != missing}
            # Go's CSV reader accepts quotes and leading zeros. Preserve these bytes.
            frozen = b"\n" + profile(18, seconds * 4).replace(
                b"rc18-250ms,0,0,", b'"rc18-250ms","0",00,', 48)
            with tempfile.TemporaryDirectory() as tmp:
                source, out = Path(tmp)/"source.csv", Path(tmp)/"out"
                source.write_bytes(frozen)

                def provider(args, **kwargs):
                    self.assertEqual(args[args.index("-field-profile")+1].read_bytes(), frozen)
                    source.write_bytes(b"changed after launch")
                    output(args[args.index("-dir")+1]/"provider.json",
                           dict(root="root", mapping="observed-ordinal-v1", tail_source="rc8-home",
                                client_upload_mbps=500, client_download_mbps=500))
                    return Mock()

                def worker(args, **kwargs):
                    self.assertEqual(float(args[args.index("-idle-observe")+1].removesuffix("s")), seconds)
                    output(out/"result.json", raw)
                    (out/"candidate-client-trace.jsonl").write_text(
                        '{"Event":"client_runtime","SampledAtMS":1000,"Mail":{"lines":[]}}')
                    (out/"candidate-server-trace.jsonl").write_text(
                        '{"Event":"runtime","SampledAtMS":1000,"Mail":{},"Session":{"active":1}}')
                    return subprocess.CompletedProcess(args, 0)

                args = [str(out), "--revision", REVISION, "--field-mix", "exit", "--exit-rtt-ms", "21",
                        "--field-tail", "--tail-source", "rc8-home", "--field-profile", str(source)]
                with patch("run_home.subprocess.Popen", provider), patch("run_home.subprocess.run", worker), \
                        contextlib.redirect_stdout(io.StringIO()):
                    status = replay_home.main(args, prebuilt=("provider", "worker", {}))
                report = json.loads((out/"replay.json").read_text())
                self.assertEqual(report["identity"]["field_profile_sha256"], hashlib.sha256(frozen).hexdigest())
                self.assertEqual(report["identity"]["field_profile_version"], "rc18-250ms")
                self.assertEqual(report["idle_seconds"], seconds)
                self.assertEqual(report["evidence_failures"], [failure] if failure else [])
                issues = {"DATA_TAG_SERVER": ["missing asymmetric service samples"],
                          "STALL_CONTROL_PHONE": ["no observed reader stall exercised"]}
                self.assertEqual(report["issues"], issues.get(missing, []))
                self.assertEqual(status, int(bool(failure or missing)))


def custom_trial(version=18, *, timing="rc8-home", rate=100, p95=190):
    # Reuse an observed 26 s fixture and supply the matching phone-side bins.
    frozen = profile(version, 104)
    trial = reports(timing="rc22-home", rate=rate, p95=p95)
    for r in trial.values():
        r.update(profile=timing, tail_source=timing, idle_seconds=26,
                 client_cap_mbps=40 if timing == "rc8-cell" else 500)
        r["identity"].update(field_profile_sha256=hashlib.sha256(frozen).hexdigest(),
                             field_profile_version=f"rc{version}-250ms")
        if version in (16, 18):
            r["tail_samples"].update(DATA_TAG_PHONE=2, DATA_TAG_SERVER=1)
        if version == 18:
            r["reader_blocks"] = dict(STALL_CONTROL_PHONE=0, STALL_CONTROL_SERVER=1,
                                      STALL_DATA_PHONE=0, STALL_DATA_SERVER=0)
    return trial, frozen


class PairedProfile(unittest.TestCase):
    def score(self, trial, frozen, timing="rc8-home"):
        return compare_native.diagnostic(trial, "full", timing, CANDIDATE, REVISION, frozen)

    def test_require_the_independent_profile_and_complete_service(self):
        for version in (8, 16, 18):
            trial, frozen = custom_trial(version)
            self.assertEqual(self.score(trial, frozen)["failures"], [])
            for key in trial["candidate"]["tail_samples"]:
                incomplete = copy.deepcopy(trial)
                incomplete["rc17"]["tail_samples"].pop(key)
                self.assertTrue(self.score(incomplete, frozen)["failures"])
        for bad in (None, b"", bytearray(frozen), frozen + b"\n", profile(18, 128), b"\n"*(1 << 20) + frozen):
            self.assertTrue(self.score(trial, bad)["failures"])
        for mutate in (
            lambda r: r["identity"].update(field_profile_sha256="0"*64),
            lambda r: r["identity"].update(field_profile_version="rc16-250ms"),
            lambda r: r.update(idle_seconds=20),
            lambda r: r.pop("idle_seconds"),
            lambda r: r.pop("reader_blocks"),
            lambda r: r["reader_blocks"].pop("STALL_DATA_PHONE"),
            lambda r: r["reader_blocks"].update(STALL_DATA_PHONE=-1),
            lambda r: r["reader_blocks"].update(STALL_DATA_SERVER=True),
            lambda r: r["reader_blocks"].update(STALL_CONTROL_SERVER=0),
            lambda r: r["reader_blocks"].update(other=1),
        ):
            forged = copy.deepcopy(trial)
            for record in forged.values():
                mutate(record)
            self.assertTrue(self.score(forged, frozen)["failures"])
        self.assertTrue(self.score(reports(timing="exit"), frozen, "exit")["failures"])
        self.assertTrue(self.score(*custom_trial(rate=35))["failures"])

    def test_matching_hashes_require_complete_ordered_bins(self):
        for version in (8, 16, 18):
            trial, frozen = custom_trial(version)
            rows = frozen.splitlines(keepends=True)

            def rescore(data):
                for record in trial.values():
                    record["identity"]["field_profile_sha256"] = hashlib.sha256(data).hexdigest()
                return self.score(trial, data)

            # The provider requires order per phase and side, with no global sort.
            interleaved = sorted(rows, key=lambda row: int(row.split(b",")[3]))
            self.assertEqual(rescore(b"".join(interleaved).replace(b"\n", b"\r\n"))["failures"], [])
            for name, data in (
                    ("idle only", b"".join(rows[:208])),
                    ("no server idle", b"".join(rows[:104] + rows[208:])),
                    ("missing phase", b"".join(rows[:-2])),
                    ("missing side", b"".join(rows[:-1])),
                    ("unequal sides", b"".join(rows[:207] + rows[208:])),
                    ("duplicate", frozen + rows[-1]),
                    ("gap", b"".join(rows[:1] + rows[2:])),
                    ("swapped", b"".join(rows[:2][::-1] + rows[2:])),
                    ("bare CR", frozen.replace(b"\n", b"\r"))):
                with self.subTest(version=version, problem=name):
                    result = rescore(data)
                    self.assertTrue(result["failures"])
                    self.assertFalse(result["p95_ms"])

    def test_cell_cap_keeps_per_phase_regressions(self):
        timing = "rc8-cell"
        trial, frozen = custom_trial(timing=timing, rate=35)
        result = self.score(trial, frozen, timing)
        self.assertTrue(result["diagnostic_only"])
        self.assertFalse(result["home_thresholds_applied"])
        self.assertTrue(result["home_exit_failures"]["candidate"])
        self.assertEqual(result["failures"], [])
        trial["candidate"] = custom_trial(timing=timing, rate=35, p95=190.001)[0]["candidate"]
        self.assertTrue(any("p95" in e for e in self.score(trial, frozen, timing)["failures"]))

    def test_paired_cli_freezes_once_and_keeps_paths_private(self):
        trial, frozen = custom_trial()
        with tempfile.TemporaryDirectory() as tmp:
            source, out = Path(tmp)/"sensitive.csv", Path(tmp)/"out"
            source.write_bytes(frozen)
            seen = []

            def replay(argv, *, prebuilt, field_profile):
                seen.append(field_profile)
                dest = Path(argv[0])
                dest.mkdir(parents=True)
                output(dest/"replay.json", trial[dest.parent.name])
                source.write_bytes(b"changed after launch")
                return 0

            base = ["compare_native", str(out), "--candidate", CANDIDATE, "--revision", REVISION,
                    "--rc17", "../rc17", "--rc18", "../rc18", "--route", "full"]
            custom = ["--replay", "rc8-home"]
            path = ["--field-profile", str(source)]
            for options in (custom, ["--seconds", "15"] + path, ["--replay", "exit"] + path):
                with patch.object(sys, "argv", base + options), contextlib.redirect_stderr(io.StringIO()), \
                        self.assertRaises(SystemExit):
                    compare_native.main()
            with (patch.object(compare_native, "verify"), patch.object(compare_native, "git", return_value="1"*40),
                  patch.object(compare_native, "build", return_value="2"*64),
                  patch.object(compare_native, "build_worker", return_value="3"*64),
                  patch.object(replay_home, "main", replay), patch.object(sys, "argv", base + custom + path),
                  patch.dict(os.environ), contextlib.redirect_stdout(io.StringIO()) as log):
                self.assertEqual(compare_native.main(), 0)
            self.assertEqual(seen, [frozen]*3)
            self.assertTrue(all(b is seen[0] for b in seen))
            result = json.loads((out/"comparison.json").read_text())
            self.assertEqual(result["field_profile_sha256"], hashlib.sha256(frozen).hexdigest())
            public = log.getvalue() + "".join(p.read_text() for p in out.rglob("*.json"))
            self.assertNotIn(source.name, public)
            self.assertNotIn("rc18-250ms,0,0,", public)
