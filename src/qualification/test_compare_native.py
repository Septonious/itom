"""Small worker-shaped fixtures. No throughput measurements or production access."""
import contextlib
import copy
import io
import json
import math
import os
from pathlib import Path
import subprocess
import sys
import tempfile
import unittest
from unittest.mock import patch

import compare_native

from compare_native import CONTROLS, ROOT, compare, diagnostic
from stage2_screen import distribution, screen, summarize
from home_gate import check
from run_home import OBSERVED, paired_mapping
from test_stage2_gate import exit_case, two_cycles


CANDIDATE = "a" * 40
REVISION = "itom-2-0-rc18"


def reports(*, full=True, seconds=15, rate=100, p95=190, edit=None, timing=None):
    records = {}
    for label, source in dict(candidate=CANDIDATE, **CONTROLS).items():
        revision = "itom-2-0-rc17" if label == "rc17" else REVISION
        raw = exit_case()
        raw["granted_accounts"] = list(raw["granted_accounts"])
        if timing:
            raw["light"] = []
            for group in ("adaptive_samples", "account_samples"):
                raw[group] = [s for s in raw[group] if s["phase"] in ("idle", "download", "upload", "post_load")]
        else:
            two_cycles(raw)
            raw["light"] = [dict(p, application_ms=[95] * 9) for p in raw["light"]]
        raw.update(encrypted_exit=full, exit_rtt_ms=21 if full else 0,
                   path_probe_skipped_adaptive=0, path_probe_skipped_pinned=0,
                   control_readiness=dict(count=15, wait_ms=321))
        raw["diagnostics"]["Revision"] = revision
        raw["AfterMS"] = [100] * 24
        idle_count = max(24, math.ceil(OBSERVED.get(timing, 0) * 1000 / (400 if full else 350)))
        raw["IdleMS"] = [100] * idle_count
        if full:
            below = math.ceil(.95 * idle_count) - 1
            raw["IdleMS"] = [150]*below + [p95]*(idle_count - below - 1) + [250]
        for phase in raw["Phases"]:
            phase.update(send_seconds=seconds, elapsed_seconds=seconds, loaded_ms=[100] * (4*seconds))
            phase[phase["name"]].update(verified_bytes=round(rate*seconds*125000),
                                        full_phase_mbps=rate, half_second_mbps=[rate] * (2*seconds))
        for probe in raw["adaptive_samples"] + raw["account_samples"]:
            probe.update(since_ms=1000, scope=2 if full else 1)
        raw["LoadedMS"] = sum((p["loaded_ms"] for p in raw["Phases"]), [])
        counts = dict(download=2*seconds, upload=2*seconds, post_load=16,
                      idle=int((sum(raw["IdleMS"]) + 250 * idle_count) // 500))
        for i, first in enumerate(list(raw["adaptive_samples"])):
            first["since_ms"] = 10000 + i * 100000
            for n in range(1, counts.get(first["phase"], 6)):
                raw["adaptive_samples"].append(dict(first, token=3000 + 500*i + n,
                                                     since_ms=first["since_ms"] + 500*n))
        if edit:
            edit(label, raw)
        identity = dict(source=source, fixture="1"*40, dirty=False, provider="2"*64, worker="3"*64)
        if timing:
            records[label] = mixed_report(raw, identity, revision, full, timing)
        else:
            records[label] = screen(raw, identity, [], revision, seconds, "minus", False, full, 21 if full else 0)
    return records


def mixed_report(raw, identity, revision, full, timing):
    report = summarize(raw, revision, light_cycles=0)
    checks = report.pop("failed_checks")
    if full:
        report["exit_diagnostic_failures"] = checks["exit"]
    identity.update(revision=revision, exit_rtt_ms=raw["exit_rtt_ms"])
    opening = [110]*32
    udp = {"download": [110]*1350, "upload": [110]*720}
    counts = dict(TAIL_PHONE=10, TAIL_SERVER=10)
    if timing in OBSERVED:
        counts.update(FETCH_PHONE=10, FETCH_SERVER=10)
    report.update(identity=identity, diagnostic_only=True, stage="complete", mode="plus", holdout=False,
                  field_mix="exit" if full else "direct", tail_source=timing, tail_samples=counts,
                  mapping=paired_mapping(timing), profile=timing if timing in OBSERVED else "rc5-tail",
                  early_visible=False, dynamic=False, replay_exit=0, client=[{"ms": 5}], server=[{"ms": 5}],
                  opening_waves=distribution(opening), opening_samples_ms=opening, udp_ms=udp,
                  udp={key: distribution(values) for key, values in udp.items()}, latency_failures=[],
                  requested_exit=full, encrypted_exit=full, exit_rtt_ms=raw["exit_rtt_ms"], seconds=15,
                  client_cap_mbps=40 if timing == "rc22-cell" else 500, issues=[],
                  evidence_failures=check(raw, 15, 0, revision, policy="evidence",
                                          idle_seconds=OBSERVED.get(timing, 0)))
    return report


def failures(trial, seconds=15, route="full"):
    return compare(trial, CANDIDATE, REVISION, route, seconds)["failures"]


class Comparison(unittest.TestCase):
    def test_equal_rate_and_p95_with_complete_but_slow_controls(self):
        for seconds in (15, 60):
            self.assertEqual(failures(reports(seconds=seconds, rate=100, p95=199.999), seconds), [])
            self.assertTrue(failures(reports(seconds=seconds, rate=99.99), seconds))
        self.assertTrue(failures(reports(p95=200)))
        trial = reports(p95=220, rate=80)
        trial["candidate"] = reports()["candidate"]
        self.assertEqual(failures(trial), [])

    def test_either_reference_can_veto_a_faster_candidate(self):
        for label in CONTROLS:
            trial = reports(rate=220, p95=191)
            trial[label] = reports(rate=100, p95=190)[label]
            self.assertTrue(trial["candidate"]["exit_gate_passed"])
            self.assertTrue(any("idle" in err and label in err for err in failures(trial)))

    def test_hidden_adaptive_regression_and_missing_second_light_interval(self):
        for phase in ("idle", "download", "upload", "post_load", "9_burst_100k"):
            def change(label, raw):
                if label == "candidate":
                    for probe in raw["adaptive_samples"]:
                        if probe["phase"] == phase:
                            probe["rtt_ms"] = 101
            self.assertTrue(any(phase in err for err in failures(reports(edit=change))))

        def omit(label, raw):
            if label == "rc17":
                raw["adaptive_samples"] = [s for s in raw["adaptive_samples"] if s["phase"] != "9_burst_100k"]
        self.assertTrue(failures(reports(edit=omit)))

    def test_invalid_source_or_native_evidence(self):
        good = reports()
        for label in good:
            for mutate in (
                lambda r: r["identity"].update(dirty=True),
                lambda r: r["control_readiness"].update(count=14),
                lambda r: r["identity"].update(fixture="4"*40),
                lambda r: r["identity"].update(provider="5"*64),
                lambda r: r["identity"].update(revision="wrong"),
                lambda r: r.update(diagnostic_only=True),
                lambda r: r.update(exit_rtt_ms=0),
                lambda r: r["application"]["upload"].update(mbps=99.99),
                lambda r: r["application"]["download"].update(minimum_10s_mbps=99.99),
                lambda r: r["application"]["upload"]["receiver_mbps"].pop(),
                lambda r: r["paths"]["idle/adaptive"].update(lost=1),
                lambda r: r["application_samples_ms"]["upload"].append(None),
                lambda r: r["path_samples_ms"].pop(),
                lambda r: r["failed_checks"].pop("exit"),
                lambda r: r.pop("tcp"),
                lambda r: r.update(evidence_failures=["worker exit 1"]),
            ):
                trial = copy.deepcopy(good)
                mutate(trial[label])
                self.assertTrue(failures(trial), (label, mutate.__code__.co_firstlineno))
        self.assertTrue(failures(dict(good, rc17=good["rc18"])))
        self.assertTrue(failures(dict(good, extra=good["candidate"])))
        del good["rc18"]
        self.assertTrue(failures(good))

    def test_lost_probe_and_duplicate_token(self):
        for field in ("account_samples", "adaptive_samples"):
            def loss(label, raw):
                raw[field][0].update(error="TIMEOUT")
            self.assertTrue(failures(reports(edit=loss)))

        def duplicate(label, raw):
            raw["adaptive_samples"][0]["token"] = raw["account_samples"][0]["token"]
        self.assertTrue(failures(reports(edit=duplicate)))

    def test_direct_and_mixed_replay_cannot_qualify_full(self):
        direct = reports(full=False, rate=220)
        self.assertEqual(failures(direct, route="direct"), [])
        self.assertTrue(failures(direct))
        direct["candidate"]["failed_checks"] = {"other": []}
        self.assertTrue(failures(direct, route="direct"))
        mixed = reports(timing="exit")
        self.assertEqual(diagnostic(mixed, "full", "exit", CANDIDATE, REVISION)["failures"], [])
        mixed["candidate"]["exit_diagnostic_failures"] = ["idle p95"]
        result = diagnostic(mixed, "full", "exit", CANDIDATE, REVISION)
        self.assertTrue(result["diagnostic_only"])
        self.assertIn("candidate idle p95", result["failures"])
        self.assertTrue(failures(mixed))

    def test_capped_replay_retains_home_misses_and_never_waives_integrity(self):
        for timing in ("rc22-cell", "rc22-home", "exit"):
            trial = reports(timing=timing, rate=35)
            result = diagnostic(trial, "full", timing, CANDIDATE, REVISION)
            self.assertTrue(result["diagnostic_only"])
            self.assertTrue(result["home_exit_failures"]["candidate"])
            self.assertEqual(bool(result["failures"]), timing != "rc22-cell")
        timing = "rc22-cell"
        for mutate in (
            lambda r: r["identity"].update(dirty=True),
            lambda r: r.update(mapping="legacy"),
            lambda r: r.update(client_cap_mbps=500),
            lambda r: r.update(replay_exit=7),
            lambda r: r["granted"].reverse(),
            lambda r: r["tail_samples"].pop("FETCH_PHONE"),
            lambda r: r["application_samples_ms"]["upload"].clear(),
            lambda r: r["opening_samples_ms"].pop(),
            lambda r: r["udp_ms"]["upload"].pop(),
            lambda r: r.update(latency_failures=["over 400 ms"]),
            lambda r: r.update(evidence_failures=["missing TCP evidence"]),
            lambda r: r["paths"]["idle/adaptive"].update(lost=1),
        ):
            trial = reports(timing=timing, rate=35)
            mutate(trial["rc17"])
            self.assertTrue(diagnostic(trial, "full", timing, CANDIDATE, REVISION)["failures"])
        trial = reports(timing=timing, rate=35)
        trial["candidate"] = reports(timing=timing, rate=35, p95=190.001)["candidate"]
        self.assertTrue(diagnostic(trial, "full", timing, CANDIDATE, REVISION)["failures"])

    def test_direct_and_pinned_p95_increases_retain_sample_counts(self):
        for full in (False, True):
            def rise(label, raw):
                if label == "candidate":
                    raw["account_samples"][0]["rtt_ms"] += .001
                    if not full:
                        raw["Phases"][0]["loaded_ms"] = [100.001]*60
                        raw["LoadedMS"] = sum((p["loaded_ms"] for p in raw["Phases"]), [])
            result = compare(reports(full=full, rate=220, edit=rise), CANDIDATE, REVISION,
                             "full" if full else "direct", 15)
            self.assertEqual(result["failures"], [])
            self.assertEqual(len(result["p95_increases"]), 2 if full else 4)
            for change in result["p95_increases"]:
                self.assertGreater(change["candidate_ms"], change["control_ms"])
                self.assertEqual(change["candidate_samples"], change["control_samples"])

    def test_loaded_observation_and_receiver_intervals(self):
        for seconds in (15, 60):
            for mutate in (
                lambda r: r["LoadedMS"].pop(),
                lambda r: r.update(path_probe_skipped_adaptive=300),
                lambda r: r.update(adaptive_samples=[s for s in r["adaptive_samples"]
                                                   if s["phase"] != "upload"] + [r["adaptive_samples"][-1]]),
                lambda r: r["Phases"][0]["download"]["half_second_mbps"].extend([0, 0]),
            ):
                trial = reports(seconds=seconds, edit=lambda label, r: mutate(r) if label == "rc18" else None)
                self.assertTrue(failures(trial, seconds))
            def shorten(label, raw):
                raw["Phases"][0]["loaded_ms"] = [100]
                raw["LoadedMS"] = [100] + raw["Phases"][1]["loaded_ms"]
            self.assertTrue(failures(reports(seconds=seconds, edit=shorten), seconds))

    def test_sparse_quiet_samples_fail_raw_and_rechecked_reports(self):
        for phase in ("idle", "post_load", "1_burst_100k", "16_idle_after_5000k"):
            def compress(label, raw):
                if label == "rc17":
                    for i, probe in enumerate(raw["adaptive_samples"]):
                        if probe["phase"] == phase:
                            probe["since_ms"] = i
            trial = reports(edit=compress)
            self.assertIn(f"{phase} incomplete adaptive coverage", trial["rc17"]["evidence_failures"])
            trial["rc17"]["evidence_failures"] = []
            self.assertTrue(failures(trial))

        def sparse(label, raw):
            if label == "rc18":
                raw["light"][8]["application_ms"] = [100]
        trial = reports(edit=sparse)
        self.assertIn("9_burst_100k incomplete application coverage", trial["rc18"]["evidence_failures"])
        trial["rc18"]["evidence_failures"] = []
        self.assertTrue(failures(trial))

    def test_light_boundary_and_observed_idle_duration(self):
        def boundary(label, raw):
            raw["light"][0]["application_ms"] = [93.75]*8
            probes = [s for s in raw["adaptive_samples"] if s["phase"] == "1_burst_100k"]
            raw["adaptive_samples"].remove(probes[-1])
        self.assertEqual(failures(reports(edit=boundary)), [])

        def truncate(label, raw):
            if label == "candidate":
                raw["IdleMS"] = raw["IdleMS"][:24]
        trial = reports(timing="rc22-cell", rate=35, edit=truncate)
        self.assertIn("idle incomplete application coverage", trial["candidate"]["evidence_failures"])
        trial["candidate"]["evidence_failures"] = []
        self.assertTrue(diagnostic(trial, "full", "rc22-cell", CANDIDATE, REVISION)["failures"])

    def test_failed_trials_are_sanitized_and_others_still_attempted(self):
        for replay in (False, True):
            with tempfile.TemporaryDirectory() as tmp:
                out = Path(tmp) / "results"
                args = ["compare_native", str(out), "--candidate", CANDIDATE, "--revision", REVISION,
                        "--rc17", "../rc17", "--rc18", "../rc18", "--route", "full"]
                args += ["--replay", "exit", "--reverse"] if replay else ["--seconds", "15"]
                target = compare_native.replay_home if replay else compare_native
                failures = [subprocess.TimeoutExpired("private", 2), FileNotFoundError("private"),
                            ValueError("private")]
                with (patch.object(compare_native, "verify"), patch.object(compare_native, "git", return_value="1"*40),
                      patch.object(compare_native, "build", return_value="2"*64),
                      patch.object(compare_native, "build_worker", return_value="3"*64),
                      patch.object(target, "main" if replay else "run", side_effect=failures),
                      patch.object(sys, "argv", args), patch.dict(os.environ), contextlib.redirect_stdout(io.StringIO())):
                    self.assertEqual(compare_native.main(), 1)
                result = json.loads((out / "comparison.json").read_text())
                order = ["rc17", "candidate", "rc18"]
                self.assertEqual(result["order"], order[::-1] if replay else order)
                self.assertEqual(set(result["interrupted"]), {"candidate", *CONTROLS})
                for label in result["interrupted"]:
                    self.assertIn("phase", result["interrupted"][label])
                    self.assertNotIn("private", (out / label / "failure.json").read_text())

    def test_public_failure_does_not_expose_worker_error(self):
        def failed(label, raw):
            raw.update(success=False, stage="server_readers", error="private endpoint and temporary paths")
        record = reports(edit=failed)["candidate"]
        self.assertIn("worker failed at server_readers", record["evidence_failures"])
        self.assertNotIn("private endpoint", json.dumps(record))

    def test_stage_two_workflow_has_no_packaging_step(self):
        active = ROOT / ".github/workflows"
        files = {path.name for path in active.glob("*.y*ml")}
        self.assertEqual(files, {"itom-2-stage2.yml", "itom-2-ui.yml"})
        workflow = (active / "itom-2-stage2.yml").read_text()
        self.assertIn("compare_native.py", workflow)
        self.assertNotRegex(workflow.lower(), r"assemble|apk|gradle|gomobile|build-field|integrated-arm64")


if __name__ == "__main__":
    unittest.main()
