#!/usr/bin/env python3
"""Offline unit and orchestration tests for verification instrumentation."""
import io
import json
import os
import shutil
import subprocess
import tempfile
import unittest
from pathlib import Path

from ci_metrics import collect_go, collect_playwright, collect_playwright_reports, collect_stages, decode

SCRIPTS = Path(__file__).resolve().parent


class MetricsTests(unittest.TestCase):
    def setUp(self):
        self.temp = tempfile.TemporaryDirectory()
        self.addCleanup(self.temp.cleanup)
        self.root = Path(self.temp.name)

    def write(self, name, data):
        p = self.root / name
        p.write_text(data, encoding='utf-8')
        return p

    def log(self, *rows):
        return self.write('events.jsonl', ''.join(json.dumps(row) + '\n' for row in rows))

    def test_go_top_level_only_and_no_output_leak(self):
        p = self.log(
            {'Action': 'output', 'Package': 'a', 'Output': 'PRIVATE_FIXTURE_DATA'},
            {'Action': 'pass', 'Package': 'a', 'Test': 'TestParent/PRIVATE_FIXTURE_DATA', 'Elapsed': 9},
            {'Action': 'pass', 'Package': 'a', 'Test': 'TestParent', 'Elapsed': 2},
            {'Action': 'pass', 'Package': 'a', 'Elapsed': 3},
        )
        result = collect_go(p, self.write('inventory', 'a\n'))
        self.assertEqual(result['packages'][0]['seconds'], 3)
        self.assertEqual(result['tests'][0]['attempts'], [{'status': 'pass', 'seconds': 2}])
        self.assertNotIn('PRIVATE_FIXTURE_DATA', json.dumps(result))
        private = io.StringIO(); decode(p, private)
        self.assertIn('PRIVATE_FIXTURE_DATA', private.getvalue())

    def test_cache_and_no_tests(self):
        p = self.log(
            {'Action': 'pass', 'Package': 'a', 'Test': 'TestA', 'Elapsed': 5},
            {'Action': 'output', 'Package': 'a', 'Output': 'ok\ta\t(cached)\n'},
            {'Action': 'pass', 'Package': 'a', 'Elapsed': 0},
            {'Action': 'output', 'Package': 'b', 'Output': '?\tb\t[no test files]\n'},
            {'Action': 'skip', 'Package': 'b'},
        )
        result = collect_go(p)
        self.assertTrue(result['all_packages_passed'])
        self.assertEqual(result['cached_package_count'], 1)
        self.assertEqual(result['fresh_package_count'], 0)
        self.assertEqual(result['tests'], [])

    def test_missing_extra_or_duplicate_package(self):
        e = {'Action': 'pass', 'Package': 'a', 'Elapsed': 1}
        for path, inventory in [(self.log(e), 'a\nb\n'), (self.log(e), 'b\n')]:
            with self.subTest(inventory=inventory), self.assertRaises(ValueError):
                collect_go(path, self.write('inventory', inventory))
        with self.assertRaises(ValueError):
            collect_go(self.log(e, e))

    def test_failed_build_and_package(self):
        result = collect_go(self.log({'Action': 'build-fail', 'ImportPath': 'a'},
                                     {'Action': 'fail', 'Package': 'a', 'Elapsed': 2}))
        self.assertFalse(result['all_packages_passed'])
        self.assertEqual(result['build_failures'], 1)

    def test_skip_not_equal_no_test_files(self):
        self.assertFalse(collect_go(self.log({'Action': 'skip', 'Package': 'a'}))['all_packages_passed'])

    def test_invalid_elapsed(self):
        for bad in (True, -1, float('nan'), '1'):
            with self.subTest(bad=bad), self.assertRaises(ValueError):
                collect_go(self.log({'Action': 'pass', 'Package': 'a', 'Elapsed': bad}))

    def test_repeated_test_attempts_not_summed(self):
        result = collect_go(self.log({'Action': 'pass', 'Package': 'a', 'Test': 'TestA', 'Elapsed': 1},
                                     {'Action': 'pass', 'Package': 'a', 'Test': 'TestA', 'Elapsed': 2},
                                     {'Action': 'pass', 'Package': 'a', 'Elapsed': 2}))
        self.assertEqual(len(result['tests'][0]['attempts']), 2)

    def test_playwright_counts_only(self):
        stats = dict(expected=4, unexpected=1, skipped=2, flaky=3)
        self.assertEqual(collect_playwright(self.write('pw', json.dumps({'stats': stats, 'suites': ['PRIVATE_FIXTURE_DATA']}))), stats)

    def test_playwright_invalid_or_empty(self):
        for stats in ({}, dict(expected=0, unexpected=0, skipped=0, flaky=0), dict(expected=True, unexpected=0, skipped=0, flaky=0)):
            with self.subTest(stats=stats), self.assertRaises((ValueError, KeyError)):
                collect_playwright(self.write('pw', json.dumps({'stats': stats})))

    def test_playwright_reports_require_each_suite_and_sum_counts(self):
        first = self.write('pw-mock', json.dumps({'stats': dict(expected=3, unexpected=0, skipped=0, flaky=0)}))
        second = self.write('pw-real', json.dumps({'stats': dict(expected=2, unexpected=0, skipped=0, flaky=0)}))
        self.assertEqual(collect_playwright_reports(first, second)['expected'], 5)
        second.write_text(json.dumps({'stats': dict(expected=0, unexpected=0, skipped=1, flaky=0)}))
        with self.assertRaises(ValueError):
            collect_playwright_reports(first, second)

    def test_stages_validated(self):
        self.assertEqual(collect_stages(self.write('stages', 'go-race\tPASS\t1500000000\n'))[0]['seconds'], 1.5)
        for bad in ('go-race\tPASS\t-1\n', 'invalid\tPASS\t1\n', 'go-race\tPASS\t1\ngo-race\tFAIL\t1\n'):
            with self.subTest(bad=bad), self.assertRaises(ValueError):
                collect_stages(self.write('stages', bad))


