"""Score custom replay profiles with the same bytes and idle clock as the worker."""
import contextlib
import hashlib
import io
import json
from pathlib import Path
import subprocess
import tempfile
import unittest
from unittest.mock import Mock, patch

import replay_home
from run_home import observed_idle_seconds, output
from test_compare_native import REVISION, reports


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
                self.assertEqual(report["idle_seconds"], seconds)
                self.assertEqual(report["evidence_failures"], [failure] if failure else [])
                issues = {"DATA_TAG_SERVER": ["missing asymmetric service samples"],
                          "STALL_CONTROL_PHONE": ["no observed reader stall exercised"]}
                self.assertEqual(report["issues"], issues.get(missing, []))
                self.assertEqual(status, int(bool(failure or missing)))
