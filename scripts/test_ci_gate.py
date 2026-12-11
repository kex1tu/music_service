#!/usr/bin/env python3
"""Offline positive and negative checks of the aggregate CI gate."""
import copy
import hashlib
import json
import tempfile
import unittest
from pathlib import Path

from ci_gate import GROUPS, check_candidate, check_jobs, check_report, check_reports

SHA = 'a' * 40
BASE = 'b' * 40
DIGEST = hashlib.sha256(b'candidate').hexdigest()
RUN = '12345'


def jobs():
    needs = {'prepare': {'result': 'success', 'outputs': {
        'commit_sha': SHA, 'base_sha': BASE, 'race_plan_name': f'race-package-plan-{RUN}-1'}}}
    for group in GROUPS:
        outputs = {} if group == 'race_shards' else {'report_name': f'verification-metrics-{group}-{RUN}-1'}
        needs[group] = {'result': 'success', 'outputs': outputs}
    needs['build']['outputs'].update(commit_sha=SHA, binary_sha256=DIGEST, candidate_name=f'music-manager-candidate-{RUN}-1')
    needs['legacy']['outputs'].update(tested_candidate=f'music-manager-candidate-{RUN}-1', tested_sha256=DIGEST)
    return needs


def report(group, mode='baseline'):
    names = list(GROUPS[group])
    if group == 'browser' and mode == 'full':
        names.insert(0, 'full-test-prerequisites')
    data = dict(schema=1, group=group, mode=mode, commit=SHA, errors=[], go={}, playwright=None,
                stages=[dict(name=name, status='PASS', seconds=1.0) for name in names])
    if group in ('backend', 'race_shards'):
        key = 'go-tests' if group == 'backend' else 'go-race'
        data['go'][key] = dict(all_packages_passed=True, build_failures=0,
            fresh_package_count=1, cached_package_count=0,
            packages=[
                dict(package='fixture/a', status='pass', no_test_files=False, cached=False),
                dict(package='fixture/b', status='skip', no_test_files=True, cached=False)],
            tests=[dict(package='fixture/a', test='TestExample',
                        attempts=[dict(status='pass', seconds=0.1)])])
    if group == 'browser':
        data['playwright'] = dict(expected=3, unexpected=0, skipped=0, flaky=0)
    return data


