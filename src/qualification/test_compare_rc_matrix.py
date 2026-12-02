import json
from pathlib import Path
from tempfile import TemporaryDirectory
import unittest

from compare_rc_matrix import cases, measured, summarize
from run_home import write_rtt_report


class CompareMatrixTests(unittest.TestCase):
    def test_matrix_inventory(self):
        matrix = list(cases())
        self.assertEqual(len(matrix), 48)
        self.assertEqual(len({case[0] for case in matrix}), 48)
        self.assertEqual(sum(x[1] == 'home' for x in matrix), 42)
        self.assertEqual(sum(x[1] == 'cellular' for x in matrix), 2)
        self.assertEqual(sum(x[1] == 'handover' for x in matrix), 4)
        self.assertEqual(len(matrix) * 3 * 5, 720)

    def test_mean_includes_measured_threshold_failure(self):
        rows = [{'rc': 'RC1', 'case': 'home', 'matrix': i, 'passed': i != 3,
                 'worker_complete': True, 'metrics': {'idle_p95_ms': v}}
                for i, v in enumerate((10, 20, 90), 1)]
        result, = summarize(rows)
        self.assertEqual(result['passes'], 2)
        self.assertFalse(result['qualified'])
        self.assertEqual(result['metrics']['idle_p95_ms']['mean'], 40)
        rows[2]['worker_complete'] = False
        self.assertIsNone(summarize(rows)[0]['metrics']['idle_p95_ms']['mean'])
        self.assertIsNone(summarize(rows[:2])[0]['metrics']['idle_p95_ms']['mean'])

    def test_incomplete_phase_not_synthesized(self):
        result = {'IdleMS': [1, 3, 2], 'Phases': [
            {'name': 'upload', 'success': True, 'elapsed_seconds': 2,
             'loaded_ms': [8, 20], 'upload': {'verified_bytes': 500000},
             'download': {'verified_bytes': 0}},
            {'name': 'download', 'success': False, 'elapsed_seconds': 1,
             'download': {'verified_bytes': 1000}}]}
        self.assertEqual(measured(result, 'home'), {
            'idle_count': 3, 'idle_min_ms': 1, 'idle_median_ms': 2, 'idle_p95_ms': 3, 'idle_max_ms': 3,
            'upload_upload_mbps': 2, 'upload_loaded_count': 2, 'upload_loaded_min_ms': 8,
            'upload_loaded_median_ms': 14, 'upload_loaded_p95_ms': 20, 'upload_loaded_max_ms': 20})
        self.assertEqual(measured({'handover': {'verified_echoes': 5,
                                               'verified_after_restore_ms': 50}}, 'handover'), {})

    def test_frozen_worker_writes_available_samples(self):
        legacy = {'IdleMS': [4, 1, 0, 2, 3], 'Phases': [
            {'name': 'download', 'loaded_ms': [10, 12]},
            {'name': 'download', 'loaded_ms': [11]}]}
        with TemporaryDirectory() as name:
            destination = Path(name)
            write_rtt_report(destination, legacy)
            report = json.loads((destination / 'rtt.json').read_text())
        idle = report['application']['idle']
        self.assertEqual(idle, {'failed': None, 'invalid': 1, 'distribution': {
            'count': 4, 'min_ms': 1, 'median_ms': 2.5, 'p95_ms': 4, 'max_ms': 4}})
        self.assertEqual(report['application']['download']['distribution']['count'], 3)
        self.assertEqual(report['same_account_by_phase'], {})


if __name__ == '__main__':
    unittest.main()