class VerifyIntegration(unittest.TestCase):
    def setUp(self):
        self.temp = tempfile.TemporaryDirectory()
        self.addCleanup(self.temp.cleanup)
        self.root = Path(self.temp.name)
        self.repo = self.root / 'repo'; self.repo.mkdir()
        self.bin = self.root / 'bin'; self.bin.mkdir()
        self.log = self.root / 'tmp'; self.log.mkdir()
        self.env = dict(os.environ, PATH=f'{self.bin}:{os.environ["PATH"]}', TMPDIR=str(self.log),
                        VERIFY_METRICS_FILE=str(self.root/'report.json'), GITHUB_STEP_SUMMARY=str(self.root/'summary.md'))
        for path in ('scripts/verify.sh', 'scripts/ci_metrics.py'):
            self.put(path, (SCRIPTS / Path(path).name).read_text())
        self.put('scripts/build-production.sh', 'exit 0\n')
        self.put('scripts/test-legacy-duplicates.sh', 'exit 0\n')
        self.put('frontend/package.json', '{"devDependencies":{"@axe-core/playwright":"fixture"}}')
        self.put('frontend/src/shared/api/generated/openapi.ts', 'generated\n')
        for name in ('navigation', 'library', 'components', 'audit', 'radar', 'accessibility', 'real-backend'):
            self.put('frontend/tests/'+name+'.spec.ts', '// fixture\n')
        self.mock('go', '''#!/usr/bin/env bash
set -eu
if [[ "$1" == build ]]; then exit 0; fi
if [[ "$1" == list ]]; then
  [[ "$*" == 'list ./...' || "$*" == 'list -race ./...' ]] || exit 91
  printf 'fixture/a\\n'; exit 0
fi
if [[ "$*" == 'test -json -v ./...' || "$*" == 'test -json -race -count=1 ./...' ]]; then
  printf '%s\\n' '{"Package":"fixture/a","Action":"output","Output":"PRIVATE_FIXTURE_DATA"}'
  if [[ ${MOCK_RACE_FAIL:-0} == 1 && "$*" == *-race* ]]; then
    printf '%s\\n' '{"Package":"fixture/a","Action":"fail","Elapsed":1}'
    exit 8
  fi
  printf '%s\\n' '{"Package":"fixture/a","Action":"pass","Elapsed":1}'
  exit 0
fi
if [[ "$*" == 'test -v ./...' || "$*" == 'test -race -count=1 ./...' || "$1" == vet || "$*" == *internal/core/sandbox* || "$*" == *internal/doccheck* ]]; then exit 0; fi
exit 92
''')
        self.mock('pnpm', '''#!/usr/bin/env bash
set -eu
if [[ "$3" == exec && "$4" == playwright ]]; then
  if [[ "$*" == *"test --list" ]]; then
    printf '%s\\n' '  audit.spec.ts:1:1 fixture' '  radar.spec.ts:1:1 fixture' '  accessibility.spec.ts:1:1 fixture'
    exit 0
  fi
  [[ "$*" == *--forbid-only* && "$*" == *--reporter=line,json* && -n ${PLAYWRIGHT_JSON_OUTPUT_FILE:-} ]] || exit 95
  printf '%s\\n' '{"stats":{"expected":2,"unexpected":0,"skipped":0,"flaky":0}}' > "$PLAYWRIGHT_JSON_OUTPUT_FILE"
  exit 0
fi
if [[ "$3" == exec ]]; then printf 'generated\\n' > "${@: -1}"; exit 0; fi
if [[ "$3" == build ]]; then exit 0; fi
if [[ "$3" == test:e2e ]]; then
  if [[ -n ${PLAYWRIGHT_JSON_OUTPUT_FILE:-} ]]; then
    [[ "$*" == *--forbid-only* && "$*" == *--reporter=line,json* ]] || exit 93
    printf '%s\\n' '{"stats":{"expected":2,"unexpected":0,"skipped":0,"flaky":0},"suites":["PRIVATE_FIXTURE_DATA"]}' > "$PLAYWRIGHT_JSON_OUTPUT_FILE"
  fi
  exit 0
fi
exit 94
''')
        self.mock('gitleaks', '#!/usr/bin/env bash\ncat >/dev/null\n')
        self.git('init','-q'); self.git('config','user.email','fixture@example.invalid'); self.git('config','user.name','Fixture')
        self.git('add','.'); self.git('commit','-qm','fixture')

    def put(self, rel, text):
        path = self.repo / rel; path.parent.mkdir(parents=True, exist_ok=True); path.write_text(text)

    def mock(self, name, text):
        path = self.bin/name; path.write_text(text); path.chmod(0o755)

    def git(self, *args):
        subprocess.run(['git', *args], cwd=self.repo, env=self.env, check=True, stdout=subprocess.DEVNULL)

    def verify(self, mode='baseline', group=None, **env):
        args = ['bash','scripts/verify.sh', mode,'--base','HEAD']
        if group is not None:
            args += ['--group', group]
        return subprocess.run(args, cwd=self.repo,
                              env=dict(self.env, **env), text=True, capture_output=True, timeout=30)

    def test_baseline_metrics_all_12_checks_and_no_raw_output(self):
        result = self.verify()
        self.assertEqual(result.returncode, 0, result.stdout+result.stderr)
        self.assertIn('RESULT baseline: 12 passed, 0 failed/blocked', result.stdout)
        report = (self.root/'report.json').read_text(); data = json.loads(report)
        self.assertEqual(len(data['stages']), 12)
        self.assertEqual(data['go']['go-race']['packages'][0]['package'], 'fixture/a')
        self.assertEqual(data['playwright']['expected'], 4)
        self.assertNotIn('PRIVATE_FIXTURE_DATA', report)
        self.assertNotIn('PRIVATE_FIXTURE_DATA', (self.root/'summary.md').read_text())
        self.assertEqual((self.root/'report.json').stat().st_mode & 0o777, 0o600)

    def test_race_failure_still_fails_and_reports(self):
        result = self.verify(MOCK_RACE_FAIL='1')
        self.assertNotEqual(result.returncode, 0)
        self.assertIn('FAIL  go-race (exit 8', result.stdout)
        data = json.loads((self.root/'report.json').read_text())
        self.assertFalse(data['go']['go-race']['all_packages_passed'])
        self.assertEqual(next(row['status'] for row in data['stages'] if row['name']=='go-race'), 'FAIL')

    def test_uninstrumented_contract(self):
        result = self.verify(VERIFY_METRICS_FILE='')
        self.assertEqual(result.returncode, 0, result.stdout+result.stderr)
        self.assertIn('RESULT baseline: 12 passed, 0 failed/blocked', result.stdout)
        self.assertFalse((self.root/'report.json').exists())

    def test_full_fixture_13_checks(self):
        if not shutil.which('node'):
            self.fail('node is required for full fixture')
        result = self.verify('full')
        self.assertEqual(result.returncode, 0, result.stdout+result.stderr)
        self.assertIn('RESULT full: 13 passed, 0 failed/blocked', result.stdout)
        self.assertEqual(len(json.loads((self.root/'report.json').read_text())['stages']), 13)

    def test_groups_partition_canonical_inventory(self):
        groups = {
            'static': ['diff-check', 'secrets', 'go-vet', 'doccheck'],
            'backend': ['go-tests'], 'race': ['sandbox-tests'], 'race_shards': ['go-race'],
            'build': ['production-build'], 'api': ['api-types'],
            'browser': ['existing-browser-prerequisites', 'playwright'],
            'legacy': ['legacy-duplicates'],
        }
        for mode in ('baseline', 'full'):
            with self.subTest(mode=mode):
                whole_path = self.root / (mode + '-whole.json')
                whole = self.verify(mode, VERIFY_METRICS_FILE=str(whole_path))
                self.assertEqual(whole.returncode, 0, whole.stdout+whole.stderr)
                report = json.loads(whole_path.read_text())
                self.assertEqual(report['group'], 'all')
                expected = [row['name'] for row in report['stages']]
                actual = []
                for group, names in groups.items():
                    with self.subTest(group=group):
                        path = self.root / (mode + '-' + group + '.json')
                        result = self.verify(mode, group, VERIFY_METRICS_FILE=str(path))
                        self.assertEqual(result.returncode, 0, result.stdout+result.stderr)
                        self.assertIn(f'RESULT {mode} group={group} (partial):', result.stdout)
                        self.assertNotIn(f'RESULT {mode}:', result.stdout)
                        data = json.loads(path.read_text())
                        self.assertEqual(data['group'], group)
                        stages = [row['name'] for row in data['stages']]
                        group_expected = (['full-test-prerequisites'] + names
                                          if mode == 'full' and group == 'browser' else names)
                        self.assertEqual(stages, group_expected)
                        self.assertTrue(all(row['status'] == 'PASS' for row in data['stages']))
                        actual.extend(stages)
                self.assertEqual(sorted(actual), sorted(expected))
                self.assertEqual(len(actual), len(set(actual)))

    def test_group_failure_and_invalid_arguments(self):
        failed = self.verify('baseline', 'race_shards', MOCK_RACE_FAIL='1')
        self.assertNotEqual(failed.returncode, 0)
        self.assertIn('FAIL  go-race (exit 8', failed.stdout)
        self.assertIn('RESULT baseline group=race_shards (partial): 0 passed, 1 failed/blocked', failed.stdout)
        for mode, group in [('baseline', 'all'), ('full', 'unknown'), ('docs', 'static'), ('quick', 'api')]:
            with self.subTest(mode=mode, group=group):
                result = self.verify(mode, group, VERIFY_METRICS_FILE='')
                self.assertEqual(result.returncode, 2)
                self.assertNotIn('RESULT', result.stdout)

    def test_stale_report_rejected(self):
        (self.root/'report.json').write_text('{}')
        result = self.verify()
        self.assertEqual(result.returncode, 2)
        self.assertIn('already exists', result.stderr)


if __name__ == '__main__':
    unittest.main(verbosity=2)
