import json
from pathlib import Path
import tempfile
import unittest
from rc35_trace_evidence import evidence, compact

class TraceEvidenceTest(unittest.TestCase):
    def test_only_generated_runtime_numbers_and_phase_alignment(self):
        with tempfile.TemporaryDirectory() as d:
            root=Path(d)
            for side in ("client","server"):
                (root/side).mkdir()
                (root/side/"transport-trace.jsonl").write_text(json.dumps({
                    "Event":"runtime" if side=="server" else "client_runtime",
                    "SampledAtMS":1200,"User":"not exported",
                    "Session":{"pending_bytes":123,"failure":"not exported"},
                    "Mail":{"allocated_accounts":8,"lines":[{"account":"not exported","queued_mime_bytes":22}]}
                })+"\ninvalid\n")
            result=evidence(root,[{"name":"duplex","phase_started_ms":1000,"phase_completed_ms":2000}])
            self.assertEqual(result["runtime_samples"],{"client":1,"server":1})
            self.assertEqual(result["invalid_lines"],2)
            self.assertEqual(result["rows"][0]["t_ms"],200)
            self.assertEqual(result["rows"][0]["queued_mime_bytes"],22)
            self.assertNotIn("not exported",json.dumps(result))
            self.assertEqual(len(compact(result)["series"]["client_duplex"]),1)