class GateTests(unittest.TestCase):
    def test_all_jobs_and_previous_successful_attempt(self):
        self.assertEqual(check_jobs(jobs(), SHA, RUN, 1)['binary_sha256'], DIGEST)
        self.assertEqual(check_jobs(jobs(), SHA, RUN, 2)['binary_sha256'], DIGEST)
        current = jobs()
        current['prepare']['outputs']['race_plan_name'] = f'race-package-plan-{RUN}-2'
        self.assertEqual(check_jobs(current, SHA, RUN, 2)['binary_sha256'], DIGEST)

    def test_all_non_success_statuses(self):
        for group in ('prepare', *GROUPS):
            for status in ('failure', 'cancelled', 'skipped', 'neutral', ''):
                with self.subTest(group=group, status=status), self.assertRaises(ValueError):
                    data = jobs(); data[group]['result'] = status
                    check_jobs(data, SHA, RUN, 1)

    def test_missing_and_extra_job(self):
        for group in ('prepare', *GROUPS):
            data = jobs(); del data[group]
            with self.assertRaises(ValueError):
                check_jobs(data, SHA, RUN, 1)
        data = jobs(); data['other'] = data['api']
        with self.assertRaises(ValueError):
            check_jobs(data, SHA, RUN, 1)

    def test_artifact_names(self):
        for name in ('', 'verification-metrics-api-999-1', 'verification-metrics-race-12345-1',
                     'verification-metrics-api-12345-2', 'verification-metrics-api-12345-0'):
            with self.subTest(name=name), self.assertRaises(ValueError):
                data = jobs(); data['api']['outputs']['report_name'] = name
                check_jobs(data, SHA, RUN, 1)

        data = jobs(); data['prepare']['outputs']['race_plan_name'] = f'race-package-plan-{RUN}-2'
        with self.assertRaises(ValueError):
            check_jobs(data, SHA, RUN, 1)

    def test_candidate_metadata_and_legacy_proof(self):
        for group, key, value in [('prepare', 'commit_sha', BASE), ('prepare', 'base_sha', SHA),
                                  ('build', 'commit_sha', BASE), ('build', 'binary_sha256', ''),
                                  ('build', 'candidate_name', 'music-manager-bin-12345-1'),
                                  ('legacy', 'tested_candidate', 'other'), ('legacy', 'tested_sha256', '0'*64)]:
            with self.subTest(key=key), self.assertRaises(ValueError):
                data = jobs(); data[group]['outputs'][key] = value
                check_jobs(data, SHA, RUN, 1)

    def test_exact_reports_baseline_and_full(self):
        for mode, count in [('baseline', 12), ('full', 13)]:
            with tempfile.TemporaryDirectory() as temp:
                root = Path(temp)
                for group in GROUPS:
                    directory = root / group; directory.mkdir()
                    (directory / 'verification-metrics.json').write_text(json.dumps(report(group, mode)))
                self.assertEqual(check_reports(root, mode, SHA), count)
                (root / 'api' / 'verification-metrics.json').unlink()
                with self.assertRaises(ValueError):
                    check_reports(root, mode, SHA)

    def test_report_identity_and_errors(self):
        for key, value in [('commit', BASE), ('group', 'race'), ('mode', 'full'), ('schema', 2), ('errors', ['bad'])]:
            with self.subTest(key=key), self.assertRaises(ValueError):
                data = report('backend'); data[key] = value
                check_report(data, 'backend', 'baseline', SHA)

    def test_stage_missing_duplicate_or_failed(self):
        for rows in ([], [dict(name='go-tests', status='FAIL', seconds=1)],
                     [dict(name='go-tests', status='BLOCK', seconds=1)],
                     report('backend')['stages'] * 2, [dict(name='go-tests', status='PASS', seconds=float('nan'))]):
            with self.subTest(rows=rows), self.assertRaises(ValueError):
                data = report('backend'); data['stages'] = rows
                check_report(data, 'backend', 'baseline', SHA)

    def test_go_missing_duplicate_failure_and_cached_race(self):
        original = report('race_shards')
        for key, value in [('packages', []), ('packages', original['go']['go-race']['packages'] * 2),
                           ('all_packages_passed', False), ('build_failures', 1),
                           ('cached_package_count', 1), ('fresh_package_count', 99)]:
            with self.subTest(key=key), self.assertRaises(ValueError):
                data = copy.deepcopy(original); data['go']['go-race'][key] = value
                check_report(data, 'race_shards', 'baseline', SHA)
        for key, value in [('status', 'fail'), ('status', 'skip'), ('cached', True)]:
            with self.subTest(key=key), self.assertRaises(ValueError):
                data = copy.deepcopy(original); data['go']['go-race']['packages'][0][key] = value
                check_report(data, 'race_shards', 'baseline', SHA)
        data = copy.deepcopy(original); data['go']['go-race']['tests'][0]['attempts'][0]['status'] = 'fail'
        with self.assertRaises(ValueError):
            check_report(data, 'race_shards', 'baseline', SHA)

    def test_race_shard_test_cannot_belong_to_no_test_package(self):
        data = report('race_shards')
        data['go']['go-race']['tests'].append(dict(
            package='fixture/b', test='TestUnexpected',
            attempts=[dict(status='pass', seconds=0.1)]))
        with self.assertRaises(ValueError):
            check_report(data, 'race_shards', 'baseline', SHA)

    def test_browser_nonzero_bad_counters_and_missing_full_requirement(self):
        for key, value in [('unexpected', 1), ('skipped', 1), ('flaky', 1), ('expected', 0), ('expected', True)]:
            with self.subTest(key=key), self.assertRaises(ValueError):
                data = report('browser'); data['playwright'][key] = value
                check_report(data, 'browser', 'baseline', SHA)
        data = report('browser', 'full'); del data['stages'][0]
        with self.assertRaises(ValueError):
            check_report(data, 'browser', 'full', SHA)

    def test_candidate_bytes_and_sha(self):
        with tempfile.TemporaryDirectory() as temp:
            binary = Path(temp) / 'music-manager'; binary.write_bytes(b'candidate')
            check_candidate(binary, DIGEST, SHA, SHA)
            with self.assertRaises(ValueError):
                check_candidate(binary, DIGEST, BASE, SHA)
            binary.write_bytes(b'changed')
            with self.assertRaises(ValueError):
                check_candidate(binary, DIGEST, SHA, SHA)
            binary.unlink()
            with self.assertRaises(ValueError):
                check_candidate(binary, DIGEST, SHA, SHA)


if __name__ == '__main__':
    unittest.main(verbosity=2)
